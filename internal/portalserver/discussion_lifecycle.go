package portalserver

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func discussionAttachmentNamesForCourse(db dbtx, courseYearID, termID int) ([]string, error) {
	rows, err := db.Query(`SELECT stored_name FROM discussion_attachments WHERE thread_id IN
		(SELECT id FROM discussion_threads WHERE course_year_id = ? AND term_id = ?)`, courseYearID, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// deleteDiscussionCourse explicitly removes every dependent row because the
// portal does not enable SQLite foreign-key cascades globally.
func deleteDiscussionCourse(tx *sql.Tx, courseYearID, termID int) error {
	courseThreads := `SELECT id FROM discussion_threads WHERE course_year_id = ? AND term_id = ?`
	statements := []string{
		`DELETE FROM admin_notifications WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_notifications WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_reactions WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_bookmarks WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_follows WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_reads WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_aliases WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_revisions WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_attachments WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_poll_votes WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_poll_options WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_polls WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_entries WHERE thread_id IN (` + courseThreads + `)`,
		`DELETE FROM discussion_threads WHERE course_year_id = ? AND term_id = ?`,
		`DELETE FROM discussion_categories WHERE course_year_id = ? AND term_id = ?`,
		`DELETE FROM discussion_restrictions WHERE course_year_id = ? AND term_id = ?`,
		`DELETE FROM discussion_karma_settings WHERE course_year_id = ? AND term_id = ?`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement, courseYearID, termID); err != nil {
			return fmt.Errorf("delete course discussions: %w", err)
		}
	}
	return nil
}

func removeDiscussionFiles(db dbtx, root string, names []string) error {
	if root == "" {
		return nil
	}
	cleanupErrors := []error{}
	for _, name := range names {
		if filepath.Base(name) != name || name == "" {
			continue
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove discussion image %s: %w", name, err))
			continue
		}
		if _, err := db.Exec(`DELETE FROM discussion_pending_unlinks WHERE stored_name = ?`, name); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("clear pending image cleanup %s: %w", name, err))
		}
	}
	return errors.Join(cleanupErrors...)
}
