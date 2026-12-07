package migrate

import (
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed sql/001_init.sql
var initSQL string

//go:embed sql/002_assignment_weight.sql
var assignmentWeightSQL string

//go:embed sql/003_category_aliases.sql
var categoryAliasesSQL string

//go:embed sql/004_grading_models.sql
var gradingModelsSQL string

//go:embed sql/005_pass_rates.sql
var passRatesSQL string

//go:embed sql/006_assignment_exports.sql
var assignmentExportsSQL string

//go:embed sql/007_student_portal.sql
var studentPortalSQL string

//go:embed sql/008_submissions.sql
var submissionsSQL string

//go:embed sql/009_submission_kind.sql
var submissionKindSQL string

//go:embed sql/010_overview_cutoff.sql
var overviewCutoffSQL string

//go:embed sql/012_category_overview_visibility.sql
var categoryOverviewVisibilitySQL string

//go:embed sql/013_assignment_export_rows.sql
var assignmentExportRowsSQL string

//go:embed sql/014_capitalize_student_names.sql
var capitalizeStudentNamesSQL string

//go:embed sql/015_drop_lowest.sql
var dropLowestSQL string

//go:embed sql/016_rubrics.sql
var rubricsSQL string

//go:embed sql/017_category_exports.sql
var categoryExportsSQL string

//go:embed sql/018_overall_bonuses.sql
var overallBonusesSQL string

//go:embed sql/019_extra_credit_settings.sql
var extraCreditSettingsSQL string

type migration struct {
	version string
	sql     string
}

var migrations = []migration{
	{version: "001_init", sql: initSQL},
	{version: "002_assignment_weight", sql: assignmentWeightSQL},
	{version: "003_category_aliases", sql: categoryAliasesSQL},
	{version: "004_grading_models", sql: gradingModelsSQL},
	{version: "005_pass_rates", sql: passRatesSQL},
	{version: "006_assignment_exports", sql: assignmentExportsSQL},
	{version: "007_student_portal", sql: studentPortalSQL},
	{version: "008_submissions", sql: submissionsSQL},
	{version: "009_submission_kind", sql: submissionKindSQL},
	{version: "010_overview_cutoff", sql: overviewCutoffSQL},
	{version: "012_category_overview_visibility", sql: categoryOverviewVisibilitySQL},
	{version: "013_assignment_export_rows", sql: assignmentExportRowsSQL},
	{version: "014_capitalize_student_names", sql: capitalizeStudentNamesSQL},
	{version: "015_drop_lowest", sql: dropLowestSQL},
	{version: "016_rubrics", sql: rubricsSQL},
	{version: "017_category_exports", sql: categoryExportsSQL},
	{version: "018_overall_bonuses", sql: overallBonusesSQL},
	{version: "019_extra_credit_settings", sql: extraCreditSettingsSQL},
}

func Up(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	rows, err := db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("load schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]struct{}, len(migrations))
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[version] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read schema_migrations: %w", err)
	}

	for _, m := range migrations {
		if _, ok := applied[m.version]; ok {
			continue
		}
		if err := apply(db, m); err != nil {
			return err
		}
	}
	return nil
}

func Down(db *sql.DB) error {
	statements := []string{
		`DROP TABLE IF EXISTS rubric_scores;`,
		`DROP TABLE IF EXISTS assignment_rubrics;`,
		`DROP TABLE IF EXISTS grade_audit;`,
		`DROP TABLE IF EXISTS grades;`,
		`DROP TABLE IF EXISTS assignment_curves;`,
		`DROP TABLE IF EXISTS assignment_exports;`,
		`DROP TABLE IF EXISTS category_exports;`,
		`DROP TABLE IF EXISTS submission_files;`,
		`DROP TABLE IF EXISTS submission_attempts;`,
		`DROP TABLE IF EXISTS submission_policies;`,
		`DROP TABLE IF EXISTS student_accounts;`,
		`DROP TABLE IF EXISTS legacy_extra_credit_backfills;`,
		`DROP TABLE IF EXISTS extra_credit_settings;`,
		`DROP TABLE IF EXISTS student_overall_bonuses;`,
		`DROP TABLE IF EXISTS assignments;`,
		`DROP TABLE IF EXISTS category_grading_policies;`,
		`DROP TABLE IF EXISTS category_aliases;`,
		`DROP TABLE IF EXISTS section_enrollments;`,
		`DROP TABLE IF EXISTS sections;`,
		`DROP TABLE IF EXISTS course_year_terms;`,
		`DROP TABLE IF EXISTS course_years;`,
		`DROP TABLE IF EXISTS courses;`,
		`DROP TABLE IF EXISTS category_scheme_weights;`,
		`DROP TABLE IF EXISTS category_schemes;`,
		`DROP TABLE IF EXISTS categories;`,
		`DROP TABLE IF EXISTS terms;`,
		`DROP TABLE IF EXISTS students;`,
		`DROP TABLE IF EXISTS schema_migrations;`,
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("drop schema: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit down migration: %w", err)
	}
	return nil
}

func apply(db *sql.DB, m migration) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx for %s: %w", m.version, err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(m.sql); err != nil {
		return fmt.Errorf("apply %s: %w", m.version, err)
	}
	appliedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`, m.version, appliedAt); err != nil {
		return fmt.Errorf("record %s: %w", m.version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", m.version, err)
	}
	return nil
}
