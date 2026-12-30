package finance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
)

// NewDocument is what a user enters on an invoice or another document with a party.
type NewDocument struct {
	Document string            `json:"document"` // such as sales_invoice
	Date     string            `json:"date"`
	PartyID  int32             `json:"partyId"`
	Included bool              `json:"included"` // the amounts include tax
	ValueIDs []int32           `json:"valueIds"` // for the line of the party
	Lines    []NewDocumentLine `json:"lines"`
}

// NewDocumentLine is one thing that is sold or bought.
type NewDocumentLine struct {
	CategoryID *int32  `json:"categoryId"`
	Amount     string  `json:"amount"`
	Note       string  `json:"note"`
	ValueIDs   []int32 `json:"valueIds"`
}

// BuiltLine is a line that posting would write, and why.
type BuiltLine struct {
	PostingLine
	AccountName string `json:"accountName"`
	Party       string `json:"party"` // the customer or supplier, on its own line
	Why         string `json:"why"`
}

// BuiltDocument is what a document would post.
type BuiltDocument struct {
	Lines []BuiltLine `json:"lines"`
}

// BuildDocument chooses the accounts and tax of a document by the rules, and posts nothing. Its lines
// are what the posting service reads. A document that fits no rule, or two equal ones, is refused.
func BuildDocument(s *access.Session, companyID int32, in NewDocument) (BuiltDocument, error) {
	out := BuiltDocument{Lines: []BuiltLine{}}
	kind, ok := findDocumentType(in.Document)
	if !ok || kind.Role == "" {
		return out, access.Refuse(access.Invalid, "Choose a kind of document.")
	}
	if err := checkDay(in.Date); err != nil {
		return out, err
	}
	if len(in.Lines) == 0 || len(in.Lines) > maxLines {
		return out, access.Refuse(access.Invalid, "A document has 1 to %d lines.", maxLines)
	}
	b, err := readBook(s, companyID)
	if err != nil {
		return out, err
	}
	i := slices.IndexFunc(b.subs.Accounts, func(a SubAccount) bool { return a.ID == in.PartyID && a.Type == kind.Party && a.Active })
	if i < 0 {
		return out, access.Refuse(access.Invalid, "Choose a %s.", kind.Party)
	}
	party := b.subs.Accounts[i]
	// Income is a credit and cost a debit, and a credit note turns them round.
	negative := (kind.Side == sales) != kind.Credit

	lines, amounts, why := []PostingLine{}, []taxedAmount{}, []string{}
	for i, l := range in.Lines {
		amount, err := decimal.NewFromString(l.Amount)
		if err != nil || !amountFormat.MatchString(l.Amount) || amount.IsZero() || !amount.Equal(amount.Truncate(4)) || amount.GreaterThanOrEqual(decimal.New(1, 15)) {
			return out, access.Refuse(access.Invalid, "Line %d: enter the amount as a plain number, such as 1250.50.", i+1)
		}
		if negative {
			amount = amount.Neg()
		}
		values := append([]int32{}, l.ValueIDs...)
		for _, v := range values {
			if _, ok := b.values[v]; !ok {
				return out, access.Refuse(access.Invalid, "Line %d: this dimension value does not exist.", i+1)
			}
		}
		rule, err := b.accountFor(accountCase{kind.Role, kind.Code, party.GroupID, l.CategoryID, values})
		if err != nil {
			return out, access.Refuse(access.Invalid, "Line %d: %s", i+1, err)
		}
		taxed, reason, err := b.taxFor(kind.Side, in.Date, party.TaxGroupID, l.CategoryID)
		if err != nil {
			return out, access.Refuse(access.Invalid, "Line %d: %s", i+1, err)
		}
		taxed.amount = amount
		lines = append(lines, PostingLine{Account: rule.AccountID, Amount: amount.String(), Values: values, Note: l.Note})
		amounts, why = append(amounts, taxed), append(why, b.accountRule(*rule)+". "+reason)
	}
	built := addTax(lines, amounts, in.Included, b.company.Currency, b.tax.Rounding)

	total, tax := decimal.Zero, map[int]string{}
	for i, l := range built {
		amount, err := decimal.NewFromString(l.Amount)
		if err != nil {
			return out, err
		}
		total = total.Add(amount)
		for _, t := range l.Taxes {
			if t.Line != nil {
				tax[*t.Line] = fmt.Sprintf("Tax code %s, %s%% of line %d", amounts[i].code.Code, amounts[i].rate.Rate, i+1)
			}
		}
	}
	name := func(id int32) string { return b.accounts[id].Code + " " + b.accounts[id].Name }
	for i, l := range built {
		one := BuiltLine{PostingLine: l, AccountName: name(l.Account), Why: tax[i+1]}
		if i < len(why) {
			one.Why = why[i]
		}
		out.Lines = append(out.Lines, one)
	}
	group := b.group(party.GroupID)
	out.Lines = append(out.Lines, BuiltLine{PostingLine{SubAccount: party.ID, Amount: total.Neg().String(), Values: append([]int32{}, in.ValueIDs...)},
		name(group.AccountID), party.Code + " " + party.Name, "The account of the group " + group.Name})
	return out, nil
}

func (b book) accountFor(c accountCase) (*AccountRule, error) {
	won, tied := chooseAccount(b.account, b.values, c)
	role, _ := findLineRole(c.role)
	if won == nil {
		return nil, access.Refuse(access.Invalid, "no account rule for %s fits. Add one on the Account rules page.", strings.ToLower(role.Name))
	}
	if tied != nil {
		return nil, access.Refuse(access.Invalid, "two account rules tie: %s, and %s. Change one on the Account rules page.", b.accountRule(*won), b.accountRule(*tied))
	}
	return won, nil
}

// taxFor returns the tax code and rate, and the reason in words.
func (b book) taxFor(side, day string, party, categoryID *int32) (taxedAmount, string, error) {
	var item *int32
	if categoryID != nil {
		category := b.category(*categoryID)
		if category == nil {
			return taxedAmount{}, "", access.Refuse(access.Invalid, "choose a category of goods and services.")
		}
		item = category.TaxGroupID
	}
	won, tied, some := chooseTax(b.tax.Rules, side, party, item)
	switch {
	case !some:
		return taxedAmount{}, "No tax, because there are no tax rules for " + side, nil
	case won == nil:
		return taxedAmount{}, "", access.Refuse(access.Invalid, "no tax rule for %s fits. Add one on the Tax page.", side)
	case tied != nil:
		return taxedAmount{}, "", access.Refuse(access.Invalid, "two tax rules tie: %s, and %s. Change one on the Tax page.", b.taxRule(*won), b.taxRule(*tied))
	case won.TaxCodeID == nil:
		return taxedAmount{}, b.taxRule(*won), nil
	}
	code := b.tax.code(*won.TaxCodeID)
	rate, err := code.on(side, day)
	return taxedAmount{code: code, rate: rate, side: side}, b.taxRule(*won), err
}
