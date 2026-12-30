package finance

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

const (
	maxReportRows    = 300
	maxReportColumns = 12
)

// Report is the definition of a statement, shared by all companies.
type Report struct {
	ID        int32           `json:"id"`
	Name      string          `json:"name"`
	Statement string          `json:"statement"` // balance, income, cash or equity
	Standard  bool            `json:"standard"`  // can be copied, but not changed
	Versions  []ReportVersion `json:"versions"`  // newest first
}

// ReportVersion is one state of a definition. Only a draft can change.
type ReportVersion struct {
	Version int32     `json:"version"`
	Status  string    `json:"status"` // draft, active or retired
	SavedAt time.Time `json:"savedAt"`
	SavedBy string    `json:"savedBy"` // empty for a standard statement
}

// Layout is what a version says: its rows, its columns and what proves it right.
type Layout struct {
	Rows    []ReportRow    `json:"rows"`
	Columns []ReportColumn `json:"columns"`
	Proof   ReportProof    `json:"proof"`
}

// ReportRow is a heading, an amount of accounts or a formula.
type ReportRow struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Type  string `json:"type"` // heading, accounts or formula
	// Accounts: those that fit each list that is not empty.
	Categories []int32  `json:"categories"` // with everything inside them
	Kinds      []string `json:"kinds"`
	CashFlow   []string `json:"cashFlow"`
	Measure    string   `json:"measure"` // which amount of the accounts
	Reverse    bool     `json:"reverse"` // show a credit as a positive amount
	Split      bool     `json:"split"`   // show each category as its own line
	Memo       bool     `json:"memo"`    // leave it out of the check of accounts

	Formula string `json:"formula"` // with codes of other rows
	Percent bool   `json:"percent"`

	Hidden  bool   `json:"hidden"`
	HideNil bool   `json:"hideNil"`
	Style   string `json:"style"` // empty, subtotal or total
}

// ReportColumn is a stretch of time that follows from the chosen period, or a formula.
type ReportColumn struct {
	Code    string `json:"code"`
	Label   string `json:"label"`   // empty: made from the dates
	Period  string `json:"period"`  // one of columnPeriods, or empty for a formula
	Formula string `json:"formula"` // with codes of other columns
	Percent bool   `json:"percent"`
}

// ReportProof is two formulas with row codes that are always equal when the statement is right.
type ReportProof struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

const (
	measureMovement = "movement"      // posted between the first and the last day
	measureOpening  = "opening"       // everything before the first day
	measureClosing  = "closing"       // everything up to the last day
	measureThisYear = "this_year"     // since the fiscal year began, up to the last day
	measureEarlier  = "earlier_years" // everything before the fiscal year began
)

var (
	statements    = []string{"balance", "income", "cash", "equity"}
	measures      = []string{measureMovement, measureOpening, measureClosing, measureThisYear, measureEarlier}
	columnPeriods = []string{"period", "previous", "year_to_date", "period_last_year", "last_year_to_date", "last_year", "twelve_months"}
	reportCode    = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,29}$`)
)

// Definition is one version with its layout, and what is wrong with it.
type Definition struct {
	ID        int32           `json:"id"`
	Name      string          `json:"name"`
	Statement string          `json:"statement"`
	Standard  bool            `json:"standard"`
	Version   int32           `json:"version"`
	Status    string          `json:"status"`
	Revision  int32           `json:"revision"`
	Layout    Layout          `json:"layout"`
	Problems  []ReportProblem `json:"problems"`
}

// Reports lists the definitions. Drafts are only for those who may change them.
func Reports(s *access.Session) ([]Report, error) {
	q := queries(s)
	rows, err := q.ListReports(s.Context())
	if err != nil {
		return nil, err
	}
	versions, err := q.ListReportVersions(s.Context())
	if err != nil {
		return nil, err
	}
	manages, list := managesReports(s), []Report{}
	for _, r := range rows {
		one := Report{r.ReportID, r.Name, r.Statement, r.IsStandard, []ReportVersion{}}
		for _, v := range versions {
			if v.ReportID == r.ReportID && (manages || v.Status != "draft") {
				one.Versions = append(one.Versions, ReportVersion{v.Version, v.Status, v.SavedAt.Time, v.SavedBy})
			}
		}
		if len(one.Versions) > 0 {
			list = append(list, one)
		}
	}
	return list, nil
}

func managesReports(s *access.Session) bool { return s.Can(access.ManageReports, access.Place{}) }

// OpenReport returns a version of a definition, or the one in use.
func OpenReport(s *access.Session, id int32, version *int32) (Definition, error) {
	d, err := readDefinition(s, id, version)
	if err != nil {
		return d, err
	}
	d.Problems, err = checkEverywhere(s, d)
	return d, err
}

func readDefinition(s *access.Session, id int32, version *int32) (Definition, error) {
	q := queries(s)
	r, err := q.GetReport(s.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Definition{}, errNoReport
	}
	if err != nil {
		return Definition{}, err
	}
	v, err := q.GetReportVersion(s.Context(), financedb.GetReportVersionParams{ReportID: id, Version: version})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.Status == "draft" && !managesReports(s)) {
		if version == nil {
			return Definition{}, access.Refuse(access.NotFound, "The statement %s is not in use. Choose another one.", r.Name)
		}
		return Definition{}, access.Refuse(access.NotFound, "This version does not exist.")
	}
	if err != nil {
		return Definition{}, err
	}
	d := Definition{ID: id, Name: r.Name, Statement: r.Statement, Standard: r.IsStandard, Version: v.Version, Status: v.Status, Revision: v.Revision,
		Problems: []ReportProblem{}}
	if err := json.Unmarshal(v.Layout, &d.Layout); err != nil {
		return Definition{}, fmt.Errorf("read version %d of report %d: %w", v.Version, id, err)
	}
	for i := range d.Layout.Rows { // so that the page always gets lists
		row := &d.Layout.Rows[i]
		row.Categories, row.Kinds, row.CashFlow = append([]int32{}, row.Categories...), append([]string{}, row.Kinds...), append([]string{}, row.CashFlow...)
	}
	return d, nil
}

var errNoReport = access.Refuse(access.NotFound, "This statement does not exist.")

// ReportCopy says what to copy, and the name of the new definition.
type ReportCopy struct {
	Name     string `json:"name"`
	ReportID int32  `json:"reportId"`
	Version  *int32 `json:"version"` // empty: the one in use
}

// ReportRef names a version of a definition.
type ReportRef struct {
	ID      int32 `json:"id"`
	Version int32 `json:"version"`
}

// CopyReport starts a new definition as a draft.
func CopyReport(s *access.Session, in ReportCopy) (ReportRef, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return ReportRef{}, err
	}
	from, err := readDefinition(s, in.ReportID, in.Version)
	if err != nil {
		return ReportRef{}, err
	}
	id, err := queries(s).AddReport(s.Context(), financedb.AddReportParams{Name: name, Statement: from.Statement})
	if err != nil {
		return ReportRef{}, explainReport(err)
	}
	version, err := addReportDraft(s, id, from.Layout)
	if err != nil {
		return ReportRef{}, err
	}
	return ReportRef{id, version}, s.Record("report.added", "%s, copied from version %d of %s", name, from.Version, from.Name)
}

func explainReport(err error) error {
	return explain(err, map[string]string{
		"reports_name":               "Another statement has this name.",
		"report_categories_category": "A category of a row does not exist any more. Reload the page and choose another one.",
	})
}

func addReportDraft(s *access.Session, id int32, layout Layout) (int32, error) {
	text, err := json.Marshal(layout)
	if err != nil {
		return 0, err
	}
	version, err := queries(s).AddReportDraft(s.Context(), financedb.AddReportDraftParams{ReportID: id, Layout: text, UserID: s.User()})
	if err != nil {
		return 0, err
	}
	return version, keepCategories(s, id, version, layout)
}

// keepCategories lists the categories of a draft, so that nobody can remove one.
func keepCategories(s *access.Session, id, version int32, layout Layout) error {
	used := []int32{}
	for _, r := range layout.Rows {
		used = append(used, r.Categories...)
	}
	q := queries(s)
	if err := q.DeleteReportCategories(s.Context(), financedb.DeleteReportCategoriesParams{ReportID: id, Version: version}); err != nil {
		return err
	}
	return explainReport(q.AddReportCategories(s.Context(), financedb.AddReportCategoriesParams{ReportID: id, Version: version, CategoryIds: used}))
}

// ReportChange is a changed definition. Version and Revision say what the user started from.
type ReportChange struct {
	Name     string `json:"name"`
	Version  int32  `json:"version"`
	Revision int32  `json:"revision"`
	Layout   Layout `json:"layout"`
}

// SaveReport saves the draft of a definition. A change to a version that was in use starts a new draft.
func SaveReport(s *access.Session, id int32, in ReportChange) (Definition, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return Definition{}, err
	}
	if err := cleanLayout(&in.Layout); err != nil {
		return Definition{}, err
	}
	old, err := reportToChange(s, id, &in.Version)
	if err != nil {
		return Definition{}, err
	}
	q, version := queries(s), in.Version
	if old.Status == "draft" {
		text, err := json.Marshal(in.Layout)
		if err != nil {
			return Definition{}, err
		}
		_, err = q.UpdateReportDraft(s.Context(), financedb.UpdateReportDraftParams{ReportID: id, Version: version, Revision: in.Revision, Layout: text, UserID: s.User()})
		if errors.Is(err, pgx.ErrNoRows) {
			return Definition{}, errReportChanged
		}
		if err != nil {
			return Definition{}, err
		}
		if err := keepCategories(s, id, version, in.Layout); err != nil {
			return Definition{}, err
		}
	} else {
		all, err := Reports(s)
		if err != nil {
			return Definition{}, err
		}
		if all[slices.IndexFunc(all, func(r Report) bool { return r.ID == id })].Versions[0].Status == "draft" {
			return Definition{}, access.Refuse(access.Invalid, "This statement already has a draft. Open that one, or remove it first.")
		}
		if version, err = addReportDraft(s, id, in.Layout); err != nil {
			return Definition{}, err
		}
	}
	if name != old.Name {
		if err := q.RenameReport(s.Context(), financedb.RenameReportParams{ReportID: id, Name: name}); err != nil {
			return Definition{}, explainReport(err)
		}
	}
	if err := s.Record("report.changed", "%s, draft of version %d", name, version); err != nil {
		return Definition{}, err
	}
	return OpenReport(s, id, &version)
}

var errReportChanged = access.Refuse(access.Invalid, "Someone else has changed this draft. Reload the page to see it.")

// reportToChange locks a definition and refuses a standard one.
func reportToChange(s *access.Session, id int32, version *int32) (Definition, error) {
	r, err := queries(s).LockReport(s.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Definition{}, errNoReport
	}
	if err != nil {
		return Definition{}, err
	}
	if r.IsStandard {
		return Definition{}, access.Refuse(access.Invalid, "A standard statement stays as it is. Copy it and change the copy.")
	}
	if version == nil {
		return Definition{ID: id, Name: r.Name}, nil
	}
	return readDefinition(s, id, version)
}

// ActivateReport puts a draft into use, in place of the version before it. An incomplete one is refused.
func ActivateReport(s *access.Session, id int32, in ReportChange) error {
	d, err := reportToChange(s, id, &in.Version)
	if err != nil {
		return err
	}
	if d.Status != "draft" {
		return access.Refuse(access.Invalid, "Only a draft can be put into use. Change this version to make one.")
	}
	if d.Revision != in.Revision {
		return errReportChanged
	}
	if d.Problems, err = checkEverywhere(s, d); err != nil {
		return err
	}
	if len(d.Problems) > 0 {
		words := []string{}
		for _, p := range d.Problems {
			words = append(words, p.String())
		}
		return access.Refuse(access.Invalid, "This statement cannot be used yet. %s", strings.Join(words, " "))
	}
	q := queries(s)
	if _, err := q.RetireReport(s.Context(), id); err != nil {
		return err
	}
	if _, err := q.ActivateReport(s.Context(), financedb.ActivateReportParams{ReportID: id, Version: d.Version}); err != nil {
		return err
	}
	return s.Record("report.used", "%s, version %d", d.Name, d.Version)
}

// RemoveReportDraft throws the draft away, and the definition too when it was never in use.
func RemoveReportDraft(s *access.Session, id int32) error {
	d, err := reportToChange(s, id, nil)
	if err != nil {
		return err
	}
	q := queries(s)
	removed, err := q.DeleteReportDraft(s.Context(), id)
	if err != nil {
		return err
	}
	if removed == 0 {
		return access.Refuse(access.NotFound, "This statement has no draft.")
	}
	if err := q.DeleteReportWithoutVersions(s.Context(), id); err != nil {
		return err
	}
	return s.Record("report.draft_removed", "%s", d.Name)
}

// RetireReport takes a definition out of use. Its versions can still be opened.
func RetireReport(s *access.Session, id int32) error {
	d, err := reportToChange(s, id, nil)
	if err != nil {
		return err
	}
	retired, err := queries(s).RetireReport(s.Context(), id)
	if err != nil {
		return err
	}
	if retired == 0 {
		return access.Refuse(access.Invalid, "This statement is not in use.")
	}
	return s.Record("report.retired", "%s", d.Name)
}

// cleanLayout refuses a layout that cannot be read. One that is only incomplete can be saved as a draft.
func cleanLayout(l *Layout) error {
	if len(l.Rows) == 0 || len(l.Rows) > maxReportRows {
		return access.Refuse(access.Invalid, "A statement has 1 to %d rows.", maxReportRows)
	}
	if len(l.Columns) == 0 || len(l.Columns) > maxReportColumns {
		return access.Refuse(access.Invalid, "A statement has 1 to %d columns.", maxReportColumns)
	}
	rows, columns := map[string][]string{}, map[string][]string{} // the codes that each formula uses
	for i := range l.Rows {
		if err := cleanRow(&l.Rows[i], rows); err != nil {
			return access.Refuse(access.Invalid, "Row %d: %s", i+1, err)
		}
	}
	for i := range l.Columns {
		if err := cleanColumn(&l.Columns[i], columns); err != nil {
			return access.Refuse(access.Invalid, "Column %d: %s", i+1, err)
		}
	}
	for what, uses := range map[string]map[string][]string{"row": rows, "column": columns} {
		if err := checkUses(what, uses); err != nil {
			return err
		}
	}
	for _, r := range l.Rows {
		if r.Type == "heading" {
			for _, other := range l.Rows {
				if slices.Contains(rows[other.Code], r.Code) {
					return access.Refuse(access.Invalid, "%s uses %s, but a heading has no amount.", other.Code, r.Code)
				}
			}
		}
	}
	for _, side := range []*string{&l.Proof.Left, &l.Proof.Right} {
		if *side = strings.TrimSpace(*side); *side == "" {
			continue // a draft may still lack it
		}
		f, err := readFormula(*side)
		if err != nil {
			return access.Refuse(access.Invalid, "Proof: %s.", err)
		}
		for _, code := range f.codes(nil) {
			at := slices.IndexFunc(l.Rows, func(r ReportRow) bool { return r.Code == code })
			if at < 0 || l.Rows[at].Type == "heading" {
				return access.Refuse(access.Invalid, "Proof: there is no amount with the code %s.", code)
			}
		}
	}
	if !slices.ContainsFunc(l.Columns, func(c ReportColumn) bool { return c.Period != "" }) {
		return access.Refuse(access.Invalid, "At least one column needs a period.")
	}
	return nil
}

func cleanRow(r *ReportRow, uses map[string][]string) error {
	if err := cleanCodeAndLabel(&r.Code, &r.Label, uses); err != nil {
		return err
	}
	if r.Label == "" {
		return errors.New("enter a name.")
	}
	if !slices.Contains([]string{"", "subtotal", "total"}, r.Style) {
		return errors.New("this look does not exist.")
	}
	switch r.Type {
	case "heading":
		*r = ReportRow{Code: r.Code, Label: r.Label, Type: r.Type}
	case "accounts":
		if len(r.Categories)+len(r.Kinds)+len(r.CashFlow) == 0 {
			return errors.New("choose at least one category, kind or cash flow class.")
		}
		if len(r.Categories) > 1000 || !allIn(r.Kinds, kinds) || !allIn(r.CashFlow, cashFlowClasses) {
			return errors.New("this kind or cash flow class does not exist.")
		}
		if !slices.Contains(measures, r.Measure) {
			return errors.New("choose which amount to show.")
		}
		r.Formula, r.Percent = "", false
	case "formula":
		f, err := readFormula(r.Formula)
		if err != nil {
			return fmt.Errorf("%w.", err)
		}
		uses[r.Code] = f.codes(nil)
		r.Categories, r.Kinds, r.CashFlow, r.Measure = nil, nil, nil, ""
		r.Reverse, r.Split, r.Memo = false, false, false
	default:
		return errors.New("choose what the row holds.")
	}
	return nil
}

func cleanColumn(c *ReportColumn, uses map[string][]string) error {
	if err := cleanCodeAndLabel(&c.Code, &c.Label, uses); err != nil {
		return err
	}
	if c.Period != "" {
		c.Formula, c.Percent = "", false
		if !slices.Contains(columnPeriods, c.Period) {
			return errors.New("this period does not exist.")
		}
		return nil
	}
	f, err := readFormula(c.Formula)
	if err != nil {
		return fmt.Errorf("%w.", err)
	}
	if c.Label == "" {
		return errors.New("enter a name.")
	}
	uses[c.Code] = f.codes(nil)
	return nil
}

func cleanCodeAndLabel(code, label *string, uses map[string][]string) error {
	*code = strings.ToUpper(strings.TrimSpace(*code))
	if !reportCode.MatchString(*code) {
		return errors.New("use a code of up to 30 letters, digits and low lines, such as NET_SALES.")
	}
	if _, ok := uses[*code]; ok {
		return fmt.Errorf("another one has the code %s.", *code)
	}
	uses[*code] = nil
	text, err := cleanText(*label, 200)
	*label = text
	return err
}

func allIn(list, known []string) bool {
	return !slices.ContainsFunc(list, func(one string) bool { return !slices.Contains(known, one) })
}

// checkUses refuses a formula with an unknown code, or one that needs its own result.
func checkUses(what string, uses map[string][]string) error {
	const (
		busy = 1
		done = 2
	)
	state := map[string]int{}
	var visit func(code string) error
	visit = func(code string) error {
		if state[code] == done {
			return nil
		}
		if state[code] == busy {
			return access.Refuse(access.Invalid, "The formula of the %s %s needs its own result.", what, code)
		}
		state[code] = busy
		for _, next := range uses[code] {
			if _, ok := uses[next]; !ok {
				return access.Refuse(access.Invalid, "The formula of %s uses %s, but no %s has that code.", code, next, what)
			}
			if err := visit(next); err != nil {
				return err
			}
		}
		state[code] = done
		return nil
	}
	codes := []string{}
	for code := range uses {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	for _, code := range codes {
		if err := visit(code); err != nil {
			return err
		}
	}
	return nil
}
