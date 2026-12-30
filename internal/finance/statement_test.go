package finance

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// yearsFrom makes years that follow each other, each with a number of months.
func yearsFrom(first string, months ...int) (list []Year) {
	for _, length := range months {
		y := Year{Starts: first, Ends: lastOfMonth(monthsLater(first, length-1))}
		for i := range length {
			starts := monthsLater(first, i)
			y.Periods = append(y.Periods, Period{Starts: starts, Ends: lastOfMonth(starts)})
		}
		list, first = append(list, y), monthsLater(first, length)
	}
	return list
}

func TestColumnDates(t *testing.T) {
	calendar, july := yearsFrom("2025-01-01", 12, 12), yearsFrom("2023-07-01", 12, 12, 12)
	short := yearsFrom("2025-09-01", 4, 12, 12) // the first year has four months
	for _, one := range []struct {
		years    []Year
		rule, to string
		want     string // first day, last day, first day of its fiscal year, name
	}{
		{calendar, "period", "2026-02-28", "2026-02-01 2026-02-28 2026-01-01 Feb 2026"},
		{calendar, "previous", "2026-03-31", "2026-02-01 2026-02-28 2026-01-01 Feb 2026"},
		{calendar, "previous", "2026-01-31", "2025-12-01 2025-12-31 2025-01-01 Dec 2025"},
		{calendar, "previous", "2025-01-31", "blank Dec 2024"},
		{calendar, "year_to_date", "2026-02-28", "2026-01-01 2026-02-28 2026-01-01 Jan to Feb 2026"},
		{calendar, "period_last_year", "2026-02-28", "2025-02-01 2025-02-28 2025-01-01 Feb 2025"},
		{calendar, "last_year_to_date", "2026-02-28", "2025-01-01 2025-02-28 2025-01-01 Jan to Feb 2025"},
		{calendar, "last_year", "2026-02-28", "2025-01-01 2025-12-31 2025-01-01 Jan to Dec 2025"},
		{calendar, "last_year", "2025-02-28", "blank Last year"},
		{calendar, "last_year_to_date", "2025-02-28", "blank Jan to Feb 2024"},
		{calendar, "twelve_months", "2026-02-28", "2025-03-01 2026-02-28 2026-01-01 Mar 2025 to Feb 2026"},
		{calendar, "twelve_months", "2025-12-31", "2025-01-01 2025-12-31 2025-01-01 Jan to Dec 2025"},
		{calendar, "twelve_months", "2025-11-30", "blank Dec 2024 to Nov 2025"}, // eleven months would look like twelve
		{july, "year_to_date", "2025-08-31", "2025-07-01 2025-08-31 2025-07-01 Jul to Aug 2025"},
		{july, "last_year_to_date", "2026-02-28", "2024-07-01 2025-02-28 2024-07-01 Jul 2024 to Feb 2025"},
		{july, "last_year", "2025-08-31", "2024-07-01 2025-06-30 2024-07-01 Jul 2024 to Jun 2025"},
		{july, "period_last_year", "2025-02-28", "2024-02-01 2024-02-29 2023-07-01 Feb 2024"}, // a leap year
		{july, "previous", "2024-03-31", "2024-02-01 2024-02-29 2023-07-01 Feb 2024"},
		{short, "last_year", "2026-10-31", "2025-09-01 2025-12-31 2025-09-01 Sep to Dec 2025"},
		{short, "last_year_to_date", "2026-10-31", "blank Jan to Oct 2025"},
		{short, "period_last_year", "2026-10-31", "2025-10-01 2025-10-31 2025-09-01 Oct 2025"},
		{short, "twelve_months", "2026-10-31", "2025-11-01 2026-10-31 2026-01-01 Nov 2025 to Oct 2026"},
	} {
		c := columnsAt(one.years, "income", []ReportColumn{{Code: "A", Period: one.rule}}, one.to)[0]
		got := strings.Join([]string{c.From, c.To, c.YearStarts, c.Label}, " ")
		if c.Blank {
			got = "blank " + c.Label
		}
		if got != one.want {
			t.Errorf("%s at %s: got %s, want %s", one.rule, one.to, got, one.want)
		}
	}
	if got := columnsAt(calendar, "balance", []ReportColumn{{Code: "A", Period: "year_to_date"}}, "2026-02-28")[0].Label; got != "28 Feb 2026" {
		t.Errorf("got %s", got)
	}
}

func TestCheckFindsAccounts(t *testing.T) {
	cash, operating, one := "cash", "operating", int32(1)
	c := newChart([]financedb.ListAllAccountsRow{
		{AccountID: 11, CompanyID: 1, Company: "ONE", Code: "1000", Name: "Bank", CategoryID: 2, Kind: "asset"},
		{AccountID: 12, CompanyID: 1, Company: "ONE", Code: "1200", Name: "Loans", CategoryID: 3, Kind: "asset"},
		{AccountID: 13, CompanyID: 1, Company: "ONE", Code: "3000", Name: "Capital", CategoryID: 4, Kind: "equity"},
		{AccountID: 14, CompanyID: 1, Company: "ONE", Code: "4000", Name: "Sales", CategoryID: 5, Kind: "income"},
		{AccountID: 15, CompanyID: 1, Company: "ONE", Code: "5000", Name: "Rent", CategoryID: 6, Kind: "expense"},
	}, []Category{
		{ID: 1, Name: "Assets", Kind: "asset"}, {ID: 2, Name: "Cash", Kind: "asset", ParentID: &one, CashFlowClass: &cash},
		{ID: 3, Name: "Loans", Kind: "asset", ParentID: &one, CashFlowClass: &operating},
		{ID: 4, Name: "Capital", Kind: "equity"}, {ID: 5, Name: "Sales", Kind: "income"}, {ID: 6, Name: "Rent", Kind: "expense"},
	})
	row := func(measure string, categories ...int32) ReportRow {
		return ReportRow{Code: fmt.Sprintf("R%d%d%s", len(categories), categories[0], strings.ToUpper(measure)), Type: "accounts", Measure: measure, Categories: categories}
	}
	memo := row(measureMovement, 5)
	memo.Memo = true
	for name, one := range map[string]struct {
		statement string
		rows      []ReportRow
		want      string
	}{
		"complete, with a group":   {"balance", []ReportRow{row(measureClosing, 1), row(measureClosing, 4), row(measureThisYear, 5, 6), row(measureEarlier, 5, 6)}, ""},
		"missing":                  {"balance", []ReportRow{row(measureClosing, 1), row(measureClosing, 5, 6)}, "These accounts are missing: 3000 Capital."},
		"half missing":             {"balance", []ReportRow{row(measureClosing, 1, 4), row(measureThisYear, 5, 6)}, "These accounts are missing: 4000 Sales, 5000 Rent."},
		"twice":                    {"balance", []ReportRow{row(measureClosing, 1, 4, 5, 6), row(measureClosing, 2)}, "These accounts are counted twice: 1000 Bank."},
		"twice in parts":           {"balance", []ReportRow{row(measureClosing, 1, 4, 5, 6), row(measureThisYear, 6)}, "These accounts are counted twice: 5000 Rent."},
		"a memo row does not":      {"income", []ReportRow{row(measureMovement, 5, 6), memo}, ""},
		"only a memo row":          {"income", []ReportRow{row(measureMovement, 6), memo}, "These accounts are missing: 4000 Sales."},
		"a wrong kind":             {"income", []ReportRow{row(measureMovement, 5, 6, 2)}, "These accounts, or the amounts chosen for them, do not belong on this statement: 1000 Bank."},
		"a wrong amount":           {"income", []ReportRow{row(measureMovement, 5, 6), row(measureClosing, 5)}, "These accounts, or the amounts chosen for them, do not belong on this statement: 4000 Sales."},
		"no class":                 {"cash", []ReportRow{row(measureMovement, 5, 6, 3), row(measureOpening, 2), row(measureClosing, 2)}, "The category of these accounts has no cash flow class: 3000 Capital."},
		"changes in equity":        {"equity", []ReportRow{row(measureOpening, 4, 5, 6), row(measureMovement, 4, 5, 6), row(measureClosing, 4, 5, 6)}, ""},
		"changes in equity, short": {"equity", []ReportRow{row(measureOpening, 4, 5, 6), row(measureMovement, 4, 5), row(measureClosing, 4, 5, 6)}, "These accounts are missing: 5000 Rent."},
	} {
		words := []string{}
		for _, p := range c.check(one.statement, Layout{Rows: one.rows}) {
			words = append(words, p.String())
		}
		if got := strings.Join(words, " "); got != one.want {
			t.Errorf("%s: got %q, want %q", name, got, one.want)
		}
	}

	// A total that leaves out a row is found by the proof, although every account has a row.
	rows := []ReportRow{row(measureClosing, 1), row(measureClosing, 4), row(measureClosing, 5, 6),
		{Code: "TOTAL", Type: "formula", Formula: "R14CLOSING + R25CLOSING"}, {Code: "SHORT", Type: "formula", Formula: "R14CLOSING"}}
	for right, fits := range map[string]bool{"-TOTAL": true, "0 - R14CLOSING - R25CLOSING": true, "TOTAL": false, "-SHORT": false, "": false, "1 / 0": false} {
		problems, err := c.testProof(Layout{Rows: rows, Proof: ReportProof{"R11CLOSING", right}})
		if err != nil || (len(problems) == 0) != fits {
			t.Errorf("proof with %q: got %v, %v", right, problems, err)
		}
	}
	many := ReportProblem{"These accounts are missing.", slices.Repeat([]string{"1 A"}, 12)}
	if got := many.String(); !strings.HasSuffix(got, "1 A and 2 more.") {
		t.Errorf("got %s", got)
	}
}
