package portalserver

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

type discussionStatsStudent struct {
	StudentID           int    `json:"studentId"`
	Username            string `json:"username"`
	Name                string `json:"name"`
	Questions           int    `json:"questions"`
	Statements          int    `json:"statements"`
	Answers             int    `json:"answers"`
	Comments            int    `json:"comments"`
	AcceptedAnswers     int    `json:"acceptedAnswers"`
	Endorsements        int    `json:"endorsements"`
	HelpfulVotes        int    `json:"helpfulVotes"`
	QuestionUpvotesCast int    `json:"questionUpvotesCast"`
	HelpfulReceived     int    `json:"helpfulReceived"`
	MeTooVotes          int    `json:"meTooVotes"`
	PollVotes           int    `json:"pollVotes"`
	PollParticipation   int    `json:"pollParticipation"`
	Reads               int    `json:"reads"`
	Contributions       int    `json:"contributions"`
	Karma               int    `json:"karma"`
	Earned              int    `json:"earned"`
	Lost                int    `json:"lost"`
	Net                 int    `json:"net"`
	Level               int    `json:"level"`
	Title               string `json:"title"`
	Rank                int    `json:"rank"`
	PointsToNextLevel   int    `json:"pointsToNextLevel"`
	DownvotesReceived   int    `json:"downvotesReceived"`
	LastActivityAt      string `json:"lastActivityAt,omitempty"`
}

type discussionStatsReport struct {
	Summary            map[string]any           `json:"summary"`
	Students           []discussionStatsStudent `json:"students"`
	Nonparticipants    []discussionStatsStudent `json:"nonparticipants"`
	ActivityByDate     []map[string]any         `json:"activityByDate"`
	ActivityByCategory []map[string]any         `json:"activityByCategory"`
}

func discussionCSVCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func discussionStatsScope(r *http.Request) (string, []any, error) {
	courseYearID, termID, err := discussionCourseQuery(r)
	if err != nil {
		return "", nil, err
	}
	conditions := []string{"t.course_year_id = ?", "t.term_id = ?", "t.deleted_at IS NULL"}
	args := []any{courseYearID, termID}
	for _, item := range []struct {
		name string
		op   string
	}{{"from", ">="}, {"to", "<="}} {
		raw := r.URL.Query().Get(item.name)
		if raw == "" {
			continue
		}
		parsed, err := parseDiscussionTime(raw)
		if err != nil {
			return "", nil, err
		}
		conditions = append(conditions, "t.created_at "+item.op+" ?")
		args = append(args, parsed)
	}
	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		categoryID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return "", nil, fmt.Errorf("invalid categoryId")
		}
		conditions = append(conditions, "t.category_id = ?")
		args = append(args, categoryID)
	}
	return strings.Join(conditions, " AND "), args, nil
}

func discussionCount(db dbtx, query string, args []any) (int, error) {
	var count int
	err := db.QueryRow(query, args...).Scan(&count)
	return count, err
}

func (s *Server) discussionStats(w http.ResponseWriter, r *http.Request, actor *discussionActor) (*discussionStatsReport, string, []any, error) {
	courseYearID, termID, err := discussionCourseQuery(r)
	if err != nil {
		return nil, "", nil, err
	}
	if s.discussionCourse(w, actor, courseYearID, termID) == nil {
		return nil, "", nil, fmt.Errorf("course access denied")
	}
	scope, args, err := discussionStatsScope(r)
	if err != nil {
		return nil, "", nil, err
	}
	roster, err := s.store.ListStudentsForCourse(courseYearID, termID)
	if err != nil {
		return nil, "", nil, err
	}
	students := map[int]*discussionStatsStudent{}
	for _, student := range roster {
		name := strings.TrimSpace(student.FirstName + " " + student.LastName)
		if name == "" {
			name = student.Username
		}
		students[student.StudentID] = &discussionStatsStudent{StudentID: student.StudentID, Username: student.Username, Name: name}
	}
	summary := map[string]any{
		"questions": 0, "statements": 0, "announcements": 0, "polls": 0,
		"answers": 0, "comments": 0, "acceptedAnswers": 0, "endorsements": 0,
		"helpfulVotes": 0, "pollVotes": 0, "pollParticipants": 0, "activeStudents": 0,
		"totalStudents": len(roster), "reads": 0,
	}
	rows, err := s.store.db.Query(`SELECT t.kind, COUNT(*) FROM discussion_threads t WHERE `+scope+` GROUP BY t.kind`, args...)
	if err != nil {
		return nil, "", nil, err
	}
	for rows.Next() {
		var kind string
		var count int
		if err := rows.Scan(&kind, &count); err != nil {
			rows.Close()
			return nil, "", nil, err
		}
		summary[kind+"s"] = count
	}
	rows.Close()
	for name, query := range map[string]string{
		"answers":             `SELECT COUNT(*) FROM discussion_entries e JOIN discussion_threads t ON t.id = e.thread_id WHERE ` + scope + ` AND e.kind = 'answer' AND e.deleted_at IS NULL`,
		"comments":            `SELECT COUNT(*) FROM discussion_entries e JOIN discussion_threads t ON t.id = e.thread_id WHERE ` + scope + ` AND e.kind = 'comment' AND e.deleted_at IS NULL`,
		"acceptedAnswers":     `SELECT COUNT(*) FROM discussion_threads t WHERE ` + scope + ` AND t.accepted_entry_id IS NOT NULL`,
		"unansweredQuestions": `SELECT COUNT(*) FROM discussion_threads t WHERE ` + scope + ` AND t.kind = 'question' AND NOT EXISTS (SELECT 1 FROM discussion_entries e WHERE e.thread_id = t.id AND e.kind = 'answer' AND e.deleted_at IS NULL)`,
		"unresolvedQuestions": `SELECT COUNT(*) FROM discussion_threads t WHERE ` + scope + ` AND t.kind = 'question' AND t.accepted_entry_id IS NULL`,
		"endorsements":        `SELECT COUNT(*) FROM discussion_entries e JOIN discussion_threads t ON t.id = e.thread_id WHERE ` + scope + ` AND e.endorsed = 1 AND e.deleted_at IS NULL`,
		"helpfulVotes":        `SELECT COUNT(*) FROM discussion_reactions r JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope + ` AND r.kind = 'helpful'`,
		"pollVotes":           `SELECT COUNT(*) FROM discussion_poll_votes v JOIN discussion_threads t ON t.id = v.thread_id WHERE ` + scope,
		"pollParticipants":    `SELECT COUNT(DISTINCT v.student_pk) FROM discussion_poll_votes v JOIN discussion_threads t ON t.id = v.thread_id WHERE ` + scope,
		"reads":               `SELECT COUNT(*) FROM discussion_reads r JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope,
	} {
		count, err := discussionCount(s.store.db, query, args)
		if err != nil {
			return nil, "", nil, err
		}
		summary[name] = count
	}

	update := func(studentPK int, field string, amount int, activityAt string) {
		student := students[studentPK]
		if student == nil {
			return
		}
		switch field {
		case "questions":
			student.Questions += amount
		case "statements":
			student.Statements += amount
		case "answers":
			student.Answers += amount
		case "comments":
			student.Comments += amount
		case "acceptedAnswers":
			student.AcceptedAnswers += amount
		case "endorsements":
			student.Endorsements += amount
		case "helpfulVotes":
			student.HelpfulVotes += amount
		case "questionUpvotesCast":
			student.QuestionUpvotesCast += amount
		case "helpfulReceived":
			student.HelpfulReceived += amount
		case "meTooVotes":
			student.MeTooVotes += amount
		case "pollVotes":
			student.PollVotes += amount
		case "pollParticipation":
			student.PollParticipation += amount
		case "reads":
			student.Reads += amount
		}
		if activityAt > student.LastActivityAt {
			student.LastActivityAt = activityAt
		}
	}
	rows, err = s.store.db.Query(`SELECT t.student_pk, t.kind, COUNT(*), MAX(t.created_at) FROM discussion_threads t
		WHERE `+scope+` AND t.teacher = 0 GROUP BY t.student_pk, t.kind`, args...)
	if err != nil {
		return nil, "", nil, err
	}
	for rows.Next() {
		var studentPK, count int
		var kind, activityAt string
		if err := rows.Scan(&studentPK, &kind, &count, &activityAt); err != nil {
			rows.Close()
			return nil, "", nil, err
		}
		if kind == discussionQuestion || kind == discussionStatement {
			update(studentPK, kind+"s", count, activityAt)
		}
	}
	rows.Close()
	rows, err = s.store.db.Query(`SELECT e.student_pk, e.kind, COUNT(*), MAX(e.created_at), SUM(e.endorsed)
		FROM discussion_entries e JOIN discussion_threads t ON t.id = e.thread_id WHERE `+scope+`
		AND e.teacher = 0 AND e.deleted_at IS NULL GROUP BY e.student_pk, e.kind`, args...)
	if err != nil {
		return nil, "", nil, err
	}
	for rows.Next() {
		var studentPK, count, endorsements int
		var kind, activityAt string
		if err := rows.Scan(&studentPK, &kind, &count, &activityAt, &endorsements); err != nil {
			rows.Close()
			return nil, "", nil, err
		}
		if kind == discussionAnswer || kind == discussionComment {
			update(studentPK, kind+"s", count, activityAt)
		}
		update(studentPK, "endorsements", endorsements, activityAt)
	}
	rows.Close()
	for field, query := range map[string]string{
		"acceptedAnswers":     `SELECT e.student_pk, COUNT(*), MAX(e.created_at) FROM discussion_entries e JOIN discussion_threads t ON t.accepted_entry_id = e.id WHERE ` + scope + ` GROUP BY e.student_pk`,
		"helpfulReceived":     `SELECT e.student_pk, COUNT(*), MAX(r.created_at) FROM discussion_reactions r JOIN discussion_entries e ON e.id = r.entry_id JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope + ` AND r.kind = 'helpful' GROUP BY e.student_pk`,
		"helpfulVotes":        `SELECT r.student_pk, COUNT(*), MAX(r.created_at) FROM discussion_reactions r JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope + ` AND r.kind = 'helpful' GROUP BY r.student_pk`,
		"questionUpvotesCast": `SELECT r.student_pk, COUNT(*), MAX(r.created_at) FROM discussion_reactions r JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope + ` AND r.kind = 'upvote' AND r.entry_id = 0 GROUP BY r.student_pk`,
		"meTooVotes":          `SELECT r.student_pk, COUNT(*), MAX(r.created_at) FROM discussion_reactions r JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope + ` AND r.kind = 'me_too' GROUP BY r.student_pk`,
		"pollVotes":           `SELECT v.student_pk, COUNT(*), MAX(v.created_at) FROM discussion_poll_votes v JOIN discussion_threads t ON t.id = v.thread_id WHERE ` + scope + ` GROUP BY v.student_pk`,
		"pollParticipation":   `SELECT v.student_pk, COUNT(DISTINCT v.thread_id), MAX(v.created_at) FROM discussion_poll_votes v JOIN discussion_threads t ON t.id = v.thread_id WHERE ` + scope + ` GROUP BY v.student_pk`,
		"reads":               `SELECT r.student_pk, COUNT(*), MAX(r.last_read_at) FROM discussion_reads r JOIN discussion_threads t ON t.id = r.thread_id WHERE ` + scope + ` GROUP BY r.student_pk`,
	} {
		rows, err = s.store.db.Query(query, args...)
		if err != nil {
			return nil, "", nil, err
		}
		for rows.Next() {
			var studentPK, count int
			var activityAt string
			if err := rows.Scan(&studentPK, &count, &activityAt); err != nil {
				rows.Close()
				return nil, "", nil, err
			}
			update(studentPK, field, count, activityAt)
		}
		rows.Close()
	}
	studentList := []discussionStatsStudent{}
	nonparticipants := []discussionStatsStudent{}
	karmaResult, err := s.store.CalculateDiscussionKarmaContext(r.Context(), courseYearID, termID)
	if err != nil {
		return nil, "", nil, err
	}
	for _, karma := range karmaResult.Students {
		student := students[karma.StudentID]
		if student == nil {
			continue
		}
		student.Karma, student.Earned, student.Lost, student.Net = karma.Karma, karma.Earned, karma.Lost, karma.Net
		student.Level, student.Title, student.Rank = karma.Level, karma.Title, karma.Rank
		student.PointsToNextLevel = karma.PointsToNextLevel
		student.DownvotesReceived = karma.DownvotesReceived
	}
	active := 0
	for _, student := range students {
		student.Contributions = student.Questions + student.Statements + student.Answers + student.Comments
		if student.Contributions+student.HelpfulVotes+student.QuestionUpvotesCast+student.MeTooVotes+student.PollVotes > 0 {
			active++
		} else {
			nonparticipants = append(nonparticipants, *student)
		}
		studentList = append(studentList, *student)
	}
	summary["activeStudents"] = active
	sort.Slice(studentList, func(i, j int) bool { return studentList[i].StudentID < studentList[j].StudentID })
	sort.Slice(nonparticipants, func(i, j int) bool { return nonparticipants[i].StudentID < nonparticipants[j].StudentID })

	activityByDate := []map[string]any{}
	rows, err = s.store.db.Query(`SELECT day, SUM(threads), SUM(answers), SUM(comments) FROM (
		SELECT substr(t.created_at, 1, 10) day, COUNT(*) threads, 0 answers, 0 comments FROM discussion_threads t WHERE `+scope+` GROUP BY day
		UNION ALL SELECT substr(e.created_at, 1, 10), 0, SUM(e.kind = 'answer'), SUM(e.kind = 'comment')
		FROM discussion_entries e JOIN discussion_threads t ON t.id = e.thread_id WHERE `+scope+` AND e.deleted_at IS NULL GROUP BY substr(e.created_at, 1, 10)
	) GROUP BY day ORDER BY day`, append(append([]any{}, args...), args...)...)
	if err != nil {
		return nil, "", nil, err
	}
	for rows.Next() {
		var day string
		var threads, answers, comments int
		if err := rows.Scan(&day, &threads, &answers, &comments); err != nil {
			rows.Close()
			return nil, "", nil, err
		}
		activityByDate = append(activityByDate, map[string]any{"date": day, "threads": threads, "answers": answers, "comments": comments})
	}
	rows.Close()
	activityByCategory := []map[string]any{}
	rows, err = s.store.db.Query(`SELECT COALESCE(c.name, 'Uncategorized'), COUNT(*) FROM discussion_threads t
		LEFT JOIN discussion_categories c ON c.id = t.category_id WHERE `+scope+` GROUP BY t.category_id ORDER BY c.sort_order, c.name`, args...)
	if err != nil {
		return nil, "", nil, err
	}
	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			rows.Close()
			return nil, "", nil, err
		}
		activityByCategory = append(activityByCategory, map[string]any{"category": name, "threads": count})
	}
	rows.Close()

	firstResponse, resolution, unresolvedAge, err := s.discussionTimingStats(scope, args)
	if err != nil {
		return nil, "", nil, err
	}
	summary["averageFirstResponseSeconds"] = firstResponse
	summary["averageResolutionSeconds"] = resolution
	summary["averageUnresolvedAgeSeconds"] = unresolvedAge
	return &discussionStatsReport{Summary: summary, Students: studentList, Nonparticipants: nonparticipants,
		ActivityByDate: activityByDate, ActivityByCategory: activityByCategory}, scope, args, nil
}

func (s *Server) discussionTimingStats(scope string, args []any) (float64, float64, float64, error) {
	average := func(query string) (float64, error) {
		var value *float64
		if err := s.store.db.QueryRow(query, args...).Scan(&value); err != nil {
			return 0, err
		}
		if value == nil {
			return 0, nil
		}
		return *value, nil
	}
	first, err := average(`SELECT AVG(strftime('%s', first_answer.created_at) - strftime('%s', t.created_at)) FROM discussion_threads t
		JOIN (SELECT thread_id, MIN(created_at) created_at FROM discussion_entries WHERE kind = 'answer' AND deleted_at IS NULL GROUP BY thread_id) first_answer
		ON first_answer.thread_id = t.id WHERE ` + scope + ` AND t.kind = 'question'`)
	if err != nil {
		return 0, 0, 0, err
	}
	resolution, err := average(`SELECT AVG(strftime('%s', e.created_at) - strftime('%s', t.created_at)) FROM discussion_threads t
		JOIN discussion_entries e ON e.id = t.accepted_entry_id WHERE ` + scope + ` AND t.kind = 'question'`)
	if err != nil {
		return 0, 0, 0, err
	}
	unresolved, err := average(`SELECT AVG(strftime('%s', 'now') - strftime('%s', t.created_at)) FROM discussion_threads t
		WHERE ` + scope + ` AND t.kind = 'question' AND t.accepted_entry_id IS NULL`)
	return first, resolution, unresolved, err
}

func (s *Server) handleDiscussionStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, false)
	if actor == nil {
		return
	}
	report, _, _, err := s.discussionStats(w, r, actor)
	if err != nil {
		if report == nil && err.Error() != "course access denied" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}
	if !actor.Teacher {
		for _, student := range report.Students {
			if student.StudentID == actor.StudentPK {
				writeJSON(w, http.StatusOK, map[string]any{"stats": map[string]any{
					"questions": student.Questions, "statements": student.Statements, "answers": student.Answers,
					"comments": student.Comments, "acceptedAnswers": student.AcceptedAnswers, "endorsements": student.Endorsements,
					"helpfulVotes": student.HelpfulVotes, "questionUpvotesCast": student.QuestionUpvotesCast,
					"helpfulReceived": student.HelpfulReceived, "meTooVotes": student.MeTooVotes,
					"pollVotes": student.PollVotes, "pollParticipation": student.PollParticipation, "reads": student.Reads,
					"contributions": student.Contributions, "karma": student.Karma, "earned": student.Earned,
					"lost": student.Lost, "net": student.Net, "level": student.Level, "title": student.Title,
					"rank": student.Rank, "pointsToNextLevel": student.PointsToNextLevel, "downvotesReceived": student.DownvotesReceived,
				}})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"stats": map[string]int{}})
		return
	}
	sortField := r.URL.Query().Get("sort")
	descending := r.URL.Query().Get("order") == "desc"
	if sortField != "" {
		allowed := map[string]bool{"name": true, "contributions": true, "answers": true, "acceptedAnswers": true,
			"endorsements": true, "helpfulVotes": true, "pollParticipation": true, "reads": true, "lastActivityAt": true,
			"karma": true, "rank": true, "level": true, "earned": true, "lost": true, "downvotesReceived": true}
		if !allowed[sortField] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid student sort field"})
			return
		}
		sort.SliceStable(report.Students, func(i, j int) bool {
			a, b := report.Students[i], report.Students[j]
			if descending {
				a, b = b, a
			}
			less := false
			switch sortField {
			case "name":
				less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
			case "contributions":
				less = a.Contributions < b.Contributions
			case "answers":
				less = a.Answers < b.Answers
			case "acceptedAnswers":
				less = a.AcceptedAnswers < b.AcceptedAnswers
			case "endorsements":
				less = a.Endorsements < b.Endorsements
			case "helpfulVotes":
				less = a.HelpfulVotes < b.HelpfulVotes
			case "pollParticipation":
				less = a.PollParticipation < b.PollParticipation
			case "reads":
				less = a.Reads < b.Reads
			case "lastActivityAt":
				less = a.LastActivityAt < b.LastActivityAt
			case "karma":
				less = a.Karma < b.Karma
			case "rank":
				less = a.Rank < b.Rank
			case "level":
				less = a.Level < b.Level
			case "earned":
				less = a.Earned < b.Earned
			case "lost":
				less = a.Lost < b.Lost
			case "downvotesReceived":
				less = a.DownvotesReceived < b.DownvotesReceived
			}
			return less
		})
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleDiscussionStatsCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, false)
	if actor == nil || !actor.Teacher {
		return
	}
	report, _, _, err := s.discussionStats(w, r, actor)
	if err != nil {
		if err.Error() != "course access denied" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="discussion-participation.csv"`)
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"student_id", "username", "name", "questions", "statements", "answers", "comments",
		"accepted_answers", "endorsements", "helpful_votes", "helpful_received", "me_too_votes", "poll_votes",
		"poll_participation", "reads", "contributions", "karma", "earned", "lost", "net", "level", "title", "rank", "points_to_next_level", "downvotes_received", "last_activity_at"})
	for _, student := range report.Students {
		_ = writer.Write([]string{strconv.Itoa(student.StudentID), discussionCSVCell(student.Username), discussionCSVCell(student.Name),
			strconv.Itoa(student.Questions), strconv.Itoa(student.Statements), strconv.Itoa(student.Answers), strconv.Itoa(student.Comments),
			strconv.Itoa(student.AcceptedAnswers), strconv.Itoa(student.Endorsements), strconv.Itoa(student.HelpfulVotes),
			strconv.Itoa(student.HelpfulReceived), strconv.Itoa(student.MeTooVotes), strconv.Itoa(student.PollVotes),
			strconv.Itoa(student.PollParticipation), strconv.Itoa(student.Reads), strconv.Itoa(student.Contributions),
			strconv.Itoa(student.Karma), strconv.Itoa(student.Earned), strconv.Itoa(student.Lost), strconv.Itoa(student.Net),
			strconv.Itoa(student.Level), discussionCSVCell(student.Title), strconv.Itoa(student.Rank), strconv.Itoa(student.PointsToNextLevel),
			strconv.Itoa(student.DownvotesReceived), student.LastActivityAt})
	}
	writer.Flush()
}
