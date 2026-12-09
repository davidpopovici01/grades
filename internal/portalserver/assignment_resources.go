package portalserver

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

func resourcesDir(base string, assignmentID int64) string {
	return filepath.Join(assignmentDir(base, assignmentID), "resources")
}

func (s *Server) listAssignmentResources(assignmentID int64) ([]MaterialFile, error) {
	files, err := listMaterialFiles(resourcesDir(s.config.SubmissionsDir, assignmentID))
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []MaterialFile{}
	}
	return files, nil
}

func (s *Server) handleAdminAssignmentResources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	a := s.adminAssignment(w, r)
	if a == nil {
		return
	}
	dir := resourcesDir(s.config.SubmissionsDir, a.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create directory"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes*10+1<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart form with file parts required"})
		return
	}

	uploaded := []string{}
	failed := []map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "failed to read multipart upload", "uploaded": uploaded, "failed": failed,
			})
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}
		name, err := sanitizeFilename(part.FileName())
		if err != nil {
			failed = append(failed, map[string]string{"name": part.FileName(), "error": err.Error()})
			continue
		}
		if err := storeUpload(dir, name, part); err != nil {
			failed = append(failed, map[string]string{"name": name, "error": err.Error()})
			continue
		}
		uploaded = append(uploaded, name)
	}
	if len(uploaded) == 0 && len(failed) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no files in request"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"uploaded": uploaded, "failed": failed})
}

func (s *Server) handleAdminAssignmentResource(w http.ResponseWriter, r *http.Request) {
	a := s.adminAssignment(w, r)
	if a == nil {
		return
	}
	name, err := sanitizeFilename(r.PathValue("name"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	path := filepath.Join(resourcesDir(s.config.SubmissionsDir, a.ID), name)

	switch r.Method {
	case http.MethodGet:
		serveAssignmentResource(w, r, path, name)
	case http.MethodDelete:
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete file"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleStudentAssignmentResource(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	claims, err := s.readToken(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	a := s.studentAssignment(w, r, claims.StudentID)
	if a == nil {
		return
	}
	name, err := sanitizeFilename(r.PathValue("name"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	path := filepath.Join(resourcesDir(s.config.SubmissionsDir, a.ID), name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	defer file.Close()
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	s.logActivity(claims.StudentID, claims.Username, activityDownload, name)
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func serveAssignmentResource(w http.ResponseWriter, r *http.Request, path, name string) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	defer file.Close()
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
