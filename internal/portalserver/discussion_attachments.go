package portalserver

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	maxDiscussionImageDimension = 8192
	maxDiscussionImagePixels    = 16000000
)

var discussionImageDecodeSlots = make(chan struct{}, 2)

func discussionAttachmentsJSON(actor *discussionActor, attachments []DiscussionAttachment) []map[string]any {
	out := []map[string]any{}
	for _, attachment := range attachments {
		mapped := map[string]any{
			"id": attachment.ID, "mime": attachment.MIME, "byteSize": attachment.ByteSize,
			"altText": attachment.AltText, "sortOrder": attachment.SortOrder,
			"url": discussionAttachmentURL(actor, attachment.ID),
		}
		if actor.Teacher {
			mapped["originalName"] = attachment.OriginalName
			mapped["createdAt"] = attachment.CreatedAt
		}
		out = append(out, mapped)
	}
	return out
}

func discussionAttachmentURL(actor *discussionActor, id int64) string {
	if actor.Teacher {
		return "/api/admin/discussion-attachments/" + strconv.FormatInt(id, 10)
	}
	return "/api/discussion-attachments/" + strconv.FormatInt(id, 10)
}

func randomDiscussionImageName(extension string) (string, error) {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(data[:]) + extension, nil
}

func safeDiscussionOriginalName(name string) (string, error) {
	name, err := sanitizeFilename(name)
	if err != nil {
		return "", err
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return '_'
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 240 {
		name = string(runes[:240])
	}
	return name, nil
}

// reencodeDiscussionImage validates the actual decoded content and writes a
// fresh image, dropping EXIF and other source metadata. Animated GIFs are
// intentionally flattened to their first frame.
func reencodeDiscussionImage(sourcePath, destinationDir string, maxBytes int64) (storedName, mime string, size int64, err error) {
	discussionImageDecodeSlots <- struct{}{}
	defer func() { <-discussionImageDecodeSlots }()
	source, err := os.Open(sourcePath)
	if err != nil {
		return "", "", 0, err
	}
	config, format, err := image.DecodeConfig(source)
	if err != nil {
		source.Close()
		return "", "", 0, fmt.Errorf("image must be a valid JPEG, PNG, or GIF")
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxDiscussionImageDimension ||
		config.Height > maxDiscussionImageDimension || int64(config.Width)*int64(config.Height) > maxDiscussionImagePixels {
		source.Close()
		return "", "", 0, fmt.Errorf("image dimensions exceed limits")
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		source.Close()
		return "", "", 0, err
	}
	decoded, decodedFormat, err := image.Decode(source)
	closeErr := source.Close()
	if err != nil || closeErr != nil || decodedFormat != format {
		return "", "", 0, fmt.Errorf("image could not be decoded")
	}
	if format != "jpeg" && format != "png" && format != "gif" {
		return "", "", 0, fmt.Errorf("image must be JPEG, PNG, or GIF")
	}
	encoded, err := os.CreateTemp(destinationDir, ".encoded-*")
	if err != nil {
		return "", "", 0, err
	}
	encodedPath := encoded.Name()
	defer func() {
		_ = os.Remove(encodedPath)
	}()
	extension := ".png"
	mime = "image/png"
	switch format {
	case "jpeg":
		extension, mime = ".jpg", "image/jpeg"
		err = jpeg.Encode(encoded, decoded, &jpeg.Options{Quality: 90})
	case "png":
		err = png.Encode(encoded, decoded)
	case "gif":
		extension, mime = ".gif", "image/gif"
		err = gif.Encode(encoded, decoded, nil)
	}
	if err == nil {
		err = encoded.Sync()
	}
	if closeErr := encoded.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", "", 0, fmt.Errorf("failed to re-encode image")
	}
	info, err := os.Stat(encodedPath)
	if err != nil {
		return "", "", 0, err
	}
	if info.Size() == 0 || info.Size() > maxBytes {
		return "", "", 0, fmt.Errorf("re-encoded image exceeds size limit")
	}
	storedName, err = randomDiscussionImageName(extension)
	if err != nil {
		return "", "", 0, err
	}
	if err := os.Rename(encodedPath, filepath.Join(destinationDir, storedName)); err != nil {
		return "", "", 0, err
	}
	return storedName, mime, info.Size(), nil
}

func (s *Server) discussionAttachmentTarget(w http.ResponseWriter, actor *discussionActor, threadID, entryID int64) (*DiscussionThread, *DiscussionEntry) {
	thread := s.visibleDiscussionThread(w, actor, threadID)
	if thread == nil {
		return nil, nil
	}
	var entry *DiscussionEntry
	if entryID != 0 {
		var err error
		entry, err = s.store.DiscussionEntry(entryID)
		if err != nil || entry == nil || entry.ThreadID != thread.ID || entry.DeletedAt != nil || entry.Kind == discussionStaffNote && !actor.Teacher {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "entry not found"})
			return nil, nil
		}
	}
	if !actor.Teacher {
		owns := !thread.Teacher && thread.StudentPK == actor.StudentPK
		if entry != nil {
			owns = !entry.Teacher && entry.StudentPK == actor.StudentPK
		}
		if !owns || thread.Locked {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the contribution author can add images"})
			return nil, nil
		}
		restricted, err := s.store.discussionRestricted(thread.CourseYearID, thread.TermID, actor.StudentPK)
		if err != nil || restricted {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "posting is restricted"})
			return nil, nil
		}
	}
	return thread, entry
}

func (s *Server) handleDiscussionAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, true)
	if actor == nil {
		return
	}
	maxBytes := s.config.DiscussionMaxImageBytes
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(2<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart form with an image is required"})
		return
	}
	if err := os.MkdirAll(s.config.DiscussionDir, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to prepare image storage"})
		return
	}
	var threadID, entryID int64
	var altText, originalName, tempPath string
	defer func() {
		if tempPath != "" {
			_ = os.Remove(tempPath)
		}
	}()
	files := 0
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "upload is too large or malformed"})
			return
		}
		switch part.FormName() {
		case "threadId", "entryId", "altText":
			value, _ := io.ReadAll(io.LimitReader(part, 4096))
			switch part.FormName() {
			case "threadId":
				threadID, _ = strconv.ParseInt(strings.TrimSpace(string(value)), 10, 64)
			case "entryId":
				entryID, _ = strconv.ParseInt(strings.TrimSpace(string(value)), 10, 64)
			case "altText":
				altText = strings.TrimSpace(string(value))
			}
		case "file":
			if part.FileName() == "" {
				continue
			}
			files++
			if files > 1 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "upload one image per request"})
				return
			}
			originalName, err = safeDiscussionOriginalName(part.FileName())
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			temp, err := os.CreateTemp(s.config.DiscussionDir, ".upload-*")
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to store upload"})
				return
			}
			tempPath = temp.Name()
			written, copyErr := io.Copy(temp, io.LimitReader(part, maxBytes+1))
			closeErr := temp.Close()
			if copyErr != nil || closeErr != nil || written == 0 || written > maxBytes {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "image is empty or exceeds the size limit"})
				return
			}
		}
	}
	if tempPath == "" || threadID == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "threadId and image file are required"})
		return
	}
	if altText == "" || len(altText) > 500 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "alt text is required and must be at most 500 characters"})
		return
	}
	thread, entry := s.discussionAttachmentTarget(w, actor, threadID, entryID)
	if thread == nil {
		return
	}
	var entryFilter *int64
	if entry != nil {
		entryFilter = &entry.ID
	}
	existing, err := s.store.DiscussionAttachments(thread.ID, entryFilter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check image count"})
		return
	}
	if len(existing) >= s.config.DiscussionMaxImages {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "contribution image count limit reached"})
		return
	}
	var total int64
	for _, attachment := range existing {
		total += attachment.ByteSize
	}
	storedName, mime, size, err := reencodeDiscussionImage(tempPath, s.config.DiscussionDir, maxBytes)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	storedPath := filepath.Join(s.config.DiscussionDir, storedName)
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(storedPath)
		}
	}()
	if total+size > maxBytes*int64(s.config.DiscussionMaxImages) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "contribution image total size limit reached"})
		return
	}
	var nullableEntry any
	if entry != nil {
		nullableEntry = entry.ID
	}
	tx, err := s.store.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save image"})
		return
	}
	defer func() { _ = tx.Rollback() }()
	var threadExists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM discussion_threads WHERE id = ?`, thread.ID).Scan(&threadExists); err != nil || threadExists != 1 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "discussion was deleted before the image was saved"})
		return
	}
	result, err := tx.Exec(`INSERT INTO discussion_attachments
		(thread_id, entry_id, stored_name, original_name, mime, byte_size, alt_text, sort_order, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, thread.ID, nullableEntry, storedName, originalName, mime, size, altText, len(existing), discussionNow())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save image"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save image"})
		return
	}
	keep = true
	id, _ := result.LastInsertId()
	attachment := DiscussionAttachment{ID: id, ThreadID: thread.ID, EntryID: entryFilter, StoredName: storedName,
		OriginalName: originalName, MIME: mime, ByteSize: size, AltText: altText, SortOrder: len(existing), CreatedAt: discussionNow()}
	mapped := discussionAttachmentsJSON(actor, []DiscussionAttachment{attachment})[0]
	s.logActivity(actor.StudentPK, actor.Username, activityDiscussionUpload, thread.Title)
	writeJSON(w, http.StatusCreated, map[string]any{"attachment": mapped})
}

func (s *Server) handleDiscussionAttachmentByID(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil {
		return
	}
	id, err := discussionPathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid attachment id"})
		return
	}
	attachment, err := s.store.DiscussionAttachment(id)
	if err != nil || attachment == nil || filepath.Base(attachment.StoredName) != attachment.StoredName {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	thread := s.visibleDiscussionThread(w, actor, attachment.ThreadID)
	if thread == nil {
		return
	}
	if attachment.EntryID != nil {
		entry, err := s.store.DiscussionEntry(*attachment.EntryID)
		if err != nil || entry == nil || entry.ThreadID != thread.ID || !actor.Teacher && (entry.DeletedAt != nil || entry.Kind == discussionStaffNote) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
			return
		}
	}
	switch r.Method {
	case http.MethodGet:
		path := filepath.Join(s.config.DiscussionDir, attachment.StoredName)
		file, err := os.Open(path)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment file not found"})
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment file not found"})
			return
		}
		filename := "image" + filepath.Ext(attachment.StoredName)
		if actor.Teacher {
			filename = attachment.OriginalName
		}
		w.Header().Set("Content-Type", attachment.MIME)
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, attachment.StoredName, info.ModTime(), file)
	case http.MethodDelete:
		var entry *DiscussionEntry
		if attachment.EntryID != nil {
			entry, _ = s.store.DiscussionEntry(*attachment.EntryID)
		}
		if !actor.Teacher {
			owns := !thread.Teacher && thread.StudentPK == actor.StudentPK
			if entry != nil {
				owns = !entry.Teacher && entry.StudentPK == actor.StudentPK
			}
			if !owns || thread.Locked {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the contribution author can remove images"})
				return
			}
		}
		if _, err := s.store.db.Exec(`DELETE FROM discussion_attachments WHERE id = ?`, attachment.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete image"})
			return
		}
		if err := os.Remove(filepath.Join(s.config.DiscussionDir, attachment.StoredName)); err != nil && !os.IsNotExist(err) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "image record deleted but file cleanup failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		discussionMethodNotAllowed(w)
	}
}
