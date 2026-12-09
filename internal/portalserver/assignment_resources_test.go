package portalserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type assignmentResourceUpload struct {
	name    string
	content []byte
}

func uploadAssignmentResources(t *testing.T, handler http.Handler, assignmentID int64, files []assignmentResourceUpload, token string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, file := range files {
		part, err := writer.CreateFormFile("file", file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/api/admin/submissions/assignments/%d/resources", assignmentID), &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func assignmentResourcesFromDetail(t *testing.T, rec *httptest.ResponseRecorder) []MaterialFile {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("assignment detail: %d %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Resources []MaterialFile `json:"resources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response.Resources
}

func TestAssignmentResourcesLifecycle(t *testing.T) {
	server, handler, cookies := newSubmissionsTestServer(t)
	assignmentID := createTestAssignment(t, handler, nil)

	binary := []byte{0, 1, 2, 0, 255, 254, 10}
	rec := uploadAssignmentResources(t, handler, assignmentID, []assignmentResourceUpload{
		{name: "spec.pdf", content: binary},
		{name: "rubric.txt", content: []byte("Clear rubric\n")},
	}, "test-teacher-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload resources: %d %s", rec.Code, rec.Body.String())
	}
	var uploadResponse struct {
		Uploaded []string            `json:"uploaded"`
		Failed   []map[string]string `json:"failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &uploadResponse); err != nil {
		t.Fatal(err)
	}
	if len(uploadResponse.Uploaded) != 2 || len(uploadResponse.Failed) != 0 {
		t.Fatalf("unexpected upload response: %+v", uploadResponse)
	}

	adminDetail := adminRequest(t, handler, http.MethodGet,
		fmt.Sprintf("/api/admin/submissions/assignments/%d", assignmentID), nil)
	resources := assignmentResourcesFromDetail(t, adminDetail)
	if len(resources) != 2 || resources[0].Name != "rubric.txt" || resources[1].Name != "spec.pdf" {
		t.Fatalf("unexpected admin resources: %+v", resources)
	}
	if resources[1].Size != int64(len(binary)) || resources[1].Modified == "" {
		t.Fatalf("unexpected resource metadata: %+v", resources[1])
	}

	studentDetail := studentGet(t, handler, cookies, fmt.Sprintf("/api/submissions/%d", assignmentID))
	studentResources := assignmentResourcesFromDetail(t, studentDetail)
	if len(studentResources) != 2 {
		t.Fatalf("unexpected student resources: %+v", studentResources)
	}

	resourcePath := fmt.Sprintf("/api/admin/submissions/assignments/%d/resources/spec.pdf", assignmentID)
	rec = adminRequest(t, handler, http.MethodGet, resourcePath, nil)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), binary) {
		t.Fatalf("admin download: %d %v", rec.Code, rec.Body.Bytes())
	}
	if disposition := rec.Header().Get("Content-Disposition"); !strings.Contains(disposition, "attachment") || !strings.Contains(disposition, "spec.pdf") {
		t.Fatalf("admin Content-Disposition: %q", disposition)
	}

	studentPath := fmt.Sprintf("/api/submissions/%d/resources/spec.pdf", assignmentID)
	rec = studentGet(t, handler, cookies, studentPath)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), binary) {
		t.Fatalf("student download: %d %v", rec.Code, rec.Body.Bytes())
	}
	if disposition := rec.Header().Get("Content-Disposition"); !strings.Contains(disposition, "attachment") || !strings.Contains(disposition, "spec.pdf") {
		t.Fatalf("student Content-Disposition: %q", disposition)
	}

	replacement := []byte("replacement specification")
	rec = uploadAssignmentResources(t, handler, assignmentID, []assignmentResourceUpload{
		{name: "spec.pdf", content: replacement},
	}, "test-teacher-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("replace resource: %d %s", rec.Code, rec.Body.String())
	}
	rec = studentGet(t, handler, cookies, studentPath)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), replacement) {
		t.Fatalf("replaced download: %d %q", rec.Code, rec.Body.String())
	}

	rec = adminRequest(t, handler, http.MethodDelete,
		fmt.Sprintf("/api/admin/submissions/assignments/%d/resources/rubric.txt", assignmentID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete resource: %d %s", rec.Code, rec.Body.String())
	}
	rec = studentGet(t, handler, cookies, fmt.Sprintf("/api/submissions/%d/resources/rubric.txt", assignmentID))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted student download: got %d, want 404", rec.Code)
	}
	resources = assignmentResourcesFromDetail(t, studentGet(t, handler, cookies, fmt.Sprintf("/api/submissions/%d", assignmentID)))
	if len(resources) != 1 || resources[0].Name != "spec.pdf" {
		t.Fatalf("resources after delete: %+v", resources)
	}

	indexContent := []byte("<html><body>Assignment index</body></html>")
	rec = uploadAssignmentResources(t, handler, assignmentID, []assignmentResourceUpload{
		{name: "index.html", content: indexContent},
	}, "test-teacher-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload index.html: %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{
		fmt.Sprintf("/api/admin/submissions/assignments/%d/resources/index.html", assignmentID),
		fmt.Sprintf("/api/submissions/%d/resources/index.html", assignmentID),
	} {
		var download *httptest.ResponseRecorder
		if strings.HasPrefix(path, "/api/admin/") {
			download = adminRequest(t, handler, http.MethodGet, path, nil)
		} else {
			download = studentGet(t, handler, cookies, path)
		}
		if download.Code != http.StatusOK || !bytes.Equal(download.Body.Bytes(), indexContent) {
			t.Fatalf("index.html download %s: %d %q", path, download.Code, download.Body.String())
		}
	}

	rec = adminRequest(t, handler, http.MethodDelete,
		fmt.Sprintf("/api/admin/submissions/assignments/%d", assignmentID), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete assignment: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(resourcesDir(server.config.SubmissionsDir, assignmentID)); !os.IsNotExist(err) {
		t.Fatalf("resource directory remains after assignment deletion: %v", err)
	}
}

func TestAssignmentResourcesAuthorizationAndPaths(t *testing.T) {
	server, handler, cookies := newSubmissionsTestServer(t)
	assignmentID := createTestAssignment(t, handler, nil)
	files := []assignmentResourceUpload{{name: "spec.pdf", content: []byte("specification")}}

	if rec := uploadAssignmentResources(t, handler, assignmentID, files, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload without token: got %d, want 401", rec.Code)
	}
	if rec := uploadAssignmentResources(t, handler, 999999, files, "test-teacher-token"); rec.Code != http.StatusNotFound {
		t.Fatalf("upload to unknown assignment: got %d, want 404", rec.Code)
	}
	if rec := uploadAssignmentResources(t, handler, assignmentID, files, "test-teacher-token"); rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}

	adminPath := fmt.Sprintf("/api/admin/submissions/assignments/%d/resources/spec.pdf", assignmentID)
	req := httptest.NewRequest(http.MethodGet, adminPath, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("admin download without token: got %d, want 401", rec.Code)
	}

	studentPath := fmt.Sprintf("/api/submissions/%d/resources/spec.pdf", assignmentID)
	if rec := studentGet(t, handler, nil, studentPath); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous download: got %d, want 401", rec.Code)
	}
	outsider := studentCookies(t, server, 999, "outsider")
	if rec := studentGet(t, handler, outsider, studentPath); rec.Code != http.StatusForbidden {
		t.Fatalf("non-enrolled download: got %d, want 403", rec.Code)
	}
	if rec := studentGet(t, handler, cookies, fmt.Sprintf("/api/submissions/%d/resources/missing.pdf", assignmentID)); rec.Code != http.StatusNotFound {
		t.Fatalf("missing download: got %d, want 404", rec.Code)
	}
	if rec := studentGet(t, handler, cookies, fmt.Sprintf("/api/submissions/%d/resources/..%%5C..%%5Cportal.db", assignmentID)); rec.Code != http.StatusNotFound {
		t.Fatalf("traversal download: got %d, want 404", rec.Code)
	}
}

func TestAssignmentResourcesMultipartError(t *testing.T) {
	_, handler, _ := newSubmissionsTestServer(t)
	assignmentID := createTestAssignment(t, handler, nil)
	body := strings.NewReader("--boundary\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"spec.pdf\"\r\n" +
		"Content-Type: application/octet-stream\r\n\r\n" +
		"specification\r\n--boundary\r\nbroken")
	req := httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/api/admin/submissions/assignments/%d/resources", assignmentID), body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=boundary")
	req.Header.Set("Authorization", "Bearer test-teacher-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "failed to read multipart upload") {
		t.Fatalf("malformed multipart upload: %d %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Uploaded []string `json:"uploaded"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Uploaded) != 1 || response.Uploaded[0] != "spec.pdf" {
		t.Fatalf("stored files missing from error response: %+v", response)
	}
}
