package finance

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// StatementQuery says which statement to run, and for what.
type StatementQuery struct {
	ReportID int32
	Version  *int32 // empty: the one in use
	To       string // the last day of a period
	Compare  string // empty: the columns of the definition, or else none, previous, same_last_year or last_year
	Split    *Split
	Only     Only
}

// Split shows one part for each value of a dimension at a level of its tree. The top is level 1.
type Split struct {
	DimensionID int32
	Level       int
}

// Statement is a definition with its figures.
type Statement struct {
	Definition StatementOf       `json:"definition"`
	Problems   []ReportProblem   `json:"problems"` // when there are any and it is not a draft, there are no lines
	Columns    []StatementColumn `json:"columns"`
	Parts      []StatementPart   `json:"parts"` // the first is the total
	Lines      []StatementLine   `json:"lines"`
	// Differences is how far the two sides of the proof are apart, for each part and column.
	Differences [][]*decimal.Decimal `json:"differences"`
	Closed      bool                 `json:"closed"`   // whether the chosen period is closed
	Complete    bool                 `json:"complete"` // false when the user's access is limited
	Compares    []string             `json:"compares"` // what this statement can be compared with
}

// StatementOf names the version that a statement was made with.
type StatementOf struct {
	ID        int32  `json:"id"`
	Name      string `json:"name"`
	Statement string `json:"statement"`
	Version   int32  `json:"version"`
	Status    string `json:"status"`
}

// StatementColumn is a column with its dates. A calculated one has none.
type StatementColumn struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	Calculated bool   `json:"calculated"`
	Percent    bool   `json:"percent"`
	Blank      bool   `json:"blank"` // the company has no periods for it
	From       string `json:"from"`
	To         string `json:"to"`
	YearStarts string `json:"yearStarts"`
}

// StatementPart is the total, one value of the split, or what has no value.
type StatementPart struct {
	Name string `json:"name"` // empty for the total
	// Together these limit the ledger to the part.
	ValueIDs []int32 `json:"valueIds"`
	Without  *int32  `json:"without"`
}

// StatementLine is one line with its figures for each part and column. A blank is null.
type StatementLine struct {
	Row      string               `json:"row"` // the code of its row
	Label    string               `json:"label"`
	Depth    int                  `json:"depth"`
	Style    string               `json:"style"`   // heading, empty, subtotal or total
	Measure  string               `json:"measure"` // of accounts; empty when it has no lines of its own
	Category *int32               `json:"category"`
	Own      bool                 `json:"own"` // only the accounts of the category itself, not of those inside it
	Percent  bool                 `json:"percent"`
	Cells    [][]*decimal.Decimal `json:"cells"`
}

// RunStatement calculates a statement of a company, as far as the user may see it.
func RunStatement(s *access.Session, companyID int32, in StatementQuery) (Statement, error) {
	d, err := readDefinition(s, in.ReportID, in.Version)
	if err != nil {
		return Statement{}, err
	}
	years, err := Years(s, companyID)
	if err != nil {
		return Statement{}, err
	}
	period, ok := periodThatEnds(years, in.To)
	if !ok {
		return Statement{}, access.Refuse(access.Invalid, "Choose a period.")
	}
	compares := comparesOf(d.Layout.Columns)
	if d.Layout.Columns, err = compared(d.Layout.Columns, in.Compare); err != nil {
		return Statement{}, err
	}
	c, err := readChart(s, &companyID)
	if err != nil {
		return Statement{}, err
	}
	limit, err := in.Only.read(s)
	if err != nil {
		return Statement{}, err
	}
	out := Statement{Definition: StatementOf{d.ID, d.Name, d.Statement, d.Version, d.Status}, Problems: c.check(d.Statement, d.Layout),
		Columns: columnsAt(years, d.Statement, d.Layout.Columns, in.To), Parts: []StatementPart{}, Lines: []StatementLine{},
		Differences: [][]*decimal.Decimal{}, Closed: period.Status == "closed", Compares: compares}
	reach, everything := s.Reach(access.SeeReports, companyID)
	out.Complete = everything
	if len(out.Problems) > 0 && d.Status != "draft" {
		return out, nil
	}
	split, err := readSplit(s, in.Split, limit)
	if err != nil {
		return Statement{}, err
	}
	p, err := newPlan(d.Layout, c)
	if err != nil {
		return Statement{}, err
	}

	// Ask for all columns that have data at once.
	ask := financedb.ReadStatementParams{CompanyID: companyID, Reach: reach, Everything: everything, Dimensions: limit.dimensions, Chosen: limit.chosen,
		Without: limit.without, SplitValues: split.values, SplitParts: split.places, EverySet: everything && !limit.any() && in.Split == nil, OnlyMovement: true, AccountIds: []int32{}}
	for _, r := range d.Layout.Rows {
		ask.AccountIds = append(ask.AccountIds, p.accounts[r.Code]...)
		ask.OnlyMovement = ask.OnlyMovement && (r.Type != "accounts" || r.Measure == measureMovement)
	}
	slices.Sort(ask.AccountIds)
	ask.AccountIds = slices.Compact(ask.AccountIds)
	asked := []int{} // the column of each one in the question
	for i, column := range out.Columns {
		if column.Calculated || column.Blank {
			continue
		}
		from, _ := parseDay(column.From)
		to, _ := parseDay(column.To)
		year, _ := parseDay(column.YearStarts)
		ask.FromDays, ask.ToDays, ask.YearDays = append(ask.FromDays, from), append(ask.ToDays, to), append(ask.YearDays, year)
		asked = append(asked, i)
	}
	if len(asked) == 0 {
		ask.FromDays, ask.ToDays, ask.YearDays = []pgtype.Date{}, []pgtype.Date{}, []pgtype.Date{}
	}
	if err := queries(s).TuneForStatement(s.Context()); err != nil {
		return Statement{}, err
	}
	rows, err := queries(s).ReadStatement(s.Context(), ask)
	if err != nil {
		return Statement{}, err
	}

	f := figures{plan: p, columns: d.Layout.Columns}
	f.gather(&out, split, rows, asked)
	if err := f.fill(&out, d.Layout, c); err != nil {
		return Statement{}, err
	}
	return out, nil
}

// figures has the amounts of every account, for each part and column of a statement.
type figures struct {
	plan
	columns []ReportColumn
	cells   [][]*rowValues // for each part and column; nil for a calculated column
}

// gather puts the rows of the database into parts, and adds up the total. A part without lines is left out.
func (f *figures) gather(out *Statement, split splitting, rows []financedb.ReadStatementRow, asked []int) {
	found := map[int32]bool{}
	for _, r := range rows {
		found[r.Part] = true
	}
	out.Parts = append(out.Parts, split.total)
	place := map[int32]int{}
	if split.parts != nil {
		for i, part := range split.parts {
			number := int32(i+1) % int32(len(split.parts)) // the last one has no value, and is 0 in the question
			if found[number] {
				place[number] = len(out.Parts)
				out.Parts = append(out.Parts, part)
			}
		}
	}
	for range out.Parts {
		columns := make([]*rowValues, len(out.Columns))
		for i, column := range out.Columns {
			if column.Blank {
				columns[i] = f.with(nil)
			} else if !column.Calculated {
				columns[i] = f.with(map[int32]financedb.ReadStatementRow{})
			}
		}
		f.cells = append(f.cells, columns)
	}
	for _, r := range rows {
		column := asked[r.Col-1]
		places := []int{0}
		if at, ok := place[r.Part]; ok {
			places = append(places, at)
		}
		for _, at := range places {
			amounts := f.cells[at][column].amounts
			sum := amounts[r.AccountID]
			amounts[r.AccountID] = financedb.ReadStatementRow{Opening: sum.Opening.Add(r.Opening), Movement: sum.Movement.Add(r.Movement),
				ThisYear: sum.ThisYear.Add(r.ThisYear), Closing: sum.Closing.Add(r.Closing)}
		}
	}
}

// fill makes the lines, and compares the two sides of the proof.
func (f *figures) fill(out *Statement, layout Layout, c chart) error {
	formulas := make([]*formula, len(f.columns))
	for i, column := range f.columns {
		if column.Period != "" {
			continue
		}
		var err error
		if formulas[i], err = readFormula(column.Formula); err != nil {
			return fmt.Errorf("column %s: %w", column.Code, err)
		}
	}
	// row calculates one line: first the columns with dates, then those with a formula.
	row := func(percent bool, amount func(*rowValues) *decimal.Decimal) [][]*decimal.Decimal {
		cells := make([][]*decimal.Decimal, len(f.cells))
		for part := range f.cells {
			cells[part] = make([]*decimal.Decimal, len(f.columns))
			var of func(code string) *decimal.Decimal
			of = func(code string) *decimal.Decimal {
				at := slices.IndexFunc(f.columns, func(c ReportColumn) bool { return c.Code == code })
				if formulas[at] != nil {
					return formulas[at].value(of)
				}
				return amount(f.cells[part][at])
			}
			for i, column := range f.columns {
				if value := of(column.Code); value != nil {
					rounded := value.Round(4)
					if percent || column.Percent {
						rounded = value.Round(2)
					}
					cells[part][i] = &rounded
				}
			}
		}
		return cells
	}
	depth := 0 // 1 for the lines between a heading and its total
	for _, r := range layout.Rows {
		line := StatementLine{Row: r.Code, Label: r.Label, Depth: depth, Style: r.Style, Measure: r.Measure, Percent: r.Percent}
		switch {
		case r.Hidden:
			continue
		case r.Type == "heading":
			line.Depth, line.Style, line.Cells = 0, "heading", [][]*decimal.Decimal{}
			depth = 1
		case r.Split:
			f.splitLines(out, r, c, depth, row)
			continue
		default:
			if r.Style != "" {
				line.Depth, depth = 0, 0
			}
			line.Cells = row(r.Percent, func(v *rowValues) *decimal.Decimal { return v.value(r.Code) })
			if r.HideNil && allNil(line.Cells) {
				continue
			}
		}
		out.Lines = append(out.Lines, line)
	}
	left, errLeft := readFormula(layout.Proof.Left)
	right, errRight := readFormula(layout.Proof.Right)
	if errLeft != nil || errRight != nil {
		return nil // a draft without a proof
	}
	for part := range f.cells {
		differences := make([]*decimal.Decimal, len(f.columns))
		for i, v := range f.cells[part] {
			if v == nil {
				continue
			}
			if l, r := left.value(v.value), right.value(v.value); l != nil && r != nil {
				difference := l.Sub(*r).Round(4)
				differences[i] = &difference
			}
		}
		out.Differences = append(out.Differences, differences)
	}
	return nil
}

func allNil(cells [][]*decimal.Decimal) bool {
	return !slices.ContainsFunc(cells, func(part []*decimal.Decimal) bool {
		return slices.ContainsFunc(part, func(d *decimal.Decimal) bool { return d != nil && !d.IsZero() })
	})
}

// splitLines shows the categories of a row as a tree. A category that holds others gets a heading and a
// total. Categories without any amount are left out.
func (f *figures) splitLines(out *Statement, r ReportRow, c chart, depth int, row func(bool, func(*rowValues) *decimal.Decimal) [][]*decimal.Decimal) {
	own := map[int32][]int32{} // the accounts directly in each category
	categoryOf := map[int32]int32{}
	for _, a := range c.accounts {
		categoryOf[a.AccountID] = a.CategoryID
	}
	for _, id := range f.accounts[r.Code] {
		own[categoryOf[id]] = append(own[categoryOf[id]], id)
	}
	cellsOf := func(accounts []int32) [][]*decimal.Decimal {
		return row(false, func(v *rowValues) *decimal.Decimal {
			if v.amounts == nil {
				return nil
			}
			sum := v.sum(r, accounts)
			return &sum
		})
	}
	type node struct {
		category Category
		own      [][]*decimal.Decimal // nil when it has no amount of its own
		all      []int32
		inside   []node
	}
	var tree func(parent int32) []node
	tree = func(parent int32) (list []node) {
		for _, category := range c.categories {
			if (category.ParentID == nil && parent != 0) || (category.ParentID != nil && *category.ParentID != parent) {
				continue
			}
			n := node{category: category, all: slices.Clone(own[category.ID]), inside: tree(category.ID)}
			if len(n.all) > 0 {
				if n.own = cellsOf(n.all); allNil(n.own) {
					n.own = nil
				}
			}
			for _, one := range n.inside {
				n.all = append(n.all, one.all...)
			}
			if n.own != nil || len(n.inside) > 0 {
				list = append(list, n)
			}
		}
		return list
	}
	var write func(list []node, depth int)
	write = func(list []node, depth int) {
		for _, n := range list {
			id := n.category.ID
			line := StatementLine{Row: r.Code, Label: n.category.Name, Depth: depth, Measure: r.Measure, Category: &id, Own: true, Cells: n.own}
			if len(n.inside) == 0 {
				out.Lines = append(out.Lines, line)
				continue
			}
			out.Lines = append(out.Lines, StatementLine{Row: r.Code, Label: n.category.Name, Depth: depth, Style: "heading", Cells: [][]*decimal.Decimal{}})
			if n.own != nil {
				line.Depth++
				out.Lines = append(out.Lines, line)
			}
			write(n.inside, depth+1)
			out.Lines = append(out.Lines, StatementLine{Row: r.Code, Label: "Total " + startSmall(n.category.Name), Depth: depth, Style: "subtotal",
				Measure: r.Measure, Category: &id, Cells: cellsOf(n.all)})
		}
	}
	top := tree(0)
	for len(top) == 1 && top[0].own == nil && len(top[0].inside) > 0 {
		top = top[0].inside // one category around everything says nothing new
	}
	write(top, depth)
}

// startSmall writes Current assets as current assets, but leaves VAT payable as it is.
func startSmall(name string) string {
	first, size := utf8.DecodeRuneInString(name)
	if next, _ := utf8.DecodeRuneInString(name[size:]); !unicode.IsLower(next) {
		return name
	}
	return string(unicode.ToLower(first)) + name[size:]
}

// comparisons has the period to compare with, for each choice and each period of the first column.
var comparisons = map[string]map[string]string{
	"previous":       {"period": "previous"},
	"same_last_year": {"period": "period_last_year", "year_to_date": "last_year_to_date"},
	"last_year":      {"period": "last_year", "year_to_date": "last_year"},
}

func firstPeriod(columns []ReportColumn) ReportColumn {
	return columns[slices.IndexFunc(columns, func(c ReportColumn) bool { return c.Period != "" })]
}

// comparesOf lists what a statement can be compared with.
func comparesOf(columns []ReportColumn) []string {
	list := []string{}
	for _, with := range []string{"previous", "same_last_year", "last_year"} {
		if comparisons[with][firstPeriod(columns).Period] != "" {
			list = append(list, with)
		}
	}
	return list
}

// compared replaces the columns of a definition by its first one and another period.
func compared(columns []ReportColumn, with string) ([]ReportColumn, error) {
	if with == "" {
		return columns, nil
	}
	first := firstPeriod(columns)
	first.Code, first.Label = "NOW", ""
	if with == "none" {
		return []ReportColumn{first}, nil
	}
	other := comparisons[with][first.Period]
	if other == "" {
		return nil, access.Refuse(access.Invalid, "This statement cannot be compared in that way.")
	}
	return []ReportColumn{first, {Code: "BEFORE", Period: other}, {Code: "CHANGE", Label: "Change", Formula: "NOW - BEFORE"}}, nil
}

func periodThatEnds(years []Year, day string) (Period, bool) {
	for _, y := range years {
		for _, p := range y.Periods {
			if p.Ends == day {
				return p, true
			}
		}
	}
	return Period{}, false
}

// columnsAt finds the dates and the names of the columns for the period that ends on a day.
func columnsAt(years []Year, statement string, columns []ReportColumn, to string) []StatementColumn {
	list := []StatementColumn{}
	for _, c := range columns {
		one := StatementColumn{Code: c.Code, Label: c.Label, Calculated: c.Period == "", Percent: c.Percent}
		if !one.Calculated {
			from, last := columnDates(years, c.Period, to)
			year := ""
			for _, y := range years {
				if y.Starts <= last && last <= y.Ends {
					year = y.Starts
				}
			}
			one.From, one.To, one.YearStarts = from, last, year
			_, ends := periodThatEnds(years, last)
			starts := slices.ContainsFunc(years, func(y Year) bool {
				return slices.ContainsFunc(y.Periods, func(p Period) bool { return p.Starts == from })
			})
			one.Blank = !starts || !ends
			if one.Label == "" {
				one.Label = datesInWords(from, last, statement == "balance")
			}
		}
		list = append(list, one)
	}
	return list
}

// columnDates returns the first and last day of a column, for the period that ends on a day. They are
// empty when there is no year before. Dates that fall outside the years of the company have no data.
func columnDates(years []Year, rule, to string) (string, string) {
	var year, before Year
	var period Period
	for i, y := range years {
		for _, p := range y.Periods {
			if p.Ends == to {
				year, period = y, p
				if i > 0 {
					before = years[i-1]
				}
			}
		}
	}
	switch rule {
	case "period":
		return period.Starts, to
	case "previous":
		return monthsLater(period.Starts, -1), lastOfMonth(monthsLater(period.Starts, -1))
	case "year_to_date":
		return year.Starts, to
	case "period_last_year":
		return monthsLater(period.Starts, -12), lastOfMonth(monthsLater(period.Starts, -12))
	case "last_year_to_date":
		return monthsLater(year.Starts, -12), lastOfMonth(monthsLater(period.Starts, -12))
	case "last_year":
		return before.Starts, before.Ends
	case "twelve_months":
		return monthsLater(period.Starts, -11), to
	}
	return "", ""
}

// monthsLater moves the first day of a month.
func monthsLater(first string, months int) string {
	day, err := time.Parse(time.DateOnly, first)
	if err != nil {
		return ""
	}
	return day.AddDate(0, months, 0).Format(time.DateOnly)
}

func lastOfMonth(first string) string {
	day, err := time.Parse(time.DateOnly, monthsLater(first, 1))
	if err != nil {
		return ""
	}
	return day.AddDate(0, 0, -1).Format(time.DateOnly)
}

// datesInWords writes the name of a column, such as 31 Dec 2026, Dec 2026 or Jan to Dec 2026.
func datesInWords(from, to string, atEnd bool) string {
	first, errFirst := time.Parse(time.DateOnly, from)
	last, errLast := time.Parse(time.DateOnly, to)
	switch {
	case errFirst != nil || errLast != nil:
		return "Last year"
	case atEnd:
		return last.Format("2 Jan 2006")
	case first.Year() != last.Year():
		return first.Format("Jan 2006") + " to " + last.Format("Jan 2006")
	case first.Month() != last.Month():
		return first.Format("Jan") + " to " + last.Format("Jan 2006")
	}
	return last.Format("Jan 2006")
}

// splitting says which part each dimension value belongs to.
type splitting struct {
	total          StatementPart
	parts          []StatementPart // the last one is without a value; nil without a split
	values, places []int32         // each value, and the number of its part from 1
}

// readSplit finds the parts. Someone who is limited to a branch gets parts that begin at that branch.
func readSplit(s *access.Session, in *Split, limit limits) (splitting, error) {
	out := splitting{total: StatementPart{ValueIDs: append([]int32{}, limit.asked...)}, values: []int32{}, places: []int32{}}
	if limit.without != 0 {
		out.total.Without = &limit.without
	}
	if in == nil {
		return out, nil
	}
	dimensions, err := queries(s).ListDimensions(s.Context())
	if err != nil {
		return out, err
	}
	at := slices.IndexFunc(dimensions, func(d financedb.ListDimensionsRow) bool { return d.DimensionID == in.DimensionID })
	if at < 0 || in.Level < 1 {
		return out, access.Refuse(access.NotFound, "This dimension does not exist.")
	}
	rows, err := queries(s).ListValues(s.Context())
	if err != nil {
		return out, err
	}
	allowed, limited := s.Values(access.SeeReports, in.DimensionID)
	rows = slices.DeleteFunc(rows, func(v financedb.ListValuesRow) bool {
		return v.DimensionID != in.DimensionID || (limited && !slices.Contains(allowed, v.ValueID))
	})
	parents := map[int32]*int32{}
	for _, v := range rows {
		parents[v.ValueID] = v.ParentID
	}
	number := map[int32]int32{}
	for _, v := range rows {
		path := []int32{v.ValueID} // up to the top
		for up := v.ParentID; up != nil; up = parents[*up] {
			if _, ok := parents[*up]; !ok {
				break
			}
			path = append(path, *up)
		}
		top := path[max(len(path)-in.Level, 0)]
		if number[top] == 0 {
			name := rows[slices.IndexFunc(rows, func(one financedb.ListValuesRow) bool { return one.ValueID == top })].Name
			out.parts = append(out.parts, StatementPart{Name: name, ValueIDs: limit.narrowed(in.DimensionID, top, parents)})
			number[top] = int32(len(out.parts))
		}
		out.values, out.places = append(out.values, v.ValueID), append(out.places, number[top])
	}
	out.parts = append(out.parts, StatementPart{Name: "Not set", ValueIDs: append([]int32{}, limit.asked...), Without: &in.DimensionID})
	return out, nil
}

// Only limits balances and lines to dimension values. Values of one dimension add up, and a line must
// fit every dimension that has values here.
type Only struct {
	ValueIDs []int32
	Without  *int32 // only lines that have no value of this dimension
}

// limits is Only in the form that the queries take.
type limits struct {
	asked       []int32
	chosen      []int32 // with everything inside each value
	dimensions  int32
	without     int32
	dimensionOf map[int32]int32
}

func (l limits) any() bool { return l.dimensions > 0 || l.without != 0 }

func (o Only) read(s *access.Session) (limits, error) {
	out := limits{asked: o.ValueIDs, chosen: []int32{}, dimensionOf: map[int32]int32{}}
	if o.Without != nil {
		out.without = *o.Without
	}
	if len(o.ValueIDs) == 0 {
		return out, nil
	}
	if len(o.ValueIDs) > 200 {
		return out, access.Refuse(access.Invalid, "Choose up to 200 values.")
	}
	rows, err := queries(s).ListValues(s.Context())
	if err != nil {
		return out, err
	}
	parents := map[int32]*int32{}
	for _, v := range rows {
		parents[v.ValueID], out.dimensionOf[v.ValueID] = v.ParentID, v.DimensionID
	}
	used := map[int32]bool{}
	for _, id := range o.ValueIDs {
		if _, ok := parents[id]; !ok {
			return out, access.Refuse(access.NotFound, "This dimension value does not exist.")
		}
		out.chosen = append(out.chosen, within(parents, id)...)
		used[out.dimensionOf[id]] = true
	}
	slices.Sort(out.chosen)
	out.chosen, out.dimensions = slices.Compact(out.chosen), int32(len(used))
	return out, nil
}

// narrowed is the choice for one part of a split: the part itself, or the chosen values that are inside it.
func (l limits) narrowed(dimension, part int32, parents map[int32]*int32) []int32 {
	list, inside := []int32{}, []int32{}
	covered := true
	for _, id := range l.asked {
		if l.dimensionOf[id] != dimension {
			list = append(list, id)
			continue
		}
		covered = false
		if slices.Contains(within(parents, part), id) {
			inside = append(inside, id)
		}
	}
	// The part counts as a whole when nothing in its dimension was chosen, or a value around it.
	if covered || slices.Contains(l.chosen, part) {
		return append(list, part)
	}
	return append(list, inside...)
}

// ReadSplit reads a split such as 3:1, the first level of dimension 3.
func ReadSplit(text string) (*Split, bool) {
	if text == "" {
		return nil, true
	}
	dimension, level, _ := strings.Cut(text, ":")
	d, err := strconv.ParseInt(dimension, 10, 32)
	l, wrong := strconv.ParseInt(level, 10, 32)
	return &Split{DimensionID: int32(d), Level: int(l)}, err == nil && wrong == nil
}
