package finance

import (
	"github.com/shopspring/decimal"
	"golang.org/x/text/currency"
)

// The kinds of tax code.
const (
	taxed         = "taxed" // also at 0%
	exempt        = "exempt"
	reverseCharge = "reverse"
)

// The sides of a document. The direction says on which tax account an amount is.
const (
	sales     = "sales"
	purchases = "purchases"

	outputTax = "output"
	inputTax  = "input"
)

var hundred = decimal.NewFromInt(100)

// taxedAmount is one amount of a document. A debit is positive.
type taxedAmount struct {
	amount decimal.Decimal
	code   *TaxCode // empty: no tax
	rate   TaxRate
	side   string
}

// splitAmount is what the line itself keeps, and its tax.
type splitAmount struct {
	own   decimal.Decimal
	taxes []taxPart
}

type taxPart struct {
	direction              string
	base, amount, notTaken decimal.Decimal // notTaken cannot be recovered, and stays on the line
}

// splitTax calculates the tax of the lines of one document. With included, the amounts include the
// tax. Rounding by document rounds the running total of each code, so that the parts add up to the
// rounded tax of the total, and none is off by more than the smallest coin.
func splitTax(lines []taxedAmount, included bool, places int32, byDocument bool) []splitAmount {
	type part struct {
		code       int32
		side, what string
	}
	type running struct{ exact, given decimal.Decimal }
	totals := map[part]running{}
	round := func(p part, amount decimal.Decimal, of func(decimal.Decimal) decimal.Decimal) decimal.Decimal {
		if !byDocument {
			return of(amount).Round(places)
		}
		t := totals[p]
		t.exact = t.exact.Add(amount)
		now := of(t.exact).Round(places).Sub(t.given)
		t.given = t.given.Add(now)
		totals[p] = t
		return now
	}
	out := []splitAmount{}
	for _, l := range lines {
		if l.code == nil {
			out = append(out, splitAmount{own: l.amount})
			continue
		}
		direction := inputTax
		if l.side == sales {
			direction = outputTax
		}
		if l.code.Kind == exempt {
			out = append(out, splitAmount{l.amount, []taxPart{{direction: direction, base: l.amount}}})
			continue
		}
		reverse := l.code.Kind == reverseCharge
		tax := round(part{l.code.ID, l.side, "tax"}, l.amount, func(total decimal.Decimal) decimal.Decimal {
			if included && !reverse { // reverse charge is never part of the price
				return total.Mul(l.rate.Rate).Div(hundred.Add(l.rate.Rate))
			}
			return total.Mul(l.rate.Rate).Div(hundred)
		})
		base := l.amount
		if included && !reverse {
			base = l.amount.Sub(tax)
		}
		taken := tax
		if l.side == purchases {
			taken = round(part{l.code.ID, l.side, "taken"}, tax, func(total decimal.Decimal) decimal.Decimal {
				return total.Mul(l.rate.Recoverable).Div(hundred)
			})
		}
		lost := tax.Sub(taken)
		one := splitAmount{base.Add(lost), []taxPart{{direction, base, taken, lost}}}
		if reverse {
			one.taxes = append(one.taxes, taxPart{direction: outputTax, base: base.Neg(), amount: tax.Neg()})
		}
		out = append(out, one)
	}
	return out
}

// decimalsOf returns how many decimals a currency has, such as 2 for KES and 0 for UGX.
func decimalsOf(code string) int32 {
	unit, err := currency.ParseISO(code)
	if err != nil {
		return 2
	}
	places, _ := currency.Standard.Rounding(unit)
	return int32(places)
}
