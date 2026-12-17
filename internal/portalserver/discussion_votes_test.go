package portalserver

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestDiscussionVotingRulesAndTeacherDownvotes(t *testing.T) {
	_, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Voting question"})
	answerID := createEntryForTest(t, handler, jane, threadID, "answer", "A useful answer", false)

	rec := discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/reactions", threadID), map[string]any{"vote": "upvote"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Fatalf("student upvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/reactions", threadID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("self-vote was accepted: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/reactions", threadID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusOK {
		t.Fatalf("switch to downvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	detail := decodeDiscussionObject(t, rec, "thread")
	if detail["upvoteCount"] != float64(0) || detail["downvoteCount"] != float64(1) || detail["downvote"] != true || detail["upvote"] != false {
		t.Fatalf("question switch did not replace upvote: %+v", detail)
	}

	rec = adminRequest(t, handler, http.MethodPost, fmt.Sprintf("/api/admin/discussions/%d/reactions", threadID), map[string]any{"vote": "upvote"})
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher question upvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, fmt.Sprintf("/api/admin/discussions/%d/reactions", threadID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher question downvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	detail = decodeDiscussionObject(t, rec, "thread")
	if detail["upvoteCount"] != float64(0) || detail["downvoteCount"] != float64(2) || detail["downvote"] != true {
		t.Fatalf("teacher question vote missing: %+v", detail)
	}
	rec = adminRequest(t, handler, http.MethodDelete, fmt.Sprintf("/api/admin/discussions/%d/reactions", threadID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reverse teacher downvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	detail = decodeDiscussionObject(t, rec, "thread")
	if detail["downvoteCount"] != float64(1) || detail["downvote"] != false {
		t.Fatalf("teacher downvote was not reversed independently: %+v", detail)
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	detail = decodeDiscussionObject(t, rec, "thread")
	if detail["downvoteCount"] != float64(1) || detail["downvote"] != true {
		t.Fatalf("student downvote changed when teacher vote was reversed: %+v", detail)
	}

	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussion-entries/%d/reactions", answerID), map[string]any{"vote": "helpful"})
	if rec.Code != http.StatusOK {
		t.Fatalf("helpful answer: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussion-entries/%d/reactions", answerID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("self answer downvote was accepted: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, fmt.Sprintf("/api/admin/discussion-entries/%d/reactions", answerID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher answer downvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussion-entries/%d/reactions", answerID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusOK {
		t.Fatalf("switch helpful to downvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	detail = decodeDiscussionObject(t, rec, "thread")
	entries := detail["entries"].([]any)
	answer := entries[0].(map[string]any)
	if answer["helpfulCount"] != float64(0) || answer["downvoteCount"] != float64(2) || answer["downvote"] != true {
		t.Fatalf("answer vote state inaccurate: %+v", answer)
	}
	if detail["studentAnswerCount"] != float64(1) || detail["teacherAnswerCount"] != float64(0) {
		t.Fatalf("student answer count inaccurate: %+v", detail)
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussion-entries", map[string]any{"threadId": threadID, "kind": "answer", "body": "Teacher answer"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("teacher answer: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	detail = decodeDiscussionObject(t, rec, "thread")
	if detail["studentAnswerCount"] != float64(1) || detail["teacherAnswerCount"] != float64(1) {
		t.Fatalf("teacher/student answer counts inaccurate: %+v", detail)
	}

	rec = adminRequest(t, handler, http.MethodPost, fmt.Sprintf("/api/admin/discussion-entries/%d/reactions", answerID), map[string]any{"vote": "helpful"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("teacher used student helpful vote: %d %s", rec.Code, rec.Body.String())
	}
	statementID := createDiscussionForTest(t, handler, john, map[string]any{"kind": "statement", "title": "No question votes"})
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/reactions", statementID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("statement accepted downvote: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodDelete, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("soft-delete question: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, fmt.Sprintf("/api/admin/discussion-entries/%d/reactions", answerID), map[string]any{"vote": "downvote"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("deleted thread accepted answer downvote: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDiscussionStatsIncludeAllTimeKarma(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Historical karma"})
	if _, err := server.store.db.Exec(`UPDATE discussion_threads SET created_at = '2000-01-01T00:00:00Z' WHERE id = ?`, threadID); err != nil {
		t.Fatal(err)
	}
	rec := discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussion-stats?courseYearId=1&termId=1&from=2001-01-01T00:00:00Z", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("student stats request failed: %d %s", rec.Code, rec.Body.String())
	}
	stats := decodeDiscussionObject(t, rec, "stats")
	if stats["questions"] != float64(0) || stats["karma"] != float64(5) || stats["title"] != "Newcomer" {
		t.Fatalf("filtered activity/all-time karma mismatch: %+v", stats)
	}
	rec = adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-stats?courseYearId=1&termId=1&sort=karma&order=desc", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"karma":5`) || !strings.Contains(rec.Body.String(), `"pointsToNextLevel":20`) {
		t.Fatalf("teacher stats missing karma or level progress: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-stats/csv?courseYearId=1&termId=1", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "karma,earned,lost,net,level,title,rank") {
		t.Fatalf("CSV export missing karma columns: %d %s", rec.Code, rec.Body.String())
	}
}
