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

const extraCreditCategoryName = "Extra Credit"

func (a *App) extraCreditEnabled(courseYearID, termID int) (bool, error) {
	var enabled int
	err := a.db.QueryRow(`
		SELECT enabled FROM extra_credit_settings
		WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return enabled == 1, err
}

func (a *App) ensureExtraCreditCategory(courseYearID, termID int) (CategoryRule, error) {
	rule := CategoryRule{CategoryName: extraCreditCategoryName, SchemeKey: "extra-credit"}
	err := a.db.QueryRow(`
		SELECT categories.category_id, categories.name
		FROM category_grading_policies
		JOIN categories ON categories.category_id = category_grading_policies.category_id
		WHERE category_grading_policies.course_year_id = ? AND category_grading_policies.term_id = ?
		  AND category_grading_policies.scheme_key = 'extra-credit'
		ORDER BY categories.category_id
		LIMIT 1`, courseYearID, termID).Scan(&rule.CategoryID, &rule.CategoryName)
	if errors.Is(err, sql.ErrNoRows) {
		candidateName := extraCreditCategoryName
		for suffix := 1; ; suffix++ {
			var existingID int
			lookupErr := a.db.QueryRow(`SELECT category_id FROM categories WHERE lower(name) = lower(?)`, candidateName).Scan(&existingID)
			if errors.Is(lookupErr, sql.ErrNoRows) {
				break
			}
			if lookupErr != nil {
				return CategoryRule{}, lookupErr
			}
			if suffix == 1 {
				candidateName = "Extra Credit (Overall)"
			} else {
				candidateName = fmt.Sprintf("Extra Credit (Overall %d)", suffix)
			}
		}
		rule.CategoryName = candidateName
		rule.CategoryID, err = a.ensureCategory(candidateName)
		if err != nil {
			return CategoryRule{}, err
		}
		if err := a.upsertCategoryPolicy(courseYearID, termID, rule.CategoryID, "extra-credit", sql.NullFloat64{Float64: 0, Valid: true}); err != nil {
			return CategoryRule{}, err
		}
	} else if err != nil {
		return CategoryRule{}, err
	}

	schemeID, err := a.ensureCourseTermScheme(courseYearID, termID)
	if err != nil {
		return CategoryRule{}, err
	}
	weight := 1.0
	var storedWeight float64
	err = a.db.QueryRow(`SELECT weight_percent FROM category_scheme_weights WHERE scheme_id = ? AND category_id = ?`, schemeID, rule.CategoryID).Scan(&storedWeight)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = a.db.Exec(`INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent) VALUES (?, ?, ?)`, schemeID, rule.CategoryID, weight)
	case err != nil:
		return CategoryRule{}, err
	case storedWeight > 0:
		weight = storedWeight
	default:
		_, err = a.db.Exec(`UPDATE category_scheme_weights SET weight_percent = ? WHERE scheme_id = ? AND category_id = ?`, weight, schemeID, rule.CategoryID)
	}
	if err != nil {
		return CategoryRule{}, err
	}
	rule.WeightPercent = weight
	rule.HasWeight = true
	return rule, nil
}

func (a *App) migrateExtraCreditSettings() error {
	if _, err := a.db.Exec(`
		INSERT INTO extra_credit_settings(course_year_id, term_id, enabled)
		SELECT DISTINCT course_year_id, term_id, 1 FROM (
			SELECT course_year_id, term_id FROM category_grading_policies WHERE scheme_key = 'extra-credit'
			UNION ALL
			SELECT course_year_id, term_id FROM student_overall_bonuses
		) AS source_rows
		WHERE 1 = 1
		ON CONFLICT(course_year_id, term_id) DO NOTHING`); err != nil {
		return err
	}
	rows, err := a.db.Query(`SELECT course_year_id, term_id FROM extra_credit_settings WHERE enabled = 1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type courseTerm struct{ courseYearID, termID int }
	var contexts []courseTerm
	for rows.Next() {
		var courseTerm courseTerm
		if err := rows.Scan(&courseTerm.courseYearID, &courseTerm.termID); err != nil {
			return err
		}
		contexts = append(contexts, courseTerm)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, courseTerm := range contexts {
		if _, err := a.ensureExtraCreditCategory(courseTerm.courseYearID, courseTerm.termID); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) SetExtraCreditEnabled(enabled bool) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	weight := 1.0
	if enabled {
		rule, err := a.ensureExtraCreditCategory(ctx.CourseYearID, ctx.TermID)
		if err != nil {
			return err
		}
		weight = rule.WeightPercent
	}
	enabledValue := 0
	if enabled {
		enabledValue = 1
	}
	_, err := a.db.Exec(`
		INSERT INTO extra_credit_settings(course_year_id, term_id, enabled, updated_at)
		VALUES (?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		ON CONFLICT(course_year_id, term_id) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at`, ctx.CourseYearID, ctx.TermID, enabledValue)
	if err != nil {
		return err
	}
	state := "disabled"
	if enabled {
		state = "enabled"
	}
	fmt.Fprintf(a.out, "Extra credit: %s\n", state)
	if enabled {
		fmt.Fprintf(a.out, "PowerSchool category: %s (weight %.1f%%)\n", extraCreditCategoryName, weight)
	} else {
		fmt.Fprintln(a.out, "Stored student bonuses are preserved and will return if re-enabled.")
	}
	return nil
}

func (a *App) ShowExtraCreditStatus() error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	enabled, err := a.extraCreditEnabled(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	if !enabled {
		fmt.Fprintln(a.out, "Extra credit: disabled")
		fmt.Fprintln(a.out, "Stored student bonuses are preserved.")
		return nil
	}
	rule, err := a.ensureExtraCreditCategory(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	fmt.Fprintln(a.out, "Extra credit: enabled")
	fmt.Fprintf(a.out, "PowerSchool category: %s\n", rule.CategoryName)
	fmt.Fprintf(a.out, "PowerSchool weight: %.1f%%\n", rule.WeightPercent)
	return nil
}

func (a *App) requireExtraCreditEnabled(courseYearID, termID int) error {
	enabled, err := a.extraCreditEnabled(courseYearID, termID)
	if err != nil {
		return err
	}
	if !enabled {
		return errors.New("extra credit is disabled; run `grades extra-credit enable` first")
	}
	return nil
}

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
	enabled, err := a.extraCreditEnabled(courseYearID, termID)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return map[int]float64{}, nil
	}
	return a.storedOverallBonusesForCourseTerm(courseYearID, termID)
}

func (a *App) storedOverallBonusesForCourseTerm(courseYearID, termID int) (map[int]float64, error) {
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
	enabled, err := a.extraCreditEnabled(courseYearID, termID)
	if err != nil {
		return 0, err
	}
	if !enabled {
		return 0, nil
	}
	var bonus float64
	err = a.db.QueryRow(`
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
	if err := a.requireExtraCreditEnabled(ctx.CourseYearID, ctx.TermID); err != nil {
		return err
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
	if err := a.requireExtraCreditEnabled(ctx.CourseYearID, ctx.TermID); err != nil {
		return err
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
	if err := a.requireExtraCreditEnabled(ctx.CourseYearID, ctx.TermID); err != nil {
		return err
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
	bonuses, err := a.storedOverallBonusesForCourseTerm(ctx.CourseYearID, ctx.TermID)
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
