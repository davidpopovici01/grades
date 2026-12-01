package cmd_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtraCreditWorkflowAndPowerSchoolExports(t *testing.T) {
	env := newTestEnv(t)
	seedBaseData(t, env)
	seedStudents(t, env, [][3]string{{"Alice", "Brown", ""}, {"Bob", "Zhang", ""}})
	dbConn := openSeedDB(t, env)
	defer dbConn.Close()

	aliceID := studentIDByName(t, dbConn, "Alice", "Brown")
	bobID := studentIDByName(t, dbConn, "Bob", "Zhang")
	statements := []string{
		`INSERT INTO categories(category_id, name) VALUES (2, 'Extra Credit')`,
		`INSERT INTO category_schemes(scheme_id, name) VALUES (1, 'APCSA Fall')`,
		`INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent) VALUES (1, 1, 100), (1, 2, 5)`,
		`UPDATE course_year_terms SET scheme_id = 1 WHERE course_year_id = 1 AND term_id = 1`,
		`INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent) VALUES
			(1, 1, 1, 'average', 0), (1, 1, 2, 'extra-credit', 0)`,
		`INSERT INTO assignments(assignment_id, course_year_id, term_id, category_id, title, max_points, pass_percent) VALUES
			(1, 1, 1, 1, 'Unit Exam', 100, NULL), (2, 1, 1, 2, 'Bonus Challenge', 100, 80)`,
	}
	for _, statement := range statements {
		if _, err := dbConn.Exec(statement); err != nil {
			t.Fatalf("seed extra-credit workflow: %v", err)
		}
	}
	if _, err := dbConn.Exec(`INSERT INTO grades(assignment_id, student_pk, score, flags_bitmask) VALUES
		(1, ?, 80, 0), (1, ?, 80, 0), (2, ?, 110, 0), (2, ?, NULL, 8)`,
		aliceID, bobID, aliceID, bobID); err != nil {
		t.Fatalf("seed extra-credit grades: %v", err)
	}
	if _, err := dbConn.Exec(`UPDATE students SET powerschool_num = CASE student_pk WHEN ? THEN '100401' WHEN ? THEN '100402' END WHERE student_pk IN (?, ?)`, aliceID, bobID, aliceID, bobID); err != nil {
		t.Fatalf("set PowerSchool numbers: %v", err)
	}

	mustRun(t, env, "", "use", "year", "2026-27")
	mustRun(t, env, "", "use", "term", "Fall 2026")
	mustRun(t, env, "", "use", "course", "1")
	mustRun(t, env, "", "use", "section", "12A")

	listed := mustRun(t, env, "", "categories", "list")
	assertContains(t, listed, "Extra Credit")
	assertContains(t, listed, "+5.0% bonus")
	assertContains(t, listed, "Regular weight:\t100.0%")
	assertContains(t, listed, "Bonus weight:\t5.0%")
	assertContains(t, listed, "Total weight:\t105.0%")
	assertNotContains(t, listed, "Warning:")

	scores := mustRun(t, env, "", "categories", "scores")
	assertContains(t, scores, "Alice Brown")
	assertContains(t, scores, "110.0%")
	assertContains(t, scores, "81.4%")
	assertContains(t, scores, "Bob Zhang")
	assertContains(t, scores, "81.0%")

	overview := mustRun(t, env, "", "overview")
	assertNotContains(t, overview, "Missing")
	_, makeupErr := runWithError(t, env, "", "make-up", "list", "Bob")
	assertContains(t, makeupErr, "has no active make-up assignments")
	_, redoErr := runWithError(t, env, "", "redo", "list", "Bob")
	assertContains(t, redoErr, "has no active redo assignments")

	exported := mustRun(t, env, "y\ny\n", "categories", "export")
	assertContains(t, exported, "Weight of Total Grade:\t+5.0% bonus")
	assertContains(t, exported, "Extra Points:\t100.0")
	exportDir := filepath.Clean(filepath.Join(env.home, "..", "gradesCategoryExports", "APCSA_2026-27", "Fall_2026"))
	examData, err := os.ReadFile(filepath.Join(exportDir, "Exam.csv"))
	if err != nil {
		t.Fatalf("read ordinary category export: %v", err)
	}
	assertContains(t, string(examData), "Extra Points:,0.0,")

	extraData, err := os.ReadFile(filepath.Join(exportDir, "Extra_Credit.csv"))
	if err != nil {
		t.Fatalf("read extra-credit category export: %v", err)
	}
	assertContains(t, string(extraData), "Points Possible:,100.0,")
	assertContains(t, string(extraData), "Extra Points:,100.0,")
	assertContains(t, string(extraData), `100401,"Brown, Alice",110.00`)
	assertContains(t, string(extraData), `100402,"Zhang, Bob",100.00`)

	mustRun(t, env, "", "use", "assignment", "Bonus Challenge")
	shown := mustRun(t, env, "", "show")
	assertContains(t, shown, "counts as 100.0%")
	assertContains(t, shown, "counts as 110.0%")
	assignmentPath := filepath.Join(env.home, "bonus.csv")
	mustRun(t, env, "y\n", "assignments", "export", assignmentPath)
	assignmentData, err := os.ReadFile(assignmentPath)
	if err != nil {
		t.Fatalf("read extra-credit assignment export: %v", err)
	}
	assertContains(t, string(assignmentData), "Extra Points:,100.0,")
	assertContains(t, string(assignmentData), `100401,"Brown, Alice",110.00`)
	assertContains(t, string(assignmentData), `100402,"Zhang, Bob",100.00`)
}
