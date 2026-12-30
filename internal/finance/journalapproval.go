package finance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

const journalKind = "journal"

func init() { approval.Register(approval.Kind{Code: journalKind, Name: "Journal"}) }

// JournalApproval says whether some journals of a company need approval.
type JournalApproval struct {
	On bool `json:"on"`
}

// ReadJournalApproval tells the pages whether to offer sending for approval.
func ReadJournalApproval(s *access.Session, companyID int32) (JournalApproval, error) {
	on, err := approval.IsOn(s, journalKind, companyID)
	return JournalApproval{on}, err
}

// SentDraft is a draft to send for approval, as the user has seen it.
type SentDraft struct {
	Version int32  `json:"version"`
	Note    string `json:"note"`
}

// Sent is the request that was made. Its number is 0 when the journal needs no approval.
type Sent struct {
	RequestID int32 `json:"requestId"`
}

// SendDraft sends a draft for approval. It tries the journal first, so that nobody is asked to
// approve one that cannot post.
func SendDraft(s *access.Session, companyID, id int32, in SentDraft) (Sent, error) {
	list, err := listDrafts(s, companyID, &id)
	if err != nil {
		return Sent{}, err
	}
	if len(list) == 0 || list[0].Version != in.Version {
		return Sent{}, errDraftChanged
	}
	var document approval.Document
	journal := NewJournal{JournalText: list[0].JournalText, Draft: &list[0].DraftVersion}
	err = tryJournal(s, companyID, fmt.Sprint("draft:", id), journal, func(_ *access.Session, d approval.Document) error {
		document = d
		return nil
	})
	if err != nil {
		return Sent{}, err
	}
	document.PreparedBy = list[0].preparedBy
	request, err := approval.Submit(s, document, in.Note)
	return Sent{request}, err
}

// freeDraft makes sure that a draft may be changed or removed.
func freeDraft(s *access.Session, companyID, id int32, changes bool) error {
	return approval.Free(s, journalKind, companyID, fmt.Sprint(id), changes)
}

func sameText(old JournalText, content []byte) bool {
	text, err := draftContent(old)
	return err == nil && bytes.Equal(text, content)
}

// journalDocument describes a journal for the approval engine. It takes the lines as they are in the
// ledger, with the default values that posting filled in, so that these count for the rules too.
func journalDocument(s *access.Session, companyID int32, batchID int64, in NewJournal) (approval.Document, error) {
	content, err := json.Marshal(in.JournalText)
	if err != nil {
		return approval.Document{}, err
	}
	d := approval.Document{Kind: journalKind, CompanyID: companyID, Title: in.Description, Content: content,
		Picture: approval.Picture{Facts: []approval.Fact{{Label: "Date", Value: in.Date}, {Label: "Reference", Value: in.Reference}},
			Columns: []approval.Column{{Name: "Account"}, {Name: "Note"}, {Name: "Dimensions"}, {Name: "Debit", Number: true}, {Name: "Credit", Number: true}}}}
	if in.Draft != nil {
		d.ID = fmt.Sprint(in.Draft.ID)
	}
	lines, err := queries(s).ListEntries(s.Context(), financedb.ListEntriesParams{CompanyID: companyID, BatchID: batchID})
	if err != nil {
		return d, err
	}
	for _, l := range lines {
		d.Places = append(d.Places, l.ValueIds)
		if !l.IsAutomatic {
			d.Amount = d.Amount.Add(l.Debit)
		}
	}
	shown, err := entries(s, companyID, batchID, access.PostJournals)
	if err != nil {
		return d, err
	}
	side := func(amount decimal.Decimal) string {
		if amount.IsZero() {
			return ""
		}
		return amount.String()
	}
	for _, e := range shown {
		var values []string
		for _, v := range e.Values {
			values = append(values, v.Dimension+": "+v.Name)
		}
		note := e.Note
		if e.Automatic {
			note = "Added so that each part balances"
		}
		d.Picture.Rows = append(d.Picture.Rows, []string{e.Account, note, strings.Join(values, ", "), side(e.Debit), side(e.Credit)})
	}
	return d, nil
}
