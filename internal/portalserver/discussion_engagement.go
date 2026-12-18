package portalserver

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) discussionPollJSON(actor *discussionActor, threadID int64) (map[string]any, error) {
	poll, options, err := s.store.DiscussionPoll(threadID)
	if err != nil || poll == nil {
		return nil, err
	}
	selected := []int64{}
	rows, err := s.store.db.Query(`SELECT option_id FROM discussion_poll_votes WHERE thread_id = ? AND student_pk = ? ORDER BY option_id`, threadID, actor.StudentPK)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var optionID int64
		if err := rows.Scan(&optionID); err != nil {
			rows.Close()
			return nil, err
		}
		selected = append(selected, optionID)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	showResults := actor.Teacher || poll.ResultsVisibility == "always" ||
		(poll.ResultsVisibility == "after_vote" && len(selected) > 0)
	if poll.ResultsVisibility == "after_close" && poll.ClosesAt != nil && *poll.ClosesAt <= discussionNow() {
		showResults = true
	}
	optionJSON := []map[string]any{}
	for _, option := range options {
		mapped := map[string]any{"id": option.ID, "label": option.Label, "sortOrder": option.SortOrder}
		if showResults {
			var count int
			if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_poll_votes WHERE thread_id = ? AND option_id = ?`, threadID, option.ID).Scan(&count); err != nil {
				return nil, err
			}
			mapped["votes"] = count
		}
		optionJSON = append(optionJSON, mapped)
	}
	out := map[string]any{
		"multipleChoice": poll.MultipleChoice, "opensAt": poll.OpensAt, "closesAt": poll.ClosesAt,
		"resultsVisibility": poll.ResultsVisibility, "allowRevote": poll.AllowRevote,
		"options": optionJSON, "selectedOptionIds": selected, "resultsVisible": showResults,
	}
	if showResults {
		var voters int
		if err := s.store.db.QueryRow(`SELECT COUNT(DISTINCT student_pk) FROM discussion_poll_votes WHERE thread_id = ?`, threadID).Scan(&voters); err != nil {
			return nil, err
		}
		out["voterCount"] = voters
	}
	if actor.Teacher {
		voteRows, err := s.store.db.Query(`SELECT v.student_pk, v.option_id, v.created_at, COALESCE(pa.username, '')
			FROM discussion_poll_votes v LEFT JOIN published_accounts pa ON pa.student_pk = v.student_pk
			WHERE v.thread_id = ? ORDER BY v.student_pk, v.option_id`, threadID)
		if err != nil {
			return nil, err
		}
		defer voteRows.Close()
		votes := []map[string]any{}
		for voteRows.Next() {
			var studentPK, optionID int
			var createdAt, username string
			if err := voteRows.Scan(&studentPK, &optionID, &createdAt, &username); err != nil {
				return nil, err
			}
			votes = append(votes, map[string]any{"studentId": studentPK, "username": username, "optionId": optionID, "createdAt": createdAt})
		}
		out["identifiedVotes"] = votes
	}
	return out, nil
}

func (s *Server) handleDiscussionVote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, true)
	if actor == nil {
		return
	}
	if actor.Teacher {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "student access required"})
		return
	}
	threadID, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid discussion id"})
		return
	}
	thread := s.visibleDiscussionThread(w, actor, threadID)
	if thread == nil {
		return
	}
	if thread.Kind != discussionPoll || thread.Locked {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "poll is not open for voting"})
		return
	}
	var req struct {
		OptionIDs []int64 `json:"optionIds"`
	}
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	if len(req.OptionIDs) == 0 || len(req.OptionIDs) > 20 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "select at least one poll option"})
		return
	}
	seen := map[int64]bool{}
	for _, id := range req.OptionIDs {
		if seen[id] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "duplicate poll option"})
			return
		}
		seen[id] = true
	}
	tx, err := s.store.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to vote"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	var multiple, allowRevote int
	var opensAt, closesAt *string
	if err := tx.QueryRow(`SELECT multiple_choice, opens_at, closes_at, allow_revote FROM discussion_polls WHERE thread_id = ?`, threadID).
		Scan(&multiple, &opensAt, &closesAt, &allowRevote); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "poll not found"})
		return
	}
	now := discussionNow()
	if (opensAt != nil && *opensAt > now) || (closesAt != nil && *closesAt <= now) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "poll is not open for voting"})
		return
	}
	if multiple == 0 && len(req.OptionIDs) != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "single-choice poll accepts exactly one option"})
		return
	}
	for _, optionID := range req.OptionIDs {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM discussion_poll_options WHERE id = ? AND thread_id = ?`, optionID, threadID).Scan(&count); err != nil || count != 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid poll option"})
			return
		}
	}
	var existing int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM discussion_poll_votes WHERE thread_id = ? AND student_pk = ?`, threadID, actor.StudentPK).Scan(&existing); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to vote"})
		return
	}
	if existing > 0 && allowRevote == 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "revoting is disabled"})
		return
	}
	if _, err := tx.Exec(`DELETE FROM discussion_poll_votes WHERE thread_id = ? AND student_pk = ?`, threadID, actor.StudentPK); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to vote"})
		return
	}
	for _, optionID := range req.OptionIDs {
		if _, err := tx.Exec(`INSERT INTO discussion_poll_votes(thread_id, option_id, student_pk, created_at) VALUES (?, ?, ?, ?)`,
			threadID, optionID, actor.StudentPK, now); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to vote"})
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to vote"})
		return
	}
	s.logActivity(actor.StudentPK, actor.Username, activityDiscussionVote, thread.Title)
	mapped, err := s.discussionPollJSON(actor, threadID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "optionIds": req.OptionIDs})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"poll": mapped})
}

type discussionNotification struct {
	ID        int64
	ThreadID  int64
	EntryID   int64
	Kind      string
	ReadAt    *string
	CreatedAt string
}

func (s *Server) ensureDiscussionNotifications(actor *discussionActor) {
	snapshots, err := s.store.GetStudentSnapshots(actor.StudentPK)
	if err != nil {
		return
	}
	for _, snapshot := range snapshots {
		rows, err := s.store.db.Query(`SELECT id FROM discussion_threads WHERE course_year_id = ? AND term_id = ?
			AND kind = 'announcement' AND scheduled_at IS NOT NULL AND scheduled_at <= ? AND pending = 0 AND hidden = 0 AND deleted_at IS NULL`,
			snapshot.CourseYearID, snapshot.TermID, discussionNow())
		if err != nil {
			continue
		}
		ids := []int64{}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			thread, err := s.store.DiscussionThread(id)
			if err == nil && thread != nil && (!thread.Private || thread.StudentPK == actor.StudentPK) {
				_ = s.store.notifyThread(thread.ID, 0, "announcement", actor.StudentPK)
			}
		}
	}
	rows, err := s.store.db.Query(`SELECT p.thread_id FROM discussion_polls p
		JOIN discussion_threads t ON t.id = p.thread_id
		WHERE p.closes_at > ? AND p.closes_at <= ? AND t.pending = 0 AND t.hidden = 0 AND t.deleted_at IS NULL
		AND (t.private = 0 OR t.student_pk = ?)`, discussionNow(), time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339), actor.StudentPK)
	if err != nil {
		return
	}
	pollIDs := []int64{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			pollIDs = append(pollIDs, id)
		}
	}
	rows.Close()
	for _, id := range pollIDs {
		thread, err := s.store.DiscussionThread(id)
		if err != nil || thread == nil {
			continue
		}
		enrolled, _ := s.enrolled(actor.StudentPK, thread.CourseYearID, thread.TermID)
		if !enrolled {
			continue
		}
		var following int
		_ = s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_follows WHERE thread_id = ? AND student_pk = ?`, id, actor.StudentPK).Scan(&following)
		if following > 0 {
			_ = s.store.notifyThread(id, 0, "poll_deadline", actor.StudentPK)
		}
	}
}

func (s *Server) handleDiscussionNotifications(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	if actor.Teacher {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "student access required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		if !s.isDemoClaims(actor) {
			s.ensureDiscussionNotifications(actor)
		}
		snapshots, _ := s.store.GetStudentSnapshots(actor.StudentPK)
		enrolledCourses := map[[2]int]bool{}
		for _, snapshot := range snapshots {
			enrolledCourses[[2]int{snapshot.CourseYearID, snapshot.TermID}] = true
		}
		rows, err := s.store.db.Query(`SELECT n.id, n.thread_id, n.entry_id, n.kind, n.read_at, n.created_at, t.title,
			t.course_year_id, t.term_id, t.student_pk, t.private, t.pending, t.hidden, t.deleted_at, t.scheduled_at
			FROM discussion_notifications n JOIN discussion_threads t ON t.id = n.thread_id
			WHERE n.recipient_student_pk = ? ORDER BY n.id DESC`, actor.StudentPK)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list notifications"})
			return
		}
		defer rows.Close()
		notifications := []map[string]any{}
		unread := 0
		for rows.Next() {
			var n discussionNotification
			var title string
			var courseYearID, termID, owner int
			var private, pending, hidden int
			var deletedAt, scheduledAt *string
			if err := rows.Scan(&n.ID, &n.ThreadID, &n.EntryID, &n.Kind, &n.ReadAt, &n.CreatedAt, &title,
				&courseYearID, &termID, &owner, &private, &pending, &hidden, &deletedAt, &scheduledAt); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list notifications"})
				return
			}
			own := owner == actor.StudentPK
			if !enrolledCourses[[2]int{courseYearID, termID}] || deletedAt != nil || hidden != 0 || (private != 0 && !own) ||
				(!own && (pending != 0 || (scheduledAt != nil && *scheduledAt > discussionNow()))) {
				continue
			}
			if n.ReadAt == nil {
				unread++
			}
			if len(notifications) < 200 {
				notifications = append(notifications, map[string]any{
					"id": n.ID, "threadId": n.ThreadID, "entryId": n.EntryID, "kind": n.Kind,
					"courseYearId": courseYearID, "termId": termID,
					"readAt": n.ReadAt, "createdAt": n.CreatedAt, "threadTitle": title, "deepLink": discussionDeepLink(n.ThreadID),
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"notifications": notifications, "unreadCount": unread})
	case http.MethodPost:
		if _, err := s.store.db.Exec(`UPDATE discussion_notifications SET read_at = ? WHERE recipient_student_pk = ? AND read_at IS NULL`,
			discussionNow(), actor.StudentPK); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark notifications read"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		discussionMethodNotAllowed(w)
	}
}

func (s *Server) handleDiscussionNotificationByID(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, true)
	if actor == nil || actor.Teacher {
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid notification id"})
		return
	}
	var result sql.Result
	switch r.Method {
	case http.MethodPost:
		result, err = s.store.db.Exec(`UPDATE discussion_notifications SET read_at = ? WHERE id = ? AND recipient_student_pk = ?`, discussionNow(), id, actor.StudentPK)
	case http.MethodDelete:
		result, err = s.store.db.Exec(`UPDATE discussion_notifications SET read_at = NULL WHERE id = ? AND recipient_student_pk = ?`, id, actor.StudentPK)
	default:
		discussionMethodNotAllowed(w)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update notification"})
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 && r.Method == http.MethodPost {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "notification not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDiscussionRevisions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, false)
	if actor == nil || !actor.Teacher {
		return
	}
	threadID, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid discussion id"})
		return
	}
	if s.visibleDiscussionThread(w, actor, threadID) == nil {
		return
	}
	query := `SELECT id, entry_id, student_pk, actor_name, teacher, before_json, after_json, created_at
		FROM discussion_revisions WHERE thread_id = ?`
	args := []any{threadID}
	if raw := r.URL.Query().Get("entryId"); raw != "" {
		entryID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid entry id"})
			return
		}
		query += ` AND entry_id = ?`
		args = append(args, entryID)
	} else {
		query += ` AND entry_id IS NULL`
	}
	query += ` ORDER BY id DESC LIMIT 200`
	rows, err := s.store.db.Query(query, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list revisions"})
		return
	}
	defer rows.Close()
	revisions := []map[string]any{}
	for rows.Next() {
		var id int64
		var entryID, studentPK *int64
		var actorName string
		var teacher int
		var before, after json.RawMessage
		var createdAt string
		if err := rows.Scan(&id, &entryID, &studentPK, &actorName, &teacher, &before, &after, &createdAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list revisions"})
			return
		}
		revisions = append(revisions, map[string]any{
			"id": id, "entryId": entryID, "studentId": studentPK, "actorName": actorName,
			"teacher": teacher != 0, "before": before, "after": after, "createdAt": createdAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"revisions": revisions})
}

func (s *Server) handleDiscussionRestrictions(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, true)
	if actor == nil || !actor.Teacher {
		return
	}
	courseYearID, termID, err := discussionCourseQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.discussionCourse(w, actor, courseYearID, termID) == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, err := s.store.db.Query(`SELECT student_pk, reason, expires_at, teacher_name, created_at, updated_at, karma_penalty
			FROM discussion_restrictions WHERE course_year_id = ? AND term_id = ? ORDER BY student_pk`, courseYearID, termID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list restrictions"})
			return
		}
		defer rows.Close()
		restrictions := []map[string]any{}
		for rows.Next() {
			var studentPK, karmaPenalty int
			var reason, teacherName, createdAt, updatedAt string
			var expiresAt *string
			if err := rows.Scan(&studentPK, &reason, &expiresAt, &teacherName, &createdAt, &updatedAt, &karmaPenalty); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list restrictions"})
				return
			}
			restrictions = append(restrictions, map[string]any{"studentId": studentPK, "reason": reason, "expiresAt": expiresAt,
				"teacherName": teacherName, "createdAt": createdAt, "updatedAt": updatedAt, "karmaPenalty": karmaPenalty})
		}
		writeJSON(w, http.StatusOK, map[string]any{"restrictions": restrictions})
	case http.MethodPost:
		var req struct {
			StudentID    int    `json:"studentId"`
			Reason       string `json:"reason"`
			ExpiresAt    string `json:"expiresAt"`
			KarmaPenalty int    `json:"karmaPenalty"`
		}
		if !decodeDiscussionJSON(w, r, &req) {
			return
		}
		enrolled, _ := s.enrolled(req.StudentID, courseYearID, termID)
		req.Reason = strings.TrimSpace(req.Reason)
		if !enrolled || req.Reason == "" || len(req.Reason) > 2000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "valid enrolled student and reason are required"})
			return
		}
		if req.KarmaPenalty < 0 || req.KarmaPenalty > maxDiscussionKarmaPoints {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "karma penalty is outside the allowed range"})
			return
		}
		expiresAt, err := optionalDiscussionTime(req.ExpiresAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		now := discussionNow()
		if _, err := s.store.db.Exec(`INSERT INTO discussion_restrictions
			(course_year_id, term_id, student_pk, reason, expires_at, teacher_name, created_at, updated_at, karma_penalty)
			VALUES (?, ?, ?, ?, ?, 'Teacher', ?, ?, ?) ON CONFLICT(course_year_id, term_id, student_pk)
			DO UPDATE SET reason = excluded.reason, expires_at = excluded.expires_at, updated_at = excluded.updated_at,
			karma_penalty = excluded.karma_penalty`,
			courseYearID, termID, req.StudentID, req.Reason, expiresAt, now, now, req.KarmaPenalty); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save restriction"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		studentID, err := strconv.Atoi(r.URL.Query().Get("studentId"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "studentId is required"})
			return
		}
		if _, err := s.store.db.Exec(`DELETE FROM discussion_restrictions WHERE course_year_id = ? AND term_id = ? AND student_pk = ?`,
			courseYearID, termID, studentID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to remove restriction"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		discussionMethodNotAllowed(w)
	}
}
