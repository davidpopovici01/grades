package migrate_test

import (
	"path/filepath"
	"testing"

	"github.com/davidpopovici01/grades/internal/db"
	"github.com/davidpopovici01/grades/internal/migrate"
)

func TestOverallBonusesMigration(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "grades.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := migrate.Up(conn); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	var table string
	if err := conn.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'student_overall_bonuses'`).Scan(&table); err != nil {
		t.Fatalf("overall bonuses table: %v", err)
	}
	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = '018_overall_bonuses'`).Scan(&count); err != nil {
		t.Fatalf("migration version: %v", err)
	}
	if count != 1 {
		t.Fatalf("migration version count = %d; want 1", count)
	}
	if err := conn.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'extra_credit_settings'`).Scan(&table); err != nil {
		t.Fatalf("extra-credit settings table: %v", err)
	}
	if err := conn.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = '019_extra_credit_settings'`).Scan(&count); err != nil {
		t.Fatalf("settings migration version: %v", err)
	}
	if count != 1 {
		t.Fatalf("settings migration version count = %d; want 1", count)
	}
}
