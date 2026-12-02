package cmd_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestOverallExtraCreditWorkflowAndPowerSchoolExport(t *testing.T) {
	env := newTestEnv(t)
	seedBaseData(t, env)
	seedStudents(t, env, [][3]string{{"Alice", "Brown", ""}, {"Bob", "Zhang", ""}, {"Carol", "Lin", ""}, {"David", "Jones", ""}})
	dbConn := openSeedDB(t, env)
	defer dbConn.Close()

	aliceID := studentIDByName(t, dbConn, "Alice", "Brown")
	bobID := studentIDByName(t, dbConn, "Bob", "Zhang")
	carolID := studentIDByName(t, dbConn, "Carol", "Lin")
	davidID := studentIDByName(t, dbConn, "David", "Jones")
	statements := []string{
		`INSERT INTO categories(category_id, name) VALUES (2, 'Extra Credit')`,
		`INSERT INTO category_schemes(scheme_id, name) VALUES (1, 'APCSA Fall')`,
		`INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent) VALUES (1, 1, 100), (1, 2, 1)`,
		`UPDATE course_year_terms SET scheme_id = 1 WHERE course_year_id = 1 AND term_id = 1`,
		`INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent) VALUES
			(1, 1, 1, 'average', 0), (1, 1, 2, 'extra-credit', 0)`,
		`INSERT INTO assignments(assignment_id, course_year_id, term_id, category_id, title, max_points) VALUES
			(1, 1, 1, 1, 'Unit Exam', 100)`,
		`UPDATE students SET status = 'inactive' WHERE student_pk = ` + strconv.Itoa(davidID),
	}
	for _, statement := range statements {
		if _, err := dbConn.Exec(statement); err != nil {
			t.Fatalf("seed overall extra-credit workflow: %v", err)
		}
	}
	if _, err := dbConn.Exec(`INSERT INTO grades(assignment_id, student_pk, score, flags_bitmask) VALUES
		(1, ?, 89, 0), (1, ?, 89, 0)`, aliceID, bobID); err != nil {
		t.Fatalf("seed regular grades: %v", err)
	}
	if _, err := dbConn.Exec(`UPDATE students SET powerschool_num = CASE student_pk WHEN ? THEN '100401' WHEN ? THEN '100402' WHEN ? THEN '100403' WHEN ? THEN '100404' END WHERE student_pk IN (?, ?, ?, ?)`,
		aliceID, bobID, carolID, davidID, aliceID, bobID, carolID, davidID); err != nil {
		t.Fatalf("set PowerSchool numbers: %v", err)
	}

	mustRun(t, env, "", "use", "year", "2026-27")
	mustRun(t, env, "", "use", "term", "Fall 2026")
	mustRun(t, env, "", "use", "course", "1")
	mustRun(t, env, "", "use", "section", "12A")

	set := mustRun(t, env, "", "extra-credit", "set", "Alice", "1")
	assertContains(t, set, "Set overall extra credit: Alice Brown = +1.0 pts")
	mustRun(t, env, "", "extra-credit", "set", "Carol", "2")
	if _, err := dbConn.Exec(`INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points) VALUES (1, 1, ?, 3)`, davidID); err != nil {
		t.Fatalf("seed inactive student's bonus: %v", err)
	}
	_, invalidErr := runWithError(t, env, "", "extra-credit", "set", "Alice", "--", "-1")
	assertContains(t, invalidErr, "overall extra credit must be between")

	listedBonuses := mustRun(t, env, "", "extra-credit", "list")
	assertContains(t, listedBonuses, "Alice Brown")
	assertContains(t, listedBonuses, "+1.0 pts")
	assertContains(t, listedBonuses, "Bob Zhang")
	assertContains(t, listedBonuses, "+0.0 pts")
	assertContains(t, listedBonuses, "Carol Lin")
	assertContains(t, listedBonuses, "+2.0 pts")

	listed := mustRun(t, env, "", "categories", "list")
	assertContains(t, listed, "PS weight 1.0%")
	assertContains(t, listed, "Total weight:\t100.0%")
	assertContains(t, listed, "PowerSchool extra-credit weight:\t1.0%")

	scores := mustRun(t, env, "", "categories", "scores")
	assertContains(t, scores, "Regular")
	assertContains(t, scores, "Final")
	assertContains(t, scores, "Alice Brown")
	assertContains(t, scores, "90.0%")
	assertContains(t, scores, "Bob Zhang")
	assertContains(t, scores, "89.0%")
	assertContains(t, scores, "Carol Lin")
	assertContains(t, scores, "2.0%")

	student := mustRun(t, env, "", "students", "show", "Alice")
	assertContains(t, student, "Regular weighted total:\t89.0%")
	assertContains(t, student, "Overall extra credit:\t+1.0 pts")
	assertContains(t, student, "Final total:\t90.0%")

	exported := mustRun(t, env, "y\ny\n", "categories", "export")
	assertContains(t, exported, "Weight of Total Grade:\tPS weight 1.0%")
	assertContains(t, exported, "Extra Points:\t90.0")
	exportDir := filepath.Clean(filepath.Join(env.home, "..", "gradesCategoryExports", "APCSA_2026-27", "Fall_2026"))
	examData, err := os.ReadFile(filepath.Join(exportDir, "Exam.csv"))
	if err != nil {
		t.Fatalf("read ordinary category export: %v", err)
	}
	assertContains(t, string(examData), "Extra Points:,0.0,")
	assertContains(t, string(examData), `100401,"Brown, Alice",89.00`)

	extraData, err := os.ReadFile(filepath.Join(exportDir, "Extra_Credit.csv"))
	if err != nil {
		t.Fatalf("read overall extra-credit export: %v", err)
	}
	extraCSV := string(extraData)
	assertContains(t, extraCSV, "Points Possible:,100.0,")
	assertContains(t, extraCSV, "Extra Points:,90.0,")
	assertContains(t, extraCSV, `100401,"Brown, Alice",190.00`)
	assertContains(t, extraCSV, `100402,"Zhang, Bob",89.00`)
	assertContains(t, extraCSV, `100403,"Lin, Carol",2.00`)
	assertContains(t, extraCSV, "100404,\"Jones, David\",\n")

	mustRun(t, env, "", "extra-credit", "set", "Alice", "0")
	changed := mustRun(t, env, "y\n", "categories", "export")
	assertContains(t, changed, "[1/1] Extra Credit")
	extraData, err = os.ReadFile(filepath.Join(exportDir, "Extra_Credit.csv"))
	if err != nil {
		t.Fatalf("read cleared-bonus export: %v", err)
	}
	assertContains(t, string(extraData), "Extra Points:,0.0,")
	assertContains(t, string(extraData), `100401,"Brown, Alice",89.00`)

	if _, err := dbConn.Exec(`UPDATE category_scheme_weights SET weight_percent = 0 WHERE scheme_id = 1 AND category_id = 2`); err != nil {
		t.Fatalf("clear PowerSchool weight: %v", err)
	}
	_, weightErr := runWithError(t, env, "", "categories", "export")
	assertContains(t, weightErr, "needs a positive PowerSchool weight")
}
