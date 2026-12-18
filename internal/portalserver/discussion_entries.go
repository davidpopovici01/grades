package portalserver

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type discussionEntryRequest struct {
	ThreadID  int64  `json:"threadId"`
	ParentID  *int64 `json:"parentId"`
	AnswerID  *int64 `json:"answerId"`
	Kind      string `json:"kind"`
	Body      string `json:"body"`
	Anonymous bool   `json:"anonymous"`
}

func (s *Server) handleDiscussionEntries(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	if r.Method != http.MethodPost {
		discussionMethodNotAllowed(w)
		return
	}
	var req discussionEntryRequest
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	thread := s.visibleDiscussionThread(w, actor, req.ThreadID)
	if thread == nil {
		return
	}
	if !actor.Teacher {
		if thread.Locked {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "discussion is locked"})
			return
		}
		restricted, err := s.store.discussionRestricted(thread.CourseYearID, thread.TermID, actor.StudentPK)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check posting access"})
			return
		}
		if restricted {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "posting is restricted"})
			return
		}
	}
	if req.Kind == "" {
		req.Kind = discussionComment
	}
	if req.Kind != discussionAnswer && req.Kind != discussionComment && req.Kind != discussionStaffNote {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid entry type"})
		return
	}
	if req.Kind == discussionStaffNote && !actor.Teacher {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "teacher access required"})
		return
	}
	if req.Kind == discussionAnswer && thread.Kind != discussionQuestion {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "answers are only available on questions"})
		return
	}
	if req.Kind != discussionComment && req.Kind != discussionStaffNote && (req.ParentID != nil || req.AnswerID != nil) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only comments can have a parent or answer"})
		return
	}
	if req.AnswerID != nil {
		answer, err := s.store.DiscussionEntry(*req.AnswerID)
		if err != nil || answer == nil || answer.ThreadID != thread.ID || answer.Kind != discussionAnswer || answer.DeletedAt != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid answer"})
			return
		}
	}
	if req.ParentID != nil {
		parent, err := s.store.DiscussionEntry(*req.ParentID)
		if err != nil || parent == nil || parent.ThreadID != thread.ID || parent.Kind != discussionComment || parent.DeletedAt != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid parent comment"})
			return
		}
		sameAnswer := req.AnswerID == nil && parent.AnswerID == nil
		if req.AnswerID != nil && parent.AnswerID != nil {
			sameAnswer = *req.AnswerID == *parent.AnswerID
		}
		if !sameAnswer {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "parent comment belongs to a different answer"})
			return
		}
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len(req.Body) > maxDiscussionEntryLength {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "entry body is required within size limits"})
		return
	}
	entry := &DiscussionEntry{
		ThreadID: thread.ID, ParentID: req.ParentID, AnswerID: req.AnswerID, Kind: req.Kind, StudentPK: actor.StudentPK,
		AuthorName: s.discussionAuthorName(actor, thread.CourseYearID, thread.TermID), Teacher: actor.Teacher,
		Anonymous: !actor.Teacher && req.Anonymous, Body: req.Body,
	}
	if err := s.store.CreateDiscussionEntry(entry); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create entry"})
		return
	}
	if entry.Kind != discussionStaffNote {
		tx, err := s.store.db.Begin()
		if err == nil {
			err = notifyDiscussionFollowers(tx, thread.ID, entry.ID, "reply", actor.StudentPK)
			if err == nil {
				err = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
		}
		if err == nil && thread.StudentPK != 0 && thread.StudentPK != actor.StudentPK {
			_ = s.store.notifyThread(thread.ID, entry.ID, "reply", thread.StudentPK)
		}
	}
	s.logActivity(actor.StudentPK, actor.Username, activityDiscussionReply, thread.Title)
	mapped, err := s.discussionEntryJSON(actor, thread, entry)
	if err != nil {
		mapped = map[string]any{"id": entry.ID, "threadId": entry.ThreadID, "kind": entry.Kind}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"entry": mapped})
}

func (s *Server) handleDiscussionEntryByID(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid entry id"})
		return
	}
	entry, err := s.store.DiscussionEntry(id)
	if err != nil || entry == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "entry not found"})
		return
	}
	thread := s.visibleDiscussionThread(w, actor, entry.ThreadID)
	if thread == nil {
		return
	}
	if !actor.Teacher && (entry.Kind == discussionStaffNote || entry.DeletedAt != nil) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "entry not found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		mapped, err := s.discussionEntryJSON(actor, thread, entry)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load entry"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"entry": mapped})
	case http.MethodPatch:
		s.updateDiscussionEntry(w, r, actor, thread, entry)
	case http.MethodDelete:
		if !actor.Teacher && (entry.Teacher || entry.StudentPK != actor.StudentPK || thread.Locked) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the author can delete this entry"})
			return
		}
		now := discussionNow()
		tx, err := s.store.db.Begin()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete entry"})
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec(`UPDATE discussion_entries SET deleted_at = ? WHERE id = ?`, now, entry.ID); err == nil {
			_, err = tx.Exec(`UPDATE discussion_threads SET accepted_entry_id = NULL WHERE id = ? AND accepted_entry_id = ?`, thread.ID, entry.ID)
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete entry"})
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete entry"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		discussionMethodNotAllowed(w)
	}
}

func (s *Server) updateDiscussionEntry(w http.ResponseWriter, r *http.Request, actor *discussionActor, thread *DiscussionThread, entry *DiscussionEntry) {
	if !actor.Teacher && (entry.Teacher || entry.StudentPK != actor.StudentPK || thread.Locked) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the author can edit this entry"})
		return
	}
	var req struct {
		Body      *string `json:"body"`
		Anonymous *bool   `json:"anonymous"`
		Restore   bool    `json:"restore"`
	}
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	before, _ := json.Marshal(entry)
	if req.Body != nil {
		entry.Body = strings.TrimSpace(*req.Body)
	}
	if req.Anonymous != nil && !actor.Teacher && !entry.Teacher {
		entry.Anonymous = *req.Anonymous
	}
	if actor.Teacher && req.Restore {
		entry.DeletedAt = nil
	}
	if entry.Body == "" || len(entry.Body) > maxDiscussionEntryLength {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "entry body is required within size limits"})
		return
	}
	now := discussionNow()
	entry.EditedAt = &now
	actorName := s.discussionAuthorName(actor, thread.CourseYearID, thread.TermID)
	tx, err := s.store.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update entry"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	var result sql.Result
	if actor.Teacher {
		var persistedAnonymous int
		if err := tx.QueryRow(`SELECT anonymous FROM discussion_entries WHERE id = ?`, entry.ID).Scan(&persistedAnonymous); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read current entry"})
			return
		}
		entry.Anonymous = persistedAnonymous != 0
		if req.Restore {
			result, err = tx.Exec(`UPDATE discussion_entries SET body = ?, deleted_at = NULL, edited_at = ? WHERE id = ?`,
				entry.Body, entry.EditedAt, entry.ID)
		} else {
			result, err = tx.Exec(`UPDATE discussion_entries SET body = ?, edited_at = ? WHERE id = ?`,
				entry.Body, entry.EditedAt, entry.ID)
		}
	} else {
		result, err = tx.Exec(`UPDATE discussion_entries SET body = ?, anonymous = ?, edited_at = ?
			WHERE id = ? AND student_pk = ? AND teacher = 0 AND deleted_at IS NULL`,
			entry.Body, discussionBoolInt(entry.Anonymous), entry.EditedAt, entry.ID, actor.StudentPK)
	}
	if err == nil && !actor.Teacher {
		if affected, rowsErr := result.RowsAffected(); rowsErr != nil || affected != 1 {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "entry changed before this edit; reload and try again"})
			return
		}
	}
	after, _ := json.Marshal(entry)
	if err == nil {
		_, err = tx.Exec(`INSERT INTO discussion_revisions(thread_id, entry_id, student_pk, actor_name, teacher, before_json, after_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, thread.ID, entry.ID, nullableDiscussionStudent(actor),
			actorName, discussionBoolInt(actor.Teacher), before, after, now)
	}
	if err == nil && entry.Kind != discussionStaffNote {
		_, err = tx.Exec(`UPDATE discussion_threads SET last_activity_at = ? WHERE id = ?`, now, thread.ID)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update entry"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update entry"})
		return
	}
	mapped, err := s.discussionEntryJSON(actor, thread, entry)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load entry"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": mapped})
}

func (s *Server) handleDiscussionAccept(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, true)
	if actor == nil {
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
	if thread.Kind != discussionQuestion || (!actor.Teacher && (thread.Teacher || thread.StudentPK != actor.StudentPK)) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the asker or teacher can accept an answer"})
		return
	}
	var req struct {
		EntryID *int64 `json:"entryId"`
	}
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	if (thread.AcceptedEntryID == nil && req.EntryID == nil) ||
		(thread.AcceptedEntryID != nil && req.EntryID != nil && *thread.AcceptedEntryID == *req.EntryID) {
		writeJSON(w, http.StatusOK, map[string]any{"acceptedEntryId": req.EntryID})
		return
	}
	var answerAuthor int
	if req.EntryID != nil {
		entry, err := s.store.DiscussionEntry(*req.EntryID)
		if err != nil || entry == nil || entry.ThreadID != thread.ID || entry.Kind != discussionAnswer || entry.DeletedAt != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid answer"})
			return
		}
		answerAuthor = entry.StudentPK
	}
	now := discussionNow()
	var result sql.Result
	if req.EntryID == nil {
		result, err = s.store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = NULL, last_activity_at = ? WHERE id = ?`, now, thread.ID)
	} else {
		result, err = s.store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ?, last_activity_at = ? WHERE id = ?
			AND EXISTS (SELECT 1 FROM discussion_entries e WHERE e.id = ? AND e.thread_id = ? AND e.kind = 'answer' AND e.deleted_at IS NULL)`,
			req.EntryID, now, thread.ID, req.EntryID, thread.ID)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update accepted answer"})
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "answer changed before acceptance; reload and try again"})
		return
	}
	thread.AcceptedEntryID = req.EntryID
	kind := "answer_reopened"
	if req.EntryID != nil {
		kind = "answer_accepted"
	}
	recipients := []int{thread.StudentPK}
	if req.EntryID != nil {
		recipients = append(recipients, answerAuthor)
	}
	filtered := recipients[:0]
	for _, recipient := range recipients {
		if recipient != actor.StudentPK {
			filtered = append(filtered, recipient)
		}
	}
	_ = s.store.notifyThread(thread.ID, time.Now().UTC().UnixNano(), kind, filtered...)
	writeJSON(w, http.StatusOK, map[string]any{"acceptedEntryId": req.EntryID})
}

func (s *Server) handleDiscussionEndorse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, true)
	if actor == nil || !actor.Teacher {
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid entry id"})
		return
	}
	entry, err := s.store.DiscussionEntry(id)
	if err != nil || entry == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "entry not found"})
		return
	}
	thread := s.visibleDiscussionThread(w, actor, entry.ThreadID)
	if thread == nil {
		return
	}
	if entry.Kind != discussionAnswer || entry.DeletedAt != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only answers can be endorsed"})
		return
	}
	var req struct {
		Endorsed bool `json:"endorsed"`
	}
	if !decodeDiscussionJSON(w, r, &req) {
		return
	}
	if _, err := s.store.db.Exec(`UPDATE discussion_entries SET endorsed = ? WHERE id = ?`, discussionBoolInt(req.Endorsed), entry.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update endorsement"})
		return
	}
	if req.Endorsed && entry.StudentPK != 0 {
		_ = s.store.notifyThread(thread.ID, entry.ID, "endorsement", entry.StudentPK)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"endorsed": req.Endorsed})
}

var discussionEmojiReactions = map[string]bool{
	"👍": true, "❤️": true, "😂": true, "🎉": true,
	"😮": true, "😢": true, "🙏": true, "🔥": true,
}

func (s *Server) handleDiscussionReaction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, true)
	if actor == nil {
		return
	}
	adminPath := strings.HasPrefix(r.URL.Path, "/api/admin/")
	if actor.Teacher && !adminPath {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "use the teacher reaction route"})
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req struct {
		Emoji string `json:"emoji"`
		Vote  string `json:"vote"`
	}
	if r.ContentLength != 0 && !decodeDiscussionJSON(w, r, &req) {
		return
	}

	var thread *DiscussionThread
	var entryID int64
	targetAuthor := 0
	kind := ""
	emoji := ""
	if strings.Contains(r.URL.Path, "/discussion-entries/") {
		entry, err := s.store.DiscussionEntry(id)
		if err != nil || entry == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "entry not found"})
			return
		}
		if entry.Kind != discussionAnswer || entry.DeletedAt != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reactions are only available on answers"})
			return
		}
		thread = s.visibleDiscussionThread(w, actor, entry.ThreadID)
		if thread == nil {
			return
		}
		if thread.DeletedAt != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot react to an answer in a deleted post"})
			return
		}
		entryID, targetAuthor = entry.ID, entry.StudentPK
		kind = "helpful"
		if req.Vote != "" {
			kind = req.Vote
		}
		if kind != "helpful" && kind != "downvote" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "answers support helpful and downvote reactions"})
			return
		}
		if actor.Teacher && kind != "downvote" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "teachers can downvote answers but not mark them helpful"})
			return
		}
	} else {
		thread = s.visibleDiscussionThread(w, actor, id)
		if thread == nil {
			return
		}
		if thread.DeletedAt != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot react to a deleted post"})
			return
		}
		targetAuthor = thread.StudentPK
		switch {
		case req.Vote != "":
			kind = req.Vote
			if thread.Kind != discussionQuestion || (kind != "upvote" && kind != "downvote") {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "questions support upvote and downvote reactions"})
				return
			}
		case req.Emoji != "":
			if actor.Teacher {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "teacher emoji reactions are not supported"})
				return
			}
			emoji = req.Emoji
			if !discussionEmojiReactions[emoji] {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported emoji"})
				return
			}
			kind = "emoji:" + emoji
		default:
			if actor.Teacher {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "teacher me-too reactions are not supported"})
				return
			}
			kind = "me_too"
		}
		if kind == "me_too" && thread.Kind != discussionQuestion {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "me-too reactions are only available on questions"})
			return
		}
	}
	if thread == nil {
		return
	}
	if r.Method == http.MethodPost && !actor.Teacher && targetAuthor == actor.StudentPK && (kind == "upvote" || kind == "downvote" || kind == "helpful") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "cannot vote on your own content"})
		return
	}

	tx, err := s.store.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update reaction"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	if r.Method == http.MethodPost {
		opposite := ""
		switch kind {
		case "upvote":
			opposite = "downvote"
		case "downvote":
			if entryID != 0 {
				opposite = "helpful"
			} else {
				opposite = "upvote"
			}
		case "helpful":
			opposite = "downvote"
		}
		if opposite != "" {
			if _, err = tx.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND kind = ? AND student_pk = ?`,
				thread.ID, entryID, opposite, actor.StudentPK); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to replace previous vote"})
				return
			}
		}
		_, err = tx.Exec(`INSERT INTO discussion_reactions(thread_id, entry_id, kind, student_pk, created_at)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT(thread_id, entry_id, kind, student_pk) DO NOTHING`,
			thread.ID, entryID, kind, actor.StudentPK, discussionNow())
	} else {
		_, err = tx.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND kind = ? AND student_pk = ?`,
			thread.ID, entryID, kind, actor.StudentPK)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update reaction"})
		return
	}
	var count int
	if err := s.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND kind = ?`, thread.ID, entryID, kind).Scan(&count); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load reaction count"})
		return
	}
	response := map[string]any{"kind": kind, "count": count, "reacted": r.Method == http.MethodPost}
	if emoji != "" {
		response["emoji"] = emoji
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleDiscussionThreadState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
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
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid discussion id"})
		return
	}
	if s.visibleDiscussionThread(w, actor, id) == nil {
		return
	}
	state := ""
	for _, candidate := range []string{"follow", "bookmark", "read"} {
		if strings.HasSuffix(r.URL.Path, "/"+candidate) {
			state = candidate
		}
	}
	if state == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if state == "read" {
		if r.Method == http.MethodPost {
			err = s.markDiscussionRead(id, actor.StudentPK)
		} else {
			_, err = s.store.db.Exec(`DELETE FROM discussion_reads WHERE thread_id = ? AND student_pk = ?`, id, actor.StudentPK)
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update read state"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"unread": r.Method == http.MethodDelete})
		return
	}
	table := "discussion_follows"
	if state == "bookmark" {
		table = "discussion_bookmarks"
	}
	if r.Method == http.MethodPost {
		_, err = s.store.db.Exec(`INSERT INTO `+table+`(thread_id, student_pk, created_at) VALUES (?, ?, ?)
			ON CONFLICT(thread_id, student_pk) DO NOTHING`, id, actor.StudentPK, discussionNow())
	} else {
		_, err = s.store.db.Exec(`DELETE FROM `+table+` WHERE thread_id = ? AND student_pk = ?`, id, actor.StudentPK)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update state"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{state + "ing": r.Method == http.MethodPost, state + "ed": r.Method == http.MethodPost})
}

func (s *Server) markDiscussionRead(threadID int64, studentPK int) error {
	now := discussionNow()
	_, err := s.store.db.Exec(`INSERT INTO discussion_reads(thread_id, student_pk, first_read_at, last_read_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(thread_id, student_pk) DO UPDATE SET last_read_at = excluded.last_read_at`, threadID, studentPK, now, now)
	return err
}
