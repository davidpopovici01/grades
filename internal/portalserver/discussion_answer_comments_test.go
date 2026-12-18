package portalserver

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func createAnswerCommentForTest(t *testing.T, handler http.Handler, cookies []*http.Cookie, threadID, answerID, parentID int64, body string, anonymous bool) map[string]any {
	t.Helper()
	request := map[string]any{
		"threadId":  threadID,
		"answerId":  answerID,
		"kind":      discussionComment,
		"body":      body,
		"anonymous": anonymous,
	}
	if parentID != 0 {
		request["parentId"] = parentID
	}
	rec := discussionStudentRequest(t, handler, cookies, http.MethodPost, "/api/discussion-entries", request)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create answer comment: %d %s", rec.Code, rec.Body.String())
	}
	return decodeDiscussionObject(t, rec, "entry")
}

func answerCommentEntryID(t *testing.T, entry map[string]any) int64 {
	t.Helper()
	id, ok := entry["id"].(float64)
	if !ok {
		t.Fatalf("entry id missing or invalid: %+v", entry)
	}
	return int64(id)
}

func assertAnswerCommentIDs(t *testing.T, entry map[string]any, answerID, parentID int64) {
	t.Helper()
	if got := int64(entry["answerId"].(float64)); got != answerID {
		t.Fatalf("answerId = %d, want %d", got, answerID)
	}
	if parentID == 0 {
		if entry["parentId"] != nil {
			t.Fatalf("parentId = %v, want nil", entry["parentId"])
		}
		return
	}
	if got := int64(entry["parentId"].(float64)); got != parentID {
		t.Fatalf("parentId = %d, want %d", got, parentID)
	}
}

func TestDiscussionAnswerCommentMigrationFromLegacySchema(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy-discussions.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE discussion_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		thread_id INTEGER NOT NULL,
		parent_id INTEGER,
		kind TEXT NOT NULL,
		student_pk INTEGER NOT NULL DEFAULT 0,
		author_name TEXT NOT NULL DEFAULT '',
		teacher INTEGER NOT NULL DEFAULT 0,
		anonymous INTEGER NOT NULL DEFAULT 0,
		body TEXT NOT NULL,
		endorsed INTEGER NOT NULL DEFAULT 0,
		deleted_at TEXT,
		created_at TEXT NOT NULL,
		edited_at TEXT
	)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO discussion_entries
		(id, thread_id, parent_id, kind, student_pk, author_name, body, created_at)
		VALUES (7, 10, NULL, 'answer', 2, 'Jane Doe', 'Legacy answer', '2026-01-01T00:00:00Z'),
		(8, 10, NULL, 'comment', 1, 'John Doe', 'Legacy thread comment', '2026-01-01T00:01:00Z')`)
	if err != nil {
		t.Fatal(err)
	}

	store := &Store{db: db}
	if err := store.migrateDiscussions(); err != nil {
		t.Fatalf("migrate legacy schema: %v", err)
	}
	for _, id := range []int64{7, 8} {
		entry, err := store.DiscussionEntry(id)
		if err != nil {
			t.Fatal(err)
		}
		if entry == nil || entry.AnswerID != nil {
			t.Fatalf("legacy entry %d was backfilled or lost: %+v", id, entry)
		}
	}

	rows, err := db.Query(`PRAGMA index_info('idx_discussion_entries_answer')`)
	if err != nil {
		t.Fatal(err)
	}
	columns := []string{}
	for rows.Next() {
		var sequence, columnID int
		var name string
		if err := rows.Scan(&sequence, &columnID, &name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		columns = append(columns, name)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(columns, ","); got != "answer_id,created_at,id" {
		t.Fatalf("answer index columns = %q", got)
	}

	answerID := int64(7)
	comment := &DiscussionEntry{ThreadID: 10, AnswerID: &answerID, Kind: discussionComment, StudentPK: 1, AuthorName: "John Doe", Body: "New answer comment"}
	if err := store.CreateDiscussionEntry(comment); err != nil {
		t.Fatalf("insert after legacy migration: %v", err)
	}
	loaded, err := store.DiscussionEntry(comment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AnswerID == nil || *loaded.AnswerID != answerID || loaded.ParentID != nil {
		t.Fatalf("stored answer association = %+v", loaded)
	}
	if err := store.migrateDiscussions(); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
}

func TestDiscussionAnswerCommentsAndNestedReplies(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Answer discussions"})
	answerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "Use a loop.", false)

	root := createAnswerCommentForTest(t, handler, john, threadID, answerID, 0, "Why a loop?", false)
	rootID := answerCommentEntryID(t, root)
	assertAnswerCommentIDs(t, root, answerID, 0)
	firstReply := createAnswerCommentForTest(t, handler, jane, threadID, answerID, rootID, "It repeats the operation.", false)
	firstReplyID := answerCommentEntryID(t, firstReply)
	assertAnswerCommentIDs(t, firstReply, answerID, rootID)
	secondReply := createAnswerCommentForTest(t, handler, john, threadID, answerID, firstReplyID, "Could it be recursive?", false)
	secondReplyID := answerCommentEntryID(t, secondReply)
	assertAnswerCommentIDs(t, secondReply, answerID, firstReplyID)
	thirdReply := createAnswerCommentForTest(t, handler, jane, threadID, answerID, secondReplyID, "Yes, with a base case.", false)
	assertAnswerCommentIDs(t, thirdReply, answerID, secondReplyID)

	threadCommentID := createEntryForTest(t, handler, john, threadID, discussionComment, "Separate thread comment", false)
	rec := discussionStudentRequest(t, handler, jane, http.MethodPost, "/api/discussion-entries", map[string]any{
		"threadId": threadID, "kind": discussionComment, "parentId": threadCommentID, "body": "Separate nested thread reply",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create nested thread reply: %d %s", rec.Code, rec.Body.String())
	}
	threadReply := decodeDiscussionObject(t, rec, "entry")
	if threadReply["answerId"] != nil {
		t.Fatalf("thread reply gained answerId: %+v", threadReply)
	}
	threadReplyID := answerCommentEntryID(t, threadReply)
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussion-entries", map[string]any{
		"threadId": threadID, "kind": discussionComment, "parentId": threadReplyID, "body": "Deeper thread reply",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create deeper thread reply: %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeDiscussionObject(t, rec, "entry")["answerId"]; got != nil {
		t.Fatalf("deeper thread reply gained answerId: %v", got)
	}

	entries, err := server.store.DiscussionEntries(threadID, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]DiscussionEntry{}
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	for _, id := range []int64{rootID, firstReplyID, secondReplyID, answerCommentEntryID(t, thirdReply)} {
		entry := byID[id]
		if entry.AnswerID == nil || *entry.AnswerID != answerID {
			t.Errorf("entry %d answer association = %v", id, entry.AnswerID)
		}
	}
	for _, id := range []int64{threadCommentID, threadReplyID} {
		if byID[id].AnswerID != nil {
			t.Errorf("thread entry %d answer association = %v", id, byID[id].AnswerID)
		}
	}
}

func TestDiscussionAnswerCommentTargetValidation(t *testing.T) {
	_, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "First question"})
	otherThreadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Second question"})
	answerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "First answer", false)
	secondAnswerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "Second answer", false)
	otherAnswerID := createEntryForTest(t, handler, jane, otherThreadID, discussionAnswer, "Other answer", false)
	threadCommentID := createEntryForTest(t, handler, john, threadID, discussionComment, "Thread comment", false)
	rootID := answerCommentEntryID(t, createAnswerCommentForTest(t, handler, john, threadID, answerID, 0, "Answer comment", false))
	otherRootID := answerCommentEntryID(t, createAnswerCommentForTest(t, handler, john, otherThreadID, otherAnswerID, 0, "Other answer comment", false))
	deletedParentID := answerCommentEntryID(t, createAnswerCommentForTest(t, handler, john, threadID, answerID, 0, "Deleted parent", false))
	if rec := discussionStudentRequest(t, handler, john, http.MethodDelete, fmt.Sprintf("/api/discussion-entries/%d", deletedParentID), nil); rec.Code != http.StatusOK {
		t.Fatalf("delete parent: %d %s", rec.Code, rec.Body.String())
	}
	deletedAnswerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "Deleted answer", false)
	if rec := discussionStudentRequest(t, handler, jane, http.MethodDelete, fmt.Sprintf("/api/discussion-entries/%d", deletedAnswerID), nil); rec.Code != http.StatusOK {
		t.Fatalf("delete answer: %d %s", rec.Code, rec.Body.String())
	}

	tests := []struct {
		name     string
		threadID int64
		answerID *int64
		parentID *int64
		kind     string
	}{
		{name: "missing answer", threadID: threadID, answerID: int64Pointer(999999)},
		{name: "answer from another thread", threadID: threadID, answerID: &otherAnswerID},
		{name: "deleted answer", threadID: threadID, answerID: &deletedAnswerID},
		{name: "comment is not an answer", threadID: threadID, answerID: &threadCommentID},
		{name: "parent belongs to another answer", threadID: threadID, answerID: &secondAnswerID, parentID: &rootID},
		{name: "answer parent without answer id", threadID: threadID, parentID: &rootID},
		{name: "thread parent with answer id", threadID: threadID, answerID: &answerID, parentID: &threadCommentID},
		{name: "parent from another thread", threadID: threadID, answerID: &answerID, parentID: &otherRootID},
		{name: "deleted parent", threadID: threadID, answerID: &answerID, parentID: &deletedParentID},
		{name: "answer is not a parent comment", threadID: threadID, answerID: &answerID, parentID: &answerID},
		{name: "answer cannot target answer", threadID: threadID, answerID: &answerID, kind: discussionAnswer},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind := test.kind
			if kind == "" {
				kind = discussionComment
			}
			request := map[string]any{"threadId": test.threadID, "kind": kind, "body": "Invalid comment"}
			if test.answerID != nil {
				request["answerId"] = *test.answerID
			}
			if test.parentID != nil {
				request["parentId"] = *test.parentID
			}
			rec := discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussion-entries", request)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func int64Pointer(value int64) *int64 { return &value }

func TestDiscussionAnswerCommentsLockedDiscussion(t *testing.T) {
	_, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, nil)
	answerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "Answer", false)
	rootID := answerCommentEntryID(t, createAnswerCommentForTest(t, handler, john, threadID, answerID, 0, "Comment", false))
	if rec := adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{"locked": true}); rec.Code != http.StatusOK {
		t.Fatalf("lock discussion: %d %s", rec.Code, rec.Body.String())
	}
	for _, parentID := range []int64{0, rootID} {
		request := map[string]any{"threadId": threadID, "answerId": answerID, "kind": discussionComment, "body": "Blocked"}
		if parentID != 0 {
			request["parentId"] = parentID
		}
		rec := discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussion-entries", request)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("student comment on locked discussion = %d, want 403", rec.Code)
		}
	}
	rec := adminRequest(t, handler, http.MethodPost, "/api/admin/discussion-entries", map[string]any{
		"threadId": threadID, "answerId": answerID, "parentId": rootID, "kind": discussionComment, "body": "Teacher reply",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("teacher reply on locked discussion = %d %s", rec.Code, rec.Body.String())
	}
	assertAnswerCommentIDs(t, decodeDiscussionObject(t, rec, "entry"), answerID, rootID)
}

func TestDiscussionAnswerCommentAnonymity(t *testing.T) {
	_, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Anonymous answer discussion", "anonymous": true})
	answerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "Anonymous answer", true)
	rootID := answerCommentEntryID(t, createAnswerCommentForTest(t, handler, john, threadID, answerID, 0, "Anonymous comment", true))
	createAnswerCommentForTest(t, handler, jane, threadID, answerID, rootID, "Anonymous nested reply", true)

	_, raw := discussionDetail(t, handler, john, threadID)
	for _, leaked := range []string{"John Doe", "Jane Doe", "john.doe", "jane.doe", "studentId", "authorName"} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("anonymous answer comments leaked %q: %s", leaked, raw)
		}
	}
	if !strings.Contains(raw, `"answerId":`) {
		t.Fatalf("student detail omitted answer associations: %s", raw)
	}
	admin := adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	if admin.Code != http.StatusOK || !strings.Contains(admin.Body.String(), "John Doe") || !strings.Contains(admin.Body.String(), "Jane Doe") || !strings.Contains(admin.Body.String(), `"studentId"`) {
		t.Fatalf("teacher detail lost real identities: %d %s", admin.Code, admin.Body.String())
	}
}

func TestDiscussionAnswerCommentRevisionAndCourseDeletion(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, nil)
	answerID := createEntryForTest(t, handler, jane, threadID, discussionAnswer, "Answer", false)
	commentID := answerCommentEntryID(t, createAnswerCommentForTest(t, handler, john, threadID, answerID, 0, "Original comment", false))
	if rec := discussionStudentRequest(t, handler, john, http.MethodPatch, fmt.Sprintf("/api/discussion-entries/%d", commentID), map[string]any{"body": "Edited comment"}); rec.Code != http.StatusOK {
		t.Fatalf("edit answer comment: %d %s", rec.Code, rec.Body.String())
	}
	var beforeJSON, afterJSON string
	if err := server.store.db.QueryRow(`SELECT before_json, after_json FROM discussion_revisions WHERE entry_id = ?`, commentID).Scan(&beforeJSON, &afterJSON); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{beforeJSON, afterJSON} {
		var revision DiscussionEntry
		if err := json.Unmarshal([]byte(raw), &revision); err != nil {
			t.Fatal(err)
		}
		if revision.AnswerID == nil || *revision.AnswerID != answerID {
			t.Fatalf("revision lost answer association: %s", raw)
		}
	}
	if err := server.store.DeleteCourse(1, 1); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := server.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_entries`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("course deletion left %d entries", count)
	}
}
