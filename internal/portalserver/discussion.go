package portalserver

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxDiscussionTitleLength = 300
	maxDiscussionBodyLength  = 100000
	maxDiscussionEntryLength = 50000
)

type discussionActor struct {
	Teacher     bool
	StudentPK   int
	Username    string
	DisplayName string
}

type discussionThreadRequest struct {
	CourseYearID int                    `json:"courseYearId"`
	TermID       int                    `json:"termId"`
	CategoryID   *int64                 `json:"categoryId"`
	Kind         string                 `json:"kind"`
	Title        string                 `json:"title"`
	Body         string                 `json:"body"`
	Anonymous    bool                   `json:"anonymous"`
	Private      bool                   `json:"private"`
	ScheduledAt  string                 `json:"scheduledAt"`
	Poll         *discussionPollRequest `json:"poll"`
}

type discussionPollRequest struct {
	MultipleChoice    bool     `json:"multipleChoice"`
	OpensAt           string   `json:"opensAt"`
	ClosesAt          string   `json:"closesAt"`
	ResultsVisibility string   `json:"resultsVisibility"`
	AllowRevote       bool     `json:"allowRevote"`
	Options           []string `json:"options"`
}

func discussionMethodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func decodeDiscussionJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return false
	}
	return true
}

func (s *Server) discussionActor(w http.ResponseWriter, r *http.Request, mutation bool) *discussionActor {
	if strings.HasPrefix(r.URL.Path, "/api/admin/") {
		return &discussionActor{Teacher: true, Username: "teacher", DisplayName: s.config.TeacherName}
	}
	claims, err := s.readToken(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return nil
	}
	if mutation && s.isDemo(claims) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "demo account is read-only"})
		return nil
	}
	return &discussionActor{StudentPK: claims.StudentID, Username: claims.Username, DisplayName: s.config.TeacherName}
}

func (s *Server) discussionCourse(w http.ResponseWriter, actor *discussionActor, courseYearID, termID int) *CourseInfo {
	course, err := s.store.GetCourse(courseYearID, termID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load course"})
		return nil
	}
	if course == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "course not found"})
		return nil
	}
	if !actor.Teacher {
		enrolled, err := s.enrolled(actor.StudentPK, courseYearID, termID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to verify enrollment"})
			return nil
		}
		if !enrolled {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "not enrolled in this course"})
			return nil
		}
	}
	return course
}

func discussionCourseQuery(r *http.Request) (int, int, error) {
	courseYearID, err := strconv.Atoi(r.URL.Query().Get("courseYearId"))
	if err != nil {
		return 0, 0, fmt.Errorf("courseYearId and termId are required")
	}
	termID, err := strconv.Atoi(r.URL.Query().Get("termId"))
	if err != nil {
		return 0, 0, fmt.Errorf("courseYearId and termId are required")
	}
	return courseYearID, termID, nil
}

func discussionPathID(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(r.PathValue(name), 10, 64)
}

func (s *Server) visibleDiscussionThread(w http.ResponseWriter, actor *discussionActor, id int64) *DiscussionThread {
	thread, err := s.store.DiscussionThread(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load discussion"})
		return nil
	}
	if thread == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "discussion not found"})
		return nil
	}
	if s.discussionCourse(w, actor, thread.CourseYearID, thread.TermID) == nil {
		return nil
	}
	if actor.Teacher {
		return thread
	}
	now := discussionNow()
	own := !thread.Teacher && thread.StudentPK == actor.StudentPK
	if thread.DeletedAt != nil || thread.Hidden || (thread.Private && !own) ||
		(!own && (thread.Pending || (thread.ScheduledAt != nil && *thread.ScheduledAt > now))) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "discussion not found"})
		return nil
	}
	return thread
}

func (actor *discussionActor) teacherName() string {
	if strings.TrimSpace(actor.DisplayName) != "" {
		return actor.DisplayName
	}
	return "Teacher"
}

func (s *Server) discussionAuthorName(actor *discussionActor, courseYearID, termID int) string {
	if actor.Teacher {
		return actor.teacherName()
	}
	students, err := s.store.ListStudentsForCourse(courseYearID, termID)
	if err == nil {
		for _, student := range students {
			if student.StudentID == actor.StudentPK {
				name := strings.TrimSpace(student.FirstName + " " + student.LastName)
				if name != "" {
					return name
				}
			}
		}
	}
	return actor.Username
}

func (s *Store) discussionRestricted(courseYearID, termID, studentPK int) (bool, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM discussion_restrictions
		WHERE course_year_id = ? AND term_id = ? AND student_pk = ?
		AND (expires_at IS NULL OR expires_at > ?)`, courseYearID, termID, studentPK, discussionNow()).Scan(&count)
	return count > 0, err
}

func discussionAuthorJSON(actor *discussionActor, owner *DiscussionThread) map[string]any {
	return discussionOwnershipJSON(actor, owner.Teacher, owner.StudentPK, owner.AuthorName, owner.Anonymous, owner.ID, nil)
}

func discussionOwnershipJSON(actor *discussionActor, teacher bool, studentPK int, authorName string, anonymous bool, threadID int64, store *Store) map[string]any {
	if actor.Teacher {
		out := map[string]any{
			"role":      "student",
			"name":      authorName,
			"anonymous": anonymous && !teacher,
		}
		if teacher {
			out["role"] = "teacher"
			out["name"] = actor.teacherName()
			out["anonymous"] = false
		} else {
			out["studentId"] = studentPK
		}
		return out
	}
	if teacher {
		return map[string]any{"role": "teacher", "displayName": actor.teacherName(), "anonymous": false, "isOwn": false}
	}
	own := studentPK == actor.StudentPK
	if anonymous {
		displayName := "Anonymous classmate"
		if own {
			displayName = "You (anonymous to classmates)"
		} else if store != nil {
			if alias, err := store.discussionAlias(threadID, studentPK); err == nil {
				displayName = alias
			}
		}
		return map[string]any{"role": "student", "displayName": displayName, "anonymous": true, "isOwn": own}
	}
	displayName := authorName
	if own {
		displayName = "You"
	}
	return map[string]any{"role": "student", "displayName": displayName, "anonymous": false, "isOwn": own}
}

func (s *Server) discussionThreadJSON(actor *discussionActor, thread *DiscussionThread, detail bool) (map[string]any, error) {
	author := discussionOwnershipJSON(actor, thread.Teacher, thread.StudentPK, thread.AuthorName, thread.Anonymous, thread.ID, s.store)
	out := map[string]any{
		"id":              thread.ID,
		"courseYearId":    thread.CourseYearID,
		"termId":          thread.TermID,
		"categoryId":      thread.CategoryID,
		"kind":            thread.Kind,
		"title":           thread.Title,
		"body":            thread.Body,
		"author":          author,
		"anonymous":       thread.Anonymous,
		"private":         thread.Private,
		"pinned":          thread.Pinned,
		"locked":          thread.Locked,
		"acceptedEntryId": thread.AcceptedEntryID,
		"duplicateOf":     thread.DuplicateOf,
		"scheduledAt":     thread.ScheduledAt,
		"createdAt":       thread.CreatedAt,
		"editedAt":        thread.EditedAt,
		"lastActivityAt":  thread.LastActivityAt,
	}
	if actor.Teacher {
		out["pending"] = thread.Pending
		out["hidden"] = thread.Hidden
		out["moderationFeedback"] = thread.ModerationFeedback
		out["deletedAt"] = thread.DeletedAt
	} else {
		own := !thread.Teacher && thread.StudentPK == actor.StudentPK
		out["pending"] = own && thread.Pending
		if own {
			out["moderationFeedback"] = thread.ModerationFeedback
		}
	}
	counts, err := s.store.discussionCounts(thread.ID, actor.StudentPK)
	if err != nil {
		return nil, err
	}
	for key, value := range counts {
		out[key] = value
	}
	if actor.Teacher {
		var unread int
		if err := s.store.db.QueryRow(`SELECT EXISTS (
			SELECT 1 FROM admin_notifications
			WHERE thread_id = ? AND kind = ? AND read_at IS NULL
		)`, thread.ID, adminNotificationNewQuestion).Scan(&unread); err != nil {
			return nil, err
		}
		out["unread"] = unread != 0
	}
	var revisionCount int
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_revisions WHERE thread_id = ? AND entry_id IS NULL`, thread.ID).Scan(&revisionCount); err != nil {
		return nil, err
	}
	out["revisionCount"] = revisionCount
	attachments, err := s.store.DiscussionAttachments(thread.ID, nil)
	if err != nil {
		return nil, err
	}
	out["attachments"] = discussionAttachmentsJSON(actor, attachments)
	if !detail {
		return out, nil
	}
	entries, err := s.store.DiscussionEntries(thread.ID, actor.Teacher)
	if err != nil {
		return nil, err
	}
	entryJSON := []map[string]any{}
	for i := range entries {
		mapped, err := s.discussionEntryJSON(actor, thread, &entries[i])
		if err != nil {
			return nil, err
		}
		entryJSON = append(entryJSON, mapped)
	}
	if thread.AcceptedEntryID != nil {
		sort.SliceStable(entryJSON, func(i, j int) bool {
			return entryJSON[i]["id"] == *thread.AcceptedEntryID
		})
	}
	out["entries"] = entryJSON
	if thread.Kind == discussionPoll {
		poll, err := s.discussionPollJSON(actor, thread.ID)
		if err != nil {
			return nil, err
		}
		out["poll"] = poll
	}
	return out, nil
}

func (s *Server) discussionEntryJSON(actor *discussionActor, thread *DiscussionThread, entry *DiscussionEntry) (map[string]any, error) {
	out := map[string]any{
		"id":        entry.ID,
		"threadId":  entry.ThreadID,
		"parentId":  entry.ParentID,
		"answerId":  entry.AnswerID,
		"kind":      entry.Kind,
		"body":      entry.Body,
		"author":    discussionOwnershipJSON(actor, entry.Teacher, entry.StudentPK, entry.AuthorName, entry.Anonymous, thread.ID, s.store),
		"anonymous": entry.Anonymous,
		"endorsed":  entry.Endorsed,
		"accepted":  thread.AcceptedEntryID != nil && *thread.AcceptedEntryID == entry.ID,
		"createdAt": entry.CreatedAt,
		"editedAt":  entry.EditedAt,
	}
	if actor.Teacher {
		out["deletedAt"] = entry.DeletedAt
	}
	var helpful, reacted, downvotes, downvoted, revisions int
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND kind = 'helpful'`, thread.ID, entry.ID).Scan(&helpful); err != nil {
		return nil, err
	}
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND student_pk = ? AND kind = 'helpful'`, thread.ID, entry.ID, actor.StudentPK).Scan(&reacted); err != nil {
		return nil, err
	}
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND kind = 'downvote'`, thread.ID, entry.ID).Scan(&downvotes); err != nil {
		return nil, err
	}
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND student_pk = ? AND kind = 'downvote'`, thread.ID, entry.ID, actor.StudentPK).Scan(&downvoted); err != nil {
		return nil, err
	}
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_revisions WHERE thread_id = ? AND entry_id = ?`, thread.ID, entry.ID).Scan(&revisions); err != nil {
		return nil, err
	}
	out["helpfulCount"], out["helpful"], out["downvoteCount"], out["downvote"], out["revisionCount"] = helpful, reacted > 0, downvotes, downvoted > 0, revisions
	attachments, err := s.store.DiscussionAttachments(thread.ID, &entry.ID)
	if err != nil {
		return nil, err
	}
	out["attachments"] = discussionAttachmentsJSON(actor, attachments)
	return out, nil
}

func parseDiscussionFilter(r *http.Request, actor *discussionActor) (DiscussionFilter, error) {
	courseYearID, termID, err := discussionCourseQuery(r)
	if err != nil {
		return DiscussionFilter{}, err
	}
	query := r.URL.Query()
	boolValue := func(name string) bool {
		value, _ := strconv.ParseBool(query.Get(name))
		return value
	}
	categoryID, _ := strconv.ParseInt(query.Get("categoryId"), 10, 64)
	limit, _ := strconv.Atoi(query.Get("limit"))
	filter := DiscussionFilter{
		CourseYearID: courseYearID, TermID: termID, StudentPK: actor.StudentPK, Teacher: actor.Teacher,
		Query: strings.TrimSpace(query.Get("q")), CategoryID: categoryID, Kind: query.Get("kind"),
		DeletedOnly: boolValue("deletedOnly"), Aging: boolValue("aging"),
		Unread: boolValue("unread"), Updated: boolValue("updated"), Unanswered: boolValue("unanswered"),
		Unresolved: boolValue("unresolved"), Endorsed: boolValue("endorsed"), Following: boolValue("following"),
		Bookmarked: boolValue("bookmarked"), Mine: boolValue("mine"), Staff: boolValue("staff"),
		Private: boolValue("private"), Pending: boolValue("pending"), Hidden: boolValue("hidden"),
		IncludeDeleted: boolValue("includeDeleted"), From: query.Get("from"), To: query.Get("to"),
		Order: query.Get("order"), Limit: limit, Cursor: query.Get("cursor"),
	}
	if filter.Order != "" && filter.Order != "created" && filter.Order != "activity" {
		return DiscussionFilter{}, fmt.Errorf("order must be activity or created")
	}
	validKinds := map[string]bool{"": true, discussionQuestion: true, discussionStatement: true, discussionAnnouncement: true, discussionPoll: true}
	if !validKinds[filter.Kind] {
		return DiscussionFilter{}, fmt.Errorf("invalid discussion type")
	}
	if filter.DeletedOnly {
		filter.IncludeDeleted = true
	}
	for _, value := range []*string{&filter.From, &filter.To} {
		if *value != "" {
			parsed, err := parseDiscussionTime(*value)
			if err != nil {
				return DiscussionFilter{}, err
			}
			*value = parsed
		}
	}
	return filter, nil
}

func (s *Server) handleDiscussions(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		filter, err := parseDiscussionFilter(r, actor)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if s.discussionCourse(w, actor, filter.CourseYearID, filter.TermID) == nil {
			return
		}
		threads, next, err := s.store.ListDiscussionThreads(filter)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		out := []map[string]any{}
		for i := range threads {
			mapped, err := s.discussionThreadJSON(actor, &threads[i], false)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to map discussions"})
				return
			}
			out = append(out, mapped)
		}
		writeJSON(w, http.StatusOK, map[string]any{"threads": out, "nextCursor": next})
	case http.MethodPost:
		s.createDiscussionThread(w, r, actor)
	default:
		discussionMethodNotAllowed(w)
	}
}

func parseDiscussionTime(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		if parsed, err = time.ParseInLocation("2006-01-02T15:04", raw, time.Local); err != nil {
			return "", fmt.Errorf("invalid date %q", raw)
		}
	}
	return parsed.UTC().Format(time.RFC3339), nil
}

func optionalDiscussionTime(raw string) (*string, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := parseDiscussionTime(raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (s *Server) createDiscussionThread(w http.ResponseWriter, r *http.Request, actor *discussionActor) {
	var req discussionThreadRequest
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	if s.discussionCourse(w, actor, req.CourseYearID, req.TermID) == nil {
		return
	}
	req.Kind = strings.TrimSpace(req.Kind)
	if req.Kind == "" {
		req.Kind = discussionQuestion
	}
	validKinds := map[string]bool{discussionQuestion: true, discussionStatement: true, discussionAnnouncement: true, discussionPoll: true}
	if !validKinds[req.Kind] || (req.Kind == discussionAnnouncement && !actor.Teacher) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid discussion type"})
		return
	}
	req.Title, req.Body = strings.TrimSpace(req.Title), strings.TrimSpace(req.Body)
	if req.Title == "" || len(req.Title) > maxDiscussionTitleLength || req.Body == "" || len(req.Body) > maxDiscussionBodyLength {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title and body are required within size limits"})
		return
	}
	if !actor.Teacher {
		restricted, err := s.store.discussionRestricted(req.CourseYearID, req.TermID, actor.StudentPK)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check posting access"})
			return
		}
		if restricted {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "posting is restricted"})
			return
		}
		req.ScheduledAt = ""
	}
	scheduledAt, err := optionalDiscussionTime(req.ScheduledAt)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pending := false
	if req.CategoryID != nil {
		category, err := s.store.DiscussionCategory(*req.CategoryID)
		if err != nil || category == nil || category.CourseYearID != req.CourseYearID || category.TermID != req.TermID || (!actor.Teacher && !category.Active) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid category"})
			return
		}
		pending = !actor.Teacher && category.ApprovalRequired
	}
	thread := &DiscussionThread{
		CourseYearID: req.CourseYearID, TermID: req.TermID, CategoryID: req.CategoryID, Kind: req.Kind,
		Title: req.Title, Body: req.Body, StudentPK: actor.StudentPK, AuthorName: s.discussionAuthorName(actor, req.CourseYearID, req.TermID),
		Teacher: actor.Teacher, Anonymous: !actor.Teacher && req.Anonymous, Private: !actor.Teacher && req.Private,
		Pending: pending, ScheduledAt: scheduledAt,
	}
	var poll *DiscussionPoll
	options := []DiscussionPollOption{}
	if req.Kind == discussionPoll {
		if req.Poll == nil || len(req.Poll.Options) < 2 || len(req.Poll.Options) > 20 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "poll requires between 2 and 20 options"})
			return
		}
		visibility := req.Poll.ResultsVisibility
		if visibility == "" {
			visibility = "after_vote"
		}
		if visibility != "always" && visibility != "after_vote" && visibility != "after_close" && visibility != "teachers" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid poll result visibility"})
			return
		}
		opensAt, err := optionalDiscussionTime(req.Poll.OpensAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		closesAt, err := optionalDiscussionTime(req.Poll.ClosesAt)
		if err != nil || (opensAt != nil && closesAt != nil && *closesAt <= *opensAt) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "poll closing time must be after opening time"})
			return
		}
		if visibility == "after_close" && closesAt == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "after-close polls require a closing time"})
			return
		}
		poll = &DiscussionPoll{MultipleChoice: req.Poll.MultipleChoice, OpensAt: opensAt, ClosesAt: closesAt,
			ResultsVisibility: visibility, AllowRevote: req.Poll.AllowRevote}
		seen := map[string]bool{}
		for _, label := range req.Poll.Options {
			label = strings.TrimSpace(label)
			if label == "" || len(label) > 500 || seen[strings.ToLower(label)] {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "poll options must be unique and within size limits"})
				return
			}
			seen[strings.ToLower(label)] = true
			options = append(options, DiscussionPollOption{Label: label})
		}
	}
	if err := s.store.CreateDiscussionThread(thread, poll, options); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create discussion"})
		return
	}
	if !thread.Teacher && thread.Kind == discussionQuestion {
		s.queueAdminQuestion(thread)
	}
	if thread.Kind == discussionAnnouncement && thread.ScheduledAt == nil && !thread.Pending {
		s.notifyAnnouncement(thread)
	}
	s.logActivity(actor.StudentPK, actor.Username, activityDiscussionCreate, thread.Title)
	mapped, err := s.discussionThreadJSON(actor, thread, true)
	if err != nil {
		mapped = map[string]any{"id": thread.ID, "kind": thread.Kind, "title": thread.Title}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"thread": mapped})
}

func (s *Server) notifyAnnouncement(thread *DiscussionThread) {
	students, err := s.store.ListStudentsForCourse(thread.CourseYearID, thread.TermID)
	if err != nil {
		return
	}
	recipients := []int{}
	for _, student := range students {
		if !thread.Private || student.StudentID == thread.StudentPK {
			recipients = append(recipients, student.StudentID)
		}
	}
	_ = s.store.notifyThread(thread.ID, 0, "announcement", recipients...)
}

func (s *Server) handleDiscussionByID(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid discussion id"})
		return
	}
	thread := s.visibleDiscussionThread(w, actor, id)
	if thread == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		if actor.Teacher {
			if err := s.store.MarkAdminQuestionNotificationRead(thread.ID); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark discussion read"})
				return
			}
		} else if !s.isDemoClaims(actor) {
			s.markDiscussionRead(thread.ID, actor.StudentPK)
		}
		mapped, err := s.discussionThreadJSON(actor, thread, true)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load discussion"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"thread": mapped})
	case http.MethodPatch:
		s.updateDiscussionThread(w, r, actor, thread)
	case http.MethodDelete:
		if !actor.Teacher && (thread.Teacher || thread.StudentPK != actor.StudentPK || thread.Locked) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the author can delete this discussion"})
			return
		}
		now := discussionNow()
		if _, err := s.store.db.Exec(`UPDATE discussion_threads SET deleted_at = ? WHERE id = ?`, now, thread.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete discussion"})
			return
		}
		s.logActivity(actor.StudentPK, actor.Username, activityDiscussionModerate, "soft-delete thread "+strconv.FormatInt(thread.ID, 10))
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		discussionMethodNotAllowed(w)
	}
}

func (s *Server) isDemoClaims(actor *discussionActor) bool {
	return s.demoEnabled && actor.Username == demoUsername
}

type discussionThreadUpdate struct {
	CategoryID         *int64  `json:"categoryId"`
	Title              *string `json:"title"`
	Body               *string `json:"body"`
	Anonymous          *bool   `json:"anonymous"`
	Private            *bool   `json:"private"`
	Pending            *bool   `json:"pending"`
	Hidden             *bool   `json:"hidden"`
	Pinned             *bool   `json:"pinned"`
	Locked             *bool   `json:"locked"`
	DuplicateOf        *int64  `json:"duplicateOf"`
	ClearDuplicate     bool    `json:"clearDuplicate"`
	ScheduledAt        *string `json:"scheduledAt"`
	ModerationFeedback *string `json:"moderationFeedback"`
	Restore            bool    `json:"restore"`
	CategoryIDSet      bool    `json:"-"`
	ScheduledAtSet     bool    `json:"-"`
}

func (u *discussionThreadUpdate) UnmarshalJSON(data []byte) error {
	type updateAlias discussionThreadUpdate
	var decoded updateAlias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*u = discussionThreadUpdate(decoded)
	for key := range fields {
		if strings.EqualFold(key, "categoryId") {
			u.CategoryIDSet = true
		}
		if strings.EqualFold(key, "scheduledAt") {
			u.ScheduledAtSet = true
		}
	}
	return nil
}

func (s *Server) updateDiscussionThread(w http.ResponseWriter, r *http.Request, actor *discussionActor, thread *DiscussionThread) {
	if !actor.Teacher && (thread.Teacher || thread.StudentPK != actor.StudentPK || thread.Locked) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the author can edit this discussion"})
		return
	}
	var req discussionThreadUpdate
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	before, _ := json.Marshal(thread)
	requiresApproval := false
	categoryChanged := false
	if req.Title != nil {
		thread.Title = strings.TrimSpace(*req.Title)
	}
	if req.Body != nil {
		thread.Body = strings.TrimSpace(*req.Body)
	}
	if thread.Title == "" || len(thread.Title) > maxDiscussionTitleLength || thread.Body == "" || len(thread.Body) > maxDiscussionBodyLength {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title and body are required within size limits"})
		return
	}
	if req.CategoryIDSet {
		categoryChanged = (thread.CategoryID == nil) != (req.CategoryID == nil) ||
			(thread.CategoryID != nil && req.CategoryID != nil && *thread.CategoryID != *req.CategoryID)
		if req.CategoryID == nil {
			thread.CategoryID = nil
		} else {
			category, err := s.store.DiscussionCategory(*req.CategoryID)
			if err != nil || category == nil || category.CourseYearID != thread.CourseYearID || category.TermID != thread.TermID || (!actor.Teacher && !category.Active) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid category"})
				return
			}
			thread.CategoryID = req.CategoryID
		}
	}
	if !actor.Teacher && !thread.Teacher {
		if req.Anonymous != nil {
			thread.Anonymous = *req.Anonymous
		}
		if req.Private != nil {
			thread.Private = *req.Private
		}
	}
	if actor.Teacher {
		if req.Pending != nil {
			thread.Pending = *req.Pending
		}
		if req.Hidden != nil {
			thread.Hidden = *req.Hidden
		}
		if req.Pinned != nil {
			thread.Pinned = *req.Pinned
		}
		if req.Locked != nil {
			thread.Locked = *req.Locked
		}
		if req.ModerationFeedback != nil {
			if len(*req.ModerationFeedback) > 5000 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "moderation feedback is too long"})
				return
			}
			thread.ModerationFeedback = strings.TrimSpace(*req.ModerationFeedback)
		}
		if req.ClearDuplicate {
			thread.DuplicateOf = nil
		} else if req.DuplicateOf != nil {
			if *req.DuplicateOf == thread.ID {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a discussion cannot duplicate itself"})
				return
			}
			target, err := s.store.DiscussionThread(*req.DuplicateOf)
			if err != nil || target == nil || target.CourseYearID != thread.CourseYearID || target.TermID != thread.TermID {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid canonical discussion"})
				return
			}
			thread.DuplicateOf = req.DuplicateOf
		}
		if req.ScheduledAtSet {
			if req.ScheduledAt == nil {
				thread.ScheduledAt = nil
			} else {
				scheduled, err := optionalDiscussionTime(*req.ScheduledAt)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
					return
				}
				thread.ScheduledAt = scheduled
			}
		}
		if req.Restore {
			thread.DeletedAt = nil
		}
	}
	now := discussionNow()
	thread.EditedAt = &now
	actorName := s.discussionAuthorName(actor, thread.CourseYearID, thread.TermID)
	tx, err := s.store.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update discussion"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	var persistedAnonymous, persistedPrivate, persistedPending int
	if err := tx.QueryRow(`SELECT anonymous, private, pending FROM discussion_threads WHERE id = ?`, thread.ID).
		Scan(&persistedAnonymous, &persistedPrivate, &persistedPending); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read current discussion"})
		return
	}
	if actor.Teacher {
		thread.Anonymous = persistedAnonymous != 0
		thread.Private = persistedPrivate != 0
	} else {
		thread.Pending = persistedPending != 0
	}
	if req.CategoryIDSet && req.CategoryID != nil {
		var active, approvalRequired int
		err := tx.QueryRow(`SELECT active, approval_required FROM discussion_categories
			WHERE id = ? AND course_year_id = ? AND term_id = ?`, *req.CategoryID, thread.CourseYearID, thread.TermID).
			Scan(&active, &approvalRequired)
		if err == sql.ErrNoRows || (!actor.Teacher && active == 0) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid category"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to validate category"})
			return
		}
		requiresApproval = !actor.Teacher && categoryChanged && approvalRequired != 0
		if requiresApproval {
			thread.Pending = true
		}
	}
	var result sql.Result
	if actor.Teacher {
		result, err = tx.Exec(`UPDATE discussion_threads SET category_id = ?, title = ?, body = ?,
			pending = ?, hidden = ?, pinned = ?, locked = ?, duplicate_of = ?, scheduled_at = ?, moderation_feedback = ?,
			deleted_at = ?, edited_at = ?, last_activity_at = ? WHERE id = ?`, thread.CategoryID, thread.Title, thread.Body,
			discussionBoolInt(thread.Pending), discussionBoolInt(thread.Hidden), discussionBoolInt(thread.Pinned),
			discussionBoolInt(thread.Locked), thread.DuplicateOf, thread.ScheduledAt, thread.ModerationFeedback, thread.DeletedAt,
			thread.EditedAt, now, thread.ID)
	} else {
		result, err = tx.Exec(`UPDATE discussion_threads SET category_id = ?, title = ?, body = ?, anonymous = ?, private = ?,
			pending = CASE WHEN ? THEN 1 ELSE pending END, edited_at = ?, last_activity_at = ? WHERE id = ? AND student_pk = ? AND teacher = 0
			AND locked = 0 AND hidden = 0 AND deleted_at IS NULL`, thread.CategoryID, thread.Title, thread.Body,
			discussionBoolInt(thread.Anonymous), discussionBoolInt(thread.Private), requiresApproval,
			thread.EditedAt, now, thread.ID, actor.StudentPK)
	}
	if err == nil && !actor.Teacher {
		if affected, rowsErr := result.RowsAffected(); rowsErr != nil || affected != 1 {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "discussion changed before this edit; reload and try again"})
			return
		}
	}
	after, _ := json.Marshal(thread)
	if err == nil {
		_, err = tx.Exec(`INSERT INTO discussion_revisions(thread_id, student_pk, actor_name, teacher, before_json, after_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, thread.ID, nullableDiscussionStudent(actor), actorName,
			discussionBoolInt(actor.Teacher), before, after, now)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update discussion"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update discussion"})
		return
	}
	if thread.Kind == discussionAnnouncement && !thread.Pending && thread.DeletedAt == nil && !thread.Hidden &&
		(thread.ScheduledAt == nil || *thread.ScheduledAt <= discussionNow()) {
		s.notifyAnnouncement(thread)
	}
	s.logActivity(actor.StudentPK, actor.Username, activityDiscussionModerate, "update thread "+strconv.FormatInt(thread.ID, 10))
	mapped, err := s.discussionThreadJSON(actor, thread, true)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load discussion"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"thread": mapped})
}

func nullableDiscussionStudent(actor *discussionActor) any {
	if actor.Teacher || actor.StudentPK == 0 {
		return nil
	}
	return actor.StudentPK
}

func (s *Server) handleDiscussionCategories(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	if !actor.Teacher && r.Method != http.MethodGet {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "teacher access required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		courseYearID, termID, err := discussionCourseQuery(r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if s.discussionCourse(w, actor, courseYearID, termID) == nil {
			return
		}
		categories, err := s.store.DiscussionCategories(courseYearID, termID, actor.Teacher)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list categories"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"categories": categories})
	case http.MethodPost:
		var category DiscussionCategory
		if !decodeDiscussionJSON(w, r, &category) {
			return
		}
		if s.discussionCourse(w, actor, category.CourseYearID, category.TermID) == nil {
			return
		}
		category.Name = strings.TrimSpace(category.Name)
		if category.Name == "" || len(category.Name) > 100 || len(category.Template) > 10000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid category name or template"})
			return
		}
		category.Active = true
		if err := s.store.SaveDiscussionCategory(&category); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create category"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"category": category})
	default:
		discussionMethodNotAllowed(w)
	}
}

func (s *Server) handleDiscussionCategoryByID(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, true)
	if actor == nil || !actor.Teacher {
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid category id"})
		return
	}
	category, err := s.store.DiscussionCategory(id)
	if err != nil || category == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "category not found"})
		return
	}
	if s.discussionCourse(w, actor, category.CourseYearID, category.TermID) == nil {
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var update struct {
			Name             *string `json:"name"`
			Template         *string `json:"template"`
			SortOrder        *int    `json:"sortOrder"`
			ApprovalRequired *bool   `json:"approvalRequired"`
			Active           *bool   `json:"active"`
		}
		if !decodeDiscussionJSON(w, r, &update) {
			return
		}
		if update.Name != nil {
			category.Name = strings.TrimSpace(*update.Name)
		}
		if update.Template != nil {
			category.Template = *update.Template
		}
		if update.SortOrder != nil {
			category.SortOrder = *update.SortOrder
		}
		if update.ApprovalRequired != nil {
			category.ApprovalRequired = *update.ApprovalRequired
		}
		if update.Active != nil {
			category.Active = *update.Active
		}
		if category.Name == "" || len(category.Name) > 100 || len(category.Template) > 10000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid category name or template"})
			return
		}
		if err := s.store.SaveDiscussionCategory(category); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update category"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"category": category})
	case http.MethodDelete:
		if err := s.store.DeleteDiscussionCategory(id); err != nil {
			status := http.StatusInternalServerError
			if err == sql.ErrNoRows {
				status = http.StatusNotFound
			} else if err.Error() == "category is in use" {
				status = http.StatusConflict
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		discussionMethodNotAllowed(w)
	}
}

func (s *Server) handleDiscussionRelated(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, false)
	if actor == nil {
		return
	}
	filter, err := parseDiscussionFilter(r, actor)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	filter.Limit, filter.Cursor = 5, ""
	if s.discussionCourse(w, actor, filter.CourseYearID, filter.TermID) == nil {
		return
	}
	threads, _, err := s.store.ListDiscussionThreads(filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to search discussions"})
		return
	}
	out := []map[string]any{}
	for i := range threads {
		mapped, err := s.discussionThreadJSON(actor, &threads[i], false)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to map discussions"})
			return
		}
		out = append(out, mapped)
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": out})
}

func (s *Server) handleDiscussionActionRoutes(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	action := parts[len(parts)-1]
	switch action {
	case "accept":
		s.handleDiscussionAccept(w, r)
	case "reactions":
		s.handleDiscussionReaction(w, r)
	case "vote":
		s.handleDiscussionVote(w, r)
	case "follow", "bookmark", "read":
		s.handleDiscussionThreadState(w, r)
	case "revisions":
		if strings.HasPrefix(r.URL.Path, "/api/admin/") {
			s.handleDiscussionRevisions(w, r)
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// Keep url imported for consistent query escaping in generated deep links.
func discussionDeepLink(threadID int64) string {
	return "/discussion/" + url.PathEscape(strconv.FormatInt(threadID, 10))
}
