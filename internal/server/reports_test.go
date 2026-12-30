package server

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

// lender is the company of docs/finance/report-cases.md, with its journals of January and February 2026.
type lender struct {
	*shop
	urls       testdb.URLs
	categories map[string]int32
	accounts   map[string]finance.Account
	coast      finance.Value
	central    finance.Value
	mombasa    finance.Value
	nairobi    finance.Value
	reports    map[string]int32 // the standard statements
}

func newLender(t *testing.T) *lender {
	t.Helper()
	admin, link, urls := startSystem(t)
	admin.setUp(link)
	s := &lender{shop: &shop{browser: admin, id: admin.company("ONE")}, urls: urls,
		categories: map[string]int32{}, accounts: map[string]finance.Account{}, reports: map[string]int32{}}
	s.path = fmt.Sprintf("/api/companies/%d", s.id)
	for _, one := range []struct{ code, name, account, accountName, kind, class string }{
		{"CASH", "Cash", "1000", "Bank", "asset", "cash"},
		{"LOANS", "Loans", "1200", "Loans given", "asset", "operating"},
		{"DEPOSITS", "Deposits", "2000", "Deposits taken", "liability", "operating"},
		{"CAPITAL", "Capital", "3000", "Share capital", "equity", "financing"},
		{"INT-INC", "Interest income", "4000", "Interest income", "income", "operating"},
		{"FEES", "Fee income", "4100", "Fees", "income", "operating"},
		{"INT-EXP", "Interest expense", "5000", "Interest expense", "expense", "operating"},
		{"STAFF", "Staff", "5100", "Staff cost", "expense", "operating"},
	} {
		s.add(one.code, one.name, one.kind, one.class, one.account, one.accountName)
	}
	s.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch", CompanyIDs: []int32{s.id}})
	s.coast = s.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true})
	s.central = s.value("BRANCH", finance.Value{Code: "CENTRAL", Name: "Central", Group: true})
	s.mombasa = s.value("BRANCH", finance.Value{Code: "MSA", Name: "Mombasa", ParentID: &s.coast.ID})
	s.nairobi = s.value("BRANCH", finance.Value{Code: "NBO", Name: "Nairobi", ParentID: &s.central.ID})
	s.year = s.addYear(s.id, "2026-01-01")
	s.save("PUT", periodAddress(s.id, s.year.Periods[1]), periodStatus{"open"})
	for _, r := range list[finance.Report](s.browser, "/api/reports") {
		s.reports[r.Statement] = r.ID
	}
	return s
}

// add makes a category with one account in it.
func (s *lender) add(code, name, kind, class, account, accountName string) finance.Account {
	s.t.Helper()
	in := finance.Category{Code: code, Name: name, Kind: kind}
	if class != "" {
		in.CashFlowClass = &class
	}
	s.categories[code] = s.category(in)
	s.accounts[account] = s.account(s.id, finance.Account{Code: account, Name: accountName, CategoryID: s.categories[code], Type: "general", Active: true})
	return s.accounts[account]
}

// move posts a journal that debits one account and credits another.
func (s *lender) move(date, debit, credit, amount string, values ...finance.Value) {
	s.t.Helper()
	s.on(date, line(s.accounts[debit], amount, "", values...), line(s.accounts[credit], "", amount, values...))
}

func (s *lender) example() {
	s.t.Helper()
	s.move("2026-01-15", "1000", "3000", "100000")
	s.move("2026-01-15", "1200", "1000", "40000", s.mombasa)
	s.move("2026-01-15", "1000", "2000", "30000", s.nairobi)
	s.move("2026-01-15", "1000", "4000", "5000", s.mombasa)
	s.move("2026-01-15", "5000", "1000", "800", s.nairobi)
	s.move("2026-01-15", "5100", "1000", "1500", s.mombasa)
	s.move("2026-02-10", "1000", "4100", "700", s.nairobi)
}

func (s *lender) statement(as *browser, report int32, query string) finance.Statement {
	s.t.Helper()
	return fetch[finance.Statement](as, fmt.Sprint(s.path, "/statement?report=", report, "&", query))
}

// table writes each line with its figures in a column, for each part.
func table(got finance.Statement, column int) string {
	names := []string{"Total"}
	for _, p := range got.Parts[1:] {
		names = append(names, p.Name)
	}
	lines := []string{"[" + strings.Join(names, " | ") + "]"}
	for _, l := range got.Lines {
		cells := []string{}
		for _, part := range l.Cells {
			cells = append(cells, figure(part[column]))
		}
		lines = append(lines, l.Label+": "+strings.Join(cells, " "))
	}
	return strings.Join(lines, "\n")
}

func figure(d *decimal.Decimal) string {
	if d == nil {
		return "blank"
	}
	return d.String()
}

// proven fails when the two sides of the proof differ anywhere.
func (s *lender) proven(what string, got finance.Statement) {
	s.t.Helper()
	if len(got.Differences) != len(got.Parts) || len(got.Problems) > 0 {
		s.t.Errorf("%s: got %d differences for %d parts, and %v", what, len(got.Differences), len(got.Parts), got.Problems)
	}
	for part, columns := range got.Differences {
		for i, d := range columns {
			if known := !got.Columns[i].Calculated && !got.Columns[i].Blank; known != (d != nil) || (d != nil && !d.IsZero()) {
				s.t.Errorf("%s: part %d, column %s differs by %s", what, part, got.Columns[i].Code, figure(d))
			}
		}
	}
}

func text(lines ...string) string { return strings.Join(lines, "\n") }

const toDecember = "to=2026-12-31"

// lendingStatement is the income statement of the example, made from a copy of the standard one.
func (s *lender) lendingStatement() (int32, finance.Definition) {
	s.t.Helper()
	var made finance.ReportRef
	if status := s.send("POST", "/api/reports", finance.ReportCopy{Name: "Lending result", ReportID: s.reports["income"]}, &made); status != 200 {
		s.t.Fatalf("copy: %d", status)
	}
	d := fetch[finance.Definition](s.browser, fmt.Sprint("/api/reports/", made.ID, "?version=", made.Version))
	accounts := func(code, label string, categories ...string) finance.ReportRow {
		r := finance.ReportRow{Code: code, Label: label, Type: "accounts", Measure: "movement", Reverse: true}
		for _, c := range categories {
			r.Categories = append(r.Categories, s.categories[c])
		}
		return r
	}
	check := d.Layout.Rows[len(d.Layout.Rows)-1]
	d.Layout.Rows = []finance.ReportRow{
		accounts("INT_INC", "Interest income", "INT-INC"),
		accounts("INT_EXP", "Interest expense", "INT-EXP"),
		{Code: "NET_INT", Label: "Net interest", Type: "formula", Formula: "INT_INC + INT_EXP", Style: "subtotal"},
		accounts("FEES", "Fees", "FEES"),
		accounts("STAFF", "Staff cost", "STAFF"),
		{Code: "SURPLUS", Label: "Surplus", Type: "formula", Formula: "NET_INT + FEES + STAFF", Style: "total"},
		{Code: "COST_INCOME", Label: "Cost to income", Type: "formula", Formula: "−STAFF ÷ (NET_INT + FEES) × 100", Percent: true},
		check,
	}
	d.Layout.Columns = []finance.ReportColumn{{Code: "YTD", Period: "year_to_date"}, {Code: "MONTH", Period: "period"}, {Code: "BEFORE", Period: "previous"},
		{Code: "LAST", Period: "last_year"}, {Code: "GROWTH", Label: "Growth", Formula: "MONTH - BEFORE"}, {Code: "RATE", Label: "Growth, %", Formula: "(MONTH - BEFORE) / BEFORE * 100", Percent: true}}
	d.Layout.Proof.Left = "SURPLUS"
	return made.ID, s.saveReport(d)
}

func (s *lender) saveReport(d finance.Definition) (out finance.Definition) {
	s.t.Helper()
	in := finance.ReportChange{Name: d.Name, Version: d.Version, Revision: d.Revision, Layout: d.Layout}
	address := fmt.Sprint("/api/reports/", d.ID)
	if status := s.send("PUT", address, in, &out); status != 200 {
		s.refused("PUT", address, in, 200, "")
		s.t.FailNow()
	}
	return out
}

func (s *lender) use(d finance.Definition) {
	s.t.Helper()
	s.save("POST", fmt.Sprint("/api/reports/", d.ID, "/use"), finance.ReportChange{Version: d.Version, Revision: d.Revision})
}

// TestReportExample has the exact numbers of docs/finance/report-cases.md.
func TestReportExample(t *testing.T) {
	s := newLender(t)
	s.example()
	byRegion := fmt.Sprint("&split=", s.dimension("BRANCH").ID, ":1")

	id, draft := s.lendingStatement()
	if len(draft.Problems) > 0 {
		t.Fatalf("got %+v", draft.Problems)
	}
	s.use(draft)
	income := s.statement(s.browser, id, toDecember+byRegion)
	s.proven("income statement", income)
	s.equal("income statement", table(income, 0), text("[Total | Central | Coast]",
		"Interest income: 5000 0 5000", "Interest expense: -800 -800 0", "Net interest: 4200 -800 5000", "Fees: 700 700 0",
		"Staff cost: -1500 0 -1500", "Surplus: 3400 -100 3500", "Cost to income: 30.61 0 30"))
	february := s.statement(s.browser, id, "to=2026-02-28")
	s.equal("February", table(february, 1), text("[Total]", "Interest income: 0", "Interest expense: 0", "Net interest: 0", "Fees: 700", "Staff cost: 0", "Surplus: 700", "Cost to income: 0"))
	s.equal("January", table(february, 2), text("[Total]", "Interest income: 5000", "Interest expense: -800", "Net interest: 4200", "Fees: 0", "Staff cost: -1500", "Surplus: 2700", "Cost to income: 35.71"))
	s.equal("last year", table(february, 3), text("[Total]", "Interest income: blank", "Interest expense: blank", "Net interest: blank", "Fees: blank", "Staff cost: blank", "Surplus: blank", "Cost to income: blank"))
	s.equal("growth", table(february, 4), text("[Total]", "Interest income: -5000", "Interest expense: 800", "Net interest: -4200", "Fees: 700", "Staff cost: 1500", "Surplus: -2000", "Cost to income: -35.71"))
	s.equal("growth, %", table(february, 5), text("[Total]", "Interest income: -100", "Interest expense: -100", "Net interest: -100", "Fees: blank", "Staff cost: -100", "Surplus: -74.07", "Cost to income: -100"))
	// March has no net interest and no fees, so the share is blank and not zero.
	march := s.statement(s.browser, id, "to=2026-03-31")
	if last := march.Lines[len(march.Lines)-1].Cells[0]; figure(last[1]) != "blank" || figure(march.Lines[0].Cells[0][1]) != "0" {
		t.Errorf("got %v", last)
	}

	balance := s.statement(s.browser, s.reports["balance"], toDecember+byRegion)
	s.proven("balance sheet", balance)
	s.equal("balance sheet", table(balance, 0), text("[Total | Central | Coast | Not set]",
		"Assets: ", "Cash: 93400 29900 -36500 100000", "Loans: 40000 0 40000 0", "Total assets: 133400 29900 3500 100000",
		"Liabilities: ", "Deposits: 30000 30000 0 0", "Total liabilities: 30000 30000 0 0",
		"Equity: ", "Capital: 100000 0 0 100000", "Result of this year, not closed: 3400 -100 3500 0", "Total equity: 103400 -100 3500 100000",
		"Total liabilities and equity: 133400 29900 3500 100000"))
	if balance.Columns[0].Label != "31 Dec 2026" || balance.Columns[1].Label != "30 Nov 2026" || balance.Columns[2].Label != "Change" || balance.Closed || !balance.Complete {
		t.Errorf("got %+v", balance)
	}

	cash := s.statement(s.browser, s.reports["cash"], toDecember)
	s.proven("cash flow", cash)
	s.equal("cash flow", table(cash, 0), text("[Total]", "Operating: ", "Result: 3400", "Deposits: 30000", "Loans: -40000", "Net cash from operating: -6600",
		"Investing: ", "Net cash from investing: 0", "Financing: ", "Capital: 100000", "Net cash from financing: 100000",
		"Net cash flow: 93400", "Cash at the start: 0", "Cash at the end: 93400"))
	if !cash.Columns[1].Blank || figure(cash.Lines[1].Cells[0][1]) != "blank" || figure(cash.Lines[1].Cells[0][2]) != "blank" {
		t.Errorf("last year must be blank: %+v", cash.Columns)
	}

	equity := s.statement(s.browser, s.reports["equity"], toDecember)
	s.proven("changes in equity", equity)
	s.equal("changes in equity", table(equity, 0), text("[Total]", "Equity at the start: 0", "Capital: 100000", "Result: 3400", "Equity at the end: 103400"))

	standard := s.statement(s.browser, s.reports["income"], toDecember)
	s.proven("standard income statement", standard)
	s.equal("standard income statement", table(standard, 0), text("[Total]", "Income: ", "Fee income: 700", "Interest income: 5000", "Total income: 5700",
		"Costs: ", "Interest expense: -800", "Staff: -1500", "Total costs: -2300", "Result: 3400"))

	compare := s.statement(s.browser, s.reports["balance"], "to=2026-02-28&compare=previous")
	s.equal("change since January", table(compare, 2), text("[Total]", "Assets: ", "Cash: 700", "Loans: 0", "Total assets: 700", "Liabilities: ", "Deposits: 0", "Total liabilities: 0",
		"Equity: ", "Capital: 0", "Result of this year, not closed: 700", "Total equity: 700", "Total liabilities and equity: 700"))
	if len(compare.Compares) != 3 || len(standard.Compares) != 2 {
		t.Errorf("got %v and %v", compare.Compares, standard.Compares)
	}
	if alone := s.statement(s.browser, s.reports["income"], toDecember+"&compare=none"); len(alone.Columns) != 1 || alone.Columns[0].Label != "Jan to Dec 2026" {
		t.Errorf("got %+v", alone.Columns)
	}
}

// secondYear adds postings in 2027. The year before is not closed.
func (s *lender) secondYear() {
	s.t.Helper()
	year := s.addYear(s.id, "2027-01-01")
	s.save("PUT", periodAddress(s.id, year.Periods[2]), periodStatus{"open"})
	s.move("2026-12-31", "5100", "2000", "250.25", s.nairobi)
	s.move("2027-01-20", "1000", "3000", "10000", s.mombasa)
	s.move("2027-01-20", "1000", "4000", "6000.5", s.mombasa)
	s.move("2027-02-20", "1200", "1000", "3000", s.nairobi)
	s.move("2027-03-20", "5100", "1000", "900", s.nairobi)
}

func TestStatementsOfTheSecondYear(t *testing.T) {
	s := newLender(t)
	s.example()
	s.secondYear()
	const march = "to=2027-03-31"
	cash := s.statement(s.browser, s.reports["cash"], march+"&compare=last_year")
	s.proven("cash flow", cash)
	s.equal("cash flow of 2027", table(cash, 0), text("[Total]", "Operating: ", "Result: 5100.5", "Deposits: 0", "Loans: -3000", "Net cash from operating: 2100.5",
		"Investing: ", "Net cash from investing: 0", "Financing: ", "Capital: 10000", "Net cash from financing: 10000", "Net cash flow: 12100.5", "Cash at the start: 93400", "Cash at the end: 105500.5"))
	s.equal("cash flow of 2026", table(cash, 1), text("[Total]", "Operating: ", "Result: 3149.75", "Deposits: 30250.25", "Loans: -40000", "Net cash from operating: -6600",
		"Investing: ", "Net cash from investing: 0", "Financing: ", "Capital: 100000", "Net cash from financing: 100000", "Net cash flow: 93400", "Cash at the start: 0", "Cash at the end: 93400"))
	equity := s.statement(s.browser, s.reports["equity"], march)
	s.proven("changes in equity", equity)
	s.equal("equity in 2027", table(equity, 0), text("[Total]", "Equity at the start: 103149.75", "Capital: 10000", "Result: 5100.5", "Equity at the end: 118250.25"))
	s.equal("equity in 2026", table(equity, 1), text("[Total]", "Equity at the start: 0", "Capital: 100000", "Result: 3149.75", "Equity at the end: 103149.75"))
	balance := s.statement(s.browser, s.reports["balance"], march+"&compare=last_year&split="+fmt.Sprint(s.dimension("BRANCH").ID, ":2"))
	s.proven("balance sheet", balance)
	s.equal("balance sheet", table(balance, 0), text("[Total | Mombasa | Nairobi | Not set]",
		"Assets: ", "Cash: 105500.5 -20499.5 26000 100000", "Loans: 43000 40000 3000 0", "Total assets: 148500.5 19500.5 29000 100000",
		"Liabilities: ", "Deposits: 30250.25 0 30250.25 0", "Total liabilities: 30250.25 0 30250.25 0",
		"Equity: ", "Capital: 110000 10000 0 100000", "Result of earlier years, not closed: 3149.75 3500 -350.25 0", "Result of this year, not closed: 5100.5 6000.5 -900 0",
		"Total equity: 118250.25 19500.5 -1250.25 100000", "Total liabilities and equity: 148500.5 19500.5 29000 100000"))
	if got := figure(balance.Lines[9].Cells[0][1]) + " " + figure(balance.Lines[10].Cells[0][1]); balance.Lines[9].Label != "Result of earlier years, not closed" || got != "0 3149.75" {
		t.Errorf("at the end of 2026 the result is still that of the year: got %s", got)
	}
	s.recorded() // nothing is recorded for reading
}

// TestEveryFigureOpensItsLines reads the ledger lines behind every figure of every standard statement.
func TestEveryFigureOpensItsLines(t *testing.T) {
	s := newLender(t)
	s.example()
	s.secondYear()
	branch := s.dimension("BRANCH").ID
	checked := 0
	for _, query := range []string{"to=2027-03-31", fmt.Sprint("to=2027-03-31&split=", branch, ":1"), fmt.Sprint("to=2027-02-28&split=", branch, ":2&value=", s.coast.ID)} {
		for kind, id := range s.reports {
			got := s.statement(s.browser, id, query)
			for _, l := range got.Lines {
				for part, columns := range l.Cells {
					for i, amount := range columns {
						column := got.Columns[i]
						if l.Measure == "" || column.Calculated || column.Blank {
							continue
						}
						lines := s.ledger(s.browser, 0, behind(got, l, part, column))
						sum := s.follow(lines)
						if !slices.Contains([]string{"cash", "balance"}, kind) || !sum.Equal(*amount) {
							sum = sum.Neg()
						}
						if !sum.Equal(*amount) {
							t.Errorf("%s, %s, %s in %q: the lines add up to %s, not %s", query, kind, l.Label, got.Parts[part].Name, sum, amount)
						}
						if len(lines.Lines) > 0 {
							checked++
						}
					}
				}
			}
		}
	}
	if checked < 100 {
		t.Errorf("only %d figures had lines", checked)
	}
}

// behind is the question for the lines behind a figure, as the page asks it.
func behind(got finance.Statement, l finance.StatementLine, part int, c finance.StatementColumn) string {
	from, to := c.From, c.To
	switch l.Measure {
	case "opening":
		from, to = "", dayBefore(c.From)
	case "closing":
		from = ""
	case "this_year":
		from = c.YearStarts
	case "earlier_years":
		from, to = "", dayBefore(c.YearStarts)
	}
	q := url.Values{"report": {fmt.Sprint(got.Definition.ID)}, "version": {fmt.Sprint(got.Definition.Version)}, "row": {l.Row}, "from": {from}, "to": {to}}
	if l.Category != nil {
		q.Set("category", fmt.Sprint(*l.Category))
		q.Set("own", fmt.Sprint(l.Own))
	}
	for _, id := range got.Parts[part].ValueIDs {
		q.Add("value", fmt.Sprint(id))
	}
	if without := got.Parts[part].Without; without != nil {
		q.Set("without", fmt.Sprint(*without))
	}
	return q.Encode()
}

func TestSeveralValues(t *testing.T) {
	s := newLender(t)
	s.example()
	s.save("POST", "/api/dimensions", finance.Dimension{Code: "PRODUCT", Name: "Product", CompanyIDs: []int32{s.id}})
	cars, homes := s.value("PRODUCT", finance.Value{Code: "CARS", Name: "Cars"}), s.value("PRODUCT", finance.Value{Code: "HOMES", Name: "Homes"})
	s.move("2026-02-11", "1000", "4000", "10", s.mombasa, cars)
	s.move("2026-02-11", "1000", "4000", "20", s.nairobi, cars)
	s.move("2026-02-11", "1000", "4000", "40", s.nairobi, homes)
	result := func(query string) string {
		got := s.statement(s.browser, s.reports["income"], toDecember+query)
		last := got.Lines[len(got.Lines)-1]
		words := []string{}
		for i, p := range got.Parts {
			words = append(words, strings.TrimSpace(p.Name+" "+figure(last.Cells[i][0])))
		}
		return strings.Join(words, ", ")
	}
	value := func(values ...finance.Value) (out string) {
		for _, v := range values {
			out += fmt.Sprint("&value=", v.ID)
		}
		return out
	}
	branch, product := s.dimension("BRANCH").ID, s.dimension("PRODUCT").ID
	for query, want := range map[string]string{
		"":                                   "3470",
		value(s.coast):                       "3510", // a region has its branches
		value(s.coast, s.nairobi):            "3470",
		value(cars):                          "30",
		value(cars, homes):                   "70",
		value(s.nairobi, cars):               "20", // both dimensions must fit
		value(s.nairobi, cars, homes):        "60",
		fmt.Sprint("&without=", product):     "3400",
		fmt.Sprint("&split=", product, ":1"): "3470, Cars 30, Homes 40, Not set 3400",
		fmt.Sprint("&split=", product, ":1") + value(s.coast): "3510, Cars 10, Not set 3500",
		fmt.Sprint("&split=", branch, ":1") + value(cars):     "30, Central 20, Coast 10",
		fmt.Sprint("&split=", branch, ":9") + value(s.coast):  "3510, Mombasa 3510",
	} {
		s.equal(query, result(query), want)
	}
	got := s.statement(s.browser, s.reports["balance"], toDecember+value(s.coast))
	if figure(got.Differences[0][0]) != "0" || !got.Complete {
		t.Errorf("every journal has one branch, so a branch balances: %+v", got.Differences)
	}
}

func TestEachBranchBalances(t *testing.T) {
	s := newLender(t)
	clearing := s.add("CLEARING", "Between branches", "asset", "operating", "1900", "Branch clearing")
	s.save("PUT", s.path+"/posting-rules", finance.ChangedSettings{PostingSettings: finance.PostingSettings{
		Balancing: &finance.Balancing{DimensionID: s.dimension("BRANCH").ID, ClearingAccountID: clearing.ID}}})
	// A loan of Mombasa is paid out by Nairobi.
	s.on("2026-01-15", line(s.accounts["1200"], "900", "", s.mombasa), line(s.accounts["1000"], "", "900", s.nairobi))
	got := s.statement(s.browser, s.reports["balance"], fmt.Sprint(toDecember, "&split=", s.dimension("BRANCH").ID, ":2"))
	s.proven("each branch", got)
	s.equal("balance sheet", strings.Join(strings.Split(table(got, 0), "\n")[:6], "\n"), text("[Total | Mombasa | Nairobi]", "Assets: ",
		"Cash: -900 0 -900", "Between branches: 0 -900 900", "Loans: 900 900 0", "Total assets: 0 0 0"))
}

func TestVersions(t *testing.T) {
	s := newLender(t)
	s.example()
	id, first := s.lendingStatement()
	spare := s.category(finance.Category{Code: "SPARE", Name: "Spare", Kind: "income"}) // no accounts
	first.Layout.Rows[3].Categories = append(first.Layout.Rows[3].Categories, spare)
	first = s.saveReport(first)
	address := fmt.Sprint("/api/reports/", id)
	s.refused("GET", fmt.Sprint(s.path, "/statement?report=", id, "&", toDecember), nil, 404, "is not in use")
	if draft := s.statement(s.browser, id, toDecember+"&version=1"); draft.Definition.Status != "draft" || len(draft.Lines) != 7 {
		t.Errorf("got %+v", draft)
	}

	// Two people change the same draft.
	mine, theirs := first, first
	theirs.Layout.Rows[0].Label = "Interest from loans"
	theirs = s.saveReport(theirs)
	change := finance.ReportChange{Name: mine.Name, Version: mine.Version, Revision: mine.Revision, Layout: mine.Layout}
	s.refused("PUT", address, change, 422, "Someone else has changed this draft")
	s.refused("POST", address+"/use", change, 422, "Someone else has changed this draft")
	s.use(theirs)
	s.refused("POST", address+"/use", finance.ReportChange{Version: theirs.Version, Revision: theirs.Revision}, 422, "Only a draft")

	second := fetch[finance.Definition](s.browser, address)
	second.Name, second.Layout.Rows[0].Label = "Result of lending", "Interest"
	second = s.saveReport(second)
	if second.Version != 2 || second.Status != "draft" || second.Name != "Result of lending" {
		t.Errorf("got %+v", second)
	}
	change = finance.ReportChange{Name: "Result of lending", Version: 1, Layout: second.Layout}
	s.refused("PUT", address, change, 422, "already has a draft")
	label := func(query string) string { return s.statement(s.browser, id, toDecember+query).Lines[0].Label }
	s.equal("the one in use", label(""), "Interest from loans")
	s.use(second)
	s.equal("the new one", label(""), "Interest")
	s.equal("the old one", label("&version=1"), "Interest from loans")

	all := list[finance.Report](s.browser, "/api/reports")
	mineNow := all[len(all)-1]
	if len(all) != 5 || len(mineNow.Versions) != 2 || mineNow.Versions[0].Status != "active" || mineNow.Versions[1].Status != "retired" || mineNow.Versions[0].SavedBy != "Admin" {
		t.Errorf("got %+v", mineNow)
	}

	// Nobody changes a version that was in use, not even the owner of the database.
	conn, err := pgx.Connect(context.Background(), testdb.ClientOf(t, s.urls, "alpha").Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	for _, statement := range []string{
		"UPDATE report_versions SET layout = '{}' WHERE version = 1", "DELETE FROM report_versions", "UPDATE report_versions SET status = 'draft'",
		"DELETE FROM report_categories", "INSERT INTO report_categories SELECT r.tenant_id, r.report_id, 1, c.category_id FROM account_categories c JOIN reports r ON NOT r.is_standard",
	} {
		if _, err := conn.Exec(context.Background(), statement); err == nil || !strings.Contains(err.Error(), "was in use cannot be changed") {
			t.Errorf("%s: got %v", statement, err)
		}
	}
	s.refused("DELETE", fmt.Sprint("/api/categories/", spare), nil, 422, "A statement uses this category")

	s.refused("DELETE", address+"/draft", nil, 404, "has no draft")
	s.saveReport(fetch[finance.Definition](s.browser, address))
	s.save("DELETE", address+"/draft", nil)
	s.save("POST", address+"/retire", nil)
	s.refused("POST", address+"/retire", nil, 422, "is not in use")
	s.equal("an old one after it is out of use", label("&version=2"), "Interest")

	// A copy that was never in use disappears with its draft, and frees its categories.
	var made finance.ReportRef
	s.send("POST", "/api/reports", finance.ReportCopy{Name: "Spare", ReportID: id, Version: &second.Version}, &made)
	s.refused("POST", "/api/reports", finance.ReportCopy{Name: "spare", ReportID: id, Version: &second.Version}, 422, "Another statement has this name")
	s.save("DELETE", fmt.Sprint("/api/reports/", made.ID, "/draft"), nil)
	s.refused("GET", fmt.Sprint("/api/reports/", made.ID, "?version=1"), nil, 404, "does not exist")
	s.recorded("report.added", "report.changed", "report.used", "report.retired", "report.draft_removed")
}

func TestStandardStatementsStay(t *testing.T) {
	s := newLender(t)
	for kind, id := range s.reports {
		address := fmt.Sprint("/api/reports/", id)
		d := fetch[finance.Definition](s.browser, address)
		if len(d.Problems) > 0 || !d.Standard {
			t.Errorf("%s: got %+v", kind, d.Problems)
		}
		s.refused("PUT", address, finance.ReportChange{Name: "X", Version: 1, Revision: 1, Layout: d.Layout}, 422, "Copy it")
		s.refused("POST", address+"/retire", nil, 422, "Copy it")
		// A copy is complete at once.
		var made finance.ReportRef
		s.send("POST", "/api/reports", finance.ReportCopy{Name: "Own " + kind, ReportID: id}, &made)
		s.use(fetch[finance.Definition](s.browser, fmt.Sprint("/api/reports/", made.ID, "?version=1")))
	}
}

func TestIncompleteStatementIsRefused(t *testing.T) {
	s := newLender(t)
	s.example()
	id, d := s.lendingStatement()
	use := fmt.Sprint("/api/reports/", id, "/use")
	rows := d.Layout.Rows
	d.Layout.Rows = slices.Clone(rows)
	d.Layout.Rows[5].Formula = "NET_INT + FEES" // staff cost has a row, but the total forgets it
	d = s.saveReport(d)
	s.refused("POST", use, finance.ReportChange{Version: d.Version, Revision: d.Revision}, 422, "The proof does not hold: SURPLUS and ALL can differ")
	d.Layout.Rows = slices.Clone(rows)
	d.Layout.Rows[3].Categories = []int32{s.categories["STAFF"]}
	d = s.saveReport(d)
	if len(d.Problems) != 2 || !slices.Equal(d.Problems[0].Accounts, []string{"4100 Fees"}) || !slices.Equal(d.Problems[1].Accounts, []string{"5100 Staff cost"}) {
		t.Errorf("got %+v", d.Problems)
	}
	s.refused("POST", use, finance.ReportChange{Version: d.Version, Revision: d.Revision}, 422, "missing: 4100 Fees. These accounts are counted twice: 5100 Staff cost.")
	d.Layout.Rows = rows
	d = s.saveReport(d)
	s.use(d)

	// A category that comes later makes it incomplete. It then has no figures, but names the account.
	s.add("RENT", "Rent", "expense", "", "5200", "Rent")
	got := s.statement(s.browser, id, toDecember)
	if len(got.Lines) != 0 || len(got.Problems) != 1 || got.Problems[0].Accounts[0] != "5200 Rent" {
		t.Errorf("got %+v", got)
	}
	s.proven("the standard one takes it by itself", s.statement(s.browser, s.reports["income"], toDecember))
	s.proven("a cost needs no class", s.statement(s.browser, s.reports["cash"], toDecember))
	s.add("PLANT", "Machines", "asset", "", "1500", "Machines")
	got = s.statement(s.browser, s.reports["cash"], toDecember)
	if len(got.Lines) != 0 || len(got.Problems) != 1 || got.Problems[0].String() != "The category of these accounts has no cash flow class: 1500 Machines." {
		t.Errorf("got %+v", got.Problems)
	}
	// Another company's account stops the definition from being used, but not the statement of this one.
	other := s.company("TWO")
	s.account(other, finance.Account{Code: "1", Name: "Rent", CategoryID: s.categories["RENT"], Type: "general", Active: true})
	d = fetch[finance.Definition](s.browser, fmt.Sprint("/api/reports/", id))
	if got := d.Problems[0].Accounts; !slices.Equal(got, []string{"ONE: 5200 Rent", "TWO: 1 Rent"}) {
		t.Errorf("got %v", got)
	}
}

// TestCostWithoutCash adds a loss on loans back in the cash flow, and takes it out of the movement of loans.
func TestCostWithoutCash(t *testing.T) {
	s := newLender(t)
	s.example()
	s.add("IMPAIR", "Loan losses", "expense", "operating", "5300", "Loan losses")
	s.move("2026-02-12", "5300", "1200", "600", s.mombasa)
	s.add("GAIN", "Gain on sale", "income", "investing", "4900", "Gain on sale")
	s.move("2026-02-12", "1000", "4900", "75")
	var made finance.ReportRef
	s.send("POST", "/api/reports", finance.ReportCopy{Name: "Cash flow with losses", ReportID: s.reports["cash"]}, &made)
	d := fetch[finance.Definition](s.browser, fmt.Sprint("/api/reports/", made.ID, "?version=1"))
	at := slices.IndexFunc(d.Layout.Rows, func(r finance.ReportRow) bool { return r.Code == "OPERATING" })
	losses := finance.ReportRow{Code: "LOSSES", Label: "Loan losses, not paid", Type: "accounts", Measure: "movement", Categories: []int32{s.categories["IMPAIR"]}, Memo: true}
	loans := finance.ReportRow{Code: "LOANS_ALL", Label: "Loans", Type: "accounts", Measure: "movement", Categories: []int32{s.categories["LOANS"]}, Reverse: true, Hidden: true}
	paid := finance.ReportRow{Code: "LOANS_PAID", Label: "Loans given and repaid", Type: "formula", Formula: "LOANS_ALL - LOSSES"}
	d.Layout.Rows[at].Categories = []int32{s.categories["DEPOSITS"]}
	d.Layout.Rows = slices.Insert(d.Layout.Rows, at, losses, loans, paid)
	d.Layout.Rows[at+4].Formula = "RESULT + MOVED + LOSSES + LOANS_PAID + OPERATING"
	s.use(s.saveReport(d))
	got := s.statement(s.browser, made.ID, toDecember)
	s.proven("cash flow", got)
	s.equal("cash flow", table(got, 0), text("[Total]", "Operating: ", "Result: 2875", "Income and costs shown below: -75", "Loan losses, not paid: 600", "Loans given and repaid: -40000",
		"Deposits: 30000", "Net cash from operating: -6600", "Investing: ", "Income and costs of investing: 75", "Net cash from investing: 75",
		"Financing: ", "Capital: 100000", "Net cash from financing: 100000", "Net cash flow: 93475", "Cash at the start: 0", "Cash at the end: 93475"))
}

// TestCategoriesAsTree shows groups with their own totals.
func TestCategoriesAsTree(t *testing.T) {
	s := newLender(t)
	s.example()
	group := s.category(finance.Category{Code: "ALL-ASSETS", Name: "Assets", Kind: "asset"})
	current := s.category(finance.Category{Code: "CURRENT", Name: "Current assets", Kind: "asset", ParentID: &group})
	class := "cash"
	s.save("PUT", fmt.Sprint("/api/categories/", s.categories["CASH"]), finance.Category{Code: "CASH", Name: "Cash", Kind: "asset", ParentID: &current, CashFlowClass: &class})
	s.save("PUT", fmt.Sprint("/api/categories/", s.categories["LOANS"]), finance.Category{Code: "LOANS", Name: "Loans", Kind: "asset", ParentID: &group})
	got := s.statement(s.browser, s.reports["balance"], toDecember)
	s.proven("balance sheet", got)
	s.equal("balance sheet", strings.Join(strings.Split(table(got, 0), "\n")[1:7], "\n"),
		text("Assets: ", "Current assets: ", "Cash: 93400", "Total current assets: 93400", "Loans: 40000", "Total assets: 133400"))
	if got.Lines[1].Style != "heading" || got.Lines[2].Depth != 2 || got.Lines[3].Style != "subtotal" || got.Lines[3].Own {
		t.Errorf("got %+v", got.Lines[:4])
	}
}

func TestLimitedUserSeesOwnStatement(t *testing.T) {
	s := newLender(t)
	s.example()
	jane := s.colleague("jane", &s.id, &s.coast.ID, access.SeeReports, access.SeeLedger)
	branch := s.dimension("BRANCH").ID
	got := s.statement(jane, s.reports["balance"], fmt.Sprint(toDecember, "&split=", branch, ":2"))
	if got.Complete || len(got.Parts) != 2 || got.Parts[1].Name != "Mombasa" || figure(got.Lines[1].Cells[0][0]) != "-36500" || figure(got.Lines[1].Cells[1][0]) != "-36500" {
		t.Errorf("got %+v", got)
	}
	lines := s.ledger(jane, 0, behind(got, got.Lines[1], 0, got.Columns[0]))
	if sum := s.follow(lines); sum.String() != "-36500" || lines.Complete || lines.Figure != "Balance sheet: Cash" {
		t.Errorf("got %s, %+v", sum, lines)
	}
	if other := s.statement(jane, s.reports["income"], fmt.Sprint(toDecember, "&value=", s.nairobi.ID)); figure(other.Lines[len(other.Lines)-1].Cells[0][0]) != "0" {
		t.Errorf("a limited user sees another branch: %+v", other)
	}
	// Someone who is limited to a branch gets that branch as the part, also when the split is by region.
	omar := s.colleague("omar", &s.id, &s.mombasa.ID, access.SeeReports)
	if got := s.statement(omar, s.reports["income"], fmt.Sprint(toDecember, "&split=", branch, ":1")); len(got.Parts) != 2 || got.Parts[1].Name != "Mombasa" {
		t.Errorf("got %+v", got.Parts)
	}
	omar.refused("GET", s.path+"/ledger?"+behind(got, got.Lines[1], 0, got.Columns[0]), nil, 403, "permission")
	omar.refused("GET", fmt.Sprint("/api/reports/", s.reports["income"]), nil, 403, "permission")
	omar.refused("POST", "/api/reports", finance.ReportCopy{Name: "X", ReportID: s.reports["income"]}, 403, "permission")

	// A draft is only for those who may change it.
	id, _ := s.lendingStatement()
	if all := list[finance.Report](omar, "/api/reports"); len(all) != 4 {
		t.Errorf("got %+v", all)
	}
	omar.refused("GET", fmt.Sprint(s.path, "/statement?report=", id, "&version=1&", toDecember), nil, 404, "version does not exist")
	other := s.company("TWO")
	s.addYear(other, "2026-01-01")
	jane.refused("GET", fmt.Sprintf("/api/companies/%d/statement?report=%d&%s", other, s.reports["income"], toDecember), nil, 403, "permission")
	if got := fetch[finance.Statement](s.browser, fmt.Sprintf("/api/companies/%d/statement?report=%d&%s", other, s.reports["balance"], toDecember)); figure(got.Lines[1].Cells[0][0]) != "0" {
		t.Errorf("another company has figures: %+v", got.Lines)
	}
}

func TestWrongStatementRequestsAreRefused(t *testing.T) {
	s := newLender(t)
	statement := fmt.Sprint(s.path, "/statement?report=", s.reports["income"], "&")
	for query, text := range map[string]string{
		"": "Choose a period", "to=2026-12-30": "Choose a period", toDecember + "&split=x": "not complete", toDecember + "&split=1": "not complete", toDecember + "&split=1:1:1": "not complete",
		toDecember + "&value=x": "not complete", toDecember + "&compare=previous": "cannot be compared", toDecember + "&compare=x": "cannot be compared", toDecember + "&version=x": "not complete",
	} {
		s.refused("GET", statement+query, nil, 422, text)
	}
	s.refused("GET", s.path+"/statement?"+toDecember, nil, 422, "not complete")
	s.refused("GET", s.path+"/statement?report=999&"+toDecember, nil, 404, "does not exist")
	s.refused("GET", statement+toDecember+"&split=999:1", nil, 404, "dimension does not exist")
	s.refused("GET", statement+toDecember+"&value=999", nil, 404, "value does not exist")
	s.refused("GET", statement+toDecember+"&version=9", nil, 404, "version does not exist")
	for _, row := range []string{"RESULT", "H_COSTS", "NOTHING", ""} {
		s.refused("GET", fmt.Sprint(s.path, "/ledger?report=", s.reports["income"], "&row=", row, "&", toDecember), nil, 404, "no lines of its own")
	}

	id, d := s.lendingStatement()
	good := d.Layout
	for text, change := range map[string]func(*finance.Layout){
		"has 1 to 300 rows":                    func(l *finance.Layout) { l.Rows = nil },
		"has 1 to 12 columns":                  func(l *finance.Layout) { l.Columns = nil },
		"Row 2: another one has the code":      func(l *finance.Layout) { l.Rows[1].Code = "int_inc" },
		"Row 1: use a code":                    func(l *finance.Layout) { l.Rows[0].Code = "1A" },
		"Row 1: enter a name":                  func(l *finance.Layout) { l.Rows[0].Label = " " },
		"Row 1: choose at least one":           func(l *finance.Layout) { l.Rows[0].Categories = nil },
		"Row 1: choose which amount":           func(l *finance.Layout) { l.Rows[0].Measure = "x" },
		"Row 1: choose what the row":           func(l *finance.Layout) { l.Rows[0].Type = "x" },
		"Row 1: this look":                     func(l *finance.Layout) { l.Rows[0].Style = "x" },
		"Row 1: this kind":                     func(l *finance.Layout) { l.Rows[0].Kinds = []string{"x"} },
		"Row 3: the formula cannot be read":    func(l *finance.Layout) { l.Rows[2].Formula = "SUM(INT_INC)" },
		"uses NOTHING, but no row":             func(l *finance.Layout) { l.Rows[2].Formula = "NOTHING" },
		"needs its own result":                 func(l *finance.Layout) { l.Rows[2].Formula = "SURPLUS" },
		"but a heading has no amount":          func(l *finance.Layout) { l.Rows[0] = finance.ReportRow{Code: "INT_INC", Label: "X", Type: "heading"} },
		"Column 1: this period":                func(l *finance.Layout) { l.Columns[0].Period = "x" },
		"Column 5: enter a name":               func(l *finance.Layout) { l.Columns[4].Label = "" },
		"Column 5: the formula cannot be read": func(l *finance.Layout) { l.Columns[4].Formula = "a b" },
		"uses SURPLUS, but no column":          func(l *finance.Layout) { l.Columns[4].Formula = "SURPLUS" },
		"At least one column needs a period": func(l *finance.Layout) {
			l.Columns = []finance.ReportColumn{{Code: "A", Label: "A", Formula: "1"}}
		},
		"Proof: there is no amount":         func(l *finance.Layout) { l.Proof.Left = "NOTHING" },
		"Proof: the formula cannot be read": func(l *finance.Layout) { l.Proof.Left = "a ! b" },
		"category of a row does not exist":  func(l *finance.Layout) { l.Rows[0].Categories = []int32{999} },
		"Keep this text to 200 characters":  func(l *finance.Layout) { l.Rows[0].Label = strings.Repeat("x", 201) },
		"Row 3: the formula ends too early": func(l *finance.Layout) { l.Rows[2].Formula = "INT_INC +" },
	} {
		layout := finance.Layout{Rows: slices.Clone(good.Rows), Columns: slices.Clone(good.Columns), Proof: good.Proof}
		change(&layout)
		s.refused("PUT", fmt.Sprint("/api/reports/", id), finance.ReportChange{Name: d.Name, Version: d.Version, Revision: d.Revision, Layout: layout}, 422, text)
	}
}

func dayBefore(day string) string {
	at, _ := time.Parse(time.DateOnly, day)
	return at.AddDate(0, 0, -1).Format(time.DateOnly)
}
