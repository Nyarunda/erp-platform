package finance

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

const (
	journalsPerPage = 50
	maxLines        = 500
)

// JournalText is what a user types. In a draft, any part can still be missing or wrong.
type JournalText struct {
	Date        string        `json:"date"`
	Reference   string        `json:"reference"`
	Description string        `json:"description"`
	Lines       []JournalLine `json:"lines"`
}

// JournalLine has an amount in either Debit or Credit. Amounts are text, such as 1250.50.
type JournalLine struct {
	// Type is empty for a ledger account, or else what AccountID names, such as customer.
	Type      string `json:"type"`
	AccountID int32  `json:"accountId"`
	Note      string `json:"note"`
	Debit     string `json:"debit"`
	Credit    string `json:"credit"`
	// CurrencyAmount is for an account that is kept in another currency than the company's.
	CurrencyAmount string  `json:"currencyAmount"`
	ValueIDs       []int32 `json:"valueIds"`
	// Tax is for a ledger account. The amount then includes it, and posting splits it.
	Tax *LineTax `json:"tax"`
}

// LineTax says how a typed line is taxed.
type LineTax struct {
	CodeID int32  `json:"codeId"`
	Side   string `json:"side"` // sales or purchases
}

// NewJournal is a journal to post.
type NewJournal struct {
	JournalText
	// Key is made by the page for each new journal. A repeated request with the same key posts once.
	Key string `json:"key"`
	// Draft is removed when the journal is posted.
	Draft *DraftVersion `json:"draft"`
}

// DraftVersion says which draft the user has seen.
type DraftVersion struct {
	ID      int32 `json:"id"`
	Version int32 `json:"version"`
}

// Reversal says how to reverse a journal.
type Reversal struct {
	Key    string `json:"key"`
	Date   string `json:"date"`
	Reason string `json:"reason"`
}

// JournalRef names a journal.
type JournalRef struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
}

// Journal is a posted journal, as far as the user may see it.
type Journal struct {
	JournalRef
	Date        string          `json:"date"`
	Adjustment  bool            `json:"adjustment"`
	Reference   string          `json:"reference"`
	Description string          `json:"description"`
	Total       decimal.Decimal `json:"total"` // of the typed lines that the user may see
	Complete    bool            `json:"complete"`
	PostedAt    time.Time       `json:"postedAt"`
	PostedBy    *string         `json:"postedBy"`
	Reverses    *JournalRef     `json:"reverses"`
	ReversedBy  *JournalRef     `json:"reversedBy"`
	Entries     []Entry         `json:"entries"` // empty in a list
}

// Entry is one posted line.
type Entry struct {
	Line      int32           `json:"line"`
	AccountID int32           `json:"accountId"`
	Account   string          `json:"account"`
	Sub       *EntrySub       `json:"sub"` // the customer, supplier or other account behind it, if any
	Note      string          `json:"note"`
	Debit     decimal.Decimal `json:"debit"`
	Credit    decimal.Decimal `json:"credit"`
	Currency  string          `json:"currency"`
	// CurrencyAmount is in Currency, and a debit is positive.
	CurrencyAmount decimal.Decimal `json:"currencyAmount"`
	Automatic      bool            `json:"automatic"` // added to balance a branch
	Values         []EntryValue    `json:"values"`
	Tax            *EntryTax       `json:"tax"`   // how this line was taxed, if it was
	TaxOf          *int32          `json:"taxOf"` // the line whose tax this is, if it is tax
}

// EntryTax is the tax of a posted line, as it was at that moment.
type EntryTax struct {
	LineTax
	Code string           `json:"code"`
	Kind string           `json:"kind"`
	Rate *decimal.Decimal `json:"rate"` // empty when exempt
	// Typed is the amount of the line before its tax was taken out. A debit is positive.
	Typed decimal.Decimal `json:"typed"`
}

// EntrySub names the customer, supplier or other account of a posted line.
type EntrySub struct {
	Type     string `json:"type"` // such as customer
	TypeName string `json:"typeName"`
	ID       int32  `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
}

// EntryValue is a dimension value of a posted line.
type EntryValue struct {
	ID        int32  `json:"id"`
	Dimension string `json:"dimension"`
	Column    *int32 `json:"column"` // of the dimension
	Code      string `json:"code"`
	Name      string `json:"name"`
}

// Journals lists posted journals, newest first, starting before a given one.
func Journals(s *access.Session, companyID int32, before *int64) ([]Journal, error) {
	return listJournals(s, companyID, before, nil)
}

func listJournals(s *access.Session, companyID int32, before, only *int64) ([]Journal, error) {
	reach, everything := s.Reach(access.SeeJournals, companyID)
	rows, err := queries(s).ListJournals(s.Context(), financedb.ListJournalsParams{CompanyID: companyID,
		Reach: reach, Everything: everything, Before: before, Only: only, MaxRows: journalsPerPage})
	if err != nil {
		return nil, err
	}
	list := []Journal{}
	for _, j := range rows {
		list = append(list, Journal{JournalRef: *journalRef(&j.BatchID, &j.SourceID), Date: j.Day, Adjustment: j.BatchClass == "adjustment",
			Reference: j.Reference, Description: j.Description, Total: j.Total, Complete: j.EveryLine, PostedAt: j.PostedAt.Time, PostedBy: j.PostedBy,
			Reverses: journalRef(j.ReversesID, j.ReversesNumber), ReversedBy: journalRef(j.ReversedByID, j.ReversedByNumber), Entries: []Entry{}})
	}
	return list, nil
}

func journalRef(id *int64, number *string) *JournalRef {
	if id == nil {
		return nil
	}
	return &JournalRef{*id, "JV-" + strings.Repeat("0", max(0, 5-len(*number))) + *number}
}

// ReadJournal returns one posted journal with the lines that the user may see.
func ReadJournal(s *access.Session, companyID int32, id int64) (Journal, error) {
	list, err := listJournals(s, companyID, nil, &id)
	if err != nil {
		return Journal{}, err
	}
	if len(list) == 0 {
		return Journal{}, access.Refuse(access.NotFound, "This journal does not exist.")
	}
	journal := list[0]
	journal.Entries, err = entries(s, companyID, id, access.SeeJournals)
	return journal, err
}

// entries returns the lines of a batch for which the user has the permission.
func entries(s *access.Session, companyID int32, batchID int64, p access.Permission) ([]Entry, error) {
	q := queries(s)
	rows, err := q.ListEntries(s.Context(), financedb.ListEntriesParams{CompanyID: companyID, BatchID: batchID})
	if err != nil {
		return nil, err
	}
	used := []int32{}
	for _, e := range rows {
		used = append(used, e.ValueIds...)
	}
	values, err := q.ListValuesByID(s.Context(), used)
	if err != nil {
		return nil, err
	}
	taxes, err := q.ListTaxOfBatch(s.Context(), financedb.ListTaxOfBatchParams{CompanyID: companyID, BatchID: batchID})
	if err != nil {
		return nil, err
	}
	reach, everything := s.Reach(p, companyID)
	list := []Entry{}
	for _, e := range rows {
		if !everything && !slices.ContainsFunc(e.ValueIds, func(v int32) bool { return slices.Contains(reach, v) }) {
			continue
		}
		entry := Entry{e.LineNo, e.AccountID, e.Code + " " + e.Name, entrySub(e), e.Note, e.Debit, e.Credit, e.TxnCurrency, e.TxnAmount, e.IsAutomatic, []EntryValue{}, nil, nil}
		for _, v := range values {
			if slices.Contains(e.ValueIds, v.ValueID) {
				entry.Values = append(entry.Values, EntryValue{v.ValueID, v.Dimension, v.ColumnNo, v.Code, v.Name})
			}
		}
		entry.Tax, entry.TaxOf = entryTax(e, taxes)
		list = append(list, entry)
	}
	return list, nil
}

// entryTax finds how a line was taxed, or else the line whose tax it is.
func entryTax(e financedb.ListEntriesRow, taxes []financedb.ListTaxOfBatchRow) (tax *EntryTax, of *int32) {
	for _, t := range taxes {
		if t.TaxLineNo != nil && *t.TaxLineNo == e.LineNo {
			return nil, &t.LineNo
		}
		if t.LineNo != e.LineNo {
			continue
		}
		if tax == nil { // under reverse charge, the side of the purchase comes first
			tax = &EntryTax{LineTax: LineTax{t.TaxCodeID, purchases}, Code: t.Code, Kind: t.Kind, Typed: e.Debit.Sub(e.Credit)}
			if t.Direction == outputTax {
				tax.Side = sales
			}
			if t.Rate.Valid {
				tax.Rate = &t.Rate.Decimal
			}
		}
		tax.Typed = tax.Typed.Add(t.Amount)
	}
	return tax, nil
}

func entrySub(e financedb.ListEntriesRow) *EntrySub {
	if e.SubAccountID == nil {
		return nil
	}
	kind, _ := findSubType(e.SubType)
	return &EntrySub{e.SubType, kind.Name, *e.SubAccountID, e.SubCode, e.SubName}
}

// PostJournal posts a journal and removes the draft it was made from.
func PostJournal(s *access.Session, companyID int32, in NewJournal) (JournalRef, error) {
	key, err := journalKey(in.Key)
	if err != nil {
		return JournalRef{}, err
	}
	return postJournal(s, companyID, key, in, approvedOnly)
}

// PostDraft posts a draft as it is. A second request gives the journal that the first one made.
// With check, it tries the same and then undoes everything, so that not even a number is used.
func PostDraft(s *access.Session, companyID int32, draft DraftVersion, check bool) (JournalRef, error) {
	key := fmt.Sprint("draft:", draft.ID)
	list, err := listDrafts(s, companyID, &draft.ID)
	if err != nil {
		return JournalRef{}, err
	}
	if len(list) == 0 {
		done, err := queries(s).FindOwnPosting(s.Context(), financedb.FindOwnPostingParams{CompanyID: companyID, Key: key, UserID: s.User()})
		if errors.Is(err, pgx.ErrNoRows) {
			return JournalRef{}, errDraftChanged
		}
		return *journalRef(&done.BatchID, &done.SourceID), err
	}
	if list[0].Version != draft.Version {
		return JournalRef{}, errDraftChanged
	}
	in := NewJournal{JournalText: list[0].JournalText, Draft: &draft}
	if !check {
		return postJournal(s, companyID, key, in, approvedOnly)
	}
	return JournalRef{}, tryJournal(s, companyID, key, in, func(*access.Session, approval.Document) error { return nil })
}

// DraftCheck is what a check of a draft that can be posted still points out.
type DraftCheck struct {
	Warning string `json:"warning"`
}

// CheckDraft tries to post a draft, saves nothing, and warns when its reference was used before.
func CheckDraft(s *access.Session, companyID int32, draft DraftVersion) (DraftCheck, error) {
	list, err := listDrafts(s, companyID, &draft.ID)
	if err != nil {
		return DraftCheck{}, err
	}
	if len(list) == 0 {
		return DraftCheck{}, errDraftChanged
	}
	if _, err := PostDraft(s, companyID, draft, true); err != nil {
		return DraftCheck{}, err
	}
	used, err := FindReference(s, companyID, list[0].Reference)
	if err != nil || used == nil {
		return DraftCheck{}, err
	}
	return DraftCheck{fmt.Sprintf("%s has the same reference, %s. You can still post this one.", used.Number, list[0].Reference)}, nil
}

// UsedReference is an earlier journal with the same reference.
type UsedReference struct {
	JournalRef
	Date string `json:"date"`
}

// FindReference returns the latest posted journal with this reference that the user may see and
// that is not reversed, or nil.
func FindReference(s *access.Session, companyID int32, reference string) (*UsedReference, error) {
	reach, everything := s.Reach(access.SeeJournals, companyID)
	found, err := queries(s).FindReference(s.Context(), financedb.FindReferenceParams{CompanyID: companyID,
		Reference: strings.TrimSpace(reference), Reach: reach, Everything: everything})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &UsedReference{*journalRef(&found.BatchID, &found.SourceID), found.Day}, nil
}

// tryJournal posts a journal and undoes it.
func tryJournal(s *access.Session, companyID int32, key string, in NewJournal, approve approve) error {
	return s.Try(func() error {
		_, err := postJournal(s, companyID, key, in, approve)
		return err
	})
}

// approve looks at a journal as it is written to the ledger, and refuses it by an error.
type approve func(*access.Session, approval.Document) error

// approvedOnly refuses a journal that needs an approval and has none for exactly this content.
func approvedOnly(s *access.Session, d approval.Document) error { return approval.Require(s, d) }

func postJournal(s *access.Session, companyID int32, key string, in NewJournal, approve approve) (JournalRef, error) {
	if err := cleanJournal(&in.JournalText); err != nil {
		return JournalRef{}, err
	}
	if in.Description == "" {
		return JournalRef{}, access.Refuse(access.Invalid, "Say what this journal is for.")
	}
	lines, err := postingLines(s, companyID, in.Date, in.Lines)
	if err != nil {
		return JournalRef{}, err
	}
	var document approval.Document
	return post(s, companyID, in.Date, func(q *financedb.Queries, class string) (int64, error) {
		id, err := q.PostJournal(s.Context(), financedb.PostJournalParams{CompanyID: companyID, UserID: s.User(), Key: key,
			Day: in.Date, Class: class, Reference: in.Reference, Description: in.Description, Lines: lines})
		if err != nil {
			return id, err
		}
		if isNew, err := q.IsPostedNow(s.Context(), financedb.IsPostedNowParams{CompanyID: companyID, BatchID: id}); err != nil || !isNew {
			return id, err
		}
		if document, err = journalDocument(s, companyID, id, in); err != nil {
			return id, err
		}
		if err := approve(s, document); err != nil || in.Draft == nil {
			return id, err
		}
		// When a colleague posts the same draft now, this waits for them and then finds nothing.
		return id, removeDraft(s, companyID, in.Draft.ID, &in.Draft.Version)
	}, func(ref JournalRef, company string) error {
		if err := approval.Finish(s, document, ref.Number); err != nil {
			return err
		}
		return s.Record("journal.posted", "%s: %s, %s", company, ref.Number, in.Date)
	})
}

// ReverseJournal posts the opposite of a journal.
func ReverseJournal(s *access.Session, companyID int32, id int64, in Reversal) (JournalRef, error) {
	key, err := journalKey(in.Key)
	if err != nil {
		return JournalRef{}, err
	}
	reason, err := cleanText(in.Reason, 500)
	if err != nil {
		return JournalRef{}, err
	}
	if reason == "" {
		return JournalRef{}, access.Refuse(access.Invalid, "Give a reason for reversing this journal.")
	}
	old, err := ReadJournal(s, companyID, id) // also refuses a batch of another module
	if err != nil {
		return JournalRef{}, err
	}
	return post(s, companyID, in.Date, func(q *financedb.Queries, class string) (int64, error) {
		return q.ReverseJournal(s.Context(), financedb.ReverseJournalParams{CompanyID: companyID, UserID: s.User(), Key: key,
			BatchID: id, Day: in.Date, Class: class, Description: reason})
	}, func(ref JournalRef, company string) error {
		return s.Record("journal.reversed", "%s: %s by %s, %s. Reason: %s", company, old.Number, ref.Number, in.Date, reason)
	})
}

// post does what every posting by a user needs around the posting service.
func post(s *access.Session, companyID int32, date string,
	work func(q *financedb.Queries, class string) (int64, error), record func(ref JournalRef, company string) error,
) (JournalRef, error) {
	if err := checkDay(date); err != nil {
		return JournalRef{}, err
	}
	q := queries(s)
	if err := q.LimitPosting(s.Context()); err != nil {
		return JournalRef{}, err
	}
	// If the status changes before the posting service locks the period, the service refuses a wrong class.
	status, err := q.FindPeriod(s.Context(), financedb.FindPeriodParams{CompanyID: companyID, Day: date})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return JournalRef{}, err
	}
	class, needed := "normal", access.PostJournals
	if status == "adjusting" {
		class, needed = "adjustment", access.PostAdjustments
		if !s.CanPartly(needed, companyID) {
			return JournalRef{}, access.Refuse(access.Forbidden, "The period of this date takes only adjustments, and you do not have permission to post them.")
		}
	}
	id, err := work(q, class)
	if err != nil {
		return JournalRef{}, explainPosting(err)
	}
	// The lines as posted, with defaults and clearing lines, must all be within the user's reach.
	if reach, everything := s.Reach(needed, companyID); !everything {
		written, err := q.ListEntries(s.Context(), financedb.ListEntriesParams{CompanyID: companyID, BatchID: id})
		if err != nil {
			return JournalRef{}, err
		}
		for _, e := range written {
			if !slices.ContainsFunc(e.ValueIds, func(v int32) bool { return slices.Contains(reach, v) }) {
				return JournalRef{}, access.Refuse(access.Forbidden, "Line %d: your access is limited, and this line is outside it.", e.LineNo)
			}
		}
	}
	number, err := q.GetJournalNumber(s.Context(), financedb.GetJournalNumberParams{CompanyID: companyID, BatchID: id})
	if err != nil {
		return JournalRef{}, err
	}
	ref := *journalRef(&id, &number)
	isNew, err := q.IsPostedNow(s.Context(), financedb.IsPostedNowParams{CompanyID: companyID, BatchID: id})
	if err != nil || !isNew {
		return ref, err
	}
	company, err := q.GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return ref, err
	}
	return ref, record(ref, company)
}

var (
	keyFormat    = regexp.MustCompile(`^[A-Za-z0-9-]{16,64}$`)
	amountFormat = regexp.MustCompile(`^[0-9]{1,30}(\.[0-9]{1,30})?$`)
)

// journalKey keeps the keys that pages make apart from those of drafts.
func journalKey(key string) (string, error) {
	if !keyFormat.MatchString(key) {
		return "", access.Refuse(access.Invalid, "The request is not complete. Reload the page and try again.")
	}
	return "journal:" + key, nil
}

// PostingLine is a line in the form that the posting service reads. A debit is positive.
type PostingLine struct {
	Account        int32        `json:"account,omitempty"`
	SubAccount     int32        `json:"subAccount,omitempty"`
	Amount         string       `json:"amount"`
	Values         []int32      `json:"values"`
	Note           string       `json:"note"`
	Currency       *string      `json:"currency,omitempty"`
	CurrencyAmount *string      `json:"currencyAmount,omitempty"`
	Taxes          []PostingTax `json:"taxes,omitempty"`
}

// PostingTax is a tax of a line. The posting service checks it and records it for the return.
type PostingTax struct {
	Code           int32           `json:"code"`
	Direction      string          `json:"direction"`
	Line           *int            `json:"line,omitempty"` // that holds the amount; empty when it is nil
	ValidFrom      *string         `json:"validFrom,omitempty"`
	Base           decimal.Decimal `json:"base"`
	Amount         decimal.Decimal `json:"amount"`
	NotRecoverable decimal.Decimal `json:"notRecoverable"`
}

// addTax gives each line what is left without its tax, and appends the lines that hold the tax.
// amounts has the amount, code and rate of each line.
func addTax(lines []PostingLine, amounts []taxedAmount, included bool, currency, rounding string) []PostingLine {
	out := slices.Clone(lines)
	for i, split := range splitTax(amounts, included, decimalsOf(currency), rounding == "document") {
		if amounts[i].code == nil {
			continue
		}
		out[i].Amount = split.own.String()
		for _, t := range split.taxes {
			one := PostingTax{Code: amounts[i].code.ID, Direction: t.direction, Base: t.base, Amount: t.amount, NotRecoverable: t.notTaken}
			if amounts[i].code.Kind != exempt {
				one.ValidFrom = &amounts[i].rate.From
			}
			if !t.amount.IsZero() {
				out = append(out, PostingLine{Account: amounts[i].code.account(t.direction), Amount: t.amount.String(), Values: lines[i].Values, Note: lines[i].Note})
				number := len(out)
				one.Line = &number
			}
			out[i].Taxes = append(out[i].Taxes, one)
		}
	}
	return out
}

// postingLines writes the lines in the form that the posting service reads.
func postingLines(s *access.Session, companyID int32, date string, lines []JournalLine) ([]byte, error) {
	accounts, err := lineAccounts(s, companyID, lines)
	if err != nil {
		return nil, err
	}
	list, amounts, anyTax := []PostingLine{}, []taxedAmount{}, false
	for i, l := range lines {
		if (l.Debit != "") == (l.Credit != "") {
			return nil, access.Refuse(access.Invalid, "Line %d: enter either a debit or a credit.", i+1)
		}
		sign, amount := "", l.Debit
		if l.Credit != "" {
			sign, amount = "-", l.Credit
		}
		if !amountFormat.MatchString(amount) || (l.CurrencyAmount != "" && !amountFormat.MatchString(l.CurrencyAmount)) {
			return nil, access.Refuse(access.Invalid, "Line %d: enter amounts as plain numbers, such as 1250.50.", i+1)
		}
		one := PostingLine{Account: l.AccountID, Amount: sign + amount, Values: append([]int32{}, l.ValueIDs...), Note: l.Note}
		account, known := accounts[subKey{l.Type, l.AccountID}]
		if l.Type != "" {
			kind, ok := findSubType(l.Type)
			if !ok {
				return nil, errNoSubType
			}
			if !known {
				return nil, access.Refuse(access.Invalid, "Line %d: choose a %s.", i+1, strings.ToLower(kind.Name))
			}
			one.Account, one.SubAccount = 0, l.AccountID
		}
		// Without this amount, the posting service refuses an account in another currency.
		if own := account.currency; own != nil && l.CurrencyAmount != "" {
			other := sign + l.CurrencyAmount
			one.Currency, one.CurrencyAmount = own, &other
		}
		number, err := decimal.NewFromString(one.Amount)
		if err != nil {
			return nil, err
		}
		list, amounts, anyTax = append(list, one), append(amounts, taxedAmount{amount: number}), anyTax || l.Tax != nil
	}
	if anyTax {
		if list, err = taxJournal(s, companyID, date, lines, list, amounts, accounts); err != nil {
			return nil, err
		}
	}
	return json.Marshal(list)
}

// taxJournal splits the lines that have a tax code.
func taxJournal(s *access.Session, companyID int32, date string, typed []JournalLine, list []PostingLine, amounts []taxedAmount, accounts map[subKey]lineAccount) ([]PostingLine, error) {
	if err := checkDay(date); err != nil {
		return nil, err
	}
	setup, err := ReadTaxSetup(s, companyID)
	if err != nil {
		return nil, err
	}
	company, err := companyOf(s, companyID)
	if err != nil {
		return nil, err
	}
	for i, l := range typed {
		if l.Tax == nil {
			continue
		}
		if own := accounts[subKey{l.Type, l.AccountID}].currency; l.Type != "" || (own != nil && *own != company.Currency) {
			return nil, access.Refuse(access.Invalid, "Line %d: only a G/L account in the company's currency can have tax.", i+1)
		}
		// The posting service refuses such an amount too, but the calculation would round it first.
		if !amounts[i].amount.Equal(amounts[i].amount.Truncate(4)) {
			return nil, access.Refuse(access.Invalid, "Line %d: an amount can have up to four decimals.", i+1)
		}
		code := setup.code(l.Tax.CodeID)
		if code == nil {
			return nil, access.Refuse(access.Invalid, "Line %d: choose a tax code.", i+1)
		}
		rate, err := code.on(l.Tax.Side, date)
		if err != nil {
			return nil, access.Refuse(access.Invalid, "Line %d: %s", i+1, err)
		}
		amounts[i].code, amounts[i].rate, amounts[i].side = code, rate, l.Tax.Side
	}
	return addTax(list, amounts, true, company.Currency, setup.Rounding), nil
}

func companyOf(s *access.Session, id int32) (access.Company, error) {
	companies, err := s.Companies()
	if err != nil {
		return access.Company{}, err
	}
	for _, c := range companies {
		if c.ID == id {
			return c, nil
		}
	}
	return access.Company{}, access.Refuse(access.NotFound, "This company does not exist.")
}

// checkDay refuses a text that is not a date in our times.
func checkDay(date string) error {
	if day, err := time.Parse(time.DateOnly, date); err != nil || day.Year() < 1900 || day.Year() > 2200 {
		return access.Refuse(access.Invalid, "Choose a date.")
	}
	return nil
}

func cleanJournal(j *JournalText) (err error) {
	if j.Reference, err = cleanText(j.Reference, 100); err != nil {
		return err
	}
	if j.Description, err = cleanText(j.Description, 500); err != nil {
		return err
	}
	if len(j.Lines) > maxLines {
		return access.Refuse(access.Invalid, "A journal can have up to %d lines.", maxLines)
	}
	if j.Lines == nil {
		j.Lines = []JournalLine{}
	}
	for i := range j.Lines {
		l := &j.Lines[i]
		if l.Note, err = cleanText(l.Note, 200); err != nil {
			return err
		}
		if _, ok := findSubType(l.Type); l.Type != "" && !ok {
			return errNoSubType
		}
		if l.Tax != nil && l.Tax.Side != sales && l.Tax.Side != purchases {
			return access.Refuse(access.Invalid, "Line %d: choose whether the tax is for a sale or a purchase.", i+1)
		}
		if len(l.ValueIDs) > 100 {
			return access.Refuse(access.Invalid, "Line %d has too many dimension values.", i+1)
		}
		for _, amount := range []*string{&l.Debit, &l.Credit, &l.CurrencyAmount} {
			if *amount, err = cleanText(*amount, 61); err != nil {
				return err
			}
		}
	}
	return nil
}

func cleanText(text string, most int) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > most || strings.ContainsFunc(text, unicode.IsControl) {
		return "", access.Refuse(access.Invalid, "Keep this text to %d characters, on one line.", most)
	}
	return text, nil
}

// NewDraft is an unfinished journal and the batch it belongs to, if any.
type NewDraft struct {
	JournalText
	BatchID *int32 `json:"batchId"`
}

// Draft is an unfinished journal that is saved.
type Draft struct {
	DraftVersion
	NewDraft
	SavedAt time.Time `json:"savedAt"`
	SavedBy string    `json:"savedBy"`
	// Approval is the newest request for approval, if the draft was ever sent.
	Approval   *approval.State `json:"approval"`
	preparedBy []int32
}

// ChangedDraft is a draft with the version that the user started from.
type ChangedDraft struct {
	NewDraft
	Version int32 `json:"version"`
}

// seesAllDrafts says whether the user may use the drafts of colleagues.
func seesAllDrafts(s *access.Session, companyID int32) bool {
	return s.Can(access.PostJournals, access.Place{CompanyID: companyID})
}

// Drafts lists the user's drafts, and those of colleagues for someone who may post everywhere.
func Drafts(s *access.Session, companyID int32) ([]Draft, error) {
	return listDrafts(s, companyID, nil)
}

func listDrafts(s *access.Session, companyID int32, only *int32) ([]Draft, error) {
	rows, err := queries(s).ListDrafts(s.Context(), financedb.ListDraftsParams{CompanyID: companyID, Only: only,
		Everything: seesAllDrafts(s, companyID), UserID: s.User()})
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, d := range rows {
		ids = append(ids, fmt.Sprint(d.DraftID))
	}
	states, err := approval.States(s, journalKind, companyID, ids)
	if err != nil {
		return nil, err
	}
	list := []Draft{}
	for i, d := range rows {
		draft := Draft{DraftVersion: DraftVersion{d.DraftID, d.Version}, NewDraft: NewDraft{BatchID: d.JournalBatchID}, SavedAt: d.SavedAt.Time, SavedBy: d.SavedBy,
			preparedBy: []int32{d.CreatedByID, d.SavedByID}}
		if state, sent := states[ids[i]]; sent {
			draft.Approval = &state
		}
		if err := json.Unmarshal(d.Content, &draft.JournalText); err != nil {
			return nil, fmt.Errorf("read draft %d: %w", d.DraftID, err)
		}
		list = append(list, draft)
	}
	return list, nil
}

// AddDraft saves a new draft.
func AddDraft(s *access.Session, companyID int32, in NewDraft) (DraftVersion, error) {
	content, err := draftContent(in.JournalText)
	if err != nil {
		return DraftVersion{}, err
	}
	if err := joinBatch(s, companyID, in.BatchID); err != nil {
		return DraftVersion{}, err
	}
	row, err := queries(s).AddDraft(s.Context(), financedb.AddDraftParams{CompanyID: companyID, JournalBatchID: in.BatchID, Content: content, UserID: s.User()})
	return DraftVersion{row.DraftID, row.Version}, err
}

// ChangeDraft saves a draft again, unless someone else has changed it. The version goes up by one.
func ChangeDraft(s *access.Session, companyID, id int32, in ChangedDraft) error {
	content, err := draftContent(in.JournalText)
	if err != nil {
		return err
	}
	old, err := listDrafts(s, companyID, &id)
	if err != nil {
		return err
	}
	if len(old) == 1 && in.BatchID != nil && (old[0].BatchID == nil || *old[0].BatchID != *in.BatchID) {
		if err := joinBatch(s, companyID, in.BatchID); err != nil {
			return err
		}
	}
	if err := freeDraft(s, companyID, id, len(old) == 1 && !sameText(old[0].JournalText, content)); err != nil {
		return err
	}
	changed, err := queries(s).UpdateDraft(s.Context(), financedb.UpdateDraftParams{CompanyID: companyID, DraftID: id, JournalBatchID: in.BatchID,
		Version: in.Version, Content: content, UserID: s.User(), Everything: seesAllDrafts(s, companyID)})
	if err == nil && changed == 0 {
		return errDraftChanged
	}
	return err
}

// RemoveDraft removes a draft.
func RemoveDraft(s *access.Session, companyID, id int32) error {
	if err := freeDraft(s, companyID, id, true); err != nil {
		return err
	}
	return removeDraft(s, companyID, id, nil)
}

var errDraftChanged = access.Refuse(access.Invalid, "Someone else has changed, posted or removed this draft. Open Journals to see what happened.")

func removeDraft(s *access.Session, companyID, id int32, version *int32) error {
	removed, err := queries(s).DeleteDraft(s.Context(), financedb.DeleteDraftParams{CompanyID: companyID, DraftID: id,
		Version: version, UserID: s.User(), Everything: seesAllDrafts(s, companyID)})
	if err == nil && removed == 0 {
		return errDraftChanged
	}
	return err
}

func draftContent(in JournalText) ([]byte, error) {
	if err := cleanJournal(&in); err != nil {
		return nil, err
	}
	if _, err := cleanText(in.Date, 10); err != nil {
		return nil, err
	}
	return json.Marshal(in)
}
