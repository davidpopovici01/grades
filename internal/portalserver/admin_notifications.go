package portalserver

import (
	"net/http"
	"strconv"
)

const adminNotificationNewQuestion = "new_question"

// AdminNotification is teacher-only history for a newly committed student question.
type AdminNotification struct {
	ID             int64   `json:"id"`
	ThreadID       int64   `json:"threadId"`
	CourseYearID   int     `json:"courseYearId"`
	TermID         int     `json:"termId"`
	CourseName     string  `json:"courseName"`
	CourseYearName string  `json:"courseYearName"`
	TermName       string  `json:"termName"`
	Kind           string  `json:"kind"`
	Title          string  `json:"title"`
	AuthorLabel    string  `json:"authorName"`
	Anonymous      bool    `json:"anonymous"`
	CreatedAt      string  `json:"createdAt"`
	ReadAt         *string `json:"readAt"`
	DeepLink       string  `json:"deepLink"`
}

func (s *Store) migrateAdminNotifications() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS admin_notifications (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			thread_id INTEGER NOT NULL,
			course_year_id INTEGER NOT NULL,
			term_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			author_label TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			read_at TEXT,
			UNIQUE(thread_id, kind)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_admin_notifications_created ON admin_notifications(id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_admin_notifications_unread ON admin_notifications(read_at) WHERE read_at IS NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_admin_notifications_course ON admin_notifications(course_year_id, term_id);`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func createAdminQuestionNotification(db dbtx, thread *DiscussionThread, createdAt string) (bool, error) {
	result, err := db.Exec(`INSERT INTO admin_notifications
		(thread_id, course_year_id, term_id, kind, title, author_label, created_at)
		SELECT ?, ?, ?, ?, ?, ?, ?
		WHERE EXISTS (
			SELECT 1 FROM discussion_threads t
			JOIN published_courses c ON c.course_year_id = t.course_year_id AND c.term_id = t.term_id
			WHERE t.id = ?
		)
		ON CONFLICT(thread_id, kind) DO NOTHING`,
		thread.ID, thread.CourseYearID, thread.TermID, adminNotificationNewQuestion,
		thread.Title, thread.AuthorName, createdAt, thread.ID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

// CreateAdminQuestionNotification records a question if its thread and course still exist.
// The bool is false when this thread/event was already recorded or no longer exists.
func (s *Store) CreateAdminQuestionNotification(thread *DiscussionThread) (bool, error) {
	return createAdminQuestionNotification(s.db, thread, discussionNow())
}

// ListAdminNotifications returns the newest 200 rows and the count of all unread rows.
func (s *Store) ListAdminNotifications() ([]AdminNotification, int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var unread int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM admin_notifications WHERE read_at IS NULL`).Scan(&unread); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(`SELECT n.id, n.thread_id, n.course_year_id, n.term_id,
		c.course_name, c.course_year_name, c.term_name, n.kind, n.title, n.author_label,
		n.created_at, n.read_at, COALESCE(t.anonymous, 0)
		FROM admin_notifications n
		JOIN published_courses c ON c.course_year_id = n.course_year_id AND c.term_id = n.term_id
		LEFT JOIN discussion_threads t ON t.id = n.thread_id
		ORDER BY n.id DESC LIMIT 200`)
	if err != nil {
		return nil, 0, err
	}
	notifications := []AdminNotification{}
	for rows.Next() {
		var notification AdminNotification
		if err := rows.Scan(&notification.ID, &notification.ThreadID, &notification.CourseYearID,
			&notification.TermID, &notification.CourseName, &notification.CourseYearName,
			&notification.TermName, &notification.Kind, &notification.Title, &notification.AuthorLabel,
			&notification.CreatedAt, &notification.ReadAt, &notification.Anonymous); err != nil {
			rows.Close()
			return nil, 0, err
		}
		notification.DeepLink = adminDiscussionDeepLink(notification.ThreadID)
		notifications = append(notifications, notification)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return notifications, unread, nil
}

func (s *Store) MarkAdminNotificationRead(id int64) (bool, int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.Exec(`UPDATE admin_notifications SET read_at = COALESCE(read_at, ?) WHERE id = ?`, discussionNow(), id)
	if err != nil {
		return false, 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, 0, err
	}
	if affected == 0 {
		return false, 0, nil
	}
	var unread int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM admin_notifications WHERE read_at IS NULL`).Scan(&unread); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return true, unread, nil
}

func (s *Store) MarkAdminQuestionNotificationRead(threadID int64) error {
	_, err := s.db.Exec(`UPDATE admin_notifications SET read_at = COALESCE(read_at, ?)
		WHERE thread_id = ? AND kind = ?`, discussionNow(), threadID, adminNotificationNewQuestion)
	return err
}

func (s *Store) MarkAllAdminNotificationsRead() error {
	_, err := s.db.Exec(`UPDATE admin_notifications SET read_at = ? WHERE read_at IS NULL`, discussionNow())
	return err
}

func adminDiscussionDeepLink(threadID int64) string {
	return "/admin/discussion/" + strconv.FormatInt(threadID, 10)
}

func (s *Server) handleAdminNotifications(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		notifications, unread, err := s.store.ListAdminNotifications()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list notifications"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"notifications": notifications, "unreadCount": unread})
	case http.MethodPost:
		if err := s.store.MarkAllAdminNotificationsRead(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark notifications read"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unreadCount": 0})
	default:
		discussionMethodNotAllowed(w)
	}
}

func (s *Server) handleAdminNotificationByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		discussionMethodNotAllowed(w)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid notification id"})
		return
	}
	found, unread, err := s.store.MarkAdminNotificationRead(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark notification read"})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "notification not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unreadCount": unread})
}
