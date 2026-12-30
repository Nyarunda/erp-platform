package finance

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

const linesPerPage = 100

// Sides is an amount in the debit and the credit column.
type Sides struct {
	Debit  decimal.Decimal `json:"debit"`
	Credit decimal.Decimal `json:"credit"`
}

// balance puts an amount in one column. A debit is positive.
func balance(amount decimal.Decimal) Sides {
	if amount.IsNegative() {
		return Sides{Credit: amount.Neg()}
	}
	return Sides{Debit: amount}
}

func (s Sides) plus(o Sides) Sides { return Sides{s.Debit.Add(o.Debit), s.Credit.Add(o.Credit)} }

func (s Sides) net() decimal.Decimal { return s.Debit.Sub(s.Credit) }

// Amounts holds the balance before a range, what was posted in it and the balance after it.
type Amounts struct {
	Opening  Sides `json:"opening"`
	Movement Sides `json:"movement"`
	Closing  Sides `json:"closing"`
}

func amounts(opening decimal.Decimal, movement Sides) Amounts {
	return Amounts{balance(opening), movement, balance(opening.Add(movement.net()))}
}

func (a Amounts) isNil() bool {
	return a.Opening.net().IsZero() && a.Movement.Debit.IsZero() && a.Movement.Credit.IsZero()
}

// BalanceQuery says what a trial balance covers.
type BalanceQuery struct {
	From, To string // the first day of a period and the last day of one
	ValueID  *int32 // only this dimension value and everything inside it
}

// TrialBalance has every account with an amount, and the groups that hold them.
type TrialBalance struct {
	Rows     []BalanceRow `json:"rows"`
	Total    Amounts      `json:"total"`    // of the accounts, not of the groups
	Complete bool         `json:"complete"` // false when the user's access is limited
}

// BalanceRow is one account or group. A group has the net balance of everything inside it.
type BalanceRow struct {
	ID       int32  `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	ParentID *int32 `json:"parentId"`
	Group    bool   `json:"group"`
	Amounts
}

// ReadTrialBalance returns the balances of a company, as far as the user may see them.
func ReadTrialBalance(s *access.Session, companyID int32, in BalanceQuery) (TrialBalance, error) {
	years, err := Years(s, companyID)
	if err != nil {
		return TrialBalance{}, err
	}
	isPeriod := func(fits func(Period) bool) bool {
		return slices.ContainsFunc(years, func(y Year) bool { return slices.ContainsFunc(y.Periods, fits) })
	}
	if in.From > in.To || !isPeriod(func(p Period) bool { return p.Starts == in.From }) || !isPeriod(func(p Period) bool { return p.Ends == in.To }) {
		return TrialBalance{}, access.Refuse(access.Invalid, "Choose a first and a last period, in that order.")
	}
	from, _ := parseDay(in.From)
	to, _ := parseDay(in.To)
	chosen, err := valuesWithin(s, in.ValueID)
	if err != nil {
		return TrialBalance{}, err
	}
	accounts, err := Accounts(s, companyID)
	if err != nil {
		return TrialBalance{}, err
	}
	reach, everything := s.Reach(access.SeeLedger, companyID)
	rows, err := queries(s).ListTrialBalance(s.Context(), financedb.ListTrialBalanceParams{CompanyID: companyID,
		FromDay: from, ToDay: to, Reach: reach, Everything: everything, Chosen: chosen, EverySet: everything && chosen == nil})
	if err != nil {
		return TrialBalance{}, err
	}

	parents := map[int32]*int32{}
	for _, a := range accounts {
		parents[a.ID] = a.ParentID
	}
	out := TrialBalance{Rows: []BalanceRow{}, Complete: everything}
	sums := map[int32]Amounts{} // of the accounts, and of every group above them
	for _, r := range rows {
		own := amounts(r.Opening, Sides{r.Debit, r.Credit})
		if own.isNil() {
			continue
		}
		out.Total = Amounts{out.Total.Opening.plus(own.Opening), out.Total.Movement.plus(own.Movement), out.Total.Closing.plus(own.Closing)}
		for id := &r.AccountID; id != nil; id = parents[*id] {
			before := sums[*id]
			sums[*id] = amounts(before.Opening.net().Add(r.Opening), before.Movement.plus(own.Movement))
		}
	}
	for _, a := range accounts {
		if sum, ok := sums[a.ID]; ok {
			out.Rows = append(out.Rows, BalanceRow{a.ID, a.Code, a.Name, a.ParentID, a.Group, sum})
		}
	}
	return out, nil
}

// LedgerQuery says which lines of the ledger to read.
type LedgerQuery struct {
	AccountID int32  // an account, or a group for everything inside it
	SubID     *int32 // instead of an account: one customer, supplier or other sub-account
	From      string // empty: from the beginning
	To        string
	ValueID   *int32 // only this dimension value and everything inside it
	After     string // Next of the lines before; empty for the first ones
}

// Ledger is the detail of an account or a group between two dates.
type Ledger struct {
	Amounts
	Sub      *LedgerSub   `json:"sub"` // when it is of one sub-account
	Lines    []LedgerLine `json:"lines"`
	Next     string       `json:"next"`     // to ask for the lines after these; empty when there are no more
	Complete bool         `json:"complete"` // false when the user's access is limited
}

// LedgerSub names the customer, supplier or other account that a ledger is of.
type LedgerSub struct {
	TypeName  string `json:"typeName"`
	Name      string `json:"name"` // with its code
	AccountID int32  `json:"accountId"`
}

// LedgerLine is one posted line with the balance after it.
type LedgerLine struct {
	BatchID     int64           `json:"batchId"`
	Line        int32           `json:"line"`
	Date        string          `json:"date"`
	Document    string          `json:"document"`
	Journal     bool            `json:"journal"` // the batch can be opened as a journal
	Reference   string          `json:"reference"`
	Description string          `json:"description"`
	Note        string          `json:"note"`
	Account     string          `json:"account"`
	Sub         string          `json:"sub"` // the customer, supplier or other account behind it, if any
	Values      []EntryValue    `json:"values"`
	Debit       decimal.Decimal `json:"debit"`
	Credit      decimal.Decimal `json:"credit"`
	Balance     Sides           `json:"balance"`
	Currency    string          `json:"currency"`
	// CurrencyAmount is in Currency, and a debit is positive.
	CurrencyAmount decimal.Decimal `json:"currencyAmount"`
}

// ReadLedger returns the lines of an account or group, oldest first, as far as the user may see them.
func ReadLedger(s *access.Session, companyID int32, in LedgerQuery) (Ledger, error) {
	from := pgtype.Date{Time: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true}
	fromFits := true
	if in.From != "" {
		from, fromFits = parseDay(in.From)
	}
	to, toFits := parseDay(in.To)
	if !fromFits || !toFits || from.Time.After(to.Time) {
		return Ledger{}, access.Refuse(access.Invalid, "Choose a first and a last date, in that order.")
	}
	after, afterBatch, afterLine := from, int64(0), int32(0)
	if in.After != "" {
		var day string
		if _, err := fmt.Sscanf(in.After, "%s %d %d", &day, &afterBatch, &afterLine); err != nil {
			return Ledger{}, errWrongPlace
		}
		var fits bool
		if after, fits = parseDay(day); !fits || after.Time.Before(from.Time) {
			return Ledger{}, errWrongPlace
		}
	}
	accounts, err := Accounts(s, companyID)
	if err != nil {
		return Ledger{}, err
	}
	names, parents := map[int32]string{}, map[int32]*int32{}
	for _, a := range accounts {
		names[a.ID], parents[a.ID] = a.Code+" "+a.Name, a.ParentID
	}
	var sub *LedgerSub
	if in.SubID != nil {
		row, err := queries(s).GetSubAccount(s.Context(), financedb.GetSubAccountParams{CompanyID: companyID, SubAccountID: *in.SubID})
		if errors.Is(err, pgx.ErrNoRows) {
			return Ledger{}, access.Refuse(access.NotFound, "This account does not exist.")
		}
		if err != nil {
			return Ledger{}, err
		}
		kind, _ := findSubType(row.SubType)
		sub, in.AccountID = &LedgerSub{kind.Name, row.Code + " " + row.Name, row.AccountID}, row.AccountID
	}
	if names[in.AccountID] == "" {
		return Ledger{}, access.Refuse(access.NotFound, "This account does not exist.")
	}
	chosen, err := valuesWithin(s, in.ValueID)
	if err != nil {
		return Ledger{}, err
	}

	q := queries(s)
	reach, everything := s.Reach(access.SeeLedger, companyID)
	var rows []financedb.ReadLedgerRow
	if in.SubID != nil {
		var list []financedb.ReadSubLedgerRow
		list, err = q.ReadSubLedger(s.Context(), financedb.ReadSubLedgerParams{CompanyID: companyID, SubAccountID: *in.SubID,
			FromDay: from, ToDay: to, AfterDay: after, AfterBatch: afterBatch, AfterLine: afterLine,
			Reach: reach, Everything: everything, Chosen: chosen, MaxRows: linesPerPage + 1})
		for _, r := range list {
			rows = append(rows, financedb.ReadLedgerRow(r))
		}
	} else {
		rows, err = q.ReadLedger(s.Context(), financedb.ReadLedgerParams{CompanyID: companyID, AccountIds: within(parents, in.AccountID),
			FromDay: from, ToDay: to, AfterDay: after, AfterBatch: afterBatch, AfterLine: afterLine,
			Reach: reach, Everything: everything, Chosen: chosen, EverySet: everything && chosen == nil, MaxRows: linesPerPage + 1})
	}
	if err != nil {
		return Ledger{}, err
	}
	sums := rows[0] // there is always one
	opening := sums.OpeningDebit.Sub(sums.OpeningCredit)
	out := Ledger{Sub: sub, Lines: []LedgerLine{}, Complete: everything,
		Amounts: amounts(opening, Sides{sums.ClosingDebit.Sub(sums.OpeningDebit), sums.ClosingCredit.Sub(sums.OpeningCredit)})}
	if sums.BatchID == 0 {
		return out, nil
	}
	if len(rows) > linesPerPage {
		rows = rows[:linesPerPage]
		last := rows[linesPerPage-1]
		out.Next = fmt.Sprintf("%s %d %d", last.Day, last.BatchID, last.LineNo)
	}
	used := []int32{}
	for _, r := range rows {
		used = append(used, r.ValueIds...)
	}
	list, err := q.ListValuesByID(s.Context(), used)
	if err != nil {
		return Ledger{}, err
	}
	running := sums.PageDebit.Sub(sums.PageCredit)
	for _, r := range rows {
		running = running.Add(r.Debit).Sub(r.Credit)
		line := LedgerLine{BatchID: r.BatchID, Line: r.LineNo, Date: r.Day, Document: r.SourceID, Journal: r.SourceType == "journal",
			Reference: r.Reference, Description: r.Description, Note: r.Note, Account: names[r.AccountID], Sub: r.SubAccount, Values: []EntryValue{},
			Debit: r.Debit, Credit: r.Credit, Balance: balance(running), Currency: r.Currency, CurrencyAmount: r.CurrencyAmount}
		if line.Journal {
			line.Document = journalRef(&r.BatchID, &r.SourceID).Number
		}
		for _, v := range list {
			if slices.Contains(r.ValueIds, v.ValueID) {
				line.Values = append(line.Values, EntryValue{v.ValueID, v.Dimension, v.ColumnNo, v.Code, v.Name})
			}
		}
		out.Lines = append(out.Lines, line)
	}
	return out, nil
}

var errWrongPlace = access.Refuse(access.Invalid, "The request is not complete. Reload the page and try again.")

func parseDay(text string) (pgtype.Date, bool) {
	day, err := time.Parse(time.DateOnly, text)
	return pgtype.Date{Time: day, Valid: true}, err == nil && day.Year() >= 1900 && day.Year() <= 2200
}

// valuesWithin returns a dimension value with everything inside it, or nil when none is chosen.
func valuesWithin(s *access.Session, id *int32) ([]int32, error) {
	if id == nil {
		return nil, nil
	}
	rows, err := queries(s).ListValues(s.Context())
	if err != nil {
		return nil, err
	}
	parents := map[int32]*int32{}
	for _, v := range rows {
		parents[v.ValueID] = v.ParentID
	}
	if _, ok := parents[*id]; !ok {
		return nil, access.Refuse(access.NotFound, "This dimension value does not exist.")
	}
	return within(parents, *id), nil
}

// within returns a row of a tree and everything inside it. parents holds the row above each row.
func within(parents map[int32]*int32, top int32) []int32 {
	list := []int32{}
	for id := range parents {
		for at := &id; at != nil; at = parents[*at] {
			if *at == top {
				list = append(list, id)
				break
			}
		}
	}
	slices.Sort(list)
	return list
}
