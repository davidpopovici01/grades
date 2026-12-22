package portalserver

import (
	"net/http"
	"testing"
	"time"
)

func TestDiscussionKarmaIgnoresDeletedAnswerAndParentComments(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	threadID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, threadID, 2, discussionAnswer, false)
	rootComment := karmaEntry(t, store, threadID, 1, discussionComment, false)
	if _, err := store.db.Exec(`UPDATE discussion_entries SET answer_id = ? WHERE id = ?`, answerID, rootComment); err != nil {
		t.Fatal(err)
	}
	nestedComment := karmaEntry(t, store, threadID, 2, discussionComment, false)
	if _, err := store.db.Exec(`UPDATE discussion_entries SET answer_id = ?, parent_id = ? WHERE id = ?`, answerID, rootComment, nestedComment); err != nil {
		t.Fatal(err)
	}
	john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	jane := karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if john.Counts.Comments != 1 || jane.Counts.Comments != 1 {
		t.Fatalf("visible answer comments did not count initially: john=%+v jane=%+v", john, jane)
	}
	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = '2020-01-01T00:00:00Z' WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	jane = karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if john.Counts.Comments != 0 || jane.Counts.Comments != 0 || jane.Counts.Answers != 0 {
		t.Fatalf("deleted answer and comments retained karma: john=%+v jane=%+v", john, jane)
	}
	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = NULL WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = '2020-01-01T00:00:00Z' WHERE id = ?`, rootComment); err != nil {
		t.Fatal(err)
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	jane = karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if john.Counts.Comments != 0 || jane.Counts.Comments != 0 || jane.Counts.Answers != 1 {
		t.Fatalf("deleted parent ancestry was scored incorrectly: john=%+v jane=%+v", john, jane)
	}
	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = NULL WHERE id = ?`, rootComment); err != nil {
		t.Fatal(err)
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	jane = karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if john.Counts.Comments != 1 || jane.Counts.Comments != 1 || jane.Counts.Answers != 1 {
		t.Fatalf("restored answer comments were not recalculated: john=%+v jane=%+v", john, jane)
	}
}

func TestDiscussionRestrictionWithoutExpiryAndStaffAnswerNote(t *testing.T) {
	server, handler, _, _ := newDiscussionTestServer(t)
	store := server.store
	threadID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, threadID, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`INSERT INTO discussion_restrictions
		(course_year_id, term_id, student_pk, reason, expires_at, created_at, updated_at, karma_penalty)
		VALUES (1, 1, 1, 'Non-expiring restriction', NULL, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', 15)`); err != nil {
		t.Fatal(err)
	}
	john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.LostByRule["restrictionPenalty"] != 15 {
		t.Fatalf("non-expiring restriction did not deduct karma: %+v", john)
	}
	result := karmaResult(t, store, 1, 1)
	var publicJohn DiscussionKarmaLeaderboardEntry
	for _, student := range result.PublicStudents {
		if student.StudentID == 1 {
			publicJohn = student
		}
	}
	if publicJohn.Karma != john.Karma {
		t.Fatalf("restriction penalty differs between student and leaderboard: self %+v leaderboard %+v", john, publicJohn)
	}

	rec := adminRequest(t, handler, http.MethodPost, "/api/admin/discussion-entries", map[string]any{
		"threadId": threadID, "answerId": answerID, "kind": "staff_note", "body": "Teacher-only answer note",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("staff-only answer note rejected: %d %s", rec.Code, rec.Body.String())
	}

	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = '2020-01-01T00:00:00Z' WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	comment := &DiscussionEntry{ThreadID: threadID, AnswerID: &answerID, Kind: discussionComment, StudentPK: 1, Body: "Must not be inserted"}
	if err := store.CreateDiscussionEntry(comment); err == nil {
		t.Fatal("insert succeeded for deleted answer")
	}
	var count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM discussion_entries WHERE thread_id = ? AND kind = 'comment'`, threadID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("deleted answer comment was inserted: %d", count)
	}
}

func TestDiscussionRestrictionExpiryUsesTimestampPrecision(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	expiresAt := time.Now().UTC().Add(500 * time.Millisecond).Format(time.RFC3339Nano)
	if _, err := store.db.Exec(`INSERT INTO discussion_restrictions
		(course_year_id, term_id, student_pk, reason, expires_at, created_at, updated_at, karma_penalty)
		VALUES (1, 1, 1, 'Precision', ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', 20)`, expiresAt); err != nil {
		t.Fatal(err)
	}
	john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.LostByRule["restrictionPenalty"] != 20 {
		t.Fatalf("future fractional-second restriction was ignored: %+v", john)
	}
	if _, err := store.db.Exec(`UPDATE discussion_restrictions SET expires_at = ?`, time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.LostByRule["restrictionPenalty"] != 20 {
		t.Fatalf("expired posting restriction removed its karma deduction: %+v", john)
	}
}
