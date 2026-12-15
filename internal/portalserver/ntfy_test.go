package portalserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type capturedNTFYRequest struct {
	method  string
	path    string
	body    string
	header  http.Header
	readErr error
}

func captureNTFYRequest(r *http.Request) capturedNTFYRequest {
	body, err := io.ReadAll(r.Body)
	return capturedNTFYRequest{
		method: r.Method, path: r.URL.Path, body: string(body), header: r.Header.Clone(), readErr: err,
	}
}

func waitNTFYRequest(t *testing.T, requests <-chan capturedNTFYRequest) capturedNTFYRequest {
	t.Helper()
	select {
	case request := <-requests:
		if request.readErr != nil {
			t.Fatalf("read ntfy request: %v", request.readErr)
		}
		return request
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for local ntfy request")
		return capturedNTFYRequest{}
	}
}

func assertNoNTFYRequest(t *testing.T, requests <-chan capturedNTFYRequest) {
	t.Helper()
	select {
	case request := <-requests:
		t.Fatalf("unexpected duplicate ntfy request: %+v", request)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestNTFYQuestionDeliveryPrivacyAndIdempotency(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	requests := make(chan capturedNTFYRequest, 10)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureNTFYRequest(r)
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()
	publisher, err := newNTFYPublisher(receiver.URL+"/class-topic", "local-test-token", "https://grades.example.test/")
	if err != nil {
		t.Fatal(err)
	}
	server.ntfy = publisher

	threadID := createDiscussionForTest(t, handler, john, map[string]any{
		"title": "Sensitive student title", "body": "Sensitive student body", "private": true, "anonymous": true,
	})
	request := waitNTFYRequest(t, requests)
	if request.method != http.MethodPost || request.path != "/class-topic" {
		t.Fatalf("ntfy method/path = %s %s", request.method, request.path)
	}
	if request.body != "New question in Test Course" {
		t.Fatalf("ntfy body = %q", request.body)
	}
	if got := request.header.Get("Authorization"); got != "Bearer local-test-token" {
		t.Fatalf("ntfy authorization = %q", got)
	}
	wantClick := fmt.Sprintf("https://grades.example.test/admin/discussion/%d", threadID)
	if got := request.header.Get("Click"); got != wantClick {
		t.Fatalf("ntfy click = %q, want %q", got, wantClick)
	}
	if got := request.header.Get("Title"); got != "New question" {
		t.Fatalf("ntfy title = %q", got)
	}
	if got := request.header.Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Fatalf("ntfy content type = %q", got)
	}
	privacyCheck := request.body + request.header.Get("Click") + request.header.Get("Title")
	for _, private := range []string{"John", "john.doe", "Sensitive student title", "Sensitive student body"} {
		if strings.Contains(privacyCheck, private) {
			t.Fatalf("ntfy request leaked %q: %s", private, privacyCheck)
		}
	}

	thread, err := server.store.DiscussionThread(threadID)
	if err != nil || thread == nil {
		t.Fatalf("reload thread: %v", err)
	}
	server.notifyAdminQuestion(thread)
	assertNoNTFYRequest(t, requests)
	createDiscussionForTest(t, handler, john, map[string]any{"kind": "statement", "title": "No push"})
	createAdminDiscussionForTest(t, handler, map[string]any{"kind": "question", "title": "Teacher no push"})
	assertNoNTFYRequest(t, requests)
	if listed := adminNotificationsForTest(t, handler); listed.UnreadCount != 1 || len(listed.Notifications) != 1 {
		t.Fatalf("ntfy filtering changed in-app notifications: %+v", listed)
	}
}

func TestNTFYOptionalHeadersAndDisabledConfiguration(t *testing.T) {
	disabled, err := newNTFYPublisher("", "", "not a public URL")
	if err != nil || disabled != nil {
		t.Fatalf("disabled ntfy = %+v, %v", disabled, err)
	}
	for _, config := range []struct {
		publishURL string
		publicURL  string
	}{
		{publishURL: "://bad"},
		{publishURL: "file:///tmp/topic"},
		{publishURL: "https://ntfy.example.test/topic", publicURL: "https://grades.example.test/admin"},
		{publishURL: "https://ntfy.example.test/topic", publicURL: "https://user@grades.example.test"},
	} {
		publisher, err := newNTFYPublisher(config.publishURL, "", config.publicURL)
		if err == nil || publisher != nil {
			t.Fatalf("invalid config accepted: %+v publisher=%+v err=%v", config, publisher, err)
		}
	}

	requests := make(chan capturedNTFYRequest, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureNTFYRequest(r)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()
	publisher, err := newNTFYPublisher(receiver.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.close()
	if !publisher.enqueue(ntfyEvent{threadID: 42}) {
		t.Fatal("could not enqueue ntfy event")
	}
	request := waitNTFYRequest(t, requests)
	if request.body != "New question" || request.header.Get("Authorization") != "" || request.header.Get("Click") != "" {
		t.Fatalf("optional ntfy fields not omitted: %+v", request)
	}
}

func TestNTFYRetriesTemporaryFailuresOnly(t *testing.T) {
	var attempts atomic.Int32
	requests := make(chan capturedNTFYRequest, 3)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		requests <- captureNTFYRequest(r)
		if attempt < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()
	publisher, err := newNTFYPublisher(receiver.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.close()
	publisher.retryDelay = time.Millisecond
	if !publisher.enqueue(ntfyEvent{threadID: 7, courseName: "Test Course"}) {
		t.Fatal("could not enqueue retry event")
	}
	for i := 0; i < 3; i++ {
		waitNTFYRequest(t, requests)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("temporary failure attempts = %d, want 3", got)
	}

	var rejected atomic.Int32
	rejectReceiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rejected.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer rejectReceiver.Close()
	rejectPublisher, err := newNTFYPublisher(rejectReceiver.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer rejectPublisher.close()
	rejectPublisher.retryDelay = time.Millisecond
	if err := rejectPublisher.publish(context.Background(), ntfyEvent{threadID: 8}); err == nil {
		t.Fatal("permanent ntfy response reported success")
	}
	if got := rejected.Load(); got != 1 {
		t.Fatalf("permanent failure was retried %d times", got)
	}
}

func TestNTFYHTTPTimeout(t *testing.T) {
	var attempts atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		time.Sleep(200 * time.Millisecond)
	}))
	defer receiver.Close()
	publisher, err := newNTFYPublisher(receiver.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.close()
	publisher.client.Timeout = 25 * time.Millisecond
	publisher.retryDelay = time.Millisecond
	start := time.Now()
	if err := publisher.publish(context.Background(), ntfyEvent{threadID: 9}); err == nil {
		t.Fatal("timed-out ntfy request reported success")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("ntfy timeout/retry took too long: %v", elapsed)
	}
	if got := attempts.Load(); got != ntfyMaxAttempts {
		t.Fatalf("timeout attempts = %d, want %d", got, ntfyMaxAttempts)
	}
}

func TestNTFYTimeoutDoesNotBlockCommittedQuestion(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	started := make(chan struct{}, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		time.Sleep(200 * time.Millisecond)
	}))
	defer receiver.Close()
	publisher, err := newNTFYPublisher(receiver.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.close()
	server.ntfy = publisher

	responses := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		responses <- discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussions", map[string]any{
			"courseYearId": 1, "termId": 1, "kind": "question", "title": "Committed despite ntfy", "body": "Body",
		})
	}()
	select {
	case rec := <-responses:
		if rec.Code != http.StatusCreated {
			t.Fatalf("question failed during ntfy outage: %d %s", rec.Code, rec.Body.String())
		}
	case <-time.After(time.Second):
		t.Fatal("student question blocked on ntfy receiver")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("ntfy request did not start")
	}
	if listed := adminNotificationsForTest(t, handler); listed.UnreadCount != 1 || len(listed.Notifications) != 1 {
		t.Fatalf("in-app notification missing during ntfy outage: %+v", listed)
	}
	publisher.close()
}

func TestNTFYBoundedQueueAndCleanShutdown(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer receiver.Close()
	publisher, err := newNTFYPublisher(receiver.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !publisher.enqueue(ntfyEvent{threadID: 1}) {
		t.Fatal("could not enqueue first event")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("publisher worker did not start")
	}
	for i := 0; i < ntfyQueueSize; i++ {
		if !publisher.enqueue(ntfyEvent{threadID: int64(i + 2)}) {
			t.Fatalf("queue rejected event %d of %d", i+1, ntfyQueueSize)
		}
	}
	if publisher.enqueue(ntfyEvent{threadID: 999}) {
		t.Fatal("full ntfy queue accepted another event")
	}
	close(release)

	closed := make(chan struct{})
	go func() {
		publisher.close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("publisher close did not cancel in-flight delivery")
	}
	if publisher.enqueue(ntfyEvent{threadID: 1000}) {
		t.Fatal("closed publisher accepted an event")
	}
	publisher.close()
}
