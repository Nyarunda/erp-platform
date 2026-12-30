package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

func (s *shop) on(date string, lines ...finance.JournalLine) finance.JournalRef {
	s.t.Helper()
	in := s.journal(lines...)
	in.Date = date
	return s.post(s.browser, in)
}

func fetch[T any](b *browser, address string) (out T) {
	b.t.Helper()
	if status := b.send("GET", address, nil, &out); status != 200 {
		b.refused("GET", address, nil, 200, "")
		b.t.FailNow()
	}
	return out
}

func (s *shop) balances(as *browser, query string) finance.TrialBalance {
	s.t.Helper()
	return fetch[finance.TrialBalance](as, s.path+"/trial-balance?"+query)
}

func (s *shop) ledger(as *browser, account int32, query string) finance.Ledger {
	s.t.Helper()
	return fetch[finance.Ledger](as, fmt.Sprint(s.path, "/ledger?account=", account, "&", query))
}

func sides(s finance.Sides) string { return s.Debit.String() + "/" + s.Credit.String() }

// written is the opening balance, the movement and the closing balance, each as debit/credit.
func written(a finance.Amounts) string {
	return sides(a.Opening) + " " + sides(a.Movement) + " " + sides(a.Closing)
}

func rowsOf(b finance.TrialBalance) map[string]string {
	out := map[string]string{}
	for _, r := range b.Rows {
		out[r.Code] = written(r.Amounts)
	}
	return out
}

func (s *shop) equal(what, got, want string) {
	s.t.Helper()
	if got != want {
		s.t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

// newTradingShop has a group with two accounts, and journals in January and February.
func newTradingShop(t *testing.T) (*shop, finance.Account) {
	t.Helper()
	s, _ := newShop(t)
	money := s.account(s.id, finance.Account{Code: "1000", Name: "Money", CategoryID: s.bank.CategoryID, Type: "general", Group: true, Active: true})
	s.bank.ParentID = &money.ID
	s.save("PUT", fmt.Sprint(s.path, "/accounts/", s.bank.ID), s.bank)
	s.clearing.ParentID = &money.ID
	s.save("PUT", fmt.Sprint(s.path, "/accounts/", s.clearing.ID), s.clearing)
	s.on("2026-01-10", line(s.rent, "100", "", s.mombasa), line(s.bank, "", "100", s.mombasa))
	s.on("2026-01-20", line(s.rent, "40.25", "", s.nairobi), line(s.bank, "", "40.25", s.nairobi))
	s.on("2026-02-05", line(s.clearing, "30", "", s.mombasa), line(s.bank, "", "30", s.mombasa))
	s.on("2026-02-05", line(s.bank, "500", "", s.nairobi), line(s.rent, "", "500", s.nairobi))
	return s, money
}

const february = "from=2026-02-01&to=2026-02-28"

func TestTrialBalance(t *testing.T) {
	s, _ := newTradingShop(t)
	got := s.balances(s.browser, february)
	s.equal("rows", fmt.Sprint(rowsOf(got)), fmt.Sprint(map[string]string{
		"1000": "0/140.25 530/30 359.75/0", // a group: the net of the two below
		"1010": "0/140.25 500/30 329.75/0",
		"1900": "0/0 30/0 30/0",
		"6100": "140.25/0 0/500 0/359.75",
	}))
	s.equal("total", written(got.Total), "140.25/140.25 530/530 359.75/359.75")
	if !got.Complete || got.Rows[0].Code != "1000" || !got.Rows[0].Group || *got.Rows[1].ParentID != got.Rows[0].ID {
		t.Errorf("got %+v", got)
	}
	s.equal("both months", written(s.balances(s.browser, "from=2026-01-01&to=2026-02-28").Total), "0/0 670.25/670.25 359.75/359.75")
	s.equal("a region", fmt.Sprint(rowsOf(s.balances(s.browser, fmt.Sprint(february, "&value=", s.coast.ID)))), fmt.Sprint(map[string]string{
		"1000": "0/100 30/30 0/100", "1010": "0/100 0/30 0/130", "1900": "0/0 30/0 30/0", "6100": "100/0 0/0 100/0",
	}))
	// What comes to nil in every column is left out.
	first := s.on("2026-01-31", line(s.clearing, "7", ""), line(s.bank, "", "7"))
	s.send("POST", fmt.Sprint(s.path, "/journals/", first.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "x"}, nil)
	if _, ok := rowsOf(s.balances(s.browser, "from=2026-03-01&to=2026-03-31"))["1900"]; !ok {
		t.Error("an account with only an opening balance is missing")
	}
	if rows := rowsOf(s.balances(s.browser, fmt.Sprint("from=2026-01-01&to=2026-01-31&value=", s.nairobi.ID))); rows["1900"] != "" || len(rows) != 3 {
		t.Errorf("got %v", rows)
	}
}

// TestEveryBalanceOpensItsLines is the done criterion of the roadmap.
func TestEveryBalanceOpensItsLines(t *testing.T) {
	s, _ := newTradingShop(t)
	for _, value := range []string{"", fmt.Sprint("&value=", s.coast.ID), fmt.Sprint("&value=", s.nairobi.ID)} {
		rows := s.balances(s.browser, february+value).Rows
		if len(rows) < 3 {
			t.Fatalf("value %q: only %d rows", value, len(rows))
		}
		for _, row := range rows {
			what := row.Code + value
			opening := s.ledger(s.browser, row.ID, "to=2026-01-31"+value)
			s.equal(what+" opening", sides(opening.Closing), sides(row.Opening))
			s.equal(what+" opening lines", s.follow(opening).String(), row.Opening.Debit.Sub(row.Opening.Credit).String())
			movement := s.ledger(s.browser, row.ID, february+value)
			s.equal(what, written(movement.Amounts), written(row.Amounts))
			s.equal(what+" lines", s.follow(movement).String(), row.Movement.Debit.Sub(row.Movement.Credit).String())
		}
	}
}

// follow checks that the lines lead from one balance to the next, and returns their sum.
func (s *shop) follow(l finance.Ledger) decimal.Decimal {
	s.t.Helper()
	start := l.Opening.Debit.Sub(l.Opening.Credit)
	sum := decimal.Decimal{}
	for _, one := range l.Lines {
		sum = sum.Add(one.Debit).Sub(one.Credit)
		if now := one.Balance.Debit.Sub(one.Balance.Credit); !now.Equal(start.Add(sum)) {
			s.t.Errorf("line %+v does not follow from the one before", one)
		}
	}
	if !start.Add(sum).Equal(l.Closing.Debit.Sub(l.Closing.Credit)) {
		s.t.Errorf("the lines lead to %s, not to %s", start.Add(sum), sides(l.Closing))
	}
	return sum
}

func TestLedgerBetweenAnyDates(t *testing.T) {
	s, money := newTradingShop(t)
	late := s.journal(line(s.rent, "1", ""), line(s.bank, "", "1"))
	late.Date, late.Lines[1].Note = "2026-01-15", "Late"
	s.post(s.browser, late) // comes before the lines of later dates
	got := s.ledger(s.browser, s.bank.ID, "from=2026-01-11&to=2026-02-05")
	s.equal("amounts", written(got.Amounts), "0/100 500/71.25 328.75/0")
	s.follow(got)
	lines := []string{}
	for _, l := range got.Lines {
		lines = append(lines, l.Date+" "+l.Document+" "+sides(l.Balance))
	}
	s.equal("lines", strings.Join(lines, ", "),
		"2026-01-15 JV-00005 0/101, 2026-01-20 JV-00002 0/141.25, 2026-02-05 JV-00003 0/171.25, 2026-02-05 JV-00004 328.75/0")
	l := got.Lines[1]
	if !l.Journal || l.Reference != "RENT-JAN" || l.Description != "Rent for January" || l.Account != "1010 Bank" || len(l.Values) != 1 || l.Values[0].Name != "Nairobi" ||
		l.Currency != "KES" || got.Lines[0].Note != "Late" || len(got.Lines[0].Values) != 0 || got.Next != "" || !got.Complete {
		t.Errorf("got %+v", got)
	}
	if group := s.ledger(s.browser, money.ID, "to=2026-02-05"); len(group.Lines) != 6 || written(group.Amounts) != "0/0 530/171.25 358.75/0" {
		t.Errorf("got %+v", group)
	}
	for query, want := range map[string]string{
		"from=2026-01-10&to=2026-01-10": "0/0 0/100 0/100",
		"from=2026-02-06&to=2026-02-07": "328.75/0 0/0 328.75/0",
		"to=2025-12-31":                 "0/0 0/0 0/0",
		"from=2027-06-01&to=2030-01-01": "328.75/0 0/0 328.75/0", // after the last fiscal year
	} {
		s.equal(query, written(s.ledger(s.browser, s.bank.ID, query).Amounts), want)
	}
}

func TestLedgerPages(t *testing.T) {
	s, _ := newShop(t)
	many := []finance.JournalLine{line(s.bank, "", "251")}
	for range 251 {
		many = append(many, line(s.rent, "1", ""))
	}
	s.on("2026-01-05", line(s.rent, "10", ""), line(s.bank, "", "10"))
	s.on("2026-01-10", many...) // one journal runs over three pages
	s.on("2026-01-10", line(s.rent, "5", ""), line(s.bank, "", "5"))
	seen, next, running := map[string]bool{}, "", decimal.NewFromInt(10)
	for page := 1; page == 1 || next != ""; page++ {
		got := s.ledger(s.browser, s.rent.ID, "from=2026-01-06&to=2026-01-31&after="+url.QueryEscape(next))
		if page == 1 {
			s.equal("amounts", written(got.Amounts), "10/0 256/0 266/0")
			// Someone posts while the user reads on.
			s.on("2026-01-10", line(s.rent, "3", ""), line(s.bank, "", "3"))
		}
		for _, l := range got.Lines {
			key := fmt.Sprint(l.BatchID, "-", l.Line)
			running = running.Add(l.Debit)
			if seen[key] || !l.Balance.Debit.Equal(running) {
				t.Fatalf("page %d: line %s is repeated, or its balance is not %s", page, key, running)
			}
			seen[key] = true
		}
		next = got.Next
	}
	if len(seen) != 253 || running.String() != "269" {
		t.Errorf("got %d lines that lead to %s", len(seen), running)
	}
}

func TestLimitedUserSeesOwnLedger(t *testing.T) {
	s, _ := newTradingShop(t)
	jane := s.colleague("jane", &s.id, &s.coast.ID, access.SeeLedger)
	s.on("2026-01-21", line(s.rent, "9", ""), line(s.bank, "", "9")) // of no branch
	got := s.balances(jane, "from=2026-01-01&to=2026-02-28")
	s.equal("rows", fmt.Sprint(rowsOf(got)), fmt.Sprint(map[string]string{
		"1000": "0/0 30/130 0/100", "1010": "0/0 0/130 0/130", "1900": "0/0 30/0 30/0", "6100": "0/0 100/0 100/0",
	}))
	ledger := s.ledger(jane, s.bank.ID, "from=2026-01-15&to=2026-02-28")
	s.follow(ledger)
	if got.Complete || ledger.Complete || len(ledger.Lines) != 1 || written(ledger.Amounts) != "0/100 0/30 0/130" {
		t.Errorf("got %+v", ledger)
	}
	if other := s.ledger(jane, s.bank.ID, fmt.Sprint("to=2026-02-28&value=", s.nairobi.ID)); len(other.Lines) != 0 || !other.Closing.Credit.IsZero() {
		t.Errorf("a limited user sees another branch: %+v", other)
	}
	if rows := s.balances(jane, fmt.Sprint(february, "&value=", s.nairobi.ID)).Rows; len(rows) != 0 {
		t.Errorf("a limited user sees another branch: %+v", rows)
	}
	jane.refused("GET", s.path+"/journals", nil, 403, "permission")
	poster := s.colleague("omar", &s.id, nil, access.PostJournals)
	poster.refused("GET", s.path+"/trial-balance?"+february, nil, 403, "permission")
	elsewhere := s.colleague("lucy", &s.other, nil, access.SeeLedger)
	elsewhere.refused("GET", s.path+"/trial-balance?"+february, nil, 403, "permission")
	elsewhere.refused("GET", fmt.Sprint(s.path, "/ledger?to=2026-02-28&account=", s.bank.ID), nil, 403, "permission")
}

func TestWrongLedgerRequestsAreRefused(t *testing.T) {
	s, _ := newTradingShop(t)
	for query, text := range map[string]string{
		"": "first and a last period", "from=2026-02-02&to=2026-02-28": "first and a last period", "from=2026-02-01&to=2026-02-27": "first and a last period",
		"from=2026-02-01&to=2026-01-31": "first and a last period", "from=x&to=y": "first and a last period", february + "&value=x": "not complete",
	} {
		s.refused("GET", s.path+"/trial-balance?"+query, nil, 422, text)
	}
	s.refused("GET", s.path+"/trial-balance?"+february+"&value=999", nil, 404, "value does not exist")
	bank := fmt.Sprint(s.path, "/ledger?account=", s.bank.ID)
	for address, text := range map[string]string{
		s.path + "/ledger?to=2026-02-28": "Choose an account", bank: "first and a last date", bank + "&from=2026-02-30&to=2026-03-01": "first and a last date",
		bank + "&from=2026-02-02&to=2026-02-01": "first and a last date", bank + "&to=2026-02-01&after=x": "not complete",
		bank + "&from=2026-02-01&to=2026-02-28&after=" + url.QueryEscape("2026-01-01 1 1"): "not complete",
	} {
		s.refused("GET", address, nil, 422, text)
	}
	s.refused("GET", bank+"&to=2026-02-28&value=999", nil, 404, "value does not exist")

	theirs := fmt.Sprintf("/api/companies/%d", s.other)
	s.refused("GET", fmt.Sprint(theirs, "/ledger?to=2026-02-28&account=", s.bank.ID), nil, 404, "account does not exist")
	s.refused("GET", theirs+"/trial-balance?"+february, nil, 422, "first and a last period") // it has no year yet
	s.addYear(s.other, "2026-01-01")
	if got := fetch[finance.TrialBalance](s.browser, theirs+"/trial-balance?"+february); len(got.Rows) != 0 || written(got.Total) != "0/0 0/0 0/0" {
		t.Errorf("got %+v", got)
	}
}
