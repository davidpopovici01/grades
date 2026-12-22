package portalserver

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestDiscussionRestrictionPenaltyMigration(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE discussion_restrictions (
		course_year_id INTEGER NOT NULL,
		term_id INTEGER NOT NULL,
		student_pk INTEGER NOT NULL,
		reason TEXT NOT NULL,
		expires_at TEXT,
		teacher_name TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY(course_year_id, term_id, student_pk)
	)`); err != nil {
		t.Fatal(err)
	}
	store := &Store{db: db}
	if err := store.migrateDiscussionRestrictionPenalty(); err != nil {
		t.Fatal(err)
	}
	if err := store.migrateDiscussionRestrictionPenalty(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO discussion_restrictions
		(course_year_id, term_id, student_pk, reason, expires_at, created_at, updated_at, karma_penalty)
		VALUES (1, 1, 1, 'Legacy', '2030-01-01T00:00:00Z', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', 0)`); err != nil {
		t.Fatal(err)
	}
}

func TestDiscussionRestrictionPenaltyLifecycle(t *testing.T) {
	server, handler, _, _ := newDiscussionTestServer(t)
	store := server.store
	karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	insert := func(expiresAt string, penalty int) {
		t.Helper()
		if _, err := store.db.Exec(`INSERT INTO discussion_restrictions
			(course_year_id, term_id, student_pk, reason, expires_at, created_at, updated_at, karma_penalty)
			VALUES (1, 1, 1, 'Disruption', ?, ?, ?, ?)`, expiresAt, time.Now().UTC().Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339), penalty); err != nil {
			t.Fatal(err)
		}
	}
	update := func(penalty int) {
		t.Helper()
		if _, err := store.db.Exec(`UPDATE discussion_restrictions SET karma_penalty = ? WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`, penalty); err != nil {
			t.Fatal(err)
		}
	}
	insert("2030-01-01T00:00:00Z", 25)
	john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Net != -20 || john.Karma != 0 || john.LostByRule["restrictionPenalty"] != 25 || john.Counts.RestrictionPenalties != 1 {
		t.Fatalf("active restriction penalty inaccurate: %+v", john)
	}
	update(10)
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Net != -5 || john.LostByRule["restrictionPenalty"] != 10 || john.Counts.RestrictionPenalties != 1 {
		t.Fatalf("edited restriction stacked or lost points incorrectly: %+v", john)
	}
	if _, err := store.db.Exec(`UPDATE discussion_restrictions SET expires_at = '2000-01-01T00:00:00Z' WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`); err != nil {
		t.Fatal(err)
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Net != -5 || john.LostByRule["restrictionPenalty"] != 10 || john.Counts.RestrictionPenalties != 1 {
		t.Fatalf("expired posting restriction removed its karma deduction: %+v", john)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_restrictions WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`); err != nil {
		t.Fatal(err)
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Net != 5 || john.Counts.RestrictionPenalties != 0 {
		t.Fatalf("removed restriction still deducts karma: %+v", john)
	}

	rec := adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/restrictions?courseYearId=1&termId=1", map[string]any{
		"studentId": 1, "reason": "Disruption", "expiresAt": "2030-01-01T00:00:00Z", "karmaPenalty": -1,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("negative penalty accepted: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, handler, http.MethodPost, "/api/admin/discussions/restrictions?courseYearId=1&termId=1", map[string]any{
		"studentId": 1, "reason": "Disruption", "expiresAt": "2030-01-01T00:00:00Z", "karmaPenalty": 15,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("save nonzero penalty: %d %s", rec.Code, rec.Body.String())
	}
	john = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Net != -10 || john.LostByRule["restrictionPenalty"] != 15 {
		t.Fatalf("API restriction penalty not applied: %+v", john)
	}
	tx, err := store.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := deleteDiscussionCourse(tx, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var restrictions int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM discussion_restrictions`).Scan(&restrictions); err != nil {
		t.Fatal(err)
	}
	if restrictions != 0 {
		t.Fatalf("course deletion left restrictions: %d", restrictions)
	}
}
