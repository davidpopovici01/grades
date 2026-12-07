package cmd_test

import (
	"testing"
)

func newOverallBonusEntryEnv(t *testing.T, students [][3]string) testEnv {
	t.Helper()
	env := newTestEnv(t)
	seedBaseData(t, env)
	seedStudents(t, env, students)
	mustRun(t, env, "", "use", "year", "2026-27")
	mustRun(t, env, "", "use", "term", "Fall 2026")
	mustRun(t, env, "", "use", "course", "1")
	mustRun(t, env, "", "use", "section", "12A")
	mustRun(t, env, "", "extra-credit", "enable")
	return env
}

func overallBonusForTestStudent(t *testing.T, env testEnv, firstName, lastName string) float64 {
	t.Helper()
	dbConn := openSeedDB(t, env)
	defer dbConn.Close()
	studentID := studentIDByName(t, dbConn, firstName, lastName)
	var bonus float64
	if err := dbConn.QueryRow(`SELECT COALESCE((SELECT bonus_points FROM student_overall_bonuses WHERE course_year_id = 1 AND term_id = 1 AND student_pk = ?), 0)`, studentID).Scan(&bonus); err != nil {
		t.Fatalf("read overall bonus: %v", err)
	}
	return bonus
}

func TestExtraCreditEnterStudentShowsCurrentAndPrompts(t *testing.T) {
	env := newOverallBonusEntryEnv(t, [][3]string{{"Alice", "Brown", ""}})
	mustRun(t, env, "", "extra-credit", "set", "Alice", "1")

	entered := mustRun(t, env, "2\n", "extra-credit", "enter", "Alice")
	assertContains(t, entered, "Alice Brown (current extra credit: +1.0 pts) — score (blank keeps current)")
	assertContains(t, entered, "Set overall extra credit: Alice Brown = +2.0 pts")

	kept := mustRun(t, env, "\n", "extra-credit", "enter", "Alice")
	assertContains(t, kept, "current extra credit: +2.0 pts")
	assertContains(t, kept, "Kept overall extra credit for Alice Brown = +2.0 pts")

	retried := mustRun(t, env, "bad\n3\n", "extra-credit", "enter", "Alice")
	assertContains(t, retried, "invalid overall extra credit: bad")
	assertContains(t, retried, "Set overall extra credit: Alice Brown = +3.0 pts")
	if got := overallBonusForTestStudent(t, env, "Alice", "Brown"); got != 3 {
		t.Fatalf("bonus = %v; want 3", got)
	}
}

func TestExtraCreditInteractiveEntrySupportsUndo(t *testing.T) {
	env := newOverallBonusEntryEnv(t, [][3]string{{"Alice", "Brown", ""}, {"Bob", "Zhang", ""}})
	mustRun(t, env, "", "extra-credit", "set", "Alice", "1")

	out := mustRun(t, env, "ali\n2\nu\n\n", "extra-credit", "enter")
	assertContains(t, out, "Alice Brown (current extra credit: +1.0 pts)")
	assertContains(t, out, "Set overall extra credit: Alice Brown = +2.0 pts")
	assertContains(t, out, "Restored overall extra credit for Alice Brown = +1.0 pts")
	assertContains(t, out, "Finished extra-credit entry.")
	if got := overallBonusForTestStudent(t, env, "Alice", "Brown"); got != 1 {
		t.Fatalf("bonus after undo = %v; want 1", got)
	}
}

func TestExtraCreditFillEnterOnlyFillsBlankBonuses(t *testing.T) {
	env := newOverallBonusEntryEnv(t, [][3]string{{"Alice", "Brown", ""}, {"Bob", "Zhang", ""}, {"Carol", "Lin", ""}})
	mustRun(t, env, "", "extra-credit", "set", "Alice", "2")

	out := mustRun(t, env, "1.5\n", "extra-credit", "fill", "enter")
	assertContains(t, out, "Overall extra-credit points")
	assertContains(t, out, "Filled 2 blank extra-credit entries with +1.5 pts")
	if got := overallBonusForTestStudent(t, env, "Alice", "Brown"); got != 2 {
		t.Fatalf("fill overwrote Alice's bonus: %v", got)
	}
	if got := overallBonusForTestStudent(t, env, "Bob", "Zhang"); got != 1.5 {
		t.Fatalf("Bob bonus = %v; want 1.5", got)
	}
	if got := overallBonusForTestStudent(t, env, "Carol", "Lin"); got != 1.5 {
		t.Fatalf("Carol bonus = %v; want 1.5", got)
	}

	unchanged := mustRun(t, env, "", "extra-credit", "fill", "enter", "0.5")
	assertContains(t, unchanged, "Filled 0 blank extra-credit entries with +0.5 pts")
	mustRun(t, env, "", "extra-credit", "set", "Bob", "0")
	refilled := mustRun(t, env, "", "extra-credit", "fill", "enter", "0.5")
	assertContains(t, refilled, "Filled 1 blank extra-credit entry with +0.5 pts")
	if got := overallBonusForTestStudent(t, env, "Bob", "Zhang"); got != 0.5 {
		t.Fatalf("refilled Bob bonus = %v; want 0.5", got)
	}

	zero := mustRun(t, env, "", "extra-credit", "fill", "enter", "0")
	assertContains(t, zero, "Filled 0 blank extra-credit entries with +0.0 pts")
	if got := overallBonusForTestStudent(t, env, "Alice", "Brown"); got != 2 {
		t.Fatalf("zero fill changed Alice's bonus: %v", got)
	}
	if got := overallBonusForTestStudent(t, env, "Bob", "Zhang"); got != 0.5 {
		t.Fatalf("zero fill changed Bob's bonus: %v", got)
	}
}
