package app

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"text/tabwriter"
)

type overallGrade struct {
	RegularTotal  float64
	RegularWeight float64
	BonusPoints   float64
	Total         float64
	HasGrade      bool
}

func calculateOverallGrade(rules []CategoryRule, scores map[int]categoryScoreValue, bonusPoints float64) overallGrade {
	grade := overallGrade{BonusPoints: bonusPoints}
	weightedTotal := 0.0
	for _, rule := range rules {
		if rule.SchemeKey == "extra-credit" {
			continue
		}
		score := scores[rule.CategoryID]
		if !score.Included || !rule.HasWeight {
			continue
		}
		weightedTotal += score.Percent * rule.WeightPercent
		grade.RegularWeight += rule.WeightPercent
	}
	if grade.RegularWeight > 0 {
		grade.RegularTotal = weightedTotal / grade.RegularWeight
	}
	grade.Total = grade.RegularTotal + grade.BonusPoints
	grade.HasGrade = grade.RegularWeight > 0 || grade.BonusPoints > 0
	return grade
}

func overallBonusLabel(bonusPoints float64) string {
	if bonusPoints < 0 {
		return fmt.Sprintf("%.1f pts", bonusPoints)
	}
	return fmt.Sprintf("+%.1f pts", bonusPoints)
}

func (a *App) overallBonusesForCourseTerm(courseYearID, termID int) (map[int]float64, error) {
	rows, err := a.db.Query(`
		SELECT student_pk, bonus_points
		FROM student_overall_bonuses
		WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bonuses := map[int]float64{}
	for rows.Next() {
		var studentID int
		var bonus float64
		if err := rows.Scan(&studentID, &bonus); err != nil {
			return nil, err
		}
		bonuses[studentID] = bonus
	}
	return bonuses, rows.Err()
}

func (a *App) overallBonusForStudent(courseYearID, termID, studentID int) (float64, error) {
	var bonus float64
	err := a.db.QueryRow(`
		SELECT bonus_points
		FROM student_overall_bonuses
		WHERE course_year_id = ? AND term_id = ? AND student_pk = ?`, courseYearID, termID, studentID).Scan(&bonus)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return bonus, err
}

func parseOverallBonusPoints(raw string) (float64, error) {
	bonus, err := parseRangeFloat(raw, "overall extra credit", 0, 1000)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
		return 0, errors.New("overall extra credit must be a finite number")
	}
	return bonus, nil
}

func (a *App) storeOverallBonus(courseYearID, termID, studentID int, bonus float64) error {
	if bonus == 0 {
		_, err := a.db.Exec(`
			DELETE FROM student_overall_bonuses
			WHERE course_year_id = ? AND term_id = ? AND student_pk = ?`, courseYearID, termID, studentID)
		return err
	}
	_, err := a.db.Exec(`
		INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points, updated_at)
		VALUES (?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		ON CONFLICT(course_year_id, term_id, student_pk) DO UPDATE SET
			bonus_points = excluded.bonus_points,
			updated_at = excluded.updated_at`, courseYearID, termID, studentID, bonus)
	return err
}

func (a *App) SetOverallBonus(studentRef, rawBonus string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	student, err := a.resolveStudentReference(studentRef)
	if err != nil {
		return err
	}
	bonus, err := parseOverallBonusPoints(rawBonus)
	if err != nil {
		return err
	}
	if err := a.storeOverallBonus(ctx.CourseYearID, ctx.TermID, student.ID, bonus); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set overall extra credit: %s %s = %s\n", student.FirstName, student.LastName, overallBonusLabel(bonus))
	return nil
}

type overallBonusHistory struct {
	Student  Student
	Previous float64
}

func (a *App) EnterOverallBonus(studentRef string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	if strings.TrimSpace(studentRef) != "" {
		student, err := a.resolveStudentReference(studentRef)
		if err != nil {
			return err
		}
		return a.enterOverallBonusForStudent(student)
	}

	students, scope, err := a.studentsForList()
	if err != nil {
		return err
	}
	if len(students) == 0 {
		fmt.Fprintln(a.out, "No students enrolled.")
		return nil
	}
	if scope != "" {
		fmt.Fprintln(a.out, scope)
	}
	entered := map[int]bool{}
	history := []overallBonusHistory{}
	for {
		query, err := a.prompt("Search")
		if err != nil {
			if errors.Is(err, io.EOF) {
				fmt.Fprintln(a.out, "Finished extra-credit entry.")
				return nil
			}
			return err
		}
		query = strings.TrimSpace(query)
		switch strings.ToLower(query) {
		case "", "done", "quit", "q", "exit":
			fmt.Fprintln(a.out, "Finished extra-credit entry.")
			return nil
		case "undo", "u":
			if len(history) == 0 {
				fmt.Fprintln(a.out, "Nothing to undo.")
				continue
			}
			last := history[len(history)-1]
			history = history[:len(history)-1]
			if err := a.storeOverallBonus(ctx.CourseYearID, ctx.TermID, last.Student.ID, last.Previous); err != nil {
				return err
			}
			delete(entered, last.Student.ID)
			fmt.Fprintf(a.out, "Restored overall extra credit for %s %s = %s\n", last.Student.FirstName, last.Student.LastName, overallBonusLabel(last.Previous))
			continue
		}

		student, err := matchStudent(students, entered, query)
		if err != nil {
			fmt.Fprintln(a.out, err.Error())
			continue
		}
		previous, err := a.overallBonusForStudent(ctx.CourseYearID, ctx.TermID, student.ID)
		if err != nil {
			return err
		}
		if err := a.enterOverallBonusForStudent(student); err != nil {
			return err
		}
		entered[student.ID] = true
		history = append(history, overallBonusHistory{Student: student, Previous: previous})
	}
}

func (a *App) enterOverallBonusForStudent(student Student) error {
	ctx := a.context()
	current, err := a.overallBonusForStudent(ctx.CourseYearID, ctx.TermID, student.ID)
	if err != nil {
		return err
	}
	currentLabel := overallBonusLabel(current)
	for {
		raw, err := a.prompt(fmt.Sprintf("%s %s (current extra credit: %s) — score (blank keeps current)", student.FirstName, student.LastName, currentLabel))
		if err != nil {
			return err
		}
		if strings.TrimSpace(raw) == "" {
			fmt.Fprintf(a.out, "Kept overall extra credit for %s %s = %s\n", student.FirstName, student.LastName, currentLabel)
			return nil
		}
		bonus, err := parseOverallBonusPoints(raw)
		if err != nil {
			fmt.Fprintln(a.out, retryMessage(err.Error()))
			continue
		}
		if err := a.storeOverallBonus(ctx.CourseYearID, ctx.TermID, student.ID, bonus); err != nil {
			return err
		}
		fmt.Fprintf(a.out, "Set overall extra credit: %s %s = %s\n", student.FirstName, student.LastName, overallBonusLabel(bonus))
		return nil
	}
}

func (a *App) FillOverallBonus(raw string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	var bonus float64
	for {
		if strings.TrimSpace(raw) == "" {
			var err error
			raw, err = a.prompt("Overall extra-credit points")
			if err != nil {
				return err
			}
		}
		parsed, err := parseOverallBonusPoints(raw)
		if err != nil {
			fmt.Fprintln(a.out, retryMessage(err.Error()))
			raw = ""
			continue
		}
		bonus = parsed
		break
	}
	students, _, err := a.studentsForList()
	if err != nil {
		return err
	}
	bonuses, err := a.overallBonusesForCourseTerm(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	count := 0
	for _, student := range students {
		if _, exists := bonuses[student.ID]; exists {
			continue
		}
		inserted, err := a.insertBlankOverallBonus(ctx.CourseYearID, ctx.TermID, student.ID, bonus)
		if err != nil {
			return err
		}
		if inserted {
			count++
		}
	}
	label := "entries"
	if count == 1 {
		label = "entry"
	}
	fmt.Fprintf(a.out, "Filled %d blank extra-credit %s with %s\n", count, label, overallBonusLabel(bonus))
	return nil
}

func (a *App) insertBlankOverallBonus(courseYearID, termID, studentID int, bonus float64) (bool, error) {
	if bonus == 0 {
		return false, nil
	}
	result, err := a.db.Exec(`
		INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(course_year_id, term_id, student_pk) DO NOTHING`, courseYearID, termID, studentID, bonus)
	if err != nil {
		return false, err
	}
	inserted, err := result.RowsAffected()
	return inserted > 0, err
}

func (a *App) ListOverallBonuses() error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	students, scope, err := a.studentsForList()
	if err != nil {
		return err
	}
	if scope != "" {
		fmt.Fprintln(a.out, scope)
	}
	bonuses, err := a.overallBonusesForCourseTerm(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Student\tOverall extra credit")
	for _, student := range students {
		fmt.Fprintf(tw, "%s %s\t%s\n", student.FirstName, student.LastName, overallBonusLabel(bonuses[student.ID]))
	}
	return tw.Flush()
}
