package app

import (
	"database/sql"
	"fmt"
	"math"
)

type legacyExtraCreditCourseTerm struct {
	courseYearID int
	termID       int
}

func (a *App) backfillLegacyExtraCredit() error {
	rows, err := a.db.Query(`
		SELECT category_grading_policies.course_year_id, category_grading_policies.term_id
		FROM category_grading_policies
		LEFT JOIN legacy_extra_credit_backfills
		  ON legacy_extra_credit_backfills.course_year_id = category_grading_policies.course_year_id
		 AND legacy_extra_credit_backfills.term_id = category_grading_policies.term_id
		WHERE category_grading_policies.scheme_key = 'extra-credit'
		  AND legacy_extra_credit_backfills.course_year_id IS NULL
		ORDER BY category_grading_policies.course_year_id, category_grading_policies.term_id`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var contexts []legacyExtraCreditCourseTerm
	for rows.Next() {
		var courseTerm legacyExtraCreditCourseTerm
		if err := rows.Scan(&courseTerm.courseYearID, &courseTerm.termID); err != nil {
			return err
		}
		contexts = append(contexts, courseTerm)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, courseTerm := range contexts {
		if err := a.backfillLegacyExtraCreditCourseTerm(courseTerm.courseYearID, courseTerm.termID); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) backfillLegacyExtraCreditCourseTerm(courseYearID, termID int) error {
	students, _, err := a.categoryExportRoster(termID, courseYearID)
	if err != nil {
		return err
	}
	rules, err := a.categoryRulesForContext(courseYearID, termID)
	if err != nil {
		return err
	}

	previous := a.context()
	a.setContext("context.course_year_id", courseYearID)
	a.setContext("context.term_id", termID)
	scores, err := a.categoryScoreValuesByStudent(students, rules)
	a.setContext("context.course_year_id", previous.CourseYearID)
	a.setContext("context.term_id", previous.TermID)
	if err != nil {
		return err
	}

	bonusSums := map[int]float64{}
	bonusWeights := map[int]float64{}
	for _, rule := range rules {
		if rule.SchemeKey != "extra-credit" || !rule.HasWeight || rule.WeightPercent <= 0 {
			continue
		}
		assignments, err := a.legacyExtraCreditAssignments(courseYearID, termID, rule.CategoryID)
		if err != nil {
			return err
		}
		if len(assignments) == 0 {
			continue
		}
		for _, student := range students {
			grades, err := a.legacyExtraCreditGrades(courseYearID, termID, student.ID, rule.CategoryID)
			if err != nil {
				return err
			}
			score, included := calculateLegacyExtraCreditScore(rule, assignments, grades)
			if !included {
				continue
			}
			bonusSums[student.ID] += score * rule.WeightPercent
			bonusWeights[student.ID] += rule.WeightPercent
		}
	}

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	migrated := 0
	for _, student := range students {
		weight := bonusWeights[student.ID]
		if weight == 0 {
			continue
		}
		regular := calculateOverallGrade(rules, scores[student.ID], 0)
		oldTotal := bonusSums[student.ID] / weight
		if regular.RegularWeight > 0 {
			oldTotal = (regular.RegularWeight*regular.RegularTotal + bonusSums[student.ID]) / (regular.RegularWeight + weight)
		}
		bonus := oldTotal - regular.RegularTotal
		if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
			return fmt.Errorf("legacy extra credit produced an invalid bonus for student %d", student.ID)
		}
		if bonus == 0 {
			continue
		}
		result, err := tx.Exec(`
			INSERT INTO student_overall_bonuses(course_year_id, term_id, student_pk, bonus_points)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(course_year_id, term_id, student_pk) DO NOTHING`, courseYearID, termID, student.ID, bonus)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		migrated += int(changed)
	}
	if _, err := tx.Exec(`INSERT INTO legacy_extra_credit_backfills(course_year_id, term_id) VALUES (?, ?)`, courseYearID, termID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if migrated > 0 {
		fmt.Fprintf(a.out, "Migrated assignment-based extra credit to overall bonuses for %d student(s).\n", migrated)
	}
	return nil
}

func (a *App) legacyExtraCreditAssignments(courseYearID, termID, categoryID int) ([]AssignmentScoreMeta, error) {
	rows, err := a.db.Query(`
		SELECT assignments.assignment_id,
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
		WHERE assignments.course_year_id = ? AND assignments.term_id = ? AND assignments.category_id = ?
		ORDER BY assignments.assignment_id`, courseYearID, termID, categoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var assignments []AssignmentScoreMeta
	for rows.Next() {
		meta := AssignmentScoreMeta{CategoryID: categoryID}
		if err := rows.Scan(&meta.ID, &meta.MaxPoints, &meta.Anchor, &meta.Lift, &meta.PassPercent); err != nil {
			return nil, err
		}
		assignments = append(assignments, meta)
	}
	return assignments, rows.Err()
}

func (a *App) legacyExtraCreditGrades(courseYearID, termID, studentID, categoryID int) (map[int]GradeRecord, error) {
	rows, err := a.db.Query(`
		SELECT grades.assignment_id, grades.score, grades.flags_bitmask, assignments.max_points, grades.redo_count
		FROM grades
		JOIN assignments ON assignments.assignment_id = grades.assignment_id
		WHERE assignments.course_year_id = ? AND assignments.term_id = ? AND assignments.category_id = ? AND grades.student_pk = ?`, courseYearID, termID, categoryID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grades := map[int]GradeRecord{}
	for rows.Next() {
		var assignmentID int
		var record GradeRecord
		if err := rows.Scan(&assignmentID, &record.Score, &record.Flags, &record.MaxPoints, &record.RedoCount); err != nil {
			return nil, err
		}
		grades[assignmentID] = record
	}
	return grades, rows.Err()
}

func calculateLegacyExtraCreditScore(rule CategoryRule, assignments []AssignmentScoreMeta, grades map[int]GradeRecord) (float64, bool) {
	if len(assignments) == 0 {
		return 0, false
	}
	candidates := make([]dropCandidate, 0, len(assignments))
	for _, assignment := range assignments {
		record := grades[assignment.ID]
		record.MaxPoints = assignment.MaxPoints
		raw := sql.NullFloat64{Float64: 0, Valid: true}
		percent := math.Max(100, effectiveAssignmentPercent(record, raw, assignment.Anchor, assignment.Lift))
		candidates = append(candidates, dropCandidate{id: assignment.ID, maxPoints: assignment.MaxPoints, percent: percent})
	}
	dropped := dropLowestIDs(candidates, rule.DropLowest)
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
