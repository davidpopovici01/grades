package portalserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/davidpopovici01/grades/internal/portalauth"
)

func newDiscussionTestServer(t *testing.T) (*Server, http.Handler, []*http.Cookie, []*http.Cookie) {
	t.Helper()
	server, handler, john := newSubmissionsTestServer(t)
	server.config.DiscussionDir = filepath.Join(t.TempDir(), "private-discussion-images")
	server.store.discussionDir = server.config.DiscussionDir
	jane := studentCookies(t, server, 2, "jane.doe")
	return server, handler, john, jane
}

func discussionStudentRequest(t *testing.T, handler http.Handler, cookies []*http.Cookie, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeDiscussionObject(t *testing.T, rec *httptest.ResponseRecorder, key string) map[string]any {
	t.Helper()
	if rec.Code >= 300 {
		t.Fatalf("request failed: %d %s", rec.Code, rec.Body.String())
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v (%s)", err, rec.Body.String())
	}
	var object map[string]any
	if err := json.Unmarshal(response[key], &object); err != nil {
		t.Fatalf("decode %s: %v (%s)", key, err, rec.Body.String())
	}
	return object
}

func createDiscussionForTest(t *testing.T, handler http.Handler, cookies []*http.Cookie, body map[string]any) int64 {
	t.Helper()
	base := map[string]any{"courseYearId": 1, "termId": 1, "kind": "question", "title": "Question", "body": "How does this work?"}
	for key, value := range body {
		base[key] = value
	}
	rec := discussionStudentRequest(t, handler, cookies, http.MethodPost, "/api/discussions", base)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create discussion: %d %s", rec.Code, rec.Body.String())
	}
	thread := decodeDiscussionObject(t, rec, "thread")
	return int64(thread["id"].(float64))
}

func createAdminDiscussionForTest(t *testing.T, handler http.Handler, body map[string]any) int64 {
	t.Helper()
	base := map[string]any{"courseYearId": 1, "termId": 1, "kind": "statement", "title": "Teacher post", "body": "Class information"}
	for key, value := range body {
		base[key] = value
	}
	rec := adminRequest(t, handler, http.MethodPost, "/api/admin/discussions", base)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create admin discussion: %d %s", rec.Code, rec.Body.String())
	}
	thread := decodeDiscussionObject(t, rec, "thread")
	return int64(thread["id"].(float64))
}

func discussionDetail(t *testing.T, handler http.Handler, cookies []*http.Cookie, threadID int64) (map[string]any, string) {
	t.Helper()
	rec := discussionStudentRequest(t, handler, cookies, http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	return decodeDiscussionObject(t, rec, "thread"), rec.Body.String()
}

func createEntryForTest(t *testing.T, handler http.Handler, cookies []*http.Cookie, threadID int64, kind, body string, anonymous bool) int64 {
	t.Helper()
	rec := discussionStudentRequest(t, handler, cookies, http.MethodPost, "/api/discussion-entries", map[string]any{
		"threadId": threadID, "kind": kind, "body": body, "anonymous": anonymous,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create entry: %d %s", rec.Code, rec.Body.String())
	}
	entry := decodeDiscussionObject(t, rec, "entry")
	return int64(entry["id"].(float64))
}

func TestDiscussionWorkflowPrivacyAndEngagement(t *testing.T) {
	_, handler, john, jane := newDiscussionTestServer(t)
	courseQuery := "courseYearId=1&termId=1"

	rec := discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussions?"+courseQuery, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"threads":[]`) {
		t.Fatalf("empty feed must contain an empty JSON array: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/categories", map[string]any{
		"courseYearId": 1, "termId": 1, "name": "Homework", "template": "What have you tried?", "sortOrder": 1,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create category: %d %s", rec.Code, rec.Body.String())
	}
	category := decodeDiscussionObject(t, rec, "category")
	categoryID := int64(category["id"].(float64))

	threadID := createDiscussionForTest(t, handler, john, map[string]any{
		"title": "Loop question", "body": "Why does my loop stop?", "anonymous": true, "categoryId": categoryID,
	})
	thread, raw := discussionDetail(t, handler, jane, threadID)
	for _, leaked := range []string{"John Doe", "john.doe", "studentId", "authorName", "username", "originalName"} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("anonymous student response leaked %q: %s", leaked, raw)
		}
	}
	author := thread["author"].(map[string]any)
	firstAlias := author["displayName"].(string)
	if firstAlias == "" || firstAlias == "John Doe" || author["anonymous"] != true {
		t.Fatalf("unexpected anonymous author DTO: %+v", author)
	}
	_, rawAgain := discussionDetail(t, handler, jane, threadID)
	if !strings.Contains(rawAgain, firstAlias) {
		t.Fatal("alias must remain stable within a thread")
	}
	secondThread := createDiscussionForTest(t, handler, john, map[string]any{"title": "Another anonymous question", "anonymous": true})
	second, _ := discussionDetail(t, handler, jane, secondThread)
	secondAlias := second["author"].(map[string]any)["displayName"]
	if secondAlias == firstAlias {
		t.Fatalf("aliases must differ across threads, both were %q", firstAlias)
	}
	own, _ := discussionDetail(t, handler, john, threadID)
	if got := own["author"].(map[string]any)["displayName"]; got != "You (anonymous to classmates)" {
		t.Fatalf("own anonymous label = %v", got)
	}
	adminDetail := adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	if !strings.Contains(adminDetail.Body.String(), "John Doe") || !strings.Contains(adminDetail.Body.String(), `"studentId":1`) {
		t.Fatalf("teacher DTO must retain real identity: %s", adminDetail.Body.String())
	}

	privateID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Sensitive question", "private": true, "anonymous": true})
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", privateID), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("private thread visible to classmate: %d %s", rec.Code, rec.Body.String())
	}
	if rec := adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", privateID), nil); rec.Code != http.StatusOK {
		t.Fatalf("teacher cannot read private thread: %d", rec.Code)
	}

	answerID := createEntryForTest(t, handler, jane, threadID, "answer", "Check the loop condition.", true)
	commentID := createEntryForTest(t, handler, jane, threadID, "comment", "Which language?", true)
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussion-entries", map[string]any{
		"threadId": threadID, "kind": "comment", "parentId": commentID, "body": "Java.", "anonymous": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("nested comment: %d %s", rec.Code, rec.Body.String())
	}
	_, raw = discussionDetail(t, handler, john, threadID)
	for _, leaked := range []string{"John Doe", "Jane Doe", "john.doe", "jane.doe", "studentId", "authorName"} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("nested anonymous response leaked %q: %s", leaked, raw)
		}
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/accept", threadID), map[string]any{"entryId": answerID})
	if rec.Code != http.StatusOK {
		t.Fatalf("accept answer: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, fmt.Sprintf("/api/admin/discussion-entries/%d/endorse", answerID), map[string]any{"endorsed": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("endorse answer: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussion-entries/%d/reactions", answerID), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Fatalf("helpful reaction: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/reactions", threadID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("me-too reaction: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPatch, fmt.Sprintf("/api/discussion-entries/%d", answerID), map[string]any{"body": "Check the loop condition and increment."})
	if rec.Code != http.StatusOK {
		t.Fatalf("edit answer: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d/revisions", threadID), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Check the loop condition.") || !strings.Contains(rec.Body.String(), "Jane Doe") {
		t.Fatalf("teacher revision identity/history missing: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussion-entries", map[string]any{
		"threadId": threadID, "kind": "staff_note", "body": "Private grading note",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("staff note: %d %s", rec.Code, rec.Body.String())
	}
	_, raw = discussionDetail(t, handler, john, threadID)
	if strings.Contains(raw, "Private grading note") || strings.Contains(raw, "staff_note") {
		t.Fatalf("staff note leaked to student: %s", raw)
	}

	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/bookmark", threadID), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bookmarked":true`) {
		t.Fatalf("bookmark: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussions?"+courseQuery+"&bookmarked=true", nil)
	if !strings.Contains(rec.Body.String(), `"id":`+strconv.FormatInt(threadID, 10)) {
		t.Fatalf("bookmark filter missing thread: %s", rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussion-notifications", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "reply") {
		t.Fatalf("notifications missing: %d %s", rec.Code, rec.Body.String())
	}
	janeNotifications := discussionStudentRequest(t, handler, jane, http.MethodGet, "/api/discussion-notifications", nil)
	if !strings.Contains(janeNotifications.Body.String(), "answer_accepted") || !strings.Contains(janeNotifications.Body.String(), "endorsement") {
		t.Fatalf("answer author notifications missing: %s", janeNotifications.Body.String())
	}
	if strings.Contains(rec.Body.String(), "jane.doe") || strings.Contains(rec.Body.String(), "Jane Doe") {
		t.Fatalf("notification leaked anonymous identity: %s", rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussion-notifications", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("mark all notifications read: %d %s", rec.Code, rec.Body.String())
	}

	rec = adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-stats?"+courseQuery, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher stats: %d %s", rec.Code, rec.Body.String())
	}
	for _, field := range []string{"acceptedAnswers", "endorsements", "helpfulVotes", "activityByDate", "activityByCategory", "nonparticipants"} {
		if !strings.Contains(rec.Body.String(), `"`+field+`"`) {
			t.Errorf("stats missing %s: %s", field, rec.Body.String())
		}
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, "/api/discussion-stats?"+courseQuery, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"acceptedAnswers":1`) || !strings.Contains(rec.Body.String(), `"endorsements":1`) {
		t.Fatalf("personal stats inaccurate: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "john.doe") || strings.Contains(rec.Body.String(), "students") {
		t.Fatalf("personal stats exposed class report: %s", rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-stats/csv?"+courseQuery, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "jane.doe") || !strings.Contains(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("teacher CSV: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, "/api/discussion-stats/csv?"+courseQuery, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("student must not access teacher CSV route: %d", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodGet, "/api/admin/activity?limit=100", nil)
	if !strings.Contains(rec.Body.String(), activityDiscussionCreate) || !strings.Contains(rec.Body.String(), activityDiscussionReply) {
		t.Fatalf("discussion activity missing: %s", rec.Body.String())
	}
}

func TestDiscussionModerationRestrictionsAndPagination(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	rec := adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/categories", map[string]any{
		"courseYearId": 1, "termId": 1, "name": "Moderated", "approvalRequired": true,
	})
	category := decodeDiscussionObject(t, rec, "category")
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/categories/%.0f", category["id"].(float64)), map[string]any{"template": "Include a minimal example"})
	if rec.Code != http.StatusOK {
		t.Fatalf("update category through canonical item route: %d %s", rec.Code, rec.Body.String())
	}
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Pending question", "categoryId": category["id"]})
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("pending thread visible to classmate: %d", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{
		"pending": false, "moderationFeedback": "Approved with a clearer title", "pinned": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve thread: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{"locked": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("lock thread: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, "/api/discussion-entries", map[string]any{"threadId": threadID, "kind": "answer", "body": "Answer"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("locked thread accepted answer: %d", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{"locked": false, "hidden": true})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("hidden thread visible: %d", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{"hidden": false, "duplicateOf": threadID})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self duplicate accepted: %d", rec.Code)
	}
	canonicalID := createDiscussionForTest(t, handler, jane, map[string]any{"title": "Canonical"})
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{"hidden": false, "duplicateOf": canonicalID})
	if rec.Code != http.StatusOK {
		t.Fatalf("duplicate link: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodDelete, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("soft delete: %d", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodPatch, fmt.Sprintf("/api/admin/discussions/%d", threadID), map[string]any{"restore": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}

	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/restrictions?courseYearId=1&termId=1", map[string]any{
		"studentId": 1, "reason": "Cooling-off period — private moderation detail",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("restrict student: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussions", map[string]any{
		"courseYearId": 1, "termId": 1, "kind": "statement", "title": "Blocked", "body": "Blocked",
	})
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "Cooling-off") {
		t.Fatalf("restriction behavior/privacy: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/restrictions?courseYearId=1&termId=1", map[string]any{
		"studentId": 1, "reason": "Expired", "expiresAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
	})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	createDiscussionForTest(t, handler, john, map[string]any{"title": "Allowed again", "kind": "statement"})

	server.demoEnabled = true
	demo := studentCookies(t, server, 1, demoUsername)
	rec = discussionStudentRequest(t, handler, demo, http.MethodPost, fmt.Sprintf("/api/discussions/%d/follow", threadID), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demo mutated discussion state: %d %s", rec.Code, rec.Body.String())
	}
	server.demoEnabled = false

	for i := 0; i < 3; i++ {
		createDiscussionForTest(t, handler, jane, map[string]any{"title": fmt.Sprintf("Page item %d", i), "kind": "statement"})
	}
	cursor := ""
	seen := map[float64]bool{}
	for pageNumber := 0; pageNumber < 4; pageNumber++ {
		rec = discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussions?courseYearId=1&termId=1&order=created&limit=2&cursor="+cursor, nil)
		var page struct {
			Threads    []map[string]any `json:"threads"`
			NextCursor string           `json:"nextCursor"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode page %d: %v %s", pageNumber+1, err, rec.Body.String())
		}
		for _, thread := range page.Threads {
			id := thread["id"].(float64)
			if seen[id] {
				t.Fatalf("created-at cursor repeated thread %.0f on page %d", id, pageNumber+1)
			}
			seen[id] = true
		}
		if page.NextCursor == "" {
			break
		}
		if pageNumber == 3 {
			t.Fatal("created-at cursor did not terminate")
		}
		cursor = page.NextCursor
	}
	if len(seen) != 6 {
		t.Fatalf("created-at pagination returned %d unique threads, want 6", len(seen))
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussions/related?courseYearId=1&termId=1&q=Canonical", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Canonical") {
		t.Fatalf("related search: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDiscussionPollVotingResultsAndDeadlines(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	closesAt := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	pollID := createAdminDiscussionForTest(t, handler, map[string]any{
		"kind": "poll", "title": "Favorite review format", "body": "Choose one.",
		"poll": map[string]any{"resultsVisibility": "after_vote", "closesAt": closesAt, "options": []string{"Pairs", "Whole class"}},
	})
	thread, _ := discussionDetail(t, handler, jane, pollID)
	poll := thread["poll"].(map[string]any)
	if poll["resultsVisible"] != false {
		t.Fatalf("results visible before vote: %+v", poll)
	}
	options := poll["options"].([]any)
	optionA := int64(options[0].(map[string]any)["id"].(float64))
	optionB := int64(options[1].(map[string]any)["id"].(float64))
	rec := discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", pollID), map[string]any{"optionIds": []int64{optionA, optionB}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("single choice accepted two options: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", pollID), map[string]any{"optionIds": []int64{optionA}})
	if rec.Code != http.StatusOK {
		t.Fatalf("vote: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"votes":1`) || strings.Contains(rec.Body.String(), "identifiedVotes") || strings.Contains(rec.Body.String(), "jane.doe") {
		t.Fatalf("student poll result privacy/aggregation: %s", rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", pollID), map[string]any{"optionIds": []int64{optionB}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("revote should conflict: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", pollID), nil)
	if !strings.Contains(rec.Body.String(), "identifiedVotes") || !strings.Contains(rec.Body.String(), "jane.doe") {
		t.Fatalf("teacher identified poll votes missing: %s", rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/follow", pollID), nil)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, "/api/discussion-notifications", nil)
	if !strings.Contains(rec.Body.String(), "poll_deadline") {
		t.Fatalf("poll deadline notification missing: %s", rec.Body.String())
	}

	multiID := createDiscussionForTest(t, handler, john, map[string]any{
		"kind": "poll", "title": "Topics", "poll": map[string]any{
			"multipleChoice": true, "allowRevote": true, "resultsVisibility": "always", "options": []string{"Loops", "Arrays", "Objects"},
		},
	})
	multi, _ := discussionDetail(t, handler, john, multiID)
	multiOptions := multi["poll"].(map[string]any)["options"].([]any)
	first := int64(multiOptions[0].(map[string]any)["id"].(float64))
	second := int64(multiOptions[1].(map[string]any)["id"].(float64))
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", multiID), map[string]any{"optionIds": []int64{first, second}})
	if rec.Code != http.StatusOK {
		t.Fatalf("multiple vote: %d %s", rec.Code, rec.Body.String())
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", multiID), map[string]any{"optionIds": []int64{second}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"voterCount":1`) {
		t.Fatalf("transactional revote: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := server.store.db.Exec(`UPDATE discussion_polls SET closes_at = ? WHERE thread_id = ?`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), multiID); err != nil {
		t.Fatal(err)
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", multiID), map[string]any{"optionIds": []int64{first}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("closed poll accepted vote: %d", rec.Code)
	}
}

func uploadDiscussionImage(t *testing.T, handler http.Handler, cookies []*http.Cookie, threadID int64, filename, alt string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("threadId", strconv.FormatInt(threadID, 10))
	if alt != "" {
		_ = writer.WriteField("altText", alt)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/discussion-attachments", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func pngFixture(t *testing.T, width, height int) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func jpegWithEXIF(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}
	raw := buffer.Bytes()
	payload := []byte("Exif\x00\x00secret-location-and-author")
	app1 := []byte{0xff, 0xe1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	out := append([]byte{}, raw[:2]...)
	out = append(out, app1...)
	out = append(out, payload...)
	out = append(out, raw[2:]...)
	return out
}

func TestDiscussionImageUploadPrivacyValidationAndAuthorization(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"anonymous": true, "title": "Image question"})
	rec := uploadDiscussionImage(t, handler, john, threadID, "../../secret-author.jpg", "Diagram of a loop", jpegWithEXIF(t))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload JPEG: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-author") || strings.Contains(rec.Body.String(), "storedName") || strings.Contains(rec.Body.String(), "originalName") {
		t.Fatalf("anonymous upload metadata leaked: %s", rec.Body.String())
	}
	attachment := decodeDiscussionObject(t, rec, "attachment")
	attachmentID := int64(attachment["id"].(float64))
	var storedName string
	if err := server.store.db.QueryRow(`SELECT stored_name FROM discussion_attachments WHERE id = ?`, attachmentID).Scan(&storedName); err != nil {
		t.Fatal(err)
	}
	storedPath := filepath.Join(server.config.DiscussionDir, storedName)
	content, err := os.ReadFile(storedPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(content, []byte("secret-location")) || bytes.Contains(content, []byte("Exif")) {
		t.Fatal("EXIF metadata survived re-encoding")
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussion-attachments/%d", attachmentID), nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("authorized image response: %d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
	if strings.Contains(rec.Header().Get("Content-Disposition"), "secret-author") {
		t.Fatal("original filename leaked in Content-Disposition")
	}
	outsider := studentCookies(t, server, 999, "outsider")
	rec = discussionStudentRequest(t, handler, outsider, http.MethodGet, fmt.Sprintf("/api/discussion-attachments/%d", attachmentID), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outsider downloaded image: %d", rec.Code)
	}
	rec = uploadDiscussionImage(t, handler, john, threadID, "vector.svg", "Not safe", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("SVG accepted: %d %s", rec.Code, rec.Body.String())
	}
	rec = uploadDiscussionImage(t, handler, john, threadID, "missing-alt.png", "", pngFixture(t, 2, 2))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing alt text accepted: %d", rec.Code)
	}
	rec = uploadDiscussionImage(t, handler, john, threadID, "huge.png", "Huge", pngFixture(t, maxDiscussionImageDimension+1, 1))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized dimensions accepted: %d %s", rec.Code, rec.Body.String())
	}
	server.config.DiscussionMaxImages = 1
	rec = uploadDiscussionImage(t, handler, john, threadID, "second.png", "Second", pngFixture(t, 2, 2))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("image count limit not enforced: %d", rec.Code)
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodDelete, fmt.Sprintf("/api/discussion-attachments/%d", attachmentID), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("classmate deleted attachment: %d", rec.Code)
	}
	rec = discussionStudentRequest(t, handler, john, http.MethodDelete, fmt.Sprintf("/api/discussion-attachments/%d", attachmentID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner delete attachment: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(storedPath); !os.IsNotExist(err) {
		t.Fatalf("attachment file survived deletion: %v", err)
	}
}

func TestDiscussionIDRemappingAndCourseDeletion(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"anonymous": true, "title": "Lifecycle"})
	answerID := createEntryForTest(t, handler, jane, threadID, "answer", "Lifecycle answer", true)
	if _, err := server.store.discussionAlias(threadID, 1); err != nil {
		t.Fatal(err)
	}
	aliasBefore, err := server.store.discussionAlias(threadID, 1)
	if err != nil {
		t.Fatal(err)
	}
	rec := discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussion-entries/%d/reactions", answerID), nil)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	for _, action := range []string{"follow", "bookmark", "read"} {
		rec = discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/%s", threadID, action), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %s", action, rec.Body.String())
		}
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPatch, fmt.Sprintf("/api/discussion-entries/%d", answerID), map[string]any{"body": "Revised lifecycle answer"})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	pollID := createAdminDiscussionForTest(t, handler, map[string]any{
		"kind": "poll", "title": "Lifecycle poll", "poll": map[string]any{"options": []string{"A", "B"}},
	})
	poll, _ := discussionDetail(t, handler, john, pollID)
	optionID := int64(poll["poll"].(map[string]any)["options"].([]any)[0].(map[string]any)["id"].(float64))
	rec = discussionStudentRequest(t, handler, john, http.MethodPost, fmt.Sprintf("/api/discussions/%d/vote", pollID), map[string]any{"optionIds": []int64{optionID}})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/restrictions?courseYearId=1&termId=1", map[string]any{"studentId": 1, "reason": "Audit", "expiresAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec = uploadDiscussionImage(t, handler, john, threadID, "lifecycle.png", "Lifecycle diagram", pngFixture(t, 3, 3))
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Body.String())
	}
	attachment := decodeDiscussionObject(t, rec, "attachment")
	attachmentID := int64(attachment["id"].(float64))
	var storedName string
	if err := server.store.db.QueryRow(`SELECT stored_name FROM discussion_attachments WHERE id = ?`, attachmentID).Scan(&storedName); err != nil {
		t.Fatal(err)
	}
	storedPath := filepath.Join(server.config.DiscussionDir, storedName)

	now := time.Now().UTC().Format(time.RFC3339)
	accounts := []portalauth.Account{
		{StudentID: 11, Username: "john.doe", PasswordSalt: "s", PasswordHash: "h", PasswordChangedAt: now},
		{StudentID: 12, Username: "jane.doe", PasswordSalt: "s", PasswordHash: "h", PasswordChangedAt: now},
	}
	publish := &PublishRequest{
		Accounts: accounts,
		IDMap:    []PortalIDMapping{{StudentID: 11, Username: "john.doe"}, {StudentID: 12, Username: "jane.doe"}},
		Course:   CourseInfo{CourseYearID: 1, TermID: 1, CourseName: "Test Course", TermName: "Fall 2026", PublishedAt: now},
		Students: []struct {
			StudentID int             `json:"studentId"`
			Snapshot  json.RawMessage `json:"snapshot"`
		}{{StudentID: 11, Snapshot: json.RawMessage(`{"firstName":"John","lastName":"Doe"}`)}, {StudentID: 12, Snapshot: json.RawMessage(`{"firstName":"Jane","lastName":"Doe"}`)}},
	}
	if err := server.store.PublishCourse(publish); err != nil {
		t.Fatalf("remap publish: %v", err)
	}
	for _, ref := range studentIDKeyedTables {
		var count int
		query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s IS NOT NULL AND %s != 0 AND %s NOT IN (?, ?)`, ref.table, ref.column, ref.column, ref.column)
		if err := server.store.db.QueryRow(query, 11, 12).Scan(&count); err != nil {
			t.Fatalf("check %s.%s: %v", ref.table, ref.column, err)
		}
		if count != 0 {
			t.Errorf("%s.%s retained %d rows with stale student IDs", ref.table, ref.column, count)
		}
	}
	aliasAfter, err := server.store.discussionAlias(threadID, 11)
	if err != nil || aliasAfter != aliasBefore {
		t.Fatalf("alias not preserved after remap: before=%q after=%q err=%v", aliasBefore, aliasAfter, err)
	}
	rec = adminRequest(t, handler, http.MethodDelete, "/api/admin/courses/1/1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete course: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(storedPath); !os.IsNotExist(err) {
		t.Fatalf("course deletion left image behind: %v", err)
	}
	for _, table := range []string{
		"discussion_categories", "discussion_threads", "discussion_entries", "discussion_aliases", "discussion_attachments",
		"discussion_revisions", "discussion_reads", "discussion_follows", "discussion_bookmarks", "discussion_reactions",
		"discussion_notifications", "discussion_restrictions", "discussion_polls", "discussion_poll_options", "discussion_poll_votes",
	} {
		var count int
		if err := server.store.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("course deletion left %d rows in %s", count, table)
		}
	}
}

func TestDiscussionCrossCourseIsolation(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, nil)
	outsider := studentCookies(t, server, 999, "outsider")
	for _, test := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil},
		{http.MethodPost, "/api/discussion-entries", map[string]any{"threadId": threadID, "kind": "comment", "body": "intrusion"}},
		{http.MethodPost, fmt.Sprintf("/api/discussions/%d/follow", threadID), nil},
		{http.MethodPost, fmt.Sprintf("/api/discussions/%d/reactions", threadID), nil},
	} {
		rec := discussionStudentRequest(t, handler, outsider, test.method, test.path, test.body)
		if rec.Code != http.StatusForbidden {
			t.Errorf("outsider %s %s: got %d, want 403 (%s)", test.method, test.path, rec.Code, rec.Body.String())
		}
	}
	rec := discussionStudentRequest(t, handler, jane, http.MethodPost, fmt.Sprintf("/api/discussions/%d/accept", threadID), map[string]any{"entryId": nil})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-asker reopened question: %d", rec.Code)
	}
	rec = discussionStudentRequest(t, handler, jane, http.MethodPost, "/api/admin/discussions", map[string]any{})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("student cookie bypassed admin auth: %d", rec.Code)
	}
}

func TestDiscussionCSVCellPreventsSpreadsheetFormulas(t *testing.T) {
	for _, value := range []string{"=1+1", "+cmd", "-2+3", "@SUM(A1:A2)", "  =HYPERLINK(\"https://example.com\")"} {
		if got := discussionCSVCell(value); !strings.HasPrefix(got, "'") {
			t.Errorf("discussionCSVCell(%q) = %q, want a literal spreadsheet cell", value, got)
		}
	}
	for _, value := range []string{"John Doe", "john.doe", "", "汉字"} {
		if got := discussionCSVCell(value); got != value {
			t.Errorf("discussionCSVCell(%q) = %q, want unchanged", value, got)
		}
	}
}
