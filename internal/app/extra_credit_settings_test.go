package app

import (
	"path/filepath"
	"testing"

	"github.com/davidpopovici01/grades/internal/db"
	"github.com/davidpopovici01/grades/internal/migrate"
)

func TestEnsureExtraCreditCategoryReusesPolicyAndProtectsRegularCategory(t *testing.T) {
	app, home := newPortalTestApp(t)
	defer app.Close()
	conn, err := db.Open(filepath.Join(home, "grades.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := migrate.Up(conn); err != nil {
		conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	statements := []string{
		`INSERT INTO terms(term_id, name, start_date, end_date) VALUES (1, 'Fall 2026', '2026-08-15', '2026-12-20')`,
		`INSERT INTO courses(course_id, name) VALUES (1, 'APCSA')`,
		`INSERT INTO course_years(course_year_id, course_id, name) VALUES (1, 1, 'APCSA 2026-27'), (2, 1, 'APCSA 2027-28')`,
		`INSERT INTO course_year_terms(course_year_id, term_id) VALUES (1, 1), (2, 1)`,
		`INSERT INTO categories(category_id, name) VALUES (1, 'Bonus'), (2, 'Extra Credit')`,
		`INSERT INTO category_schemes(scheme_id, name) VALUES (1, 'APCSA Fall')`,
		`UPDATE course_year_terms SET scheme_id = 1 WHERE course_year_id = 1 AND term_id = 1`,
		`INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent) VALUES (1, 1, 5)`,
		`INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent) VALUES (1, 1, 1, 'extra-credit', 0)`,
	}
	for _, statement := range statements {
		if _, err := conn.Exec(statement); err != nil {
			conn.Close()
			t.Fatalf("seed category settings: %v", err)
		}
	}
	conn.Close()

	rule, err := app.ensureExtraCreditCategory(1, 1)
	if err != nil {
		t.Fatalf("reuse custom extra-credit category: %v", err)
	}
	if rule.CategoryID != 1 || rule.CategoryName != "Bonus" || rule.WeightPercent != 5 {
		t.Fatalf("existing policy was not preserved: %+v", rule)
	}

	collisionRule, err := app.ensureExtraCreditCategory(2, 1)
	if err != nil {
		t.Fatalf("handle regular-category collision: %v", err)
	}
	if collisionRule.CategoryID == 2 || collisionRule.CategoryName != "Extra Credit (Overall)" {
		t.Fatalf("collision did not create a separate internal category: %+v", collisionRule)
	}
	var scheme string
	if err := app.db.QueryRow(`SELECT scheme_key FROM category_grading_policies WHERE course_year_id = 2 AND term_id = 1 AND category_id = 2`).Scan(&scheme); err == nil {
		t.Fatalf("regular category was reclassified as %q", scheme)
	}
}

func TestExtraCreditMigrationIncludesBonusOnlyCourse(t *testing.T) {
	app, home := newPortalTestApp(t)
	defer app.Close()
	conn, err := db.Open(filepath.Join(home, "grades.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := migrate.Up(conn); err != nil {
		conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	statements := []string{
		`INSERT INTO terms(term_id, name, start_date, end_date) VALUES (1, 'Fall 2026', '2026-08-15', '2026-12-20')`,
		`INSERT INTO courses(course_id, name) VALUES (1, 'APCSA')`,
		`INSERT INTO course_years(course_year_id, course_id, name) VALUES (1, 1, 'APCSA 2026-27')`,
		`INSERT INTO course_year_terms(course_year_id, term_id) VALUES (1, 1)`,
		`INSERT INTO students(student_pk, first_name, last_name) VALUES (1, 'Alice', 'Brown')`,
		`INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points) VALUES (1, 1, 1, 1.5)`,
	}
	for _, statement := range statements {
		if _, err := conn.Exec(statement); err != nil {
			conn.Close()
			t.Fatalf("seed bonus-only course: %v", err)
		}
	}
	conn.Close()

	if err := app.migrateExtraCreditSettings(); err != nil {
		t.Fatalf("migrate bonus-only course: %v", err)
	}
	enabled, err := app.extraCreditEnabled(1, 1)
	if err != nil || !enabled {
		t.Fatalf("bonus-only course was not enabled: enabled=%t err=%v", enabled, err)
	}
	rule, err := app.ensureExtraCreditCategory(1, 1)
	if err != nil {
		t.Fatalf("prepare bonus-only category: %v", err)
	}
	if rule.CategoryName != "Extra Credit" || rule.WeightPercent != 1 {
		t.Fatalf("unexpected default category: %+v", rule)
	}
	var bonus float64
	if err := app.db.QueryRow(`SELECT bonus_points FROM student_overall_bonuses WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`).Scan(&bonus); err != nil {
		t.Fatalf("read bonus: %v", err)
	}
	if bonus != 1.5 {
		t.Fatalf("bonus changed to %v; want 1.5", bonus)
	}
}

func TestEmptyPortalCategoriesAreNonNil(t *testing.T) {
	categories, _, _, _, _, _ := portalCategorySnapshots(nil, nil, 0)
	if categories == nil || len(categories) != 0 {
		t.Fatalf("expected non-nil empty categories, got %#v", categories)
	}
}
