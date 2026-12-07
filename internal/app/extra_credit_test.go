package app

import (
	"bytes"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidpopovici01/grades/internal/db"
	"github.com/davidpopovici01/grades/internal/migrate"
)

func TestOverallBonusAddsDirectlyToRegularTotal(t *testing.T) {
	rules := []CategoryRule{
		{CategoryID: 1, CategoryName: "Exam", WeightPercent: 100, HasWeight: true, SchemeKey: "average"},
		{CategoryID: 2, CategoryName: "Extra Credit", WeightPercent: 1, HasWeight: true, SchemeKey: "extra-credit"},
	}
	scores := map[int]categoryScoreValue{
		1: {Percent: 89, Included: true},
		2: {Percent: 1000, Included: true},
	}
	withBonus := calculateOverallGrade(rules, scores, 1)
	if withBonus.RegularTotal != 89 || withBonus.Total != 90 || withBonus.RegularWeight != 100 || !withBonus.HasGrade {
		t.Fatalf("unexpected grade with bonus: %+v", withBonus)
	}
	withoutBonus := calculateOverallGrade(rules, scores, 0)
	if withoutBonus.Total != 89 {
		t.Fatalf("zero bonus changed regular total: %+v", withoutBonus)
	}
}

func TestOverallBonusUsesActiveRegularWeights(t *testing.T) {
	rules := []CategoryRule{
		{CategoryID: 1, WeightPercent: 50, HasWeight: true, SchemeKey: "average"},
		{CategoryID: 2, WeightPercent: 50, HasWeight: true, SchemeKey: "average"},
	}
	scores := map[int]categoryScoreValue{
		1: {Percent: 80, Included: true},
		2: {Percent: 100, Included: true},
	}
	grade := calculateOverallGrade(rules, scores, 2)
	if grade.RegularTotal != 90 || grade.Total != 92 || grade.RegularWeight != 100 {
		t.Fatalf("unexpected weighted grade: %+v", grade)
	}
}

func TestOverallBonusWithoutRegularGrades(t *testing.T) {
	rules := []CategoryRule{{CategoryID: 1, WeightPercent: 100, HasWeight: true, SchemeKey: "average"}}
	withoutBonus := calculateOverallGrade(rules, nil, 0)
	if withoutBonus.HasGrade {
		t.Fatal("no regular grade and zero bonus should not have a total")
	}
	withBonus := calculateOverallGrade(rules, nil, 2)
	if !withBonus.HasGrade || withBonus.Total != 2 || withBonus.RegularWeight != 0 {
		t.Fatalf("unexpected bonus-only grade: %+v", withBonus)
	}
}

func TestPowerSchoolCompatibilityScoreReconstructsDirectBonus(t *testing.T) {
	tests := []struct {
		name        string
		grade       overallGrade
		bonusWeight float64
		wantScore   float64
	}{
		{name: "one percent bonus", grade: overallGrade{RegularTotal: 89, RegularWeight: 100, BonusPoints: 1, Total: 90, HasGrade: true}, bonusWeight: 1, wantScore: 190},
		{name: "zero bonus is neutral", grade: overallGrade{RegularTotal: 89, RegularWeight: 100, Total: 89, HasGrade: true}, bonusWeight: 1, wantScore: 89},
		{name: "different fixed weight", grade: overallGrade{RegularTotal: 89, RegularWeight: 100, BonusPoints: 1, Total: 90, HasGrade: true}, bonusWeight: 5, wantScore: 110},
		{name: "bonus without regular grade", grade: overallGrade{BonusPoints: 2, Total: 2, HasGrade: true}, bonusWeight: 1, wantScore: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := powerSchoolBonusScore(tc.grade, tc.bonusWeight)
			if math.Abs(got-tc.wantScore) > 1e-9 {
				t.Fatalf("powerSchoolBonusScore() = %v; want %v", got, tc.wantScore)
			}
			if tc.grade.RegularWeight > 0 {
				reconstructed := (tc.grade.RegularWeight*tc.grade.RegularTotal + tc.bonusWeight*got) / (tc.grade.RegularWeight + tc.bonusWeight)
				if math.Abs(reconstructed-tc.grade.Total) > 1e-9 {
					t.Fatalf("PowerSchool formula reconstructed %v; want %v", reconstructed, tc.grade.Total)
				}
			}
		})
	}
}

func TestRequiredExtraPoints(t *testing.T) {
	rows := []assignmentExportRow{{Score: "89.00"}, {Score: "190.00"}, {Score: ""}}
	if got := requiredExtraPoints(rows); got != 90 {
		t.Fatalf("requiredExtraPoints() = %v; want 90", got)
	}
	if got := requiredExtraPoints([]assignmentExportRow{{Score: "100.00"}, {Score: "80.00"}}); got != 0 {
		t.Fatalf("requiredExtraPoints() below 100 = %v; want 0", got)
	}
}

func TestPortalSnapshotIncludesOverallBonus(t *testing.T) {
	portalApp, home := newPortalTestApp(t)
	defer portalApp.Close()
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
		`INSERT INTO sections(section_id, course_year_id, name) VALUES (1, 1, '12A')`,
		`INSERT INTO categories(category_id, name) VALUES (1, 'Exam'), (2, 'Extra Credit')`,
		`INSERT INTO students(student_pk, first_name, last_name) VALUES (1, 'Alice', 'Brown')`,
		`INSERT INTO section_enrollments(section_id, student_pk, term_id, start_date, status) VALUES (1, 1, 1, '2026-08-15', 'active')`,
		`INSERT INTO category_schemes(scheme_id, name) VALUES (1, 'Default')`,
		`INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent) VALUES (1, 1, 100), (1, 2, 1)`,
		`UPDATE course_year_terms SET scheme_id = 1 WHERE course_year_id = 1 AND term_id = 1`,
		`INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent) VALUES (1, 1, 1, 'average', 0), (1, 1, 2, 'extra-credit', 0)`,
		`INSERT INTO assignments(assignment_id, course_year_id, term_id, category_id, title, max_points) VALUES (1, 1, 1, 1, 'Exam 1', 100)`,
		`INSERT INTO grades(assignment_id, student_pk, score, flags_bitmask) VALUES (1, 1, 89, 0)`,
		`INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points) VALUES (1, 1, 1, 1)`,
	}
	for _, statement := range statements {
		if _, err := conn.Exec(statement); err != nil {
			conn.Close()
			t.Fatalf("seed statement failed: %v", err)
		}
	}
	conn.Close()
	if err := portalApp.migrateExtraCreditSettings(); err != nil {
		t.Fatalf("migrate existing extra-credit settings: %v", err)
	}

	portalApp.v.Set("context.year", "2026-27")
	portalApp.v.Set("context.term_id", 1)
	portalApp.v.Set("context.course_year_id", 1)
	if err := portalApp.v.WriteConfig(); err != nil {
		t.Fatalf("write config: %v", err)
	}
	snapshot, err := portalApp.buildPortalCourseSnapshot(1, 1)
	if err != nil {
		t.Fatalf("build portal snapshot: %v", err)
	}
	if len(snapshot.Students) != 1 {
		t.Fatalf("got %d students; want 1", len(snapshot.Students))
	}
	grades := snapshot.Students[0]
	if grades.RegularTotal != 89 || grades.BonusPoints != 1 || grades.WeightedTotal != 90 {
		t.Fatalf("unexpected portal totals: regular=%v bonus=%v final=%v", grades.RegularTotal, grades.BonusPoints, grades.WeightedTotal)
	}
	if grades.WeightedTotalLabel != "90.0%" || grades.BonusPointsLabel != "+1.0 pts" {
		t.Fatalf("unexpected portal labels: %+v", grades)
	}
	if !grades.ExtraCreditEnabled {
		t.Fatal("existing extra-credit setup should migrate to enabled")
	}
	if len(grades.Categories) != 1 || grades.Categories[0].CategoryName != "Exam" {
		t.Fatalf("student categories must contain only real categories: %+v", grades.Categories)
	}

	if err := portalApp.storeOverallBonus(1, 1, 1, 0); err != nil {
		t.Fatalf("clear bonus: %v", err)
	}
	snapshot, err = portalApp.buildPortalCourseSnapshot(1, 1)
	if err != nil {
		t.Fatalf("build zero-bonus snapshot: %v", err)
	}
	grades = snapshot.Students[0]
	if !grades.ExtraCreditEnabled || grades.BonusPoints != 0 || grades.BonusPointsLabel != "+0.0 pts" || grades.WeightedTotal != 89 {
		t.Fatalf("unexpected zero-bonus snapshot: %+v", grades)
	}

	if err := portalApp.storeOverallBonus(1, 1, 1, 1); err != nil {
		t.Fatalf("restore bonus: %v", err)
	}
	if err := portalApp.SetExtraCreditEnabled(false); err != nil {
		t.Fatalf("disable extra credit: %v", err)
	}
	snapshot, err = portalApp.buildPortalCourseSnapshot(1, 1)
	if err != nil {
		t.Fatalf("build disabled snapshot: %v", err)
	}
	grades = snapshot.Students[0]
	if grades.ExtraCreditEnabled || grades.BonusPoints != 0 || grades.WeightedTotal != 89 {
		t.Fatalf("unexpected disabled snapshot: %+v", grades)
	}
	var preservedBonus float64
	if err := portalApp.db.QueryRow(`SELECT bonus_points FROM student_overall_bonuses WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`).Scan(&preservedBonus); err != nil {
		t.Fatalf("read preserved bonus: %v", err)
	}
	if preservedBonus != 1 {
		t.Fatalf("disabled bonus = %v; want stored value 1", preservedBonus)
	}
	if err := portalApp.migrateExtraCreditSettings(); err != nil {
		t.Fatalf("rerun settings migration: %v", err)
	}
	enabled, err := portalApp.extraCreditEnabled(1, 1)
	if err != nil || enabled {
		t.Fatalf("migration overwrote disabled choice: enabled=%t err=%v", enabled, err)
	}
}

func TestLegacyExtraCreditBackfillPreservesFinalTotal(t *testing.T) {
	home := t.TempDir()
	dbPath := filepath.Join(home, "grades.db")
	t.Setenv("GRADES_HOME", home)
	t.Setenv("GRADES_DB_PATH", dbPath)
	conn, err := db.Open(dbPath)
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
		`INSERT INTO sections(section_id, course_year_id, name) VALUES (1, 1, '12A')`,
		`INSERT INTO categories(category_id, name) VALUES (1, 'Exam'), (2, 'Extra Credit')`,
		`INSERT INTO students(student_pk, first_name, last_name) VALUES (1, 'Alice', 'Brown')`,
		`INSERT INTO section_enrollments(section_id, student_pk, term_id, start_date, status) VALUES (1, 1, 1, '2026-08-15', 'active')`,
		`INSERT INTO category_schemes(scheme_id, name) VALUES (1, 'Default')`,
		`INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent) VALUES (1, 1, 100), (1, 2, 5)`,
		`UPDATE course_year_terms SET scheme_id = 1 WHERE course_year_id = 1 AND term_id = 1`,
		`INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent) VALUES (1, 1, 1, 'average', 0), (1, 1, 2, 'extra-credit', 0)`,
		`INSERT INTO assignments(assignment_id, course_year_id, term_id, category_id, title, max_points) VALUES (1, 1, 1, 1, 'Exam 1', 100), (2, 1, 1, 2, 'Bonus Challenge', 100)`,
		`INSERT INTO grades(assignment_id, student_pk, score, flags_bitmask) VALUES (1, 1, 89, 0), (2, 1, 110, 0)`,
	}
	for _, statement := range statements {
		if _, err := conn.Exec(statement); err != nil {
			conn.Close()
			t.Fatalf("seed legacy statement failed: %v", err)
		}
	}
	conn.Close()

	var stdout, stderr bytes.Buffer
	app, err := New(bytes.NewReader(nil), &stdout, &stderr)
	if err != nil {
		t.Fatalf("new upgraded app: %v\nstderr: %s", err, stderr.String())
	}
	defer app.Close()
	var bonus float64
	if err := app.db.QueryRow(`SELECT bonus_points FROM student_overall_bonuses WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`).Scan(&bonus); err != nil {
		t.Fatalf("read migrated bonus: %v", err)
	}
	if math.Abs(bonus-1) > 1e-9 {
		t.Fatalf("migrated bonus = %v; want 1", bonus)
	}
	enabled, err := app.extraCreditEnabled(1, 1)
	if err != nil || !enabled {
		t.Fatalf("existing extra-credit setup was not enabled: enabled=%t err=%v", enabled, err)
	}
	rule, err := app.ensureExtraCreditCategory(1, 1)
	if err != nil {
		t.Fatalf("read migrated category: %v", err)
	}
	if rule.WeightPercent != 5 {
		t.Fatalf("existing PowerSchool weight changed to %v; want 5", rule.WeightPercent)
	}

	app.v.Set("context.term_id", 1)
	app.v.Set("context.course_year_id", 1)
	rules, err := app.categoryRulesForContext(1, 1)
	if err != nil {
		t.Fatalf("rules: %v", err)
	}
	_, _, final, err := app.categoryGradeBreakdownByStudent([]Student{{ID: 1}}, rules)
	if err != nil {
		t.Fatalf("grade breakdown: %v", err)
	}
	if final[1] != "90.0%" {
		t.Fatalf("upgraded final total = %q; want 90.0%%", final[1])
	}
	if !strings.Contains(stdout.String(), "Migrated assignment-based extra credit") {
		t.Fatalf("missing migration notice: %s", stdout.String())
	}

	if err := app.SetOverallBonus("Alice", "2"); err != nil {
		t.Fatalf("set replacement bonus: %v", err)
	}
	if err := app.backfillLegacyExtraCredit(); err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	if err := app.db.QueryRow(`SELECT bonus_points FROM student_overall_bonuses WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`).Scan(&bonus); err != nil {
		t.Fatalf("read replacement bonus: %v", err)
	}
	if bonus != 2 {
		t.Fatalf("second backfill changed bonus to %v; want 2", bonus)
	}
}
