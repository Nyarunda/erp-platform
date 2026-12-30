package finance

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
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

// sameText compares what a user saved before with the new content. Writing 100 as 100.00 is no change.
func sameText(old JournalText, content []byte) bool {
	var text JournalText
	if err := json.Unmarshal(content, &text); err != nil {
		return false
	}
	return reflect.DeepEqual(plainText(old), plainText(text))
}

func plainText(t JournalText) JournalText {
	t.Reference, t.Description = strings.TrimSpace(t.Reference), strings.TrimSpace(t.Description)
	lines := []JournalLine{}
	for _, l := range t.Lines {
		for _, amount := range []*string{&l.Debit, &l.Credit, &l.CurrencyAmount} {
			if number, err := decimal.NewFromString(strings.TrimSpace(*amount)); err == nil {
				*amount = number.String()
			}
		}
		l.ValueIDs = append([]int32{}, l.ValueIDs...)
		slices.Sort(l.ValueIDs)
		lines = append(lines, l)
	}
	t.Lines = lines
	return t
}

// posted is a line as it is in the ledger. An approval counts for exactly these lines.
type posted struct {
	AccountID              int32
	SubAccountID           *int32 `json:",omitempty"`
	Note                   string
	Debit, Credit, Foreign decimal.Decimal
	ValueIDs               []int32
	Tax                    string `json:",omitempty"` // two codes can have the same amounts
}

// journalDocument describes a journal for the approval engine. It takes the lines as they are in the
// ledger, with the default values that posting filled in, so that these count for the rules too.
func journalDocument(s *access.Session, companyID int32, batchID int64, in NewJournal) (approval.Document, error) {
	d := approval.Document{Kind: journalKind, CompanyID: companyID, Title: in.Description,
		Picture: approval.Picture{Facts: []approval.Fact{{Label: "Date", Value: in.Date}, {Label: "Reference", Value: in.Reference}},
			Columns: []approval.Column{{Name: "Account"}, {Name: "Note"}, {Name: "Dimensions"}, {Name: "Debit", Number: true}, {Name: "Credit", Number: true}}}}
	if in.Draft != nil {
		d.ID = fmt.Sprint(in.Draft.ID)
	}
	lines, err := queries(s).ListEntries(s.Context(), financedb.ListEntriesParams{CompanyID: companyID, BatchID: batchID})
	if err != nil {
		return d, err
	}
	taxes, err := queries(s).ListTaxOfBatch(s.Context(), financedb.ListTaxOfBatchParams{CompanyID: companyID, BatchID: batchID})
	if err != nil {
		return d, err
	}
	content := []posted{}
	for _, l := range lines {
		values := slices.Clone(l.ValueIds)
		slices.Sort(values)
		content = append(content, posted{l.AccountID, l.SubAccountID, l.Note, l.Debit, l.Credit, l.AccountAmount, values, ""})
		if tax, _ := entryTax(l, taxes); tax != nil {
			content[len(content)-1].Tax = fmt.Sprint(tax.CodeID, tax.Side, tax.Rate)
		}
		d.Places = append(d.Places, l.ValueIds)
		if !l.IsAutomatic {
			d.Amount = d.Amount.Add(l.Debit)
		}
	}
	if d.Content, err = json.Marshal([]any{in.Date, in.Reference, in.Description, content}); err != nil {
		return d, err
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
		if e.Tax != nil {
			note = strings.TrimSpace(note + " (" + e.Tax.words() + ")")
		}
		if e.TaxOf != nil {
			note = strings.TrimSpace(fmt.Sprintf("%s (tax of line %d)", note, *e.TaxOf))
		}
		if !e.CurrencyAmount.Equal(e.Debit.Sub(e.Credit)) {
			note = strings.TrimSpace(note + " (" + e.Currency + " " + e.CurrencyAmount.String() + ")")
		}
		account := e.Account
		if e.Sub != nil {
			account = fmt.Sprintf("%s %s %s (%s)", e.Sub.TypeName, e.Sub.Code, e.Sub.Name, e.Account)
		}
		d.Picture.Rows = append(d.Picture.Rows, []string{account, note, strings.Join(values, ", "), side(e.Debit), side(e.Credit)})
	}
	return d, nil
}

// words says how a line was taxed, such as "VAT 16%".
func (t EntryTax) words() string {
	if t.Rate == nil {
		return t.Code + ", exempt"
	}
	return t.Code + " " + t.Rate.String() + "%"
}
