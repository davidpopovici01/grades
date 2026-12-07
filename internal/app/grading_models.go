package app

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
)

func gradingSchemes() []GradingSchemeDefinition {
	return []GradingSchemeDefinition{
		{
			Key:         "completion",
			Label:       "Completion",
			Description: "Homework/quiz style: starts at 100, minus 10 for each redo and minus 10 if late, then averaged.",
		},
		{
			Key:         "average",
			Label:       "Average Raw",
			Description: "Average of assignment percentages in the category after assignment curves are applied.",
		},
		{
			Key:         "total-points",
			Label:       "Total Points",
			Description: "Add curved points across the category and divide by total possible points.",
		},
	}
}

func resolveGradingScheme(value string) (GradingSchemeDefinition, error) {
	value = strings.ToLower(normalizeSpaces(value))
	switch value {
	case "completion", "complete", "homework", "quiz", "quizzes":
		return gradingSchemes()[0], nil
	case "average", "average raw", "raw", "projects", "tests", "test", "project":
		return gradingSchemes()[1], nil
	case "total-points", "total points", "totals", "midterm", "final", "finals":
		return gradingSchemes()[2], nil
	default:
		for _, scheme := range gradingSchemes() {
			if strings.EqualFold(scheme.Key, value) || strings.EqualFold(scheme.Label, value) {
				return scheme, nil
			}
		}
		return GradingSchemeDefinition{}, fmt.Errorf("unknown grading scheme: %s", value)
	}
}

func schemeLabel(key string) string {
	for _, scheme := range gradingSchemes() {
		if scheme.Key == key {
			return scheme.Label
		}
	}
	return key
}

func (a *App) ListGradingSchemes() error {
	for _, scheme := range gradingSchemes() {
		fmt.Fprintf(a.out, "%s\t%s\t%s\n", scheme.Key, scheme.Label, scheme.Description)
	}
	return nil
}

func (a *App) SetCategoryScheme(value, schemeValue string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	categoryID, categoryName, err := a.resolveCategoryInteractive(value)
	if err != nil {
		return err
	}
	scheme, err := resolveGradingScheme(schemeValue)
	if err != nil {
		return err
	}
	rule, exists, err := a.categoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID)
	if err != nil {
		return err
	}
	passPercent := rule.DefaultPassPercent
	if scheme.Key != "completion" {
		passPercent = sql.NullFloat64{Float64: 0, Valid: true}
	} else if !exists {
		passPercent = sql.NullFloat64{Float64: 80, Valid: true}
	}
	if err := a.upsertCategoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID, scheme.Key, passPercent); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set grading scheme: %s = %s\n", categoryName, scheme.Label)
	return nil
}

func (a *App) categoryRulesForContext(courseYearID, termID int) ([]CategoryRule, error) {
	rows, err := a.db.Query(`
		SELECT categories.category_id,
		       categories.name,
		       COALESCE(category_scheme_weights.weight_percent, 0),
		       category_scheme_weights.weight_percent IS NOT NULL,
		       COALESCE(category_grading_policies.scheme_key, 'average'),
		       category_grading_policies.default_pass_percent,
		       category_grading_policies.show_in_overview,
		       COALESCE(category_grading_policies.drop_lowest, 0)
		FROM categories
		LEFT JOIN category_scheme_weights
		  ON category_scheme_weights.category_id = categories.category_id
		 AND category_scheme_weights.scheme_id = (
		       SELECT scheme_id
		       FROM course_year_terms
		       WHERE course_year_id = ? AND term_id = ?
		 )
		LEFT JOIN category_grading_policies
		  ON category_grading_policies.course_year_id = ?
		 AND category_grading_policies.term_id = ?
		 AND category_grading_policies.category_id = categories.category_id
		WHERE categories.category_id IN (
			SELECT DISTINCT category_id
			FROM assignments
			WHERE course_year_id = ? AND term_id = ?
		)
		OR categories.category_id IN (
			SELECT category_id
			FROM category_scheme_weights
			WHERE scheme_id = (
				SELECT scheme_id
				FROM course_year_terms
				WHERE course_year_id = ? AND term_id = ?
			)
		)
		OR categories.category_id IN (
			SELECT category_id
			FROM category_grading_policies
			WHERE course_year_id = ? AND term_id = ?
		)
		ORDER BY categories.name`,
		courseYearID, termID,
		courseYearID, termID,
		courseYearID, termID,
		courseYearID, termID,
		courseYearID, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []CategoryRule
	for rows.Next() {
		var rule CategoryRule
		if err := rows.Scan(&rule.CategoryID, &rule.CategoryName, &rule.WeightPercent, &rule.HasWeight, &rule.SchemeKey, &rule.DefaultPassPercent, &rule.ShowInOverview, &rule.DropLowest); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func regularCategoryRules(rules []CategoryRule) []CategoryRule {
	filtered := make([]CategoryRule, 0, len(rules))
	for _, rule := range rules {
		if rule.SchemeKey != "extra-credit" {
			filtered = append(filtered, rule)
		}
	}
	return filtered
}

func (a *App) regularCategoryRulesForContext(courseYearID, termID int) ([]CategoryRule, error) {
	rules, err := a.categoryRulesForContext(courseYearID, termID)
	return regularCategoryRules(rules), err
}

func (a *App) ensureDefaultGradesForAssignment(assignmentID, courseYearID, termID int) error {
	_, err := a.db.Exec(`
		INSERT INTO grades(assignment_id, student_pk, score, flags_bitmask, redo_count)
		SELECT ?, section_enrollments.student_pk, 0, ?, 0
		FROM section_enrollments
		JOIN sections ON sections.section_id = section_enrollments.section_id
		WHERE section_enrollments.term_id = ? AND sections.course_year_id = ?
		ON CONFLICT(assignment_id, student_pk) DO NOTHING`,
		assignmentID, flagMissing, termID, courseYearID)
	return err
}

func (a *App) ensureDefaultGradesForStudent(sectionID, termID, studentID int) error {
	var courseYearID int
	if err := a.db.QueryRow(`SELECT course_year_id FROM sections WHERE section_id = ?`, sectionID).Scan(&courseYearID); err != nil {
		return err
	}
	rows, err := a.db.Query(`SELECT assignment_id FROM assignments WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID)
	if err != nil {
		return err
	}
	var assignmentIDs []int
	for rows.Next() {
		var assignmentID int
		if err := rows.Scan(&assignmentID); err != nil {
			_ = rows.Close()
			return err
		}
		assignmentIDs = append(assignmentIDs, assignmentID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, assignmentID := range assignmentIDs {
		if _, err := a.db.Exec(`
			INSERT INTO grades(assignment_id, student_pk, score, flags_bitmask, redo_count)
			VALUES (?, ?, 0, ?, 0)
			ON CONFLICT(assignment_id, student_pk) DO NOTHING`,
			assignmentID, studentID, flagMissing); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) MarkMissingLate() error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	if err := a.ensureDefaultGradesForCurrentAssignment(); err != nil {
		return err
	}
	res, err := a.db.Exec(`
		UPDATE grades
		SET score = NULL,
		    flags_bitmask = (flags_bitmask | ?) & ~?
		WHERE assignment_id = ?
		  AND (flags_bitmask & ?) != 0
		  AND (score IS NOT NULL OR (flags_bitmask & ?) = 0)`,
		flagLate, flagMissing, ctx.AssignmentID, flagMissing, flagLate)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Marked %d missing grade(s) as late.\n", affected)
	return nil
}

func (a *App) UndoMarkMissingLate() error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	res, err := a.db.Exec(`
		UPDATE grades
		SET score = 0,
		    flags_bitmask = (flags_bitmask | ?) & ~?
		WHERE assignment_id = ? AND score IS NULL AND (flags_bitmask & ?) != 0 AND (flags_bitmask & ?) = 0`,
		flagMissing, flagLate, ctx.AssignmentID, flagLate, flagMissing)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Restored %d late grade(s) back to missing.\n", affected)
	return nil
}

func (a *App) MarkZeroRedo() error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	res, err := a.db.Exec(`
		UPDATE grades
		SET flags_bitmask = (flags_bitmask | ?) & ~?
		WHERE assignment_id = ?
		  AND score = 0
		  AND (flags_bitmask & ?) = 0
		  AND (flags_bitmask & ?) = 0
		  AND (flags_bitmask & ?) = 0`,
		flagRedo, flagMissing, ctx.AssignmentID, flagPass, flagRedo, flagLocked0)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Marked %d zero grade(s) as redo.\n", affected)
	return nil
}

func (a *App) MarkZeroLate() error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	res, err := a.db.Exec(`
		UPDATE grades
		SET score = NULL,
		    flags_bitmask = (flags_bitmask | ?) & ~?
		WHERE assignment_id = ?
		  AND score = 0
		  AND (flags_bitmask & ?) = 0
		  AND (flags_bitmask & ?) = 0
		  AND (flags_bitmask & ?) = 0`,
		flagLate, flagMissing, ctx.AssignmentID, flagPass, flagLate, flagLocked0)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Marked %d zero grade(s) as late.\n", affected)
	return nil
}

func (a *App) ensureDefaultGradesForCurrentAssignment() error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	var courseYearID, termID int
	if err := a.db.QueryRow(`SELECT course_year_id, term_id FROM assignments WHERE assignment_id = ?`, ctx.AssignmentID).Scan(&courseYearID, &termID); err != nil {
		return err
	}
	return a.ensureDefaultGradesForAssignment(ctx.AssignmentID, courseYearID, termID)
}

func (a *App) AssignmentCurve() (AssignmentCurve, error) {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return AssignmentCurve{}, errors.New("set an assignment first")
	}
	return a.assignmentCurveByID(ctx.AssignmentID)
}

func (a *App) assignmentCurveByID(assignmentID int) (AssignmentCurve, error) {
	curve := AssignmentCurve{AssignmentID: assignmentID, AnchorPercent: 100, LiftPercent: 1}
	err := a.db.QueryRow(`SELECT assignment_id, anchor_percent, lift_percent FROM assignment_curves WHERE assignment_id = ?`, assignmentID).
		Scan(&curve.AssignmentID, &curve.AnchorPercent, &curve.LiftPercent)
	if errors.Is(err, sql.ErrNoRows) {
		return curve, nil
	}
	curve.AnchorPercent = 100
	curve.LiftPercent = normalizeStoredLift(curve.LiftPercent)
	return curve, err
}

func (a *App) ShowAssignmentCurve() error {
	curve, err := a.AssignmentCurve()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Curve lift:\t%.6f\n", curve.LiftPercent)
	return nil
}

func (a *App) SetAssignmentCurve(liftRaw string) error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	lift, err := parseRangeFloat(liftRaw, "lift", 0, 1)
	if err != nil {
		return err
	}
	if _, err := a.db.Exec(`
		INSERT INTO assignment_curves(assignment_id, anchor_percent, lift_percent)
		VALUES (?, ?, ?)
		ON CONFLICT(assignment_id) DO UPDATE SET anchor_percent = excluded.anchor_percent, lift_percent = excluded.lift_percent, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')`,
		ctx.AssignmentID, 100.0, lift); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set assignment curve: lift %.6f\n", lift)
	return nil
}

func (a *App) TuneAssignmentCurve(targetRaw string) error {
	ctx := a.context()
	if ctx.AssignmentID == 0 {
		return errors.New("set an assignment first")
	}
	if err := a.ensureDefaultGradesForCurrentAssignment(); err != nil {
		return err
	}
	target, err := parsePositiveFloat(targetRaw, "target average")
	if err != nil {
		return err
	}
	records, err := a.assignmentGradesForPopulation()
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return errors.New("no students found for curve tuning")
	}
	bestAnchor := 100.0
	lowLift, highLift := 0.0, 1.0
	lowAvg := averageCurvedPercent(records, bestAnchor, lowLift)
	highAvg := averageCurvedPercent(records, bestAnchor, highLift)
	if target > lowAvg+0.0001 || target < highAvg-0.0001 {
		return fmt.Errorf("target average %.4f is unreachable with lift-only curve; reachable range is %.4f to %.4f", target, highAvg, lowAvg)
	}
	for i := 0; i < 80; i++ {
		mid := (lowLift + highLift) / 2
		avg := averageCurvedPercent(records, bestAnchor, mid)
		if avg > target {
			lowLift = mid
		} else {
			highLift = mid
		}
	}
	bestLift := math.Round(highLift*1000000) / 1000000
	bestAvg := averageCurvedPercent(records, bestAnchor, bestLift)
	bestGap := math.Abs(bestAvg - target)
	if bestGap > 0.0001 {
		return fmt.Errorf("target average %.4f is unreachable with lift-only curve; closest is lift %.6f, average %.4f%%", target, bestLift, bestAvg)
	}
	if _, err := a.db.Exec(`
		INSERT INTO assignment_curves(assignment_id, anchor_percent, lift_percent)
		VALUES (?, ?, ?)
		ON CONFLICT(assignment_id) DO UPDATE SET anchor_percent = excluded.anchor_percent, lift_percent = excluded.lift_percent, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')`,
		ctx.AssignmentID, bestAnchor, bestLift); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set assignment curve target %.1f with lift %.6f (average %.4f%%)\n", target, bestLift, bestAvg)
	return nil
}

func parsePositiveFloat(raw, label string) (float64, error) {
	value, err := parseRangeFloat(raw, label, 0, 1000)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be greater than 0", label)
	}
	return value, nil
}

func parseRangeFloat(raw, label string, min, max float64) (float64, error) {
	raw = strings.TrimSpace(strings.TrimSuffix(raw, "%"))
	if raw == "" {
		return 0, fmt.Errorf("%s cannot be blank", label)
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %s", label, raw)
	}
	if value < min || value > max {
		return 0, fmt.Errorf("%s must be between %.0f and %.0f", label, min, max)
	}
	return value, nil
}

func curvedPercent(rawPercent, anchorPercent, liftPercent float64) float64 {
	if rawPercent <= 0 {
		return 0
	}
	return math.Pow(rawPercent, liftPercent) * math.Pow(100, 1-liftPercent)
}

func normalizeStoredLift(lift float64) float64 {
	switch {
	case lift == 0:
		return 1
	case lift > 1:
		return lift / 100
	default:
		return lift
	}
}

func averageCurvedPercent(records []GradeRecord, anchor, lift float64) float64 {
	total := 0.0
	count := 0
	for _, record := range records {
		if !countsTowardAssignmentAverage(record) {
			continue
		}
		total += recordPercent(record, anchor, lift)
		count++
	}
	if count == 0 {
		return 0
	}
	return total / float64(count)
}

func recordPercent(record GradeRecord, anchor, lift float64) float64 {
	if !record.Score.Valid || record.MaxPoints <= 0 || record.Flags&flagMissing != 0 {
		return 0
	}
	rawPercent := (record.Score.Float64 / float64(record.MaxPoints)) * 100
	return curvedPercent(rawPercent, anchor, lift)
}

func completionPercent(record GradeRecord, passPercent sql.NullFloat64, anchor, lift float64) float64 {
	if !passPercent.Valid || passPercent.Float64 <= 0 {
		return recordPercent(record, anchor, lift)
	}
	if record.Flags&flagMissing != 0 || !record.Score.Valid || record.MaxPoints <= 0 {
		return 0
	}
	if (record.Score.Float64/float64(record.MaxPoints))*100 < passPercent.Float64 {
		return 0
	}
	score := 100.0
	if record.Flags&flagRedo != 0 {
		score -= 10
	}
	if record.Flags&flagLate != 0 {
		score -= 10
	}
	if score < 0 {
		return 0
	}
	return score
}

func effectiveAssignmentPercent(record GradeRecord, passPercent sql.NullFloat64, anchor, lift float64) float64 {
	if passPercent.Valid && passPercent.Float64 > 0 {
		return completionPercent(record, passPercent, anchor, lift)
	}
	percent := recordPercent(record, anchor, lift)
	// Scored raw grades and explicit pass grades behave like completion passes:
	// late and redo each deduct 10%.
	if record.Flags&flagPass != 0 || (record.Score.Valid && record.Flags&flagMissing == 0) {
		if record.Flags&flagPass != 0 {
			percent = 100
		}
		if record.Flags&flagRedo != 0 {
			percent -= 10
		}
		if record.Flags&flagLate != 0 {
			percent -= 10
		}
		if percent < 0 {
			percent = 0
		}
	}
	return percent
}

func (a *App) ShowCategoryScores() error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	students, scope, err := a.studentsForList()
	if err != nil {
		return err
	}
	if len(students) == 0 {
		fmt.Fprintln(a.out, "No students found.")
		return nil
	}
	if scope != "" {
		fmt.Fprintln(a.out, scope)
	}
	rules, err := a.regularCategoryRulesForContext(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	scores, regular, weighted, err := a.categoryGradeBreakdownByStudent(students, rules)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprint(tw, "Student")
	for _, rule := range rules {
		fmt.Fprintf(tw, "\t%s", rule.CategoryName)
	}
	fmt.Fprint(tw, "\tRegular\tFinal")
	fmt.Fprintln(tw)
	for _, student := range students {
		fmt.Fprintf(tw, "%s %s", student.FirstName, student.LastName)
		for _, rule := range rules {
			fmt.Fprintf(tw, "\t%s", scores[student.ID][rule.CategoryID])
		}
		fmt.Fprintf(tw, "\t%s\t%s", regular[student.ID], weighted[student.ID])
		fmt.Fprintln(tw)
	}
	return tw.Flush()
}

type categoryScoreValue struct {
	Percent  float64
	Included bool
}

// categoryScoreValuesByStudent returns numeric category percentages and whether each category is active.
func (a *App) categoryScoreValuesByStudent(students []Student, rules []CategoryRule) (map[int]map[int]categoryScoreValue, error) {
	ctx := a.context()
	rows, err := a.db.Query(`
		SELECT assignments.assignment_id,
		       assignments.category_id,
		       assignments.max_points,
		       COALESCE(assignment_curves.anchor_percent, 100),
		       COALESCE(assignment_curves.lift_percent, 1),
		       COALESCE(assignments.pass_percent, category_grading_policies.default_pass_percent)
		FROM assignments
		LEFT JOIN assignment_curves ON assignment_curves.assignment_id = assignments.assignment_id
		LEFT JOIN category_grading_policies
		  ON category_grading_policies.course_year_id = assignments.course_year_id
		 AND category_grading_policies.term_id = assignments.term_id
		 AND category_grading_policies.category_id = assignments.category_id
		WHERE assignments.course_year_id = ? AND assignments.term_id = ?
		ORDER BY assignments.assignment_id`, ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	assignmentsByCategory := map[int][]AssignmentScoreMeta{}
	for rows.Next() {
		var meta AssignmentScoreMeta
		if err := rows.Scan(&meta.ID, &meta.CategoryID, &meta.MaxPoints, &meta.Anchor, &meta.Lift, &meta.PassPercent); err != nil {
			return nil, err
		}
		assignmentsByCategory[meta.CategoryID] = append(assignmentsByCategory[meta.CategoryID], meta)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	gradeRows, err := a.db.Query(`
		SELECT grades.assignment_id, grades.student_pk, grades.score, grades.flags_bitmask, assignments.max_points, grades.redo_count
		FROM grades
		JOIN assignments ON assignments.assignment_id = grades.assignment_id
		WHERE assignments.course_year_id = ? AND assignments.term_id = ?`, ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return nil, err
	}
	defer gradeRows.Close()

	gradesByStudent := map[int]map[int]GradeRecord{}
	for gradeRows.Next() {
		var assignmentID int
		var record GradeRecord
		if err := gradeRows.Scan(&assignmentID, &record.StudentID, &record.Score, &record.Flags, &record.MaxPoints, &record.RedoCount); err != nil {
			return nil, err
		}
		if _, ok := gradesByStudent[record.StudentID]; !ok {
			gradesByStudent[record.StudentID] = map[int]GradeRecord{}
		}
		gradesByStudent[record.StudentID][assignmentID] = record
	}
	if err := gradeRows.Err(); err != nil {
		return nil, err
	}

	values := map[int]map[int]categoryScoreValue{}
	for _, student := range students {
		values[student.ID] = map[int]categoryScoreValue{}
		for _, rule := range rules {
			score, ok := calculateCategoryScore(rule, assignmentsByCategory[rule.CategoryID], gradesByStudent[student.ID])
			values[student.ID][rule.CategoryID] = categoryScoreValue{Percent: score, Included: ok}
		}
	}
	return values, nil
}

func (a *App) categoryScoresByStudent(students []Student, rules []CategoryRule) (map[int]map[int]string, map[int]string, error) {
	values, _, weighted, err := a.categoryGradeBreakdownByStudent(students, rules)
	return values, weighted, err
}

// categoryGradeBreakdownByStudent formats category percentages and calculates regular and final totals.
func (a *App) categoryGradeBreakdownByStudent(students []Student, rules []CategoryRule) (map[int]map[int]string, map[int]string, map[int]string, error) {
	scores, err := a.categoryScoreValuesByStudent(students, rules)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx := a.context()
	bonuses, err := a.overallBonusesForCourseTerm(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return nil, nil, nil, err
	}

	values := map[int]map[int]string{}
	regular := map[int]string{}
	weighted := map[int]string{}
	for _, student := range students {
		values[student.ID] = map[int]string{}
		bonus := bonuses[student.ID]
		for _, rule := range rules {
			if rule.SchemeKey == "extra-credit" {
				values[student.ID][rule.CategoryID] = overallBonusLabel(bonus)
				continue
			}
			score := scores[student.ID][rule.CategoryID]
			if !score.Included {
				values[student.ID][rule.CategoryID] = ""
				continue
			}
			values[student.ID][rule.CategoryID] = fmt.Sprintf("%.1f%%", score.Percent)
		}
		grade := calculateOverallGrade(rules, scores[student.ID], bonus)
		if grade.RegularWeight > 0 {
			regular[student.ID] = fmt.Sprintf("%.1f%%", grade.RegularTotal)
		} else {
			regular[student.ID] = ""
		}
		if grade.HasGrade {
			weighted[student.ID] = fmt.Sprintf("%.1f%%", grade.Total)
		} else {
			weighted[student.ID] = ""
		}
	}
	return values, regular, weighted, nil
}

// dropCandidate is one counted assignment considered for a drop-lowest rule.
type dropCandidate struct {
	id        int
	maxPoints int
	percent   float64
}

// dropLowestIDs returns the set of assignment IDs to drop: the n lowest by
// effective percent. Ties drop the higher-point assignment first, then the
// lower assignment ID, keeping the choice deterministic. At least one
// candidate is always kept so a category can never be emptied by dropping.
func dropLowestIDs(candidates []dropCandidate, n int) map[int]bool {
	if n <= 0 || len(candidates) <= 1 {
		return nil
	}
	sorted := make([]dropCandidate, len(candidates))
	copy(sorted, candidates)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].percent != sorted[j].percent {
			return sorted[i].percent < sorted[j].percent
		}
		if sorted[i].maxPoints != sorted[j].maxPoints {
			return sorted[i].maxPoints > sorted[j].maxPoints
		}
		return sorted[i].id < sorted[j].id
	})
	dropCount := n
	if dropCount > len(sorted)-1 {
		dropCount = len(sorted) - 1
	}
	dropped := make(map[int]bool, dropCount)
	for _, candidate := range sorted[:dropCount] {
		dropped[candidate.id] = true
	}
	return dropped
}

func calculateCategoryScore(rule CategoryRule, assignments []AssignmentScoreMeta, grades map[int]GradeRecord) (float64, bool) {
	if len(assignments) == 0 {
		return 0, false
	}
	candidates := make([]dropCandidate, 0, len(assignments))
	for _, assignment := range assignments {
		record := grades[assignment.ID]
		record.MaxPoints = assignment.MaxPoints
		if !countsTowardAssignmentAverage(record) {
			continue
		}
		var percent float64
		if rule.SchemeKey == "completion" {
			percent = completionPercent(record, assignment.PassPercent, assignment.Anchor, assignment.Lift)
		} else {
			percent = effectiveAssignmentPercent(record, assignment.PassPercent, assignment.Anchor, assignment.Lift)
		}
		candidates = append(candidates, dropCandidate{id: assignment.ID, maxPoints: assignment.MaxPoints, percent: percent})
	}
	if len(candidates) == 0 {
		return 0, false
	}
	dropped := dropLowestIDs(candidates, rule.DropLowest)
	if rule.SchemeKey == "total-points" {
		sum := 0.0
		maxTotal := 0.0
		for _, candidate := range candidates {
			if dropped[candidate.id] {
				continue
			}
			maxTotal += float64(candidate.maxPoints)
			sum += (candidate.percent / 100) * float64(candidate.maxPoints)
		}
		if maxTotal == 0 {
			return 0, false
		}
		return (sum / maxTotal) * 100, true
	}
	total := 0.0
	count := 0
	for _, candidate := range candidates {
		if dropped[candidate.id] {
			continue
		}
		total += candidate.percent
		count++
	}
	if count == 0 {
		return 0, false
	}
	return total / float64(count), true
}

func (a *App) assignmentGradesForPopulation() ([]GradeRecord, error) {
	ctx := a.context()
	students, _, err := a.studentsForList()
	if err != nil {
		return nil, err
	}
	sort.Slice(students, func(i, j int) bool {
		if students[i].LastName == students[j].LastName {
			return students[i].FirstName < students[j].FirstName
		}
		return students[i].LastName < students[j].LastName
	})
	records := make([]GradeRecord, 0, len(students))
	for _, student := range students {
		record, err := a.currentGrade(ctx.AssignmentID, student.ID)
		if err != nil {
			return nil, err
		}
		if record == nil {
			record = &GradeRecord{StudentID: student.ID, Name: student.FirstName + " " + student.LastName}
		}
		records = append(records, *record)
	}
	return records, nil
}
