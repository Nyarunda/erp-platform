package server

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/finance"
)

type tryDraft struct {
	Version int32 `json:"version"`
	Check   bool  `json:"check"`
}

// batch adds a batch with a draft for each set of lines.
func (s *shop) batch(name string, drafts ...[]finance.JournalLine) (id int32, made []finance.DraftVersion) {
	s.t.Helper()
	s.save("POST", s.path+"/journal-batches", finance.JournalBatch{Name: name})
	for _, b := range list[finance.JournalBatch](s.browser, s.path+"/journal-batches") {
		if b.Name == name {
			id = b.ID
		}
	}
	for _, lines := range drafts {
		made = append(made, s.draft(&id, lines...))
	}
	return id, made
}

func (s *shop) draft(batch *int32, lines ...finance.JournalLine) (out finance.DraftVersion) {
	s.t.Helper()
	in := finance.NewDraft{JournalText: s.journal(lines...).JournalText, BatchID: batch}
	if status := s.send("POST", s.path+"/journal-drafts", in, &out); status != 200 {
		s.t.Fatalf("save a draft: %d", status)
	}
	return out
}

func (s *shop) postOf(d finance.DraftVersion) string {
	return fmt.Sprint(s.path, "/journal-drafts/", d.ID, "/post")
}

func TestJournalBatches(t *testing.T) {
	s, _ := newShop(t)
	good := []finance.JournalLine{line(s.rent, "10", ""), line(s.bank, "", "10")}
	id, drafts := s.batch("December rent", good, []finance.JournalLine{line(s.rent, "10", ""), line(s.bank, "", "9")}, good)
	batches, address := s.path+"/journal-batches", fmt.Sprint(s.path, "/journal-batches/", id)
	s.refused("POST", batches, finance.JournalBatch{Name: "DECEMBER rent"}, 422, "Another batch has this name")
	s.refused("POST", batches, finance.JournalBatch{Name: " "}, 422, "Enter a name")
	s.refused("DELETE", address, nil, 422, "still has drafts")
	missing := int32(999)
	s.refused("POST", s.path+"/journal-drafts", finance.NewDraft{BatchID: &missing}, 422, "does not exist any more")

	s.refused("POST", s.postOf(drafts[1]), tryDraft{Version: 1}, 422, "are not equal")
	for n, i := range []int{0, 2} {
		var ref finance.JournalRef
		if s.send("POST", s.postOf(drafts[i]), tryDraft{Version: 1}, &ref); ref.Number != fmt.Sprintf("JV-%05d", n+1) {
			t.Errorf("draft %d: got %+v", i, ref)
		}
	}
	if left := list[finance.Draft](s.browser, s.path+"/journal-drafts"); len(left) != 1 || left[0].ID != drafts[1].ID || *left[0].BatchID != id {
		t.Errorf("left in the batch: %+v", left)
	}

	// Another company, and a colleague who is limited to a branch.
	theirs := fmt.Sprintf("/api/companies/%d", s.other)
	s.refused("PUT", fmt.Sprint(theirs, "/journal-batches/", id), finance.JournalBatch{Name: "X"}, 404, "does not exist")
	s.refused("POST", theirs+"/journal-drafts", finance.NewDraft{BatchID: &id}, 422, "does not exist any more")
	s.refused("POST", fmt.Sprint(theirs, "/journal-drafts/", drafts[1].ID, "/post"), tryDraft{Version: 1}, 422, "Someone else")
	jane := s.colleague("jane", &s.id, &s.mombasa.ID, access.PostJournals)
	jane.refused("POST", s.postOf(drafts[1]), tryDraft{Version: 1}, 422, "Someone else")
	jane.refused("POST", s.postOf(drafts[0]), tryDraft{Version: 1}, 422, "Someone else")

	change := finance.ChangedDraft{NewDraft: finance.NewDraft{JournalText: finance.JournalText{Lines: good}}, Version: 1}
	s.save("PUT", fmt.Sprint(s.path, "/journal-drafts/", drafts[1].ID), change) // out of the batch
	s.save("PUT", address, finance.JournalBatch{Name: "January rent"})
	s.save("DELETE", address, nil)
	s.refused("DELETE", address, nil, 404, "does not exist")
}

func TestBatchHasRoom(t *testing.T) {
	s, _ := newShop(t)
	id, _ := s.batch("Full")
	for range maxDrafts {
		s.draft(&id)
	}
	s.refused("POST", s.path+"/journal-drafts", finance.NewDraft{BatchID: &id}, 422, "up to 500 drafts")
}

const maxDrafts = 500

func TestDraftPostsOnce(t *testing.T) {
	s, _ := newShop(t)
	draft := s.draft(nil, line(s.rent, "10", ""), line(s.bank, "", "10"))
	s.refused("POST", s.postOf(draft), tryDraft{Version: 2}, 422, "Someone else has changed")
	refs := make([]finance.JournalRef, 6)
	var group errgroup.Group
	for i := range refs {
		group.Go(func() error {
			if status := s.send("POST", s.postOf(draft), tryDraft{Version: 1}, &refs[i]); status != 200 {
				return fmt.Errorf("try %d: %d", i, status)
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		if ref.Number != "JV-00001" || ref != refs[0] {
			t.Errorf("got %+v", refs)
		}
	}
	if all := list[finance.Journal](s.browser, s.path+"/journals"); len(all) != 1 {
		t.Errorf("the draft was posted %d times", len(all))
	}
}

func TestCheckSavesNothing(t *testing.T) {
	s, _ := newShop(t)
	good := s.draft(nil, line(s.rent, "10", ""), line(s.bank, "", "10"))
	bad := s.draft(nil, line(s.rent, "10", ""), line(s.debtors, "", "10"))
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(before)
	s.send("POST", s.postOf(good), tryDraft{1, true}, nil)
	if status := s.send("POST", s.postOf(good), tryDraft{1, true}, nil); status != 200 {
		t.Errorf("check a good draft: %d", status)
	}
	s.refused("POST", s.postOf(bad), tryDraft{1, true}, 422, "is a control")
	if got := list[finance.Journal](s.browser, s.path+"/journals"); len(got) != 0 {
		t.Errorf("a check posted %+v", got)
	}
	if got := list[finance.Draft](s.browser, s.path+"/journal-drafts"); len(got) != 2 {
		t.Errorf("a check removed a draft: %+v", got)
	}
	if strings.Contains(log.String(), "journal.posted") {
		t.Error("a check is in the server log as a posting")
	}
	var ref finance.JournalRef
	if s.send("POST", s.postOf(good), tryDraft{1, false}, &ref); ref.Number != "JV-00001" {
		t.Errorf("a check used up a number: %+v", ref)
	}
	for _, a := range list[access.Activity](s.browser, "/api/activity")[1:] {
		if a.Action == "journal.posted" {
			t.Error("a check is in the activity records")
		}
	}
}

// TestBatchDoesNotBlockOthers posts a batch while colleagues post to the same accounts.
func TestBatchDoesNotBlockOthers(t *testing.T) {
	s, _ := newShop(t)
	lines := []finance.JournalLine{line(s.rent, "10", ""), line(s.bank, "", "10")}
	drafts := make([]finance.DraftVersion, 100)
	for i := range drafts {
		drafts[i] = s.draft(nil, lines...)
	}
	var group errgroup.Group
	group.Go(func() error {
		for _, d := range drafts {
			if status := s.send("POST", s.postOf(d), tryDraft{Version: d.Version}, nil); status != 200 {
				return fmt.Errorf("the batch: %d", status)
			}
		}
		return nil
	})
	slowest := make([]time.Duration, 4)
	for i := range slowest {
		colleague := s.colleague(fmt.Sprint("user", i), &s.id, nil, access.PostJournals)
		group.Go(func() error {
			for n := range 25 {
				in := finance.NewJournal{Key: fmt.Sprintf("colleague-journal-%d-%d", i, n), JournalText: finance.JournalText{Date: "2026-01-31", Description: "Rent", Lines: lines}}
				start := time.Now()
				if status := colleague.send("POST", s.path+"/journals", in, nil); status != 200 {
					return fmt.Errorf("a colleague: %d", status)
				}
				slowest[i] = max(slowest[i], time.Since(start))
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		t.Fatal(err)
	}
	t.Logf("the longest wait of each colleague: %v", slowest)
	for _, wait := range slowest {
		if wait > 2*time.Second {
			t.Errorf("a colleague waited %v", wait)
		}
	}
}

func TestJournalTemplates(t *testing.T) {
	s, _ := newShop(t)
	templates := s.path + "/journal-templates"
	in := finance.JournalTemplate{Name: " Monthly rent ", JournalText: s.journal(line(s.rent, "", "", s.nairobi), line(s.bank, "", "")).JournalText}
	s.save("POST", templates, in)
	s.refused("POST", templates, in, 422, "Another template has this name")
	got := list[finance.JournalTemplate](s.browser, templates)
	if len(got) != 1 || got[0].Name != "Monthly rent" || got[0].Date != "" || got[0].Lines[0].AccountID != s.rent.ID || got[0].Lines[0].ValueIDs[0] != s.nairobi.ID {
		t.Fatalf("got %+v", got)
	}
	address := fmt.Sprint(templates, "/", got[0].ID)
	omar := s.colleague("omar", &s.id, nil, access.PostJournals)
	if seen := list[finance.JournalTemplate](omar, templates); len(seen) != 1 {
		t.Errorf("someone who posts sees %+v", seen)
	}
	omar.refused("POST", templates, in, 403, "permission")
	omar.refused("DELETE", address, nil, 403, "permission")
	in.Name = "Rent"
	s.save("PUT", address, in)
	s.refused("PUT", fmt.Sprintf("/api/companies/%d/journal-templates/%d", s.other, got[0].ID), in, 404, "does not exist")
	s.save("DELETE", address, nil)
	s.refused("DELETE", address, nil, 404, "does not exist")
	s.recorded("journal_template.added", "journal_template.changed", "journal_template.removed")
}

// journalFlow makes ben approve the journals that fit.
func (s *shop) journalFlow(ben *browser, on approval.Conditions) {
	s.t.Helper()
	s.save("POST", "/api/approval-flows", approval.Flow{Kind: "journal", Name: fmt.Sprint("Flow ", s.key()), Active: true, CompanyID: &s.id,
		Conditions: on, Steps: []approval.Step{step("Check", 1, user(ben))}})
}

func (s *shop) sendDraft(d finance.DraftVersion) (out finance.Sent) {
	s.t.Helper()
	if status := s.send("POST", fmt.Sprint(s.path, "/journal-drafts/", d.ID, "/send"), finance.SentDraft{Version: d.Version, Note: "Please"}, &out); status != 200 {
		s.t.Fatalf("send draft %d: %d", d.ID, status)
	}
	return out
}

func TestJournalNeedsApproval(t *testing.T) {
	s, _ := newShop(t)
	ben := s.colleague("ben", nil, nil)
	lines := []finance.JournalLine{line(s.rent, "100", "", s.nairobi), line(s.bank, "", "100")}
	var state finance.JournalApproval
	if s.send("GET", s.path+"/journal-approval", nil, &state); state.On {
		t.Error("approval is on before anyone set it up")
	}
	free := s.draft(nil, lines...)
	if got := s.sendDraft(free); got.RequestID != 0 {
		t.Errorf("a journal without a rule got request %d", got.RequestID)
	}
	s.send("POST", s.postOf(free), tryDraft{Version: 1}, &finance.JournalRef{})

	s.journalFlow(ben, approval.Conditions{})
	if s.send("GET", s.path+"/journal-approval", nil, &state); !state.On {
		t.Error("the page does not know that journals need approval")
	}
	s.refused("POST", s.path+"/journals", s.journal(lines...), 422, "approv")
	draft := s.draft(nil, lines...)
	s.refused("POST", s.postOf(draft), tryDraft{Version: 1}, 422, "approv")
	if status := s.send("POST", s.postOf(draft), tryDraft{1, true}, nil); status != 200 { // it only tries the journal
		t.Errorf("a check needs an approval: %d", status)
	}

	bad := s.draft(nil, line(s.rent, "10", ""), line(s.bank, "", "9"))
	s.refused("POST", fmt.Sprint(s.path, "/journal-drafts/", bad.ID, "/send"), finance.SentDraft{Version: 1}, 422, "are not equal")
	s.refused("POST", fmt.Sprint(s.path, "/journal-drafts/", draft.ID, "/send"), finance.SentDraft{Version: 2}, 422, "Someone else")

	sent := s.sendDraft(draft)
	address := fmt.Sprint(s.path, "/journal-drafts/", draft.ID)
	change := finance.ChangedDraft{NewDraft: finance.NewDraft{JournalText: s.journal(lines...).JournalText}, Version: 1}
	s.refused("PUT", address, change, 422, "waiting for approval")
	s.refused("DELETE", address, nil, 422, "waiting for approval")
	s.refused("POST", s.postOf(draft), tryDraft{Version: 1}, 422, "waiting for approval")
	seen := ben.read(sent.RequestID)
	if seen.Amount.String() != "100" || len(seen.Picture.Rows) != 2 || seen.Picture.Rows[0][2] != "Branch: Nairobi" || seen.Picture.Rows[1][4] != "100" {
		t.Errorf("the approver sees %+v", seen)
	}
	ben.approve(sent.RequestID, 1)
	if got := list[finance.Draft](s.browser, s.path+"/journal-drafts"); got[0].Approval == nil && got[1].Approval == nil {
		t.Errorf("no draft shows its approval: %+v", got)
	}

	// Writing the same amount in another way is no change.
	change.Lines = []finance.JournalLine{line(s.rent, "100.00", "", s.nairobi), line(s.bank, "", "100.0")}
	s.save("PUT", address, change)
	draft.Version, change.Version = 2, 2
	if got := ben.read(sent.RequestID); got.Status != "approved" {
		t.Errorf("after saving the same journal the request is %s", got.Status)
	}
	// Another amount needs another approval, whether the draft is changed or posted with other lines.
	other := s.journal(line(s.rent, "900", "", s.nairobi), line(s.bank, "", "900"))
	other.Draft = &draft
	s.refused("POST", s.path+"/journals", other, 422, "approv")
	change.Lines = []finance.JournalLine{line(s.rent, "900", "", s.nairobi), line(s.bank, "", "900")}
	s.save("PUT", address, change)
	s.refused("POST", s.postOf(draft), tryDraft{Version: 3}, 422, "approv")
	draft.Version = 3
	request := s.sendDraft(draft).RequestID
	ben.approve(request, 1)
	var first, again finance.JournalRef
	s.send("POST", s.postOf(draft), tryDraft{Version: 3}, &first)
	s.send("POST", s.postOf(draft), tryDraft{Version: 3}, &again)
	if first.Number != "JV-00002" || first != again {
		t.Errorf("got %+v and %+v", first, again)
	}
	if done := ben.read(request); done.Status != "finished" || done.Result != first.Number {
		t.Errorf("after posting the request is %s with %q", done.Status, done.Result)
	}
}

// TestDefaultValueCountsForApproval leaves a branch empty that posting fills in.
func TestDefaultValueCountsForApproval(t *testing.T) {
	s, _ := newShop(t)
	ben := s.colleague("ben", nil, nil)
	s.journalFlow(ben, approval.Conditions{ValueID: &s.coast.ID})
	s.post(s.browser, s.journal(line(s.rent, "10", "", s.nairobi), line(s.bank, "", "10", s.nairobi)))
	s.save("POST", s.path+"/dimension-rules", finance.DimensionRule{DimensionID: s.mombasa.DimensionID, Rule: "default", ValueID: &s.mombasa.ID})
	s.refused("POST", s.path+"/journals", s.journal(line(s.rent, "10", ""), line(s.bank, "", "10")), 422, "approv")
}

// TestAmountLimitUsesTheJournalTotal checks that the limit looks at what is posted, not at what a page says.
func TestAmountLimitUsesTheJournalTotal(t *testing.T) {
	s, _ := newShop(t)
	ben := s.colleague("ben", nil, nil)
	s.journalFlow(ben, approval.Conditions{AmountFrom: amount("1000")})
	below := []finance.JournalLine{line(s.rent, "600", ""), line(s.rent, "399.99", ""), line(s.bank, "", "999.99")}
	small := s.draft(nil, below...)
	if got := s.sendDraft(small); got.RequestID != 0 {
		t.Error("a journal below the limit needs an approval")
	}
	s.post(s.browser, s.journal(below...))
	split := []finance.JournalLine{line(s.rent, "600", ""), line(s.rent, "400", ""), line(s.bank, "", "1000")}
	s.refused("POST", s.path+"/journals", s.journal(split...), 422, "approv")
	if got := ben.read(s.sendDraft(s.draft(nil, split...)).RequestID); got.Amount.String() != "1000" {
		t.Errorf("the approver sees %s", got.Amount)
	}
}
