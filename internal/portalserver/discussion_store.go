package portalserver

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

const (
	discussionQuestion     = "question"
	discussionStatement    = "statement"
	discussionAnnouncement = "announcement"
	discussionPoll         = "poll"
	discussionAnswer       = "answer"
	discussionComment      = "comment"
	discussionStaffNote    = "staff_note"
)

// DiscussionCategory controls organization and optional pre-publication review.
type DiscussionCategory struct {
	ID               int64  `json:"id"`
	CourseYearID     int    `json:"courseYearId"`
	TermID           int    `json:"termId"`
	Name             string `json:"name"`
	Template         string `json:"template"`
	SortOrder        int    `json:"sortOrder"`
	ApprovalRequired bool   `json:"approvalRequired"`
	Active           bool   `json:"active"`
}

// DiscussionThread retains the real author internally. Student DTOs are built
// separately and never serialize this structure directly.
type DiscussionThread struct {
	ID                 int64
	CourseYearID       int
	TermID             int
	CategoryID         *int64
	Kind               string
	Title              string
	Body               string
	StudentPK          int
	AuthorName         string
	Teacher            bool
	Anonymous          bool
	Private            bool
	Pending            bool
	Hidden             bool
	Pinned             bool
	Locked             bool
	AcceptedEntryID    *int64
	DuplicateOf        *int64
	ScheduledAt        *string
	ModerationFeedback string
	DeletedAt          *string
	CreatedAt          string
	EditedAt           *string
	LastActivityAt     string
}

// DiscussionEntry is an answer, comment, or teacher-only note.
type DiscussionEntry struct {
	ID         int64
	ThreadID   int64
	ParentID   *int64
	AnswerID   *int64
	Kind       string
	StudentPK  int
	AuthorName string
	Teacher    bool
	Anonymous  bool
	Body       string
	Endorsed   bool
	DeletedAt  *string
	CreatedAt  string
	EditedAt   *string
}

// DiscussionAttachment describes a metadata-stripped image. StoredName is never
// exposed through a student response.
type DiscussionAttachment struct {
	ID           int64
	ThreadID     int64
	EntryID      *int64
	StoredName   string
	OriginalName string
	MIME         string
	ByteSize     int64
	AltText      string
	SortOrder    int
	CreatedAt    string
}

// DiscussionPoll contains settings; options and votes are loaded separately.
type DiscussionPoll struct {
	ThreadID          int64
	MultipleChoice    bool    `json:"multipleChoice"`
	OpensAt           *string `json:"opensAt"`
	ClosesAt          *string `json:"closesAt"`
	ResultsVisibility string  `json:"resultsVisibility"`
	AllowRevote       bool    `json:"allowRevote"`
}

// DiscussionPollOption is one ballot choice.
type DiscussionPollOption struct {
	ID        int64  `json:"id"`
	ThreadID  int64  `json:"-"`
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

// DiscussionFilter controls the cursor-paginated thread feed.
type DiscussionFilter struct {
	CourseYearID   int
	TermID         int
	StudentPK      int
	Teacher        bool
	Query          string
	CategoryID     int64
	Kind           string
	DeletedOnly    bool
	Aging          bool
	Unread         bool
	Updated        bool
	Unanswered     bool
	Unresolved     bool
	Endorsed       bool
	Following      bool
	Bookmarked     bool
	Mine           bool
	Staff          bool
	Private        bool
	Pending        bool
	Hidden         bool
	IncludeDeleted bool
	From           string
	To             string
	Order          string
	Limit          int
	Cursor         string
}

func (s *Store) migrateDiscussions() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS discussion_categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			course_year_id INTEGER NOT NULL,
			term_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			template TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			approval_required INTEGER NOT NULL DEFAULT 0,
			active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_categories_course ON discussion_categories(course_year_id, term_id, sort_order, id);`,
		`CREATE TABLE IF NOT EXISTS discussion_threads (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			course_year_id INTEGER NOT NULL,
			term_id INTEGER NOT NULL,
			category_id INTEGER,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			body TEXT NOT NULL,
			student_pk INTEGER NOT NULL DEFAULT 0,
			author_name TEXT NOT NULL DEFAULT '',
			teacher INTEGER NOT NULL DEFAULT 0,
			anonymous INTEGER NOT NULL DEFAULT 0,
			private INTEGER NOT NULL DEFAULT 0,
			pending INTEGER NOT NULL DEFAULT 0,
			hidden INTEGER NOT NULL DEFAULT 0,
			pinned INTEGER NOT NULL DEFAULT 0,
			locked INTEGER NOT NULL DEFAULT 0,
			accepted_entry_id INTEGER,
			duplicate_of INTEGER,
			scheduled_at TEXT,
			moderation_feedback TEXT NOT NULL DEFAULT '',
			deleted_at TEXT,
			created_at TEXT NOT NULL,
			edited_at TEXT,
			last_activity_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_threads_course ON discussion_threads(course_year_id, term_id, pinned DESC, last_activity_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_threads_author ON discussion_threads(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			thread_id INTEGER NOT NULL,
			parent_id INTEGER,
			answer_id INTEGER,
			kind TEXT NOT NULL,
			student_pk INTEGER NOT NULL DEFAULT 0,
			author_name TEXT NOT NULL DEFAULT '',
			teacher INTEGER NOT NULL DEFAULT 0,
			anonymous INTEGER NOT NULL DEFAULT 0,
			body TEXT NOT NULL,
			endorsed INTEGER NOT NULL DEFAULT 0,
			deleted_at TEXT,
			created_at TEXT NOT NULL,
			edited_at TEXT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_entries_thread ON discussion_entries(thread_id, kind, created_at, id);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_entries_author ON discussion_entries(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_aliases (
			thread_id INTEGER NOT NULL,
			student_pk INTEGER NOT NULL,
			alias TEXT NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(thread_id, student_pk),
			UNIQUE(thread_id, alias),
			UNIQUE(student_pk, alias)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_aliases_student ON discussion_aliases(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_attachments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			thread_id INTEGER NOT NULL,
			entry_id INTEGER,
			stored_name TEXT NOT NULL UNIQUE,
			original_name TEXT NOT NULL,
			mime TEXT NOT NULL,
			byte_size INTEGER NOT NULL,
			alt_text TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_attachments_thread ON discussion_attachments(thread_id, entry_id, sort_order, id);`,
		`CREATE TABLE IF NOT EXISTS discussion_pending_unlinks (
			stored_name TEXT PRIMARY KEY,
			course_year_id INTEGER NOT NULL,
			term_id INTEGER NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_pending_unlinks_course ON discussion_pending_unlinks(course_year_id, term_id);`,
		`CREATE TABLE IF NOT EXISTS discussion_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			thread_id INTEGER NOT NULL,
			entry_id INTEGER,
			student_pk INTEGER,
			actor_name TEXT NOT NULL DEFAULT '',
			teacher INTEGER NOT NULL DEFAULT 0,
			before_json TEXT NOT NULL,
			after_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_revisions_target ON discussion_revisions(thread_id, entry_id, id);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_revisions_student ON discussion_revisions(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_reads (
			thread_id INTEGER NOT NULL,
			student_pk INTEGER NOT NULL,
			first_read_at TEXT NOT NULL,
			last_read_at TEXT NOT NULL,
			PRIMARY KEY(thread_id, student_pk)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_reads_student ON discussion_reads(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_follows (
			thread_id INTEGER NOT NULL,
			student_pk INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(thread_id, student_pk)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_follows_student ON discussion_follows(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_bookmarks (
			thread_id INTEGER NOT NULL,
			student_pk INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(thread_id, student_pk)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_bookmarks_student ON discussion_bookmarks(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_reactions (
			thread_id INTEGER NOT NULL,
			entry_id INTEGER NOT NULL DEFAULT 0,
			kind TEXT NOT NULL,
			student_pk INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(thread_id, entry_id, kind, student_pk)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_reactions_student ON discussion_reactions(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_notifications (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			recipient_student_pk INTEGER NOT NULL,
			thread_id INTEGER NOT NULL,
			entry_id INTEGER NOT NULL DEFAULT 0,
			kind TEXT NOT NULL,
			read_at TEXT,
			created_at TEXT NOT NULL,
			UNIQUE(recipient_student_pk, thread_id, entry_id, kind)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_notifications_recipient ON discussion_notifications(recipient_student_pk, read_at, id DESC);`,
		`CREATE TABLE IF NOT EXISTS discussion_restrictions (
			course_year_id INTEGER NOT NULL,
			term_id INTEGER NOT NULL,
			student_pk INTEGER NOT NULL,
			reason TEXT NOT NULL,
			expires_at TEXT,
			teacher_name TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(course_year_id, term_id, student_pk)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_restrictions_student ON discussion_restrictions(student_pk);`,
		`CREATE TABLE IF NOT EXISTS discussion_polls (
			thread_id INTEGER PRIMARY KEY,
			multiple_choice INTEGER NOT NULL DEFAULT 0,
			opens_at TEXT,
			closes_at TEXT,
			results_visibility TEXT NOT NULL DEFAULT 'after_vote',
			allow_revote INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS discussion_poll_options (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			thread_id INTEGER NOT NULL,
			label TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_poll_options_thread ON discussion_poll_options(thread_id, sort_order, id);`,
		`CREATE TABLE IF NOT EXISTS discussion_poll_votes (
			thread_id INTEGER NOT NULL,
			option_id INTEGER NOT NULL,
			student_pk INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(thread_id, option_id, student_pk)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_discussion_poll_votes_student ON discussion_poll_votes(student_pk);`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("migrate discussions: %w", err)
		}
	}
	if err := s.addColumnIfMissing("discussion_entries", "answer_id", "INTEGER"); err != nil {
		return fmt.Errorf("migrate discussion entry answers: %w", err)
	}
	if _, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_discussion_entries_answer ON discussion_entries(answer_id, created_at, id)`); err != nil {
		return fmt.Errorf("migrate discussion entry answer index: %w", err)
	}
	if _, err := s.db.Exec(`DELETE FROM discussion_reactions WHERE kind = 'helpful' AND EXISTS (
		SELECT 1 FROM discussion_entries e WHERE e.id = discussion_reactions.entry_id
		AND e.thread_id = discussion_reactions.thread_id AND e.student_pk = discussion_reactions.student_pk
	)`); err != nil {
		return fmt.Errorf("remove legacy self-helpful reactions: %w", err)
	}
	return nil
}

func discussionNow() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func discussionBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

const discussionThreadColumns = `id, course_year_id, term_id, category_id, kind, title, body,
	student_pk, author_name, teacher, anonymous, private, pending, hidden, pinned, locked,
	accepted_entry_id, duplicate_of, scheduled_at, moderation_feedback, deleted_at,
	created_at, edited_at, last_activity_at`

func scanDiscussionThread(row interface{ Scan(...any) error }) (*DiscussionThread, error) {
	var t DiscussionThread
	var teacher, anonymous, private, pending, hidden, pinned, locked int
	err := row.Scan(&t.ID, &t.CourseYearID, &t.TermID, &t.CategoryID, &t.Kind, &t.Title, &t.Body,
		&t.StudentPK, &t.AuthorName, &teacher, &anonymous, &private, &pending, &hidden, &pinned, &locked,
		&t.AcceptedEntryID, &t.DuplicateOf, &t.ScheduledAt, &t.ModerationFeedback, &t.DeletedAt,
		&t.CreatedAt, &t.EditedAt, &t.LastActivityAt)
	if err != nil {
		return nil, err
	}
	t.Teacher, t.Anonymous, t.Private = teacher != 0, anonymous != 0, private != 0
	t.Pending, t.Hidden, t.Pinned, t.Locked = pending != 0, hidden != 0, pinned != 0, locked != 0
	return &t, nil
}

func (s *Store) DiscussionThread(id int64) (*DiscussionThread, error) {
	t, err := scanDiscussionThread(s.db.QueryRow(`SELECT `+discussionThreadColumns+` FROM discussion_threads WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

func discussionThreadForUpdate(db dbtx, id int64) (*DiscussionThread, error) {
	t, err := scanDiscussionThread(db.QueryRow(`SELECT `+discussionThreadColumns+` FROM discussion_threads WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

const discussionEntryColumns = `id, thread_id, parent_id, answer_id, kind, student_pk, author_name, teacher,
	anonymous, body, endorsed, deleted_at, created_at, edited_at`

func scanDiscussionEntry(row interface{ Scan(...any) error }) (*DiscussionEntry, error) {
	var e DiscussionEntry
	var teacher, anonymous, endorsed int
	err := row.Scan(&e.ID, &e.ThreadID, &e.ParentID, &e.AnswerID, &e.Kind, &e.StudentPK, &e.AuthorName, &teacher,
		&anonymous, &e.Body, &endorsed, &e.DeletedAt, &e.CreatedAt, &e.EditedAt)
	if err != nil {
		return nil, err
	}
	e.Teacher, e.Anonymous, e.Endorsed = teacher != 0, anonymous != 0, endorsed != 0
	return &e, nil
}

func (s *Store) DiscussionEntry(id int64) (*DiscussionEntry, error) {
	e, err := scanDiscussionEntry(s.db.QueryRow(`SELECT `+discussionEntryColumns+` FROM discussion_entries WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return e, err
}

func (s *Store) DiscussionEntries(threadID int64, teacher bool) ([]DiscussionEntry, error) {
	query := `SELECT ` + discussionEntryColumns + ` FROM discussion_entries WHERE thread_id = ?`
	if !teacher {
		query += ` AND deleted_at IS NULL AND kind != 'staff_note'`
	}
	query += ` ORDER BY CASE kind WHEN 'answer' THEN 0 WHEN 'comment' THEN 1 ELSE 2 END, created_at, id`
	rows, err := s.db.Query(query, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []DiscussionEntry{}
	for rows.Next() {
		e, err := scanDiscussionEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *e)
	}
	return entries, rows.Err()
}

func (s *Store) DiscussionCategories(courseYearID, termID int, includeInactive bool) ([]DiscussionCategory, error) {
	query := `SELECT id, course_year_id, term_id, name, template, sort_order, approval_required, active
		FROM discussion_categories WHERE course_year_id = ? AND term_id = ?`
	if !includeInactive {
		query += ` AND active = 1`
	}
	query += ` ORDER BY sort_order, id`
	rows, err := s.db.Query(query, courseYearID, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categories := []DiscussionCategory{}
	for rows.Next() {
		var c DiscussionCategory
		var approval, active int
		if err := rows.Scan(&c.ID, &c.CourseYearID, &c.TermID, &c.Name, &c.Template, &c.SortOrder, &approval, &active); err != nil {
			return nil, err
		}
		c.ApprovalRequired, c.Active = approval != 0, active != 0
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (s *Store) DiscussionCategory(id int64) (*DiscussionCategory, error) {
	var c DiscussionCategory
	var approval, active int
	err := s.db.QueryRow(`SELECT id, course_year_id, term_id, name, template, sort_order, approval_required, active
		FROM discussion_categories WHERE id = ?`, id).Scan(&c.ID, &c.CourseYearID, &c.TermID, &c.Name, &c.Template, &c.SortOrder, &approval, &active)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.ApprovalRequired, c.Active = approval != 0, active != 0
	return &c, nil
}

func (s *Store) SaveDiscussionCategory(category *DiscussionCategory) error {
	now := discussionNow()
	if category.ID == 0 {
		result, err := s.db.Exec(`INSERT INTO discussion_categories
			(course_year_id, term_id, name, template, sort_order, approval_required, active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, category.CourseYearID, category.TermID, category.Name,
			category.Template, category.SortOrder, discussionBoolInt(category.ApprovalRequired), discussionBoolInt(category.Active), now, now)
		if err != nil {
			return err
		}
		category.ID, err = result.LastInsertId()
		return err
	}
	_, err := s.db.Exec(`UPDATE discussion_categories SET name = ?, template = ?, sort_order = ?,
		approval_required = ?, active = ?, updated_at = ? WHERE id = ?`, category.Name, category.Template,
		category.SortOrder, discussionBoolInt(category.ApprovalRequired), discussionBoolInt(category.Active), now, category.ID)
	return err
}

func (s *Store) DeleteDiscussionCategory(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM discussion_threads WHERE category_id = ?`, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("category is in use")
	}
	result, err := tx.Exec(`DELETE FROM discussion_categories WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// CreateDiscussionThread inserts content, poll settings, and the author's
// automatic follow atomically.
func (s *Store) CreateDiscussionThread(thread *DiscussionThread, poll *DiscussionPoll, options []DiscussionPollOption) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if thread.CategoryID != nil {
		var active, approvalRequired int
		err := tx.QueryRow(`SELECT active, approval_required FROM discussion_categories
			WHERE id = ? AND course_year_id = ? AND term_id = ?`, *thread.CategoryID, thread.CourseYearID, thread.TermID).
			Scan(&active, &approvalRequired)
		if err == sql.ErrNoRows || (!thread.Teacher && active == 0) {
			return fmt.Errorf("invalid category")
		}
		if err != nil {
			return err
		}
		thread.Pending = !thread.Teacher && approvalRequired != 0
	}
	now := discussionNow()
	thread.CreatedAt, thread.LastActivityAt = now, now
	result, err := tx.Exec(`INSERT INTO discussion_threads
		(course_year_id, term_id, category_id, kind, title, body, student_pk, author_name, teacher,
		anonymous, private, pending, hidden, pinned, locked, scheduled_at, moderation_feedback, created_at, last_activity_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		thread.CourseYearID, thread.TermID, thread.CategoryID, thread.Kind, thread.Title, thread.Body,
		thread.StudentPK, thread.AuthorName, discussionBoolInt(thread.Teacher), discussionBoolInt(thread.Anonymous),
		discussionBoolInt(thread.Private), discussionBoolInt(thread.Pending), discussionBoolInt(thread.Hidden), discussionBoolInt(thread.Pinned),
		discussionBoolInt(thread.Locked), thread.ScheduledAt, thread.ModerationFeedback, now, now)
	if err != nil {
		return err
	}
	thread.ID, err = result.LastInsertId()
	if err != nil {
		return err
	}
	if !thread.Teacher && thread.Kind == discussionQuestion {
		created, err := createAdminQuestionNotification(tx, thread, now)
		if err != nil {
			return err
		}
		if !created {
			return fmt.Errorf("published course is no longer available")
		}
	}
	if thread.StudentPK != 0 {
		if _, err := tx.Exec(`INSERT INTO discussion_follows(thread_id, student_pk, created_at) VALUES (?, ?, ?)`, thread.ID, thread.StudentPK, now); err != nil {
			return err
		}
	}
	if thread.Kind == discussionPoll {
		if poll == nil || len(options) < 2 {
			return fmt.Errorf("poll requires at least two options")
		}
		poll.ThreadID = thread.ID
		if _, err := tx.Exec(`INSERT INTO discussion_polls(thread_id, multiple_choice, opens_at, closes_at, results_visibility, allow_revote)
			VALUES (?, ?, ?, ?, ?, ?)`, thread.ID, discussionBoolInt(poll.MultipleChoice), poll.OpensAt, poll.ClosesAt,
			poll.ResultsVisibility, discussionBoolInt(poll.AllowRevote)); err != nil {
			return err
		}
		for i := range options {
			options[i].ThreadID = thread.ID
			if _, err := tx.Exec(`INSERT INTO discussion_poll_options(thread_id, label, sort_order) VALUES (?, ?, ?)`,
				thread.ID, options[i].Label, i); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func validateDiscussionEntryTarget(db dbtx, entry *DiscussionEntry) error {
	if entry.AnswerID != nil {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM discussion_entries WHERE id = ? AND thread_id = ? AND kind = 'answer' AND deleted_at IS NULL`, entry.AnswerID, entry.ThreadID).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("invalid answer")
		}
	}
	if entry.ParentID != nil {
		parent, err := scanDiscussionEntry(db.QueryRow(`SELECT `+discussionEntryColumns+` FROM discussion_entries WHERE id = ? AND thread_id = ? AND kind = 'comment' AND deleted_at IS NULL`, entry.ParentID, entry.ThreadID))
		if err != nil {
			return fmt.Errorf("invalid parent comment: %w", err)
		}
		if parent == nil {
			return fmt.Errorf("invalid parent comment")
		}
		sameAnswer := entry.AnswerID == nil && parent.AnswerID == nil
		if entry.AnswerID != nil && parent.AnswerID != nil {
			sameAnswer = *entry.AnswerID == *parent.AnswerID
		}
		if !sameAnswer {
			return fmt.Errorf("parent comment belongs to a different answer")
		}
	}
	return nil
}

func (s *Store) CreateDiscussionEntry(entry *DiscussionEntry) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateDiscussionEntryTarget(tx, entry); err != nil {
		return err
	}
	now := discussionNow()
	entry.CreatedAt = now
	result, err := tx.Exec(`INSERT INTO discussion_entries
		(thread_id, parent_id, answer_id, kind, student_pk, author_name, teacher, anonymous, body, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, entry.ThreadID, entry.ParentID, entry.AnswerID, entry.Kind, entry.StudentPK,
		entry.AuthorName, discussionBoolInt(entry.Teacher), discussionBoolInt(entry.Anonymous), entry.Body, now)
	if err != nil {
		return err
	}
	entry.ID, err = result.LastInsertId()
	if err != nil {
		return err
	}
	if entry.StudentPK != 0 {
		if _, err := tx.Exec(`INSERT INTO discussion_follows(thread_id, student_pk, created_at) VALUES (?, ?, ?)
			ON CONFLICT(thread_id, student_pk) DO NOTHING`, entry.ThreadID, entry.StudentPK, now); err != nil {
			return err
		}
	}
	if entry.Kind != discussionStaffNote {
		if _, err := tx.Exec(`UPDATE discussion_threads SET last_activity_at = ? WHERE id = ?`, now, entry.ThreadID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type discussionCursor struct {
	Pinned    int    `json:"p"`
	Time      string `json:"t"`
	CreatedAt string `json:"c"`
	ID        int64  `json:"i"`
}

func encodeDiscussionCursor(thread *DiscussionThread) string {
	value := discussionCursor{Time: thread.LastActivityAt, CreatedAt: thread.CreatedAt, ID: thread.ID}
	if thread.Pinned {
		value.Pinned = 1
	}
	data, _ := json.Marshal(value)
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeDiscussionCursor(raw string) (*discussionCursor, error) {
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	var cursor discussionCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return nil, err
	}
	return &cursor, nil
}

// ListDiscussionThreads applies visibility in SQL so hidden/private content
// cannot leak through search, counts, filters, or pagination.
func (s *Store) ListDiscussionThreads(filter DiscussionFilter) ([]DiscussionThread, string, error) {
	conditions := []string{"t.course_year_id = ?", "t.term_id = ?"}
	args := []any{filter.CourseYearID, filter.TermID}
	now := discussionNow()
	if !filter.Teacher {
		conditions = append(conditions, "t.deleted_at IS NULL", "t.hidden = 0",
			"(t.student_pk = ? OR (t.pending = 0 AND (t.scheduled_at IS NULL OR t.scheduled_at <= ?)))",
			"(t.private = 0 OR t.student_pk = ?)")
		args = append(args, filter.StudentPK, now, filter.StudentPK)
	} else {
		if !filter.IncludeDeleted {
			conditions = append(conditions, "t.deleted_at IS NULL")
		}
		if filter.DeletedOnly {
			conditions = append(conditions, "t.deleted_at IS NOT NULL")
		}
		if filter.Pending {
			conditions = append(conditions, "t.pending = 1")
		}
		if filter.Hidden {
			conditions = append(conditions, "t.hidden = 1")
		}
	}
	if filter.Kind != "" {
		conditions = append(conditions, "t.kind = ?")
		args = append(args, filter.Kind)
	}
	if filter.Aging {
		conditions = append(conditions, "t.kind = 'question' AND t.accepted_entry_id IS NULL AND julianday(t.created_at) <= julianday(?)")
		args = append(args, time.Now().UTC().Add(-72*time.Hour).Format(time.RFC3339Nano))
	}
	if filter.Query != "" {
		like := "%" + filter.Query + "%"
		entryVisibility := "e.deleted_at IS NULL"
		if !filter.Teacher {
			entryVisibility += " AND e.kind != 'staff_note'"
		}
		conditions = append(conditions, `(t.title LIKE ? OR t.body LIKE ? OR EXISTS
			(SELECT 1 FROM discussion_entries e WHERE e.thread_id = t.id AND `+entryVisibility+` AND e.body LIKE ?))`)
		args = append(args, like, like, like)
	}
	if filter.CategoryID != 0 {
		conditions = append(conditions, "t.category_id = ?")
		args = append(args, filter.CategoryID)
	}
	if filter.Unread {
		if filter.Teacher {
			conditions = append(conditions, `EXISTS (SELECT 1 FROM admin_notifications n
				WHERE n.thread_id = t.id AND n.kind = ? AND n.read_at IS NULL)`)
			args = append(args, adminNotificationNewQuestion)
		} else {
			conditions = append(conditions, `NOT EXISTS (SELECT 1 FROM discussion_reads r
				WHERE r.thread_id = t.id AND r.student_pk = ? AND r.last_read_at >= t.last_activity_at)`)
			args = append(args, filter.StudentPK)
		}
	}
	boolFilters := []struct {
		enabled bool
		sql     string
	}{
		{filter.Updated, `t.last_activity_at > t.created_at`},
		{filter.Unanswered, `t.kind = 'question' AND NOT EXISTS (SELECT 1 FROM discussion_entries a WHERE a.thread_id = t.id AND a.kind = 'answer' AND a.deleted_at IS NULL)`},
		{filter.Unresolved, `t.kind = 'question' AND t.accepted_entry_id IS NULL`},
		{filter.Endorsed, `EXISTS (SELECT 1 FROM discussion_entries a WHERE a.thread_id = t.id AND a.endorsed = 1 AND a.deleted_at IS NULL)`},
		{filter.Following, `EXISTS (SELECT 1 FROM discussion_follows f WHERE f.thread_id = t.id AND f.student_pk = ?)`},
		{filter.Bookmarked, `EXISTS (SELECT 1 FROM discussion_bookmarks b WHERE b.thread_id = t.id AND b.student_pk = ?)`},
		{filter.Mine, `t.student_pk = ?`},
		{filter.Staff, `t.teacher = 1`},
		{filter.Private, `t.private = 1`},
	}
	for _, item := range boolFilters {
		if !item.enabled {
			continue
		}
		conditions = append(conditions, item.sql)
		if strings.Contains(item.sql, "?") {
			args = append(args, filter.StudentPK)
		}
	}
	if filter.From != "" {
		conditions = append(conditions, "t.created_at >= ?")
		args = append(args, filter.From)
	}
	if filter.To != "" {
		conditions = append(conditions, "t.created_at <= ?")
		args = append(args, filter.To)
	}
	orderColumn := "t.last_activity_at"
	if filter.Order == "created" {
		orderColumn = "t.created_at"
	}
	if filter.Cursor != "" {
		cursor, err := decodeDiscussionCursor(filter.Cursor)
		if err != nil {
			return nil, "", fmt.Errorf("invalid cursor")
		}
		if filter.Order == "created" {
			createdAt := cursor.CreatedAt
			if createdAt == "" {
				createdAt = cursor.Time
			}
			conditions = append(conditions, `(t.pinned < ? OR (t.pinned = ? AND (t.created_at < ? OR (t.created_at = ? AND t.id < ?))))`)
			args = append(args, cursor.Pinned, cursor.Pinned, createdAt, createdAt, cursor.ID)
		} else {
			conditions = append(conditions, `(t.pinned < ? OR (t.pinned = ? AND (t.last_activity_at < ? OR (t.last_activity_at = ? AND t.id < ?))))`)
			args = append(args, cursor.Pinned, cursor.Pinned, cursor.Time, cursor.Time, cursor.ID)
		}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	args = append(args, limit+1)
	rows, err := s.db.Query(`SELECT `+discussionThreadColumns+` FROM discussion_threads t
		WHERE `+strings.Join(conditions, " AND ")+` ORDER BY t.pinned DESC, `+orderColumn+` DESC, t.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	threads := []DiscussionThread{}
	for rows.Next() {
		thread, err := scanDiscussionThread(rows)
		if err != nil {
			return nil, "", err
		}
		threads = append(threads, *thread)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(threads) > limit {
		threads = threads[:limit]
		next = encodeDiscussionCursor(&threads[len(threads)-1])
	}
	return threads, next, nil
}

func (s *Store) DiscussionAttachments(threadID int64, entryID *int64) ([]DiscussionAttachment, error) {
	query := `SELECT id, thread_id, entry_id, stored_name, original_name, mime, byte_size, alt_text, sort_order, created_at
		FROM discussion_attachments WHERE thread_id = ?`
	args := []any{threadID}
	if entryID == nil {
		query += ` AND entry_id IS NULL`
	} else {
		query += ` AND entry_id = ?`
		args = append(args, *entryID)
	}
	query += ` ORDER BY sort_order, id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	attachments := []DiscussionAttachment{}
	for rows.Next() {
		var a DiscussionAttachment
		if err := rows.Scan(&a.ID, &a.ThreadID, &a.EntryID, &a.StoredName, &a.OriginalName, &a.MIME,
			&a.ByteSize, &a.AltText, &a.SortOrder, &a.CreatedAt); err != nil {
			return nil, err
		}
		attachments = append(attachments, a)
	}
	return attachments, rows.Err()
}

func (s *Store) DiscussionAttachment(id int64) (*DiscussionAttachment, error) {
	var a DiscussionAttachment
	err := s.db.QueryRow(`SELECT id, thread_id, entry_id, stored_name, original_name, mime, byte_size, alt_text, sort_order, created_at
		FROM discussion_attachments WHERE id = ?`, id).Scan(&a.ID, &a.ThreadID, &a.EntryID, &a.StoredName,
		&a.OriginalName, &a.MIME, &a.ByteSize, &a.AltText, &a.SortOrder, &a.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) DiscussionPoll(threadID int64) (*DiscussionPoll, []DiscussionPollOption, error) {
	var p DiscussionPoll
	var multiple, revote int
	err := s.db.QueryRow(`SELECT thread_id, multiple_choice, opens_at, closes_at, results_visibility, allow_revote
		FROM discussion_polls WHERE thread_id = ?`, threadID).Scan(&p.ThreadID, &multiple, &p.OpensAt, &p.ClosesAt,
		&p.ResultsVisibility, &revote)
	if err == sql.ErrNoRows {
		return nil, []DiscussionPollOption{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	p.MultipleChoice, p.AllowRevote = multiple != 0, revote != 0
	rows, err := s.db.Query(`SELECT id, thread_id, label, sort_order FROM discussion_poll_options WHERE thread_id = ? ORDER BY sort_order, id`, threadID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	options := []DiscussionPollOption{}
	for rows.Next() {
		var option DiscussionPollOption
		if err := rows.Scan(&option.ID, &option.ThreadID, &option.Label, &option.SortOrder); err != nil {
			return nil, nil, err
		}
		options = append(options, option)
	}
	return &p, options, rows.Err()
}

func (s *Store) discussionAlias(threadID int64, studentPK int) (string, error) {
	var alias string
	err := s.db.QueryRow(`SELECT alias FROM discussion_aliases WHERE thread_id = ? AND student_pk = ?`, threadID, studentPK).Scan(&alias)
	if err == nil || err != sql.ErrNoRows {
		return alias, err
	}
	used := map[string]bool{}
	rows, err := s.db.Query(`SELECT alias FROM discussion_aliases WHERE student_pk = ?`, studentPK)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var existing string
		if err := rows.Scan(&existing); err != nil {
			rows.Close()
			return "", err
		}
		used[existing] = true
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	adjectives := []string{"Amber", "Blue", "Cedar", "Coral", "Golden", "Indigo", "Jade", "Lunar", "Quiet", "Silver", "Swift", "Verdant"}
	animals := []string{"Badger", "Falcon", "Fox", "Heron", "Koala", "Lynx", "Otter", "Owl", "Panda", "Robin", "Tiger", "Wren"}
	for attempt := 0; attempt < 1000; attempt++ {
		adjective, err := rand.Int(rand.Reader, big.NewInt(int64(len(adjectives))))
		if err != nil {
			return "", err
		}
		animal, err := rand.Int(rand.Reader, big.NewInt(int64(len(animals))))
		if err != nil {
			return "", err
		}
		alias = adjectives[adjective.Int64()] + " " + animals[animal.Int64()]
		if attempt >= 20 {
			alias += " " + strconv.Itoa(attempt+1)
		}
		if used[alias] {
			continue
		}
		_, err = s.db.Exec(`INSERT INTO discussion_aliases(thread_id, student_pk, alias, created_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(thread_id, student_pk) DO NOTHING`, threadID, studentPK, alias, discussionNow())
		if err == nil {
			if err := s.db.QueryRow(`SELECT alias FROM discussion_aliases WHERE thread_id = ? AND student_pk = ?`, threadID, studentPK).Scan(&alias); err != nil {
				return "", err
			}
			return alias, nil
		}
		if !strings.Contains(strings.ToLower(err.Error()), "unique") {
			return "", err
		}
	}
	return "", fmt.Errorf("could not allocate discussion alias")
}

func (s *Store) discussionCounts(threadID int64, studentPK int) (map[string]any, error) {
	out := map[string]any{}
	for name, query := range map[string]string{
		"answerCount":        `SELECT COUNT(*) FROM discussion_entries WHERE thread_id = ? AND kind = 'answer' AND deleted_at IS NULL`,
		"studentAnswerCount": `SELECT COUNT(*) FROM discussion_entries WHERE thread_id = ? AND kind = 'answer' AND teacher = 0 AND deleted_at IS NULL`,
		"teacherAnswerCount": `SELECT COUNT(*) FROM discussion_entries WHERE thread_id = ? AND kind = 'answer' AND teacher = 1 AND deleted_at IS NULL`,
		"commentCount":       `SELECT COUNT(*) FROM discussion_entries WHERE thread_id = ? AND kind = 'comment' AND deleted_at IS NULL`,
		"helpfulCount":       `SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND kind = 'helpful'`,
		"meTooCount":         `SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND kind = 'me_too'`,
		"upvoteCount":        `SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = 0 AND kind = 'upvote'`,
		"downvoteCount":      `SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = 0 AND kind = 'downvote'`,
	} {
		var count int
		if err := s.db.QueryRow(query, threadID).Scan(&count); err != nil {
			return nil, err
		}
		out[name] = count
	}
	var endorsed int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM discussion_entries WHERE thread_id = ? AND endorsed = 1 AND deleted_at IS NULL`, threadID).Scan(&endorsed); err != nil {
		return nil, err
	}
	out["endorsed"] = endorsed > 0
	for name, table := range map[string]string{"following": "discussion_follows", "bookmarked": "discussion_bookmarks"} {
		var count int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE thread_id = ? AND student_pk = ?`, threadID, studentPK).Scan(&count); err != nil {
			return nil, err
		}
		out[name] = count > 0
	}
	var read int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM discussion_reads WHERE thread_id = ? AND student_pk = ? AND last_read_at >=
		(SELECT last_activity_at FROM discussion_threads WHERE id = ?)`, threadID, studentPK, threadID).Scan(&read); err != nil {
		return nil, err
	}
	out["unread"] = read == 0
	for name, kind := range map[string]string{"meToo": "me_too", "upvote": "upvote", "downvote": "downvote"} {
		var reacted int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM discussion_reactions WHERE thread_id = ? AND entry_id = 0 AND student_pk = ? AND kind = ?`, threadID, studentPK, kind).Scan(&reacted); err != nil {
			return nil, err
		}
		out[name] = reacted > 0
	}
	emojiReactions := map[string]any{}
	rows, err := s.db.Query(`SELECT kind, COUNT(*), SUM(CASE WHEN student_pk = ? THEN 1 ELSE 0 END)
		FROM discussion_reactions WHERE thread_id = ? AND entry_id = 0 AND kind LIKE 'emoji:%'
		GROUP BY kind ORDER BY kind`, studentPK, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var count, active int
		if err := rows.Scan(&kind, &count, &active); err != nil {
			return nil, err
		}
		emoji := strings.TrimPrefix(kind, "emoji:")
		emojiReactions[emoji] = map[string]any{"count": count, "active": active > 0}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out["emojiReactions"] = emojiReactions
	return out, nil
}

// notifyDiscussionFollowers uses a stable uniqueness key, making scheduled and
// reply notification generation idempotent.
func notifyDiscussionFollowers(tx *sql.Tx, threadID, entryID int64, kind string, excludeStudent int) error {
	_, err := tx.Exec(`INSERT INTO discussion_notifications(recipient_student_pk, thread_id, entry_id, kind, created_at)
		SELECT f.student_pk, ?, ?, ?, ? FROM discussion_follows f WHERE f.thread_id = ? AND f.student_pk != ?
		ON CONFLICT(recipient_student_pk, thread_id, entry_id, kind) DO NOTHING`,
		threadID, entryID, kind, discussionNow(), threadID, excludeStudent)
	return err
}

func (s *Store) notifyThread(threadID, entryID int64, kind string, recipients ...int) error {
	if len(recipients) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	seen := map[int]bool{}
	for _, recipient := range recipients {
		if recipient == 0 || seen[recipient] {
			continue
		}
		seen[recipient] = true
		if _, err := tx.Exec(`INSERT INTO discussion_notifications(recipient_student_pk, thread_id, entry_id, kind, created_at)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT(recipient_student_pk, thread_id, entry_id, kind) DO NOTHING`,
			recipient, threadID, entryID, kind, discussionNow()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
