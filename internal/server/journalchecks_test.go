package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// TestNoFutureDates uses the two time zones that are furthest apart. Their dates always differ, so
// one of them refuses a date that the other one accepts at the same moment.
func TestNoFutureDates(t *testing.T) {
	s, _ := newShop(t)
	first, last := time.FixedZone("", 14*3600), time.FixedZone("", -11*3600)
	today := time.Now().In(first).Format(time.DateOnly)
	yesterday := time.Now().In(last).Format(time.DateOnly)
	year := s.addYear(s.other, yesterday[:7]+"-01") // the first month is open
	s.save("PUT", periodAddress(s.other, year.Periods[1]), periodStatus{"open"})
	path := fmt.Sprintf("/api/companies/%d", s.other)
	from := func(a finance.Account) finance.Account {
		a.ID = 0
		return s.account(s.other, a)
	}
	rent, bank := from(s.rent), from(s.bank)
	journal := func(date string) finance.NewJournal {
		in := s.journal(line(rent, "10", ""), line(bank, "", "10"))
		in.Date = date
		return in
	}
	set := func(zone string) {
		s.save("PUT", path+"/posting-rules", finance.ChangedSettings{PostingSettings: finance.PostingSettings{TodayIn: &zone}})
	}
	var ref finance.JournalRef
	if status := s.send("POST", path+"/journals", journal(today), &ref); status != 200 {
		t.Fatalf("without the setting: %d", status)
	}
	set("Pacific/Pago_Pago")
	const words = "after today, and your company does not allow that"
	s.refused("POST", path+"/journals", journal(today), 422, words)
	s.refused("POST", fmt.Sprint(path, "/journals/", ref.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: today, Reason: "Test"}, 422, words)
	if status := s.send("POST", path+"/journals", journal(yesterday), nil); status != 200 {
		t.Errorf("a date of today is refused: %d", status)
	}
	set("Pacific/Kiritimati")
	if status := s.send("POST", path+"/journals", journal(today), nil); status != 200 {
		t.Errorf("a date of today is refused in the first time zone: %d", status)
	}

	wrong := "Mars/Base"
	s.refused("PUT", path+"/posting-rules", finance.ChangedSettings{PostingSettings: finance.PostingSettings{TodayIn: &wrong}}, 422, "Choose a time zone")
	var rules finance.PostingRules
	if s.send("GET", path+"/posting-rules", nil, &rules); rules.TodayIn == nil || *rules.TodayIn != "Pacific/Kiritimati" {
		t.Errorf("got %+v", rules)
	}
	s.save("PUT", path+"/posting-rules", finance.ChangedSettings{})
	details := []string{}
	for _, a := range list[access.Activity](s.browser, "/api/activity") {
		if a.Action == "posting_settings.changed" {
			details = append(details, a.Detail)
		}
	}
	if len(details) != 3 || !strings.HasSuffix(details[0], "any date") || !strings.HasSuffix(details[1], "no date after today in Pacific/Kiritimati") {
		t.Errorf("got %q", details)
	}
}

func TestReferenceUsedBefore(t *testing.T) {
	s, _ := newShop(t)
	used := func(as *browser, text string) string {
		t.Helper()
		var out *finance.UsedReference
		if status := as.send("GET", s.path+"/journal-reference?text="+text, nil, &out); status != 200 {
			t.Fatalf("find a reference: %d", status)
		}
		if out == nil {
			return ""
		}
		return out.Number + " " + out.Date
	}
	jane := s.colleague("jane", &s.id, &s.mombasa.ID, access.SeeJournals)
	first := s.post(s.browser, s.journal(line(s.rent, "10", "", s.nairobi), line(s.bank, "", "10", s.nairobi)))
	if got := used(s.browser, "%20rent-JAN"); got != "JV-00001 2026-01-31" {
		t.Errorf("got %q", got)
	}
	if got := used(jane, "RENT-JAN"); got != "" {
		t.Errorf("a user limited to Mombasa is told about a journal of Nairobi: %q", got)
	}
	if used(s.browser, "") != "" || used(s.browser, "RENT") != "" {
		t.Error("an empty or shorter reference is found")
	}

	draft := s.draft(nil, line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10", s.mombasa))
	check := func() (out finance.DraftCheck) {
		if status := s.send("POST", s.postOf(draft), tryDraft{1, true}, &out); status != 200 {
			t.Errorf("check: %d", status)
		}
		return out
	}
	if got := check().Warning; got != "JV-00001 has the same reference, RENT-JAN. You can still post this one." {
		t.Errorf("got %q", got)
	}
	s.send("POST", fmt.Sprint(s.path, "/journals/", first.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "Wrong"}, nil)
	if used(s.browser, "RENT-JAN") != "" || check().Warning != "" {
		t.Error("a reversed journal or its reversal still counts")
	}
	if status := s.send("POST", s.postOf(draft), tryDraft{1, false}, nil); status != 200 {
		t.Errorf("post: %d", status)
	}
	if got := used(jane, "RENT-JAN"); got != "JV-00003 2026-01-31" {
		t.Errorf("got %q", got)
	}
}

// TestDraftIsCheckedAgain changes the setup after a good draft was saved. A check and a posting must
// both notice each change.
func TestDraftIsCheckedAgain(t *testing.T) {
	s, _ := newShop(t)
	draft := s.draft(nil, line(s.rent, "10", "", s.mombasa), line(s.bank, "", "10", s.mombasa))
	account := func(a finance.Account) string { return fmt.Sprint(s.path, "/accounts/", a.ID) }
	off, group, control := s.rent, s.rent, s.bank
	off.Active, group.Group, control.Type = false, true, "receivable"
	value, valueOff := fmt.Sprint("/api/dimension-values/", s.mombasa.ID), s.mombasa
	valueOff.Active = false
	limit := "5"
	month := periodAddress(s.id, s.year.Periods[0])
	for _, c := range []struct {
		text, address string
		wrong, right  any
	}{
		{"6100 Rent is switched off", account(s.rent), off, s.rent},
		{"6100 Rent is a group", account(s.rent), group, s.rent},
		{"1010 Bank is a control account", account(s.bank), control, s.bank},
		{"Mombasa is switched off", value, valueOff, s.mombasa},
		{"larger than your company allows", s.path + "/posting-rules", finance.PostingSettings{JournalLimit: &limit}, finance.PostingSettings{}},
		{"takes only adjustments", month, periodStatus{"adjusting"}, periodStatus{"open"}},
	} {
		s.save("PUT", c.address, c.wrong)
		who := s.browser
		if c.text == "takes only adjustments" {
			who = s.colleague("paul", &s.id, nil, access.PostJournals)
		}
		for _, check := range []bool{true, false} {
			who.refused("POST", s.postOf(draft), tryDraft{1, check}, map[bool]int{true: 403, false: 422}[who != s.browser], c.text)
		}
		s.save("PUT", c.address, c.right)
	}
	s.save("POST", s.path+"/dimension-rules", finance.DimensionRule{AccountID: &s.rent.ID, DimensionID: s.mombasa.DimensionID, Rule: "blocked"})
	for _, check := range []bool{true, false} {
		s.refused("POST", s.postOf(draft), tryDraft{1, check}, 422, "Line 1")
	}
	if got := list[finance.Journal](s.browser, s.path+"/journals"); len(got) != 0 {
		t.Errorf("posted %+v", got)
	}
}
