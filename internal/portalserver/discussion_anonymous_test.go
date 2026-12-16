package portalserver

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAdminQuestionNotificationIncludesAnonymousState(t *testing.T) {
	_, handler, john, jane := newDiscussionTestServer(t)
	threadID := createDiscussionForTest(t, handler, john, map[string]any{"title": "Anonymous question", "anonymous": true})
	listed := adminNotificationsForTest(t, handler)
	var found bool
	for _, notification := range listed.Notifications {
		if notification.ThreadID == threadID {
			found = true
			if !notification.Anonymous || notification.AuthorLabel != "John Doe" {
				t.Fatalf("teacher notification lost real author or anonymous state: %+v", notification)
			}
		}
	}
	if !found {
		t.Fatal("anonymous question notification missing")
	}

	rec := discussionStudentRequest(t, handler, jane, http.MethodGet, fmt.Sprintf("/api/discussions/%d", threadID), nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "John Doe") {
		t.Fatalf("anonymous student response exposed author: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodGet, fmt.Sprintf("/api/admin/discussions/%d", threadID), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "John Doe") || !strings.Contains(rec.Body.String(), `"anonymous":true`) {
		t.Fatalf("teacher response missing real author or anonymous state: %d %s", rec.Code, rec.Body.String())
	}
}
