package finance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// ReportProblem says why a statement is not complete, and which accounts cause it.
type ReportProblem struct {
	Text     string   `json:"text"`
	Accounts []string `json:"accounts"`
}

func (p ReportProblem) String() string {
	const most = 10
	if len(p.Accounts) == 0 {
		return p.Text
	}
	names, more := p.Accounts, ""
	if len(names) > most {
		names, more = names[:most], fmt.Sprintf(" and %d more", len(p.Accounts)-most)
	}
	return strings.TrimSuffix(p.Text, ".") + ": " + strings.Join(names, ", ") + more + "."
}

// chart is what a statement can choose from: the accounts that can have lines, and all categories.
type chart struct {
	accounts   []financedb.ListAllAccountsRow
	categories []Category
	byID       map[int32]Category
	parents    map[int32]*int32
}

// readChart reads the accounts of one company, or of every company.
func readChart(s *access.Session, companyID *int32) (chart, error) {
	accounts, err := queries(s).ListAllAccounts(s.Context(), companyID)
	if err != nil {
		return chart{}, err
	}
	categories, err := Categories(s)
	return newChart(accounts, categories), err
}

func newChart(accounts []financedb.ListAllAccountsRow, categories []Category) chart {
	c := chart{accounts, categories, map[int32]Category{}, map[int32]*int32{}}
	for _, one := range categories {
		c.byID[one.ID], c.parents[one.ID] = one, one.ParentID
	}
	return c
}

func (c chart) cashFlow(a financedb.ListAllAccountsRow) string {
	if class := c.byID[a.CategoryID].CashFlowClass; class != nil {
		return *class
	}
	return ""
}

// of returns the accounts of a row.
func (c chart) of(r ReportRow) []financedb.ListAllAccountsRow {
	if r.Type != "accounts" {
		return nil
	}
	chosen := map[int32]bool{}
	for _, id := range r.Categories {
		for _, inside := range within(c.parents, id) {
			chosen[inside] = true
		}
	}
	var list []financedb.ListAllAccountsRow
	for _, a := range c.accounts {
		if (len(r.Categories) == 0 || chosen[a.CategoryID]) && (len(r.Kinds) == 0 || slices.Contains(r.Kinds, a.Kind)) &&
			(len(r.CashFlow) == 0 || slices.Contains(r.CashFlow, c.cashFlow(a))) {
			list = append(list, a)
		}
	}
	return list
}

func hasResult(kind string) bool { return kind == "income" || kind == "expense" }

// needs lists the amounts of an account that a statement must have, each exactly once.
func (c chart) needs(statement string, a financedb.ListAllAccountsRow) []string {
	switch {
	case statement == "balance":
		return []string{measureEarlier, measureThisYear}
	case statement == "income" && hasResult(a.Kind):
		return []string{measureMovement}
	case statement == "cash" && !hasResult(a.Kind) && c.cashFlow(a) == "cash":
		return []string{measureOpening, measureClosing}
	case statement == "cash":
		return []string{measureMovement}
	case statement == "equity" && (hasResult(a.Kind) || a.Kind == "equity"):
		return []string{measureOpening, measureMovement, measureClosing}
	}
	return nil
}

// gives lists the amounts that a row counts for the check.
func gives(statement string, r ReportRow) []string {
	if statement == "balance" && r.Measure == measureClosing {
		return []string{measureEarlier, measureThisYear}
	}
	return []string{r.Measure}
}

// check finds accounts that are missing, counted twice or do not belong.
func (c chart) check(statement string, layout Layout) []ReportProblem {
	given := map[int32]map[string]int{}
	for _, r := range layout.Rows {
		if r.Memo {
			continue
		}
		for _, a := range c.of(r) {
			if given[a.AccountID] == nil {
				given[a.AccountID] = map[string]int{}
			}
			for _, amount := range gives(statement, r) {
				given[a.AccountID][amount]++
			}
		}
	}
	companies := map[int32]bool{}
	for _, a := range c.accounts {
		companies[a.CompanyID] = true
	}
	var unclassed, missing, twice, wrong []string
	for _, a := range c.accounts {
		name := a.Code + " " + a.Name
		if len(companies) > 1 {
			name = a.Company + ": " + name
		}
		needs := c.needs(statement, a)
		lacks, repeats, extra := false, false, false
		for _, amount := range needs {
			lacks = lacks || given[a.AccountID][amount] == 0
			repeats = repeats || given[a.AccountID][amount] > 1
		}
		for amount := range given[a.AccountID] {
			extra = extra || !slices.Contains(needs, amount)
		}
		if lacks && statement == "cash" && c.cashFlow(a) == "" {
			unclassed = append(unclassed, name)
		} else if lacks {
			missing = append(missing, name)
		}
		if repeats {
			twice = append(twice, name)
		}
		if extra {
			wrong = append(wrong, name)
		}
	}
	problems := []ReportProblem{}
	for _, p := range []ReportProblem{
		{"The category of these accounts has no cash flow class.", unclassed},
		{"These accounts are missing.", missing},
		{"These accounts are counted twice.", twice},
		{"These accounts, or the amounts chosen for them, do not belong on this statement.", wrong},
	} {
		if len(p.Accounts) > 0 {
			problems = append(problems, p)
		}
	}
	return problems
}

// checkEverywhere checks a definition against the accounts of every company, and tests its proof.
func checkEverywhere(s *access.Session, d Definition) ([]ReportProblem, error) {
	c, err := readChart(s, nil)
	if err != nil {
		return nil, err
	}
	problems := c.check(d.Statement, d.Layout)
	if len(problems) > 0 {
		return problems, nil // the proof would fail for the same reason
	}
	proof, err := c.testProof(d.Layout)
	return append(problems, proof...), err
}

// testProof calculates both sides of the proof with invented postings that balance, for each company.
// A total that leaves out a row then differs.
func (c chart) testProof(layout Layout) ([]ReportProblem, error) {
	left, errLeft := readFormula(layout.Proof.Left)
	right, errRight := readFormula(layout.Proof.Right)
	if errLeft != nil || errRight != nil {
		return []ReportProblem{{"Fill in both sides of the proof.", []string{}}}, nil
	}
	p, err := newPlan(layout, c)
	if err != nil {
		return nil, err
	}
	byCompany := map[int32][]financedb.ListAllAccountsRow{}
	for _, a := range c.accounts {
		byCompany[a.CompanyID] = append(byCompany[a.CompanyID], a)
	}
	for _, accounts := range byCompany {
		amounts, seed := map[int32]financedb.ReadStatementRow{}, int64(1)
		invent := func() decimal.Decimal {
			seed = seed * 48271 % 2147483647
			return decimal.NewFromInt(seed%100000 + 1)
		}
		var rest financedb.ReadStatementRow
		for i, a := range accounts {
			earlier, before, movement := invent(), invent(), invent()
			one := financedb.ReadStatementRow{Opening: earlier.Add(before), Movement: movement, ThisYear: before.Add(movement), Closing: earlier.Add(before).Add(movement)}
			if i == len(accounts)-1 {
				one = rest // takes what makes debits and credits equal
			} else {
				rest = financedb.ReadStatementRow{Opening: rest.Opening.Sub(one.Opening), Movement: rest.Movement.Sub(one.Movement),
					ThisYear: rest.ThisYear.Sub(one.ThisYear), Closing: rest.Closing.Sub(one.Closing)}
			}
			amounts[a.AccountID] = one
		}
		of := p.with(amounts).value
		l, r := left.value(of), right.value(of)
		if l == nil || r == nil || !l.Sub(*r).Round(6).IsZero() {
			return []ReportProblem{{fmt.Sprintf("The proof does not hold: %s and %s can differ. A total may leave out a row or count one twice.",
				layout.Proof.Left, layout.Proof.Right), []string{}}}, nil
		}
	}
	return nil, nil
}

// amountOf is the amount that a row takes from the sums of an account.
func amountOf(r ReportRow, sums financedb.ReadStatementRow) decimal.Decimal {
	var amount decimal.Decimal
	switch r.Measure {
	case measureMovement:
		amount = sums.Movement
	case measureOpening:
		amount = sums.Opening
	case measureClosing:
		amount = sums.Closing
	case measureThisYear:
		amount = sums.ThisYear
	case measureEarlier:
		amount = sums.Closing.Sub(sums.ThisYear)
	}
	if r.Reverse {
		return amount.Neg()
	}
	return amount
}

// plan is a layout that is ready to calculate: the accounts and the formula of each row.
type plan struct {
	rows     map[string]ReportRow
	accounts map[string][]int32
	formulas map[string]*formula
}

func newPlan(layout Layout, c chart) (plan, error) {
	p := plan{map[string]ReportRow{}, map[string][]int32{}, map[string]*formula{}}
	for _, r := range layout.Rows {
		p.rows[r.Code] = r
		for _, a := range c.of(r) {
			p.accounts[r.Code] = append(p.accounts[r.Code], a.AccountID)
		}
		if r.Type == "formula" {
			f, err := readFormula(r.Formula)
			if err != nil {
				return p, fmt.Errorf("row %s: %w", r.Code, err)
			}
			p.formulas[r.Code] = f
		}
	}
	return p, nil
}

// rowValues calculates the rows for one column and one part.
type rowValues struct {
	plan
	amounts map[int32]financedb.ReadStatementRow // of each account; nil for a blank column
	known   map[string]*decimal.Decimal
}

func (p plan) with(amounts map[int32]financedb.ReadStatementRow) *rowValues {
	return &rowValues{p, amounts, map[string]*decimal.Decimal{}}
}

func (v *rowValues) value(code string) *decimal.Decimal {
	if found, ok := v.known[code]; ok || v.amounts == nil {
		return found
	}
	var out *decimal.Decimal
	if f := v.formulas[code]; f != nil {
		out = f.value(v.value)
	} else if v.rows[code].Type == "accounts" {
		sum := v.sum(v.rows[code], v.accounts[code])
		out = &sum
	}
	v.known[code] = out
	return out
}

// sum adds up what a row takes from these accounts.
func (v *rowValues) sum(r ReportRow, accounts []int32) decimal.Decimal {
	sum := decimal.Decimal{}
	for _, id := range accounts {
		if own, ok := v.amounts[id]; ok {
			sum = sum.Add(amountOf(r, own))
		}
	}
	return sum
}
