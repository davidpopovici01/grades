package app

import (
	"database/sql"
	"math"
	"strings"
	"testing"
)

func TestExtraCreditCategoryScore(t *testing.T) {
	assignments := []AssignmentScoreMeta{{ID: 1, MaxPoints: 100, Anchor: 100, Lift: 1}}
	rule := CategoryRule{SchemeKey: "extra-credit"}
	tests := []struct {
		name   string
		grades map[int]GradeRecord
		want   float64
	}{
		{name: "no grade row", grades: nil, want: 100},
		{name: "missing", grades: map[int]GradeRecord{1: {Flags: flagMissing}}, want: 100},
		{name: "below baseline", grades: map[int]GradeRecord{1: {Score: sql.NullFloat64{Float64: 80, Valid: true}}}, want: 100},
		{name: "above baseline", grades: map[int]GradeRecord{1: {Score: sql.NullFloat64{Float64: 110, Valid: true}}}, want: 110},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, included := calculateCategoryScore(rule, assignments, tc.grades)
			if !included || math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("calculateCategoryScore() = %v, %t; want %v, true", got, included, tc.want)
			}
		})
	}
}

func TestExtraCreditPreservesAbove100WithAssignmentPassRate(t *testing.T) {
	record := GradeRecord{Score: sql.NullFloat64{Float64: 110, Valid: true}, MaxPoints: 100}
	passPercent := sql.NullFloat64{Float64: 80, Valid: true}
	if got := effectiveAssignmentPercentForScheme(record, "extra-credit", passPercent, 100, 1); math.Abs(got-110) > 1e-9 {
		t.Fatalf("effectiveAssignmentPercentForScheme() = %v; want 110", got)
	}
}

func TestExtraCreditCategoryAveragesBaselinedAssignments(t *testing.T) {
	assignments := []AssignmentScoreMeta{
		{ID: 1, MaxPoints: 100, Anchor: 100, Lift: 1},
		{ID: 2, MaxPoints: 100, Anchor: 100, Lift: 1},
	}
	grades := map[int]GradeRecord{
		1: {Score: sql.NullFloat64{Float64: 120, Valid: true}},
		2: {Score: sql.NullFloat64{Float64: 80, Valid: true}},
	}
	got, included := calculateCategoryScore(CategoryRule{SchemeKey: "extra-credit"}, assignments, grades)
	if !included || got != 110 {
		t.Fatalf("calculateCategoryScore() = %v, %t; want 110, true", got, included)
	}
}

func TestExtraCreditCategoryWithoutAssignmentsIsInactive(t *testing.T) {
	if got, included := calculateCategoryScore(CategoryRule{SchemeKey: "extra-credit"}, nil, nil); included || got != 0 {
		t.Fatalf("calculateCategoryScore() = %v, %t; want 0, false", got, included)
	}
}

func TestPortalExtraCreditMatchesCLICategoryScore(t *testing.T) {
	rule := CategoryRule{SchemeKey: "extra-credit"}
	assignments := []AssignmentScoreMeta{{ID: 1, MaxPoints: 100, Anchor: 100, Lift: 1}}
	grades := map[int]GradeRecord{1: {Score: sql.NullFloat64{Float64: 110, Valid: true}}}
	items := []portalAssignmentDetail{{
		AssignmentID: 1,
		studentAssignmentDetail: studentAssignmentDetail{
			Anchor: 100,
			Lift:   1,
			Grade:  GradeRecord{Score: sql.NullFloat64{Float64: 110, Valid: true}, MaxPoints: 100},
		},
	}}
	cliScore, cliIncluded := calculateCategoryScore(rule, assignments, grades)
	portalScore, portalIncluded := portalCategoryScore(rule, items)
	if cliScore != portalScore || cliIncluded != portalIncluded {
		t.Fatalf("CLI = %v, %t; portal = %v, %t", cliScore, cliIncluded, portalScore, portalIncluded)
	}
}

func TestPortalExtraCreditWeightedTotalUsesNormalizedWeights(t *testing.T) {
	rules := []CategoryRule{
		{CategoryID: 1, CategoryName: "Exam", WeightPercent: 100, HasWeight: true, SchemeKey: "average"},
		{CategoryID: 2, CategoryName: "Extra Credit", WeightPercent: 5, HasWeight: true, SchemeKey: "extra-credit"},
	}
	tests := []struct {
		name       string
		extraGrade GradeRecord
		want       float64
	}{
		{name: "baseline boosts below 100 regular grade", extraGrade: GradeRecord{Flags: flagMissing, MaxPoints: 100}, want: 8500.0 / 105.0},
		{name: "above 100 earns larger boost", extraGrade: GradeRecord{Score: sql.NullFloat64{Float64: 110, Valid: true}, MaxPoints: 100}, want: 8550.0 / 105.0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			details := []portalAssignmentDetail{
				{AssignmentID: 1, CategoryID: 1, studentAssignmentDetail: studentAssignmentDetail{Anchor: 100, Lift: 1, Grade: GradeRecord{Score: sql.NullFloat64{Float64: 80, Valid: true}, MaxPoints: 100}}},
				{AssignmentID: 2, CategoryID: 2, studentAssignmentDetail: studentAssignmentDetail{SchemeKey: "extra-credit", Anchor: 100, Lift: 1, Grade: tc.extraGrade}},
			}
			categories, total, _, _, _ := portalCategorySnapshots(rules, details)
			if math.Abs(total-tc.want) > 1e-9 {
				t.Fatalf("weighted total = %.12f; want %.12f", total, tc.want)
			}
			if categories[1].WeightLabel != "+5.0% bonus" {
				t.Fatalf("extra-credit weight label = %q", categories[1].WeightLabel)
			}
			if categories[1].ShowInOverview {
				t.Fatal("optional extra-credit category must not produce overview actions")
			}
			tips := portalImprovementTips(details, map[int]bool{1: true, 2: false}, categories, 0)
			for _, tip := range tips {
				if strings.Contains(tip, "Bonus") || strings.Contains(tip, "Extra Credit") {
					t.Fatalf("unexpected optional-work action: %q", tip)
				}
			}
		})
	}
}

func TestAssignmentExportHashIncludesExtraPoints(t *testing.T) {
	meta := assignmentExportMeta{Title: "Extra Credit", MaxPoints: 100}
	regularHash := hashAssignmentExport(meta, nil)
	meta.ExtraPoints = extraCreditExportPoints
	bonusHash := hashAssignmentExport(meta, nil)
	if regularHash == bonusHash {
		t.Fatal("changing extra points must invalidate the export hash")
	}
}
