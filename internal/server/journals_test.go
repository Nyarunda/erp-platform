package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

// shop is company ONE with a few accounts, two branches and January and February 2026 open.
type shop struct {
	*browser
	id, other                     int32
	path                          string
	bank, rent, clearing, debtors finance.Account
	coast, mombasa, nairobi       finance.Value
	year                          finance.Year
	keys                          int
}

func newShop(t *testing.T) (*shop, testdb.URLs) {
	t.Helper()
	admin, link, urls := startSystem(t)
	admin.setUp(link)
	s := &shop{browser: admin, id: admin.company("ONE"), other: admin.company("TWO")}
	s.path = fmt.Sprintf("/api/companies/%d", s.id)
	assets := s.category(finance.Category{Code: "ASSETS", Name: "Assets", Kind: "asset"})
	costs := s.category(finance.Category{Code: "COSTS", Name: "Costs", Kind: "expense"})
	open := func(code, name, kind string, category int32) finance.Account {
		return s.account(s.id, finance.Account{Code: code, Name: name, CategoryID: category, Type: kind, Active: true})
	}
	s.bank, s.rent = open("1010", "Bank", "bank", assets), open("6100", "Rent", "general", costs)
	s.clearing, s.debtors = open("1900", "Branch clearing", "general", assets), open("1100", "Customers", "receivable", assets)
	s.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch", CompanyIDs: []int32{s.id}})
	s.coast = s.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true})
	s.mombasa = s.value("BRANCH", finance.Value{Code: "MSA", Name: "Mombasa", ParentID: &s.coast.ID})
	s.nairobi = s.value("BRANCH", finance.Value{Code: "NBO", Name: "Nairobi"})
	s.year = s.addYear(s.id, "2026-01-01")
	s.save("PUT", periodAddress(s.id, s.year.Periods[1]), periodStatus{"open"})
	return s, urls
}

func line(account finance.Account, debit, credit string, values ...finance.Value) finance.JournalLine {
	l := finance.JournalLine{AccountID: account.ID, Debit: debit, Credit: credit, ValueIDs: []int32{}}
	for _, v := range values {
		l.ValueIDs = append(l.ValueIDs, v.ID)
	}
	return l
}

func (s *shop) key() string {
	s.keys++
	return fmt.Sprintf("test-journal-key-%d", s.keys)
}

func (s *shop) journal(lines ...finance.JournalLine) finance.NewJournal {
	return finance.NewJournal{Key: s.key(), JournalText: finance.JournalText{Date: "2026-01-31", Reference: " RENT-JAN ", Description: "Rent for January", Lines: lines}}
}

// post posts a journal of this company as a user, who may be a colleague.
func (s *shop) post(as *browser, in finance.NewJournal) (out finance.JournalRef) {
	s.t.Helper()
	if status := as.send("POST", s.path+"/journals", in, &out); status != 200 {
		as.refused("POST", s.path+"/journals", in, 200, "")
		s.t.FailNow()
	}
	return out
}

func (s *shop) read(as *browser, id int64) (out finance.Journal) {
	s.t.Helper()
	if status := as.send("GET", fmt.Sprint(s.path, "/journals/", id), nil, &out); status != 200 {
		s.t.Fatalf("read journal %d: %d", id, status)
	}
	return out
}

func TestJournals(t *testing.T) {
	s, _ := newShop(t)
	in := s.journal(line(s.rent, "1250.50", "", s.nairobi), line(s.bank, "", "1250.5"))
	in.Lines[0].Note = "Shop"
	first := s.post(s.browser, in)
	if first.Number != "JV-00001" || s.post(s.browser, in) != first {
		t.Errorf("got %+v, and another journal for the same request", first)
	}
	got := s.read(s.browser, first.ID)
	if got.Date != "2026-01-31" || got.Reference != "RENT-JAN" || got.Description != "Rent for January" || got.Total.String() != "1250.5" ||
		!got.Complete || got.Adjustment || *got.PostedBy != "Admin" || got.Reverses != nil || got.ReversedBy != nil || len(got.Entries) != 2 {
		t.Fatalf("got %+v", got)
	}
	if e := got.Entries[0]; e.Account != "6100 Rent" || e.Note != "Shop" || e.Debit.String() != "1250.5" || !e.Credit.IsZero() ||
		len(e.Values) != 1 || e.Values[0].Dimension != "Branch" || e.Values[0].Name != "Nairobi" || e.Automatic {
		t.Errorf("got %+v", e)
	}

	reverse := fmt.Sprint(s.path, "/journals/", first.ID, "/reverse")
	var second finance.JournalRef
	reversal := finance.Reversal{Key: s.key(), Date: "2026-02-01", Reason: "Paid twice"}
	if status := s.send("POST", reverse, reversal, &second); status != 200 || second.Number != "JV-00002" {
		t.Fatalf("reverse: %d %+v", status, second)
	}
	if got := s.read(s.browser, first.ID); got.ReversedBy == nil || *got.ReversedBy != second {
		t.Errorf("the original does not name its reversal: %+v", got.ReversedBy)
	}
	if got := s.read(s.browser, second.ID); *got.Reverses != first || got.Description != "Paid twice" || got.Entries[0].Credit.String() != "1250.5" {
		t.Errorf("got %+v", got)
	}
	again := reversal
	again.Key = s.key()
	s.refused("POST", reverse, again, 422, "already reversed")
	again.Reason = " "
	s.refused("POST", reverse, again, 422, "Give a reason")
	s.refused("POST", s.path+"/journals/999/reverse", reversal, 404, "does not exist")

	if all := list[finance.Journal](s.browser, s.path+"/journals"); len(all) != 2 || all[0].JournalRef != second || all[1].JournalRef != first {
		t.Errorf("got %+v", all)
	}
	if older := list[finance.Journal](s.browser, fmt.Sprint(s.path, "/journals?before=", second.ID)); len(older) != 1 {
		t.Errorf("got %+v", older)
	}
	s.recorded("journal.posted", "journal.reversed")
	activity := list[access.Activity](s.browser, "/api/activity")
	if n := len(slices.DeleteFunc(activity, func(a access.Activity) bool { return a.Action != "journal.posted" })); n != 1 {
		t.Errorf("the journal is in the activity records %d times", n)
	}
}

// TestRefusalsAreExplained checks the words. The finance package tests every rule.
func TestRefusalsAreExplained(t *testing.T) {
	s, _ := newShop(t)
	usd := "USD"
	dollars := s.account(s.id, finance.Account{Code: "1020", Name: "Dollar bank", CategoryID: s.bank.CategoryID, Type: "bank", Currency: &usd, Active: true})
	for text, change := range map[string]func(*finance.NewJournal){
		"at least two lines":                         func(j *finance.NewJournal) { j.Lines = nil },
		"are not equal":                              func(j *finance.NewJournal) { j.Lines[0].Debit = "11" },
		"Say what":                                   func(j *finance.NewJournal) { j.Description = " " },
		"up to 500 characters":                       func(j *finance.NewJournal) { j.Lines = make([]finance.JournalLine, 501) },
		"to 500 characters":                          func(j *finance.NewJournal) { j.Description = strings.Repeat("x", 501) },
		"on one line":                                func(j *finance.NewJournal) { j.Lines[0].Note = "a\nb" },
		"Choose a date":                              func(j *finance.NewJournal) { j.Date = "31 January" },
		"No fiscal year has this date":               func(j *finance.NewJournal) { j.Date = "2030-01-01" },
		"not open yet":                               func(j *finance.NewJournal) { j.Date = "2026-03-01" },
		"request is not complete":                    func(j *finance.NewJournal) { j.Key = "short" },
		"Line 1: choose an account":                  func(j *finance.NewJournal) { j.Lines[0].AccountID = 0 },
		"Line 2: 1100 Customers is a control":        func(j *finance.NewJournal) { j.Lines[1].AccountID = s.debtors.ID },
		"Line 1: enter either":                       func(j *finance.NewJournal) { j.Lines[0].Credit = "10" },
		"Line 2: enter either":                       func(j *finance.NewJournal) { j.Lines[1].Credit = "" },
		"Line 1: enter amounts as plain":             func(j *finance.NewJournal) { j.Lines[0].Debit = "-10" },
		"Line 1: enter amounts as":                   func(j *finance.NewJournal) { j.Lines[0].Debit = "1e1" },
		"up to four decimals":                        func(j *finance.NewJournal) { j.Lines[0].Debit = "10.00001" },
		"Line 1: Coast is a group":                   func(j *finance.NewJournal) { j.Lines[0].ValueIDs = []int32{s.coast.ID} },
		"Line 1: choose only one value of Branch":    func(j *finance.NewJournal) { j.Lines[0].ValueIDs = []int32{s.mombasa.ID, s.nairobi.ID} },
		"1020 Dollar bank is kept in USD, so enter ": func(j *finance.NewJournal) { j.Lines[1].AccountID = dollars.ID },
	} {
		in := s.journal(line(s.rent, "10", ""), line(s.bank, "", "10"))
		change(&in)
		if text == "up to 500 characters" {
			text = "up to 500 lines"
		}
		s.refused("POST", s.path+"/journals", in, 422, text)
	}
	in := s.journal(line(s.rent, "1300", ""), line(dollars, "", "1300"))
	in.Lines[1].CurrencyAmount = "10"
	if e := s.read(s.browser, s.post(s.browser, in).ID).Entries[1]; e.Currency != "USD" || e.CurrencyAmount.String() != "-10" {
		t.Errorf("got %+v", e)
	}
	if all := list[finance.Journal](s.browser, s.path+"/journals"); len(all) != 1 || all[0].Number != "JV-00001" {
		t.Errorf("refused journals left something behind: %+v", all)
	}

	account := s.bank
	account.Type = "cash"
	s.save("PUT", fmt.Sprint(s.path, "/accounts/", account.ID), account) // nothing is posted to it yet
	rent := s.rent
	rent.CategoryID = s.bank.CategoryID
	s.refused("PUT", fmt.Sprint(s.path, "/accounts/", rent.ID), rent, 422, "has posted entries")
	s.refused("DELETE", fmt.Sprint(s.path, "/accounts/", rent.ID), nil, 422, "in use")
	s.refused("DELETE", fmt.Sprint(s.path, "/years/", s.year.ID), nil, 422, "in use")
	s.refused("PUT", fmt.Sprint("/api/companies/", s.id), access.Company{Code: "ONE", Name: "One", Currency: "USD"}, 422, "currency cannot change")
	s.save("PUT", fmt.Sprint("/api/companies/", s.id), access.Company{Code: "ONE", Name: "First", Currency: "KES"})
}

func TestPostingRules(t *testing.T) {
	s, _ := newShop(t)
	branch, limit := s.mombasa.DimensionID, "1000.50"
	rules, single := s.path+"/posting-rules", s.path+"/dimension-rules"
	s.save("PUT", rules, finance.ChangedSettings{PostingSettings: finance.PostingSettings{Balancing: &finance.Balancing{DimensionID: branch, ClearingAccountID: s.clearing.ID}, JournalLimit: &limit}})
	s.save("POST", single, finance.DimensionRule{AccountID: &s.rent.ID, DimensionID: branch, Rule: "within", ValueID: &s.coast.ID})
	s.save("POST", single, finance.DimensionRule{DimensionID: branch, Rule: "default", ValueID: &s.nairobi.ID})
	read := func() (out finance.PostingRules) { s.send("GET", rules, nil, &out); return out }
	got := read()
	if got.Balancing.ClearingAccountID != s.clearing.ID || *got.JournalLimit != "1000.5" || len(got.Rules) != 2 || *got.Rules[0].ValueID != s.coast.ID || got.Rules[1].AccountID != nil {
		t.Fatalf("got %+v", got)
	}
	posted := s.read(s.browser, s.post(s.browser, s.journal(line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10"))).ID)
	if e := posted.Entries; len(e) != 4 || e[1].Values[0].Code != "NBO" || !e[2].Automatic || posted.Total.String() != "10" || e[2].Account != "1900 Branch clearing" {
		t.Errorf("got %+v", e)
	}
	s.refused("POST", s.path+"/journals", s.journal(line(s.rent, "1000.51", "", s.mombasa), line(s.bank, "", "1000.51")), 422, "larger than your company allows")
	s.refused("POST", s.path+"/journals", s.journal(line(s.rent, "10", "", s.nairobi), line(s.bank, "", "10")), 422, "choose a value of Branch inside Coast")

	missing, bad := int32(999), "many"
	for text, in := range map[string]finance.DimensionRule{
		"already a rule":           {DimensionID: branch, Rule: "required"},
		"rule does not exist":      {DimensionID: branch, Rule: "x"},
		"Choose a value for":       {AccountID: &s.bank.ID, DimensionID: branch, Rule: "within"},
		"and none for the other":   {AccountID: &s.bank.ID, DimensionID: branch, Rule: "blocked", ValueID: &s.coast.ID},
		"account of this company":  {AccountID: &missing, DimensionID: branch, Rule: "required"},
		"dimension that this comp": {AccountID: &s.bank.ID, DimensionID: missing, Rule: "required"},
		"value of this dimension":  {AccountID: &s.bank.ID, DimensionID: branch, Rule: "within", ValueID: &missing},
		"not a group":              {AccountID: &s.bank.ID, DimensionID: branch, Rule: "default", ValueID: &s.coast.ID},
	} {
		s.refused("POST", single, in, 422, text)
	}
	for _, account := range []int32{s.debtors.ID, missing} {
		s.refused("PUT", rules, finance.ChangedSettings{PostingSettings: finance.PostingSettings{Balancing: &finance.Balancing{DimensionID: branch, ClearingAccountID: account}}}, 422, "Choose a clearing account")
	}
	s.refused("PUT", rules, finance.ChangedSettings{PostingSettings: finance.PostingSettings{Balancing: &finance.Balancing{DimensionID: missing, ClearingAccountID: s.clearing.ID}}}, 422, "Choose a dimension")
	s.refused("PUT", rules, finance.ChangedSettings{PostingSettings: finance.PostingSettings{JournalLimit: &bad}}, 422, "largest journal as a plain number")
	s.refused("PUT", fmt.Sprint("/api/dimensions/", branch), finance.Dimension{Code: "BRANCH", Name: "Branch"}, 422, "posting rules of a company use")
	s.save("PUT", fmt.Sprint("/api/dimensions/", branch), finance.Dimension{Code: "BRANCH", Name: "Branches", CompanyIDs: []int32{s.id, s.other}})
	turned := s.nairobi
	turned.Group = true
	s.refused("PUT", fmt.Sprint("/api/dimension-values/", turned.ID), turned, 422, "cannot become a group")

	s.save("PUT", fmt.Sprint(single, "/", got.Rules[1].ID), finance.DimensionRule{DimensionID: branch, Rule: "required"})
	s.save("DELETE", fmt.Sprint(single, "/", got.Rules[0].ID), nil)
	s.refused("DELETE", fmt.Sprint(single, "/", got.Rules[0].ID), nil, 404, "does not exist")
	s.refused("PUT", fmt.Sprint(single, "/", got.Rules[0].ID), finance.DimensionRule{DimensionID: branch, Rule: "required"}, 404, "does not exist")
	s.refused("PUT", rules, finance.ChangedSettings{}, 422, "Give a reason")
	s.save("PUT", rules, finance.ChangedSettings{Reason: "Branches are closed"})
	s.save("PUT", rules, finance.ChangedSettings{}) // the balancing stays the same
	if got := read(); got.Balancing != nil || got.JournalLimit != nil || len(got.Rules) != 1 || got.Rules[0].Rule != "required" {
		t.Errorf("got %+v", got)
	}
	if first := list[access.Activity](s.browser, "/api/activity"); !strings.HasSuffix(first[1].Detail, "Reason: Branches are closed") {
		t.Errorf("got %+v", first[:2])
	}
	s.recorded("posting_settings.changed", "dimension_rule.added", "dimension_rule.changed", "dimension_rule.removed")
}

func TestDrafts(t *testing.T) {
	s, _ := newShop(t)
	jane := s.colleague("jane", &s.id, &s.mombasa.ID, access.PostJournals)
	omar := s.colleague("omar", &s.id, nil, access.PostJournals)
	drafts := s.path + "/journal-drafts"
	unfinished := finance.NewDraft{JournalText: finance.JournalText{Date: "", Description: "Later", Lines: []finance.JournalLine{{Debit: "12,"}}}}
	var mine, theirs finance.DraftVersion
	if status := jane.send("POST", drafts, unfinished, &mine); status != 200 {
		t.Fatalf("save a draft: %d", status)
	}
	s.send("POST", drafts, unfinished, &theirs)
	if got := list[finance.Draft](jane, drafts); len(got) != 1 || got[0].ID != mine.ID || got[0].Lines[0].Debit != "12," || got[0].SavedBy != "jane" {
		t.Errorf("a limited user sees %+v", got)
	}
	if got := list[finance.Draft](omar, drafts); len(got) != 2 {
		t.Errorf("a colleague sees %+v", got)
	}
	jane.refused("DELETE", fmt.Sprint(drafts, "/", theirs.ID), nil, 422, "Someone else")
	jane.refused("PUT", fmt.Sprint(drafts, "/", theirs.ID), finance.ChangedDraft{Version: 1}, 422, "Someone else")

	ready := s.journal(line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10", s.mombasa))
	address := fmt.Sprint(drafts, "/", mine.ID)
	omar.save("PUT", address, finance.ChangedDraft{NewDraft: finance.NewDraft{JournalText: ready.JournalText}, Version: 1})
	jane.refused("PUT", address, finance.ChangedDraft{NewDraft: finance.NewDraft{JournalText: ready.JournalText}, Version: 1}, 422, "Someone else has changed")
	ready.Draft = &finance.DraftVersion{ID: mine.ID, Version: 1}
	jane.refused("POST", s.path+"/journals", ready, 422, "Someone else has changed")
	ready.Draft.Version = 2
	ref := s.post(jane, ready)
	if s.post(jane, ready) != ref || ref.Number != "JV-00001" {
		t.Error("a repeated request for a draft made another journal")
	}
	second := ready
	second.Key = s.key() // a colleague who still has the draft open
	omar.refused("POST", s.path+"/journals", second, 422, "posted or removed this draft")
	if all := list[finance.Journal](s.browser, s.path+"/journals"); len(all) != 1 {
		t.Errorf("the draft was posted %d times", len(all))
	}
	s.save("DELETE", fmt.Sprint(drafts, "/", theirs.ID), nil)
	if got := list[finance.Draft](s.browser, drafts); len(got) != 0 {
		t.Errorf("left: %+v", got)
	}
}

func TestAdjustingPeriod(t *testing.T) {
	s, _ := newShop(t)
	omar := s.colleague("omar", &s.id, nil, access.PostJournals)
	lucy := s.colleague("lucy", &s.id, nil, access.PostAdjustments)
	normal := s.post(omar, s.journal(line(s.rent, "10", ""), line(s.bank, "", "10")))
	s.save("PUT", periodAddress(s.id, s.year.Periods[0]), periodStatus{"adjusting"})
	in := s.journal(line(s.rent, "5", ""), line(s.bank, "", "5"))
	omar.refused("POST", s.path+"/journals", in, 403, "takes only adjustments")
	if got := s.read(lucy, s.post(lucy, in).ID); !got.Adjustment {
		t.Errorf("got %+v", got)
	}
	reverse := fmt.Sprint(s.path, "/journals/", normal.ID, "/reverse")
	omar.refused("POST", reverse, finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "Wrong"}, 403, "takes only adjustments")
	var ref finance.JournalRef
	if status := lucy.send("POST", reverse, finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "Wrong"}, &ref); status != 200 || !s.read(lucy, ref.ID).Adjustment {
		t.Errorf("reverse as an adjustment: %d", status)
	}
}

func TestLimitedUserPostsOwnBranch(t *testing.T) {
	s, _ := newShop(t)
	jane := s.colleague("jane", &s.id, &s.coast.ID, access.PostJournals)
	journals := s.path + "/journals"
	own := s.post(jane, s.journal(line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10", s.mombasa)))
	across := s.post(s.browser, s.journal(line(s.rent, "30", "", s.mombasa), line(s.rent, "70", "", s.nairobi), line(s.bank, "", "100", s.nairobi)))
	hidden := s.post(s.browser, s.journal(line(s.rent, "10", "", s.nairobi), line(s.bank, "", "10")))

	if got := list[finance.Journal](jane, journals); len(got) != 2 || got[0].JournalRef != across || got[0].Complete || got[0].Total.String() != "30" || !got[1].Complete {
		t.Errorf("got %+v", got)
	}
	if got := s.read(jane, across.ID); len(got.Entries) != 1 || got.Entries[0].Debit.String() != "30" {
		t.Errorf("got %+v", got.Entries)
	}
	jane.refused("GET", fmt.Sprint(journals, "/", hidden.ID), nil, 404, "does not exist")
	jane.refused("POST", fmt.Sprint(journals, "/", hidden.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "x"}, 404, "does not exist")
	jane.refused("POST", fmt.Sprint(journals, "/", across.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "x"}, 403, "your access is limited")
	jane.refused("POST", journals, s.journal(line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10", s.nairobi)), 403, "Line 2: your access is limited")
	jane.refused("POST", journals, s.journal(line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10")), 403, "Line 2: your access is limited")
	s.save("POST", s.path+"/dimension-rules", finance.DimensionRule{DimensionID: s.nairobi.DimensionID, Rule: "default", ValueID: &s.nairobi.ID})
	jane.refused("POST", journals, s.journal(line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10")), 403, "Line 2: your access is limited")
	var ref finance.JournalRef
	if status := jane.send("POST", fmt.Sprint(journals, "/", own.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "x"}, &ref); status != 200 {
		t.Errorf("reverse an own journal: %d", status)
	}
	if ref.Number != "JV-00004" {
		t.Errorf("refused postings used up numbers: %s", ref.Number)
	}
	reader := s.colleague("lucy", &s.id, nil, access.SeeJournals)
	reader.refused("POST", journals, s.journal(), 403, "permission")
	if got := list[finance.Journal](reader, journals); len(got) != 4 {
		t.Errorf("a reader sees %d journals", len(got))
	}
}

func TestJournalsOfAnotherCompany(t *testing.T) {
	s, _ := newShop(t)
	ref := s.post(s.browser, s.journal(line(s.rent, "10", ""), line(s.bank, "", "10")))
	theirs := fmt.Sprintf("/api/companies/%d", s.other)
	s.refused("GET", fmt.Sprint(theirs, "/journals/", ref.ID), nil, 404, "does not exist")
	s.refused("POST", fmt.Sprint(theirs, "/journals/", ref.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "x"}, 404, "does not exist")
	year := s.addYear(s.other, "2026-01-01")
	s.save("PUT", periodAddress(s.other, year.Periods[0]), periodStatus{"open"})
	s.refused("POST", theirs+"/journals", s.journal(line(s.rent, "10", ""), line(s.bank, "", "10")), 422, "Line 1: choose an account")
	var draft finance.DraftVersion
	s.send("POST", s.path+"/journal-drafts", finance.JournalText{}, &draft)
	s.refused("DELETE", fmt.Sprint(theirs, "/journal-drafts/", draft.ID), nil, 422, "Someone else")
	if got := list[finance.Journal](s.browser, theirs+"/journals"); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	jane := s.colleague("jane", &s.other, nil, access.PostJournals)
	jane.refused("GET", s.path+"/journals", nil, 403, "permission")
	jane.refused("POST", s.path+"/journals", s.journal(), 403, "permission")
}

func TestPostingLimit(t *testing.T) {
	s, _ := newShop(t)
	in := s.journal(line(s.rent, "10", ""), line(s.bank, "", "10"))
	for range maxPostings {
		s.post(s.browser, in)
	}
	s.refused("POST", s.path+"/journals", in, 429, "posted very often")
	omar := s.colleague("omar", nil, nil, access.PostJournals)
	s.post(omar, in) // another user is not stopped
}

func TestCheckLedger(t *testing.T) {
	s, urls := newShop(t)
	s.organisation("beta")
	s.post(s.browser, s.journal(line(s.rent, "10", ""), line(s.bank, "", "10")))
	ctx := context.Background()
	if found, err := finance.CheckLedger(ctx, urls.Owner); err != nil || len(found) != 0 {
		t.Errorf("a right ledger: got %v, %v", found, err)
	}
	conn, err := pgx.Connect(ctx, testdb.ClientOf(t, urls, "alpha").Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "UPDATE gl_balances SET debit = debit + 1 WHERE debit > 0"); err != nil {
		t.Fatal(err)
	}
	found, err := finance.CheckLedger(ctx, urls.Owner)
	if err != nil || len(found) != 1 || !strings.HasPrefix(found[0], "alpha, company ONE: balance of period") || !strings.HasSuffix(found[0], "differs by 1") {
		t.Errorf("a wrong balance: got %v, %v", found, err)
	}
}
