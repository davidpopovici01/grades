package app

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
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

func (a *App) SetOverallBonus(studentRef, rawBonus string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	student, err := a.resolveStudentReference(studentRef)
	if err != nil {
		return err
	}
	bonus, err := parseRangeFloat(rawBonus, "overall extra credit", 0, 1000)
	if err != nil {
		return err
	}
	if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
		return errors.New("overall extra credit must be a finite number")
	}
	if bonus == 0 {
		_, err = a.db.Exec(`
			DELETE FROM student_overall_bonuses
			WHERE course_year_id = ? AND term_id = ? AND student_pk = ?`, ctx.CourseYearID, ctx.TermID, student.ID)
	} else {
		_, err = a.db.Exec(`
			INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points, updated_at)
			VALUES (?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
			ON CONFLICT(course_year_id, term_id, student_pk) DO UPDATE SET
				bonus_points = excluded.bonus_points,
				updated_at = excluded.updated_at`, ctx.CourseYearID, ctx.TermID, student.ID, bonus)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set overall extra credit: %s %s = %s\n", student.FirstName, student.LastName, overallBonusLabel(bonus))
	return nil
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
