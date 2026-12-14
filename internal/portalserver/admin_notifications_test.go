package portalserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type adminNotificationResponse struct {
	Notifications []AdminNotification `json:"notifications"`
	UnreadCount   int                 `json:"unreadCount"`
}

func adminNotificationsForTest(t *testing.T, handler http.Handler) adminNotificationResponse {
	t.Helper()
	rec := adminRequest(t, handler, http.MethodGet, "/api/admin/notifications", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list admin notifications: %d %s", rec.Code, rec.Body.String())
	}
	var response adminNotificationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode admin notifications: %v", err)
	}
	return response
}

func TestAdminQuestionNotificationsLifecycle(t *testing.T) {
	server, handler, john, jane := newDiscussionTestServer(t)
	empty := adminNotificationsForTest(t, handler)
	if empty.UnreadCount != 0 || empty.Notifications == nil || len(empty.Notifications) != 0 {
		t.Fatalf("empty notification response = %+v", empty)
	}

	for _, path := range []string{"/api/admin/notifications", "/api/admin/notifications/1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s: got %d, want 401", path, rec.Code)
		}
	}
	rec := discussionStudentRequest(t, handler, john, http.MethodGet, "/api/admin/notifications", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("student token reached admin notifications: %d %s", rec.Code, rec.Body.String())
	}

	privateID := createDiscussionForTest(t, handler, john, map[string]any{
		"title": "Private loop question", "private": true, "anonymous": true,
	})
	rec = discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", privateID), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("private question became visible to classmate: %d", rec.Code)
	}

	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/categories", map[string]any{
		"courseYearId": 1, "termId": 1, "name": "Review", "approvalRequired": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create approval category: %d %s", rec.Code, rec.Body.String())
	}
	category := decodeDiscussionObject(t, rec, "category")
	pendingID := createDiscussionForTest(t, handler, jane, map[string]any{
		"title": "Pending array question", "categoryId": category["id"],
	})
	rec = discussionStudentRequest(t, handler, john, http.MethodGet, fmt.Sprintf("/api/discussions/%d", pendingID), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("pending question became visible to classmate: %d", rec.Code)
	}

	createDiscussionForTest(t, handler, john, map[string]any{"kind": "statement", "title": "Student statement"})
	createDiscussionForTest(t, handler, john, map[string]any{
		"kind": "poll", "title": "Student poll", "poll": map[string]any{"options": []string{"One", "Two"}},
	})
	createAdminDiscussionForTest(t, handler, map[string]any{"kind": "question", "title": "Teacher question"})
	createAdminDiscussionForTest(t, handler, map[string]any{"kind": "announcement", "title": "Teacher announcement"})
	if _, err := server.store.db.Exec(`DELETE FROM published_accounts WHERE student_pk = 1`); err != nil {
		t.Fatal(err)
	}

	listed := adminNotificationsForTest(t, handler)
	if listed.UnreadCount != 2 || len(listed.Notifications) != 2 {
		t.Fatalf("student question filtering/count: %+v", listed)
	}
	pending, private := listed.Notifications[0], listed.Notifications[1]
	if pending.ThreadID != pendingID || private.ThreadID != privateID {
		t.Fatalf("notifications are not newest first: %+v", listed.Notifications)
	}
	if pending.AuthorLabel != "Jane Doe" || private.AuthorLabel != "John Doe" {
		t.Fatalf("teacher author labels not preserved: %+v", listed.Notifications)
	}
	if pending.Title != "Pending array question" || pending.Kind != adminNotificationNewQuestion ||
		pending.CourseName != "Test Course" || pending.CourseYearID != 1 || pending.TermID != 1 {
		t.Fatalf("unexpected pending notification: %+v", pending)
	}
	if pending.DeepLink != fmt.Sprintf("/admin/discussion/%d", pendingID) || pending.ReadAt != nil {
		t.Fatalf("unexpected pending link/read state: %+v", pending)
	}

	thread, err := server.store.DiscussionThread(privateID)
	if err != nil || thread == nil {
		t.Fatalf("reload private thread: %v", err)
	}
	server.notifyAdminQuestion(thread)
	if again := adminNotificationsForTest(t, handler); again.UnreadCount != 2 || len(again.Notifications) != 2 {
		t.Fatalf("idempotent retry duplicated notification: %+v", again)
	}

	markPath := fmt.Sprintf("/api/admin/notifications/%d", pending.ID)
	rec = adminRequest(t, handler, http.MethodPost, markPath, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unreadCount":1`) {
		t.Fatalf("read one: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, markPath, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unreadCount":1`) {
		t.Fatalf("repeat read one: %d %s", rec.Code, rec.Body.String())
	}
	afterOne := adminNotificationsForTest(t, handler)
	if afterOne.UnreadCount != 1 || afterOne.Notifications[0].ReadAt == nil || afterOne.Notifications[1].ReadAt != nil {
		t.Fatalf("read-one state/count: %+v", afterOne)
	}

	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/notifications/999999", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing notification: got %d, want 404", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/notifications/not-an-id", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid notification id: got %d, want 400", rec.Code)
	}
	rec = adminRequest(t, handler, http.MethodPut, markPath, nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unsupported notification method: got %d, want 405", rec.Code)
	}

	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/notifications", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unreadCount":0`) {
		t.Fatalf("read all: %d %s", rec.Code, rec.Body.String())
	}
	allRead := adminNotificationsForTest(t, handler)
	if allRead.UnreadCount != 0 || len(allRead.Notifications) != 2 {
		t.Fatalf("read-all response: %+v", allRead)
	}
	for _, notification := range allRead.Notifications {
		if notification.ReadAt == nil {
			t.Fatalf("notification %d remains unread", notification.ID)
		}
	}

	reopened, err := NewStore(server.config.DBPath)
	if err != nil {
		t.Fatalf("reopen portal store: %v", err)
	}
	persisted, unread, err := reopened.ListAdminNotifications()
	if err != nil {
		reopened.Close()
		t.Fatalf("list after reopen: %v", err)
	}
	if unread != 0 || len(persisted) != 2 {
		t.Fatalf("notifications did not persist: %+v unread=%d", persisted, unread)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}

	rec = adminRequest(t, handler, http.MethodDelete, "/api/admin/courses/1/1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete course: %d %s", rec.Code, rec.Body.String())
	}
	afterDelete := adminNotificationsForTest(t, handler)
	if afterDelete.UnreadCount != 0 || afterDelete.Notifications == nil || len(afterDelete.Notifications) != 0 {
		t.Fatalf("course deletion left notifications: %+v", afterDelete)
	}
	created, err := server.store.CreateAdminQuestionNotification(thread)
	if err != nil || created {
		t.Fatalf("deleted course accepted a late notification: created=%v err=%v", created, err)
	}
	var rows int
	if err := server.store.db.QueryRow(`SELECT COUNT(*) FROM admin_notifications`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("admin notification rows remain after course deletion: %d", rows)
	}
}

func TestAdminNotificationUnreadCountExceedsHistoryLimit(t *testing.T) {
	server, handler, _, _ := newDiscussionTestServer(t)
	for i := 0; i < 205; i++ {
		if _, err := server.store.db.Exec(`INSERT INTO admin_notifications
			(thread_id, course_year_id, term_id, kind, title, author_label, created_at)
			VALUES (?, 1, 1, ?, 'Question', 'Student', ?)`,
			1000+i, adminNotificationNewQuestion, discussionNow()); err != nil {
			t.Fatal(err)
		}
	}
	listed := adminNotificationsForTest(t, handler)
	if len(listed.Notifications) != 200 || listed.UnreadCount != 205 {
		t.Fatalf("capped history must retain full unread count: len=%d unread=%d", len(listed.Notifications), listed.UnreadCount)
	}
	rec := adminRequest(t, handler, http.MethodPost, "/api/admin/notifications", nil)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if allRead := adminNotificationsForTest(t, handler); allRead.UnreadCount != 0 || len(allRead.Notifications) != 200 {
		t.Fatalf("read-all beyond returned history: %+v", allRead)
	}
}

func TestQuestionCreationRollsBackWhenAdminNotificationFails(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	if _, err := server.store.db.Exec(`DROP TABLE admin_notifications`); err != nil {
		t.Fatal(err)
	}
	rec := discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussions", map[string]any{
		"courseYearId": 1, "termId": 1, "kind": "question", "title": "Atomic notification", "body": "Question body",
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("notification failure did not roll back question: %d %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := server.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_threads`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("question committed without its admin notification")
	}
}
