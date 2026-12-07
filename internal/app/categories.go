package app

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
)

func categoryDefaultShowInOverview(name string) bool {
	switch strings.ToLower(name) {
	case "quiz", "quizzes", "test", "tests", "classwork", "classworks":
		return false
	}
	return true
}

func (r CategoryRule) IsVisibleInOverview() bool {
	if r.ShowInOverview.Valid {
		return r.ShowInOverview.Bool
	}
	return categoryDefaultShowInOverview(r.CategoryName)
}

func (a *App) ListCategories() error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	rules, err := a.regularCategoryRulesForContext(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		fmt.Fprintln(a.out, "No categories configured for the current course and term.")
		return nil
	}
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Category\tWeight\tScoring\tDefault pass\tDrop lowest\tOverview")
	for _, rule := range rules {
		weightLabel := categoryWeightLabel(rule)
		if weightLabel == "" {
			weightLabel = "unweighted"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", rule.CategoryName, weightLabel, categoryScoringLabel(rule), passPercentLabel(rule.DefaultPassPercent, true), dropLowestLabel(rule.DropLowest), categoryOverviewLabel(rule))
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	regularWeight, bonusWeight, err := a.categoryWeightTotals(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	a.printCategoryWeightTotals(regularWeight, bonusWeight)
	return nil
}

func (a *App) SetCategoryWeight(value, rawWeight string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	categoryID, categoryName, err := a.resolveCategoryInteractive(value)
	if err != nil {
		return err
	}
	weight, err := parseWeight(rawWeight)
	if err != nil {
		return err
	}
	schemeID, err := a.ensureCourseTermScheme(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	if _, err := a.db.Exec(`
		INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent)
		VALUES (?, ?, ?)
		ON CONFLICT(scheme_id, category_id) DO UPDATE SET weight_percent = excluded.weight_percent`,
		schemeID, categoryID, weight); err != nil {
		return err
	}
	regularWeight, bonusWeight, err := a.categoryWeightTotals(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set category weight: %s = %.1f%%\n", categoryName, weight)
	a.printCategoryWeightTotals(regularWeight, bonusWeight)
	if regularWeight > 100 {
		fmt.Fprintln(a.out, "Warning: regular category weights are over 100%.")
	}
	return nil
}

func (a *App) SetCategoryPassRate(value, raw string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	categoryID, categoryName, err := a.resolveCategoryInteractive(value)
	if err != nil {
		return err
	}
	passPercent, schemeKey, err := parsePassRateSetting(raw)
	if err != nil {
		return err
	}
	if err := a.upsertCategoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID, schemeKey, passPercent); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Set category pass rate: %s = %s\n", categoryName, passPercentLabel(passPercent, false))
	return nil
}

func (a *App) upsertCategoryShowInOverview(courseYearID, termID, categoryID int, visible bool) error {
	showValue := 0
	if visible {
		showValue = 1
	}
	_, err := a.db.Exec(`
		INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent, show_in_overview)
		VALUES (?, ?, ?, 'average', NULL, ?)
		ON CONFLICT(course_year_id, term_id, category_id) DO UPDATE
		SET show_in_overview = excluded.show_in_overview`,
		courseYearID, termID, categoryID, showValue)
	return err
}

func (a *App) upsertCategoryDropLowest(courseYearID, termID, categoryID, n int) error {
	_, err := a.db.Exec(`
		INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent, drop_lowest)
		VALUES (?, ?, ?, 'average', NULL, ?)
		ON CONFLICT(course_year_id, term_id, category_id) DO UPDATE
		SET drop_lowest = excluded.drop_lowest`,
		courseYearID, termID, categoryID, n)
	return err
}

func (a *App) SetCategoryDropLowest(value, raw string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	categoryID, categoryName, err := a.resolveCategoryInteractive(value)
	if err != nil {
		return err
	}
	n, err := parseDropLowestSetting(raw)
	if err != nil {
		return err
	}
	if err := a.upsertCategoryDropLowest(ctx.CourseYearID, ctx.TermID, categoryID, n); err != nil {
		return err
	}
	if n == 0 {
		fmt.Fprintf(a.out, "Set drop lowest: %s = off\n", categoryName)
	} else {
		fmt.Fprintf(a.out, "Set drop lowest: %s = %d\n", categoryName, n)
	}
	return nil
}

func parseDropLowestSetting(raw string) (int, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch raw {
	case "", "off", "none", "no":
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid drop lowest: %s", raw)
	}
	if n < 0 {
		return 0, errors.New("drop lowest must be 0 or greater")
	}
	return n, nil
}

func dropLowestLabel(n int) string {
	if n <= 0 {
		return "—"
	}
	return strconv.Itoa(n)
}

func (a *App) SetCategoryShowInOverview(value string, visible bool) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	categoryID, categoryName, err := a.resolveCategoryInteractive(value)
	if err != nil {
		return err
	}
	if err := a.upsertCategoryShowInOverview(ctx.CourseYearID, ctx.TermID, categoryID, visible); err != nil {
		return err
	}
	state := "hidden"
	if visible {
		state = "visible"
	}
	fmt.Fprintf(a.out, "Set category overview visibility: %s = %s\n", categoryName, state)
	return nil
}

func parseWeight(raw string) (float64, error) {
	raw = strings.TrimSpace(strings.TrimSuffix(raw, "%"))
	if raw == "" {
		return 0, errors.New("weight cannot be blank")
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid weight: %s", raw)
	}
	if value < 0 || value > 100 {
		return 0, errors.New("weight must be between 0 and 100")
	}
	return value, nil
}

func (a *App) ensureCourseTermScheme(courseYearID, termID int) (int, error) {
	var schemeID sql.NullInt64
	err := a.db.QueryRow(`
		SELECT scheme_id
		FROM course_year_terms
		WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID).Scan(&schemeID)
	if err == nil && schemeID.Valid {
		return int(schemeID.Int64), nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	var courseName string
	if err := a.db.QueryRow(`SELECT name FROM course_years WHERE course_year_id = ?`, courseYearID).Scan(&courseName); err != nil {
		return 0, err
	}
	var termName string
	if err := a.db.QueryRow(`SELECT name FROM terms WHERE term_id = ?`, termID).Scan(&termName); err != nil {
		return 0, err
	}
	name := normalizeSpaces(courseName + " " + termName)
	// The name is globally unique, so a new year of the same course with the
	// same term name (or a course-year named without a year suffix) would
	// collide with the old scheme. Suffix with the course-year id to keep
	// schemes separate per course-year.
	var taken int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM category_schemes WHERE name = ?`, name).Scan(&taken); err != nil {
		return 0, err
	}
	if taken > 0 {
		name = fmt.Sprintf("%s (cy%d)", name, courseYearID)
	}
	res, err := a.db.Exec(`INSERT INTO category_schemes(name) VALUES (?)`, name)
	if err != nil {
		return 0, err
	}
	lastID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	scheme := int(lastID)
	_, err = a.db.Exec(`
		INSERT INTO course_year_terms(course_year_id, term_id, scheme_id)
		VALUES (?, ?, ?)
		ON CONFLICT(course_year_id, term_id) DO UPDATE SET scheme_id = excluded.scheme_id`,
		courseYearID, termID, scheme)
	if err != nil {
		return 0, err
	}
	return scheme, nil
}

func (a *App) categoryWeightTotals(courseYearID, termID int) (float64, float64, error) {
	var regularWeight, bonusWeight float64
	if err := a.db.QueryRow(`
		SELECT COALESCE(SUM(CASE WHEN COALESCE(category_grading_policies.scheme_key, 'average') = 'extra-credit' THEN 0 ELSE category_scheme_weights.weight_percent END), 0),
		       COALESCE(SUM(CASE WHEN COALESCE(category_grading_policies.scheme_key, 'average') = 'extra-credit' THEN category_scheme_weights.weight_percent ELSE 0 END), 0)
		FROM course_year_terms
		JOIN category_scheme_weights ON category_scheme_weights.scheme_id = course_year_terms.scheme_id
		LEFT JOIN category_grading_policies
		  ON category_grading_policies.course_year_id = course_year_terms.course_year_id
		 AND category_grading_policies.term_id = course_year_terms.term_id
		 AND category_grading_policies.category_id = category_scheme_weights.category_id
		WHERE course_year_terms.course_year_id = ? AND course_year_terms.term_id = ?`,
		courseYearID, termID).Scan(&regularWeight, &bonusWeight); err != nil {
		return 0, 0, err
	}
	return regularWeight, bonusWeight, nil
}

func (a *App) printCategoryWeightTotals(regularWeight, _ float64) {
	fmt.Fprintf(a.out, "Total weight:\t%.1f%%\n", regularWeight)
}

func (a *App) categoryPolicy(courseYearID, termID, categoryID int) (CategoryRule, bool, error) {
	var rule CategoryRule
	err := a.db.QueryRow(`
		SELECT category_id, name
		FROM categories
		WHERE category_id = ?`, categoryID).Scan(&rule.CategoryID, &rule.CategoryName)
	if err != nil {
		return CategoryRule{}, false, err
	}
	err = a.db.QueryRow(`
		SELECT scheme_key, default_pass_percent, show_in_overview
		FROM category_grading_policies
		WHERE course_year_id = ? AND term_id = ? AND category_id = ?`, courseYearID, termID, categoryID).
		Scan(&rule.SchemeKey, &rule.DefaultPassPercent, &rule.ShowInOverview)
	if errors.Is(err, sql.ErrNoRows) {
		rule.SchemeKey = "average"
		return rule, false, nil
	}
	if err != nil {
		return CategoryRule{}, false, err
	}
	return rule, true, nil
}

func (a *App) upsertCategoryPolicy(courseYearID, termID, categoryID int, schemeKey string, passPercent sql.NullFloat64) error {
	_, err := a.db.Exec(`
		INSERT INTO category_grading_policies(course_year_id, term_id, category_id, scheme_key, default_pass_percent)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(course_year_id, term_id, category_id) DO UPDATE
		SET scheme_key = excluded.scheme_key,
		    default_pass_percent = excluded.default_pass_percent`,
		courseYearID, termID, categoryID, schemeKey, nullablePassRateValue(passPercent))
	return err
}

func parsePassRateSetting(raw string) (sql.NullFloat64, string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch raw {
	case "", "inherit", "default":
		return sql.NullFloat64{}, "completion", nil
	case "raw", "none", "off":
		return sql.NullFloat64{Float64: 0, Valid: true}, "average", nil
	}
	value, err := parseRangeFloat(raw, "pass rate", 1, 100)
	if err != nil {
		return sql.NullFloat64{}, "", err
	}
	return sql.NullFloat64{Float64: value, Valid: true}, "completion", nil
}

func parseShowInOverviewSetting(raw string) (bool, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch raw {
	case "true", "1", "yes", "visible", "show":
		return true, nil
	case "false", "0", "no", "hidden", "hide":
		return false, nil
	}
	return false, fmt.Errorf("invalid overview visibility: %s", raw)
}

func passPercentLabel(value sql.NullFloat64, defaulted bool) string {
	if !value.Valid {
		if defaulted {
			return "(none)"
		}
		return "category default"
	}
	if value.Float64 <= 0 {
		return "raw"
	}
	return fmt.Sprintf("%.1f%%", value.Float64)
}

func categoryScoringLabel(rule CategoryRule) string {
	switch rule.SchemeKey {
	case "completion":
		if rule.DefaultPassPercent.Valid && rule.DefaultPassPercent.Float64 > 0 {
			return "Pass-rate"
		}
		return "Raw average"
	case "total-points":
		return "Total points"
	case "extra-credit":
		return "Extra credit"
	default:
		return "Raw average"
	}
}

func categoryWeightLabel(rule CategoryRule) string {
	if !rule.HasWeight {
		return ""
	}
	if rule.SchemeKey == "extra-credit" {
		return fmt.Sprintf("PS weight %.1f%%", rule.WeightPercent)
	}
	return fmt.Sprintf("%.1f%%", rule.WeightPercent)
}

func categoryOverviewLabel(rule CategoryRule) string {
	visible := rule.IsVisibleInOverview()
	if rule.ShowInOverview.Valid {
		if visible {
			return "visible"
		}
		return "hidden"
	}
	if visible {
		return "visible (default)"
	}
	return "hidden (default)"
}

func nullablePassRateValue(value sql.NullFloat64) any {
	if !value.Valid {
		return nil
	}
	return value.Float64
}

func (a *App) ImportCategories(file string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return err
	}
	if len(rows) < 2 {
		return errors.New("category import file is empty")
	}

	headers := map[string]int{}
	for idx, header := range rows[0] {
		headers[normalizedCSVHeader(header)] = idx
	}
	if _, ok := headers["category"]; !ok {
		return errors.New("missing column: category")
	}

	imported := 0
	for rowIndex, row := range rows[1:] {
		if isSkippedImportRow(row) {
			continue
		}
		record, err := categoryImportRecordFromRow(headers, row)
		if err != nil {
			return fmt.Errorf("row %d: %w", rowIndex+2, err)
		}
		categoryID, err := a.ensureCategory(record.Category)
		if err != nil {
			return err
		}
		if record.Scheme != "" {
			scheme, err := resolveGradingScheme(record.Scheme)
			if err != nil {
				return fmt.Errorf("row %d: %w", rowIndex+2, err)
			}
			rule, exists, err := a.categoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID)
			if err != nil {
				return err
			}
			passPercent := rule.DefaultPassPercent
			if scheme.Key != "completion" {
				passPercent = sql.NullFloat64{Float64: 0, Valid: true}
			} else if !exists && !passPercent.Valid {
				passPercent = sql.NullFloat64{Float64: 80, Valid: true}
			}
			if err := a.upsertCategoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID, scheme.Key, passPercent); err != nil {
				return err
			}
		}
		if record.PassRate != nil {
			passPercent, schemeKey, err := parsePassRateSetting(*record.PassRate)
			if err != nil {
				return fmt.Errorf("row %d: %w", rowIndex+2, err)
			}
			rule, exists, err := a.categoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID)
			if err != nil {
				return err
			}
			if !exists && record.Scheme == "" && schemeKey == "completion" && !passPercent.Valid {
				passPercent = sql.NullFloat64{Float64: 80, Valid: true}
			}
			if rule.SchemeKey != "" {
				schemeKey = rule.SchemeKey
			}
			if err := a.upsertCategoryPolicy(ctx.CourseYearID, ctx.TermID, categoryID, schemeKey, passPercent); err != nil {
				return err
			}
		}
		if record.Weight != nil {
			weight, err := parseWeight(*record.Weight)
			if err != nil {
				return fmt.Errorf("row %d: %w", rowIndex+2, err)
			}
			schemeID, err := a.ensureCourseTermScheme(ctx.CourseYearID, ctx.TermID)
			if err != nil {
				return err
			}
			if _, err := a.db.Exec(`
				INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent)
				VALUES (?, ?, ?)
				ON CONFLICT(scheme_id, category_id) DO UPDATE SET weight_percent = excluded.weight_percent`,
				schemeID, categoryID, weight); err != nil {
				return err
			}
		}
		if record.ShowInOverview != nil {
			visible, err := parseShowInOverviewSetting(*record.ShowInOverview)
			if err != nil {
				return fmt.Errorf("row %d: %w", rowIndex+2, err)
			}
			if err := a.upsertCategoryShowInOverview(ctx.CourseYearID, ctx.TermID, categoryID, visible); err != nil {
				return err
			}
		}
		if record.DropLowest != nil {
			n, err := parseDropLowestSetting(*record.DropLowest)
			if err != nil {
				return fmt.Errorf("row %d: %w", rowIndex+2, err)
			}
			if err := a.upsertCategoryDropLowest(ctx.CourseYearID, ctx.TermID, categoryID, n); err != nil {
				return err
			}
		}
		imported++
	}
	fmt.Fprintf(a.out, "Imported %d category row(s)\n", imported)
	return nil
}

func (a *App) RunCategoryImportWizard() error {
	defaultFile := filepath.Join(a.homeDir, "categories_setup.csv")
	defaultExists := true
	if _, err := os.Stat(defaultFile); os.IsNotExist(err) {
		defaultExists = false
	} else if err != nil {
		return err
	}

	action, err := a.promptFileImportAction("categories", defaultExists)
	if err != nil {
		return err
	}

	switch action {
	case "import-default":
		if !defaultExists {
			fmt.Fprintf(a.out, "Default category file not found: %s\n", defaultFile)
			return a.WriteCategorySetupCSV(defaultFile)
		}
		return a.ImportCategoriesWithGuidance(defaultFile)
	case "create-default":
		if !defaultExists {
			fmt.Fprintf(a.out, "Default category file not found: %s\n", defaultFile)
		}
		return a.WriteCategorySetupCSV(defaultFile)
	default:
		file, err := a.promptPath("Category CSV file path")
		if err != nil {
			return err
		}
		if file == "" {
			fmt.Fprintf(a.out, "Default category file not found: %s\n", defaultFile)
			return a.WriteCategorySetupCSV(defaultFile)
		}
		if _, err := os.Stat(file); err == nil {
			return a.ImportCategoriesWithGuidance(file)
		}
		fmt.Fprintf(a.out, "Category file not found: %s\n", file)
		return a.WriteCategorySetupCSV(file)
	}
}

func (a *App) ImportCategoriesWithGuidance(file string) error {
	if err := a.ImportCategories(file); err != nil {
		if openErr := openFile(file); openErr == nil {
			fmt.Fprintf(a.out, "Import failed. Opened %s so you can fix it.\n", file)
		} else {
			fmt.Fprintf(a.out, "Import failed. Could not open %s automatically: %v\n", file, openErr)
		}
		return fmt.Errorf("%w\nFix the CSV and run `grades categories import` again", err)
	}
	return nil
}

func (a *App) WriteCategorySetupCSV(file string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}
	if strings.TrimSpace(file) == "" {
		file = filepath.Join(a.homeDir, "categories_setup.csv")
	}

	rows, err := a.categorySetupRows()
	if err != nil {
		return err
	}
	f, err := os.Create(file)
	if err != nil {
		return rosterTemplateWriteError(file, err)
	}
	defer f.Close()

	writer := csv.NewWriter(f)
	data := [][]string{
		{"category", "weight", "scheme", "pass_rate", "show_in_overview", "drop_lowest"},
		{"# example row - importer ignores rows whose first cell starts with #", "40", "completion", "80", "true", "1"},
	}
	data = append(data, rows...)
	for _, row := range data {
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	if err := openFile(file); err != nil {
		fmt.Fprintf(a.out, "Created category setup CSV: %s\n", file)
		fmt.Fprintf(a.out, "Could not open it automatically: %v\n", err)
		return nil
	}
	fmt.Fprintf(a.out, "Created category setup CSV: %s\n", file)
	fmt.Fprintln(a.out, "Opened category setup CSV.")
	return nil
}

func (a *App) categorySetupRows() ([][]string, error) {
	ctx := a.context()
	rules, err := a.regularCategoryRulesForContext(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return nil, err
	}
	out := make([][]string, 0, len(rules))
	for _, rule := range rules {
		weight := ""
		if rule.HasWeight {
			weight = fmt.Sprintf("%.1f", rule.WeightPercent)
		}
		showInOverview := ""
		if rule.ShowInOverview.Valid {
			if rule.ShowInOverview.Bool {
				showInOverview = "true"
			} else {
				showInOverview = "false"
			}
		}
		dropLowest := ""
		if rule.DropLowest > 0 {
			dropLowest = strconv.Itoa(rule.DropLowest)
		}
		out = append(out, []string{
			rule.CategoryName,
			weight,
			rule.SchemeKey,
			exportPassPercent(rule.DefaultPassPercent),
			showInOverview,
			dropLowest,
		})
	}
	return out, nil
}

type categoryImportRecord struct {
	Category       string
	Weight         *string
	Scheme         string
	PassRate       *string
	ShowInOverview *string
	DropLowest     *string
}

func categoryImportRecordFromRow(headers map[string]int, row []string) (categoryImportRecord, error) {
	get := func(key string) string {
		idx, ok := headers[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return normalizeSpaces(row[idx])
	}
	record := categoryImportRecord{
		Category: get("category"),
		Scheme:   get("scheme"),
	}
	if record.Category == "" {
		return categoryImportRecord{}, errors.New("category cannot be blank")
	}
	if raw := get("weight"); raw != "" {
		record.Weight = &raw
	}
	if raw := get("pass_rate"); raw != "" {
		record.PassRate = &raw
	}
	if raw := get("show_in_overview"); raw != "" {
		record.ShowInOverview = &raw
	}
	if raw := get("visible"); raw != "" && record.ShowInOverview == nil {
		record.ShowInOverview = &raw
	}
	if raw := get("drop_lowest"); raw != "" {
		record.DropLowest = &raw
	}
	return record, nil
}

func exportPassPercent(value sql.NullFloat64) string {
	if !value.Valid {
		return ""
	}
	if value.Float64 <= 0 {
		return "raw"
	}
	return fmt.Sprintf("%.1f", value.Float64)
}

// CopyCategoriesFromYear copies the category setup — schemes, pass rates,
// overview visibility, and weights — from another course-year into the current
// course-year and term. With no name it picks the most recent other
// course-year of the same course (typically the previous year).
func (a *App) CopyCategoriesFromYear(name string) error {
	ctx := a.context()
	if ctx.TermID == 0 || ctx.CourseYearID == 0 {
		return errors.New("set year, term, and course first")
	}

	var srcID int
	var srcName string
	if strings.TrimSpace(name) != "" {
		id, display, err := a.lookupCourseYear(name, "")
		if err != nil {
			return err
		}
		srcID, srcName = id, display
	} else {
		err := a.db.QueryRow(`
			SELECT course_year_id, name FROM course_years
			WHERE course_id = (SELECT course_id FROM course_years WHERE course_year_id = ?)
				AND course_year_id != ?
			ORDER BY course_year_id DESC LIMIT 1`, ctx.CourseYearID, ctx.CourseYearID).Scan(&srcID, &srcName)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("no other course-year of this course to copy from")
		}
		if err != nil {
			return err
		}
	}
	if srcID == ctx.CourseYearID {
		return errors.New("cannot copy from the current course-year")
	}

	type policyRow struct {
		categoryID int
		schemeKey  string
		pass       sql.NullFloat64
		show       sql.NullBool
		dropLowest int
	}
	rows, err := a.db.Query(`
		SELECT category_id, scheme_key, default_pass_percent, show_in_overview, drop_lowest
		FROM category_grading_policies
		WHERE course_year_id = ? AND term_id = ?`, srcID, ctx.TermID)
	if err != nil {
		return err
	}
	policies := []policyRow{}
	for rows.Next() {
		var p policyRow
		if err := rows.Scan(&p.categoryID, &p.schemeKey, &p.pass, &p.show, &p.dropLowest); err != nil {
			rows.Close()
			return err
		}
		policies = append(policies, p)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	var srcSchemeID sql.NullInt64
	if err := a.db.QueryRow(`
		SELECT scheme_id FROM course_year_terms
		WHERE course_year_id = ? AND term_id = ?`, srcID, ctx.TermID).Scan(&srcSchemeID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if len(policies) == 0 && !srcSchemeID.Valid {
		return fmt.Errorf("%s has no category setup for the current term", srcName)
	}

	for _, p := range policies {
		if err := a.upsertCategoryPolicy(ctx.CourseYearID, ctx.TermID, p.categoryID, p.schemeKey, p.pass); err != nil {
			return err
		}
		if p.show.Valid {
			if err := a.upsertCategoryShowInOverview(ctx.CourseYearID, ctx.TermID, p.categoryID, p.show.Bool); err != nil {
				return err
			}
		}
		if p.dropLowest > 0 {
			if err := a.upsertCategoryDropLowest(ctx.CourseYearID, ctx.TermID, p.categoryID, p.dropLowest); err != nil {
				return err
			}
		}
	}

	weightsCopied := 0
	if srcSchemeID.Valid {
		weightRows, err := a.db.Query(`
			SELECT category_id, weight_percent FROM category_scheme_weights WHERE scheme_id = ?`, srcSchemeID.Int64)
		if err != nil {
			return err
		}
		type weightRow struct {
			categoryID int
			weight     float64
		}
		weights := []weightRow{}
		for weightRows.Next() {
			var w weightRow
			if err := weightRows.Scan(&w.categoryID, &w.weight); err != nil {
				weightRows.Close()
				return err
			}
			weights = append(weights, w)
		}
		if err := weightRows.Close(); err != nil {
			return err
		}
		if len(weights) > 0 {
			schemeID, err := a.ensureCourseTermScheme(ctx.CourseYearID, ctx.TermID)
			if err != nil {
				return err
			}
			for _, w := range weights {
				if _, err := a.db.Exec(`
					INSERT INTO category_scheme_weights(scheme_id, category_id, weight_percent)
					VALUES (?, ?, ?)
					ON CONFLICT(scheme_id, category_id) DO UPDATE SET weight_percent = excluded.weight_percent`,
					schemeID, w.categoryID, w.weight); err != nil {
					return err
				}
				weightsCopied++
			}
		}
	}

	extraCreditEnabled, err := a.extraCreditEnabled(srcID, ctx.TermID)
	if err != nil {
		return err
	}
	enabledValue := 0
	if extraCreditEnabled {
		enabledValue = 1
	}
	if _, err := a.db.Exec(`
		INSERT INTO extra_credit_settings(course_year_id, term_id, enabled, updated_at)
		VALUES (?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		ON CONFLICT(course_year_id, term_id) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at`, ctx.CourseYearID, ctx.TermID, enabledValue); err != nil {
		return err
	}

	fmt.Fprintf(a.out, "Copied %d category policies and %d weights from %s.\n", len(policies), weightsCopied, srcName)
	regularWeight, bonusWeight, err := a.categoryWeightTotals(ctx.CourseYearID, ctx.TermID)
	if err != nil {
		return err
	}
	a.printCategoryWeightTotals(regularWeight, bonusWeight)
	return nil
}
