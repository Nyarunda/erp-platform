package finance

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

func number(text string) decimal.Decimal { return decimal.RequireFromString(text) }

// written says what each line keeps, and its taxes.
func writtenSplits(splits []splitAmount) string {
	var lines []string
	for _, s := range splits {
		line := s.own.String()
		for _, t := range s.taxes {
			line += fmt.Sprintf(" %s %s on %s", t.direction, t.amount, t.base)
			if !t.notTaken.IsZero() {
				line += " lost " + t.notTaken.String()
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "; ")
}

func TestSplitTax(t *testing.T) {
	account := int32(1)
	code := func(kind string) *TaxCode {
		return &TaxCode{ID: 1, Kind: kind, OutputAccountID: &account, InputAccountID: &account, Active: true}
	}
	full, half, none := TaxRate{Rate: number("16"), Recoverable: hundred}, TaxRate{Rate: number("16"), Recoverable: number("50")}, TaxRate{Recoverable: hundred}
	for name, c := range map[string]struct {
		amounts    string
		code       *TaxCode
		rate       TaxRate
		side       string
		included   bool
		places     int32
		byDocument bool
		want       string
	}{
		"a sale":                    {"-1160", code(taxed), full, sales, true, 2, false, "-1000 output -160 on -1000"},
		"a sale without tax in it":  {"-1000", code(taxed), full, sales, false, 2, false, "-1000 output -160 on -1000"},
		"a credit note":             {"1160", code(taxed), full, sales, true, 2, false, "1000 output 160 on 1000"},
		"a purchase":                {"1160", code(taxed), full, purchases, true, 2, false, "1000 input 160 on 1000"},
		"half recovered":            {"1160", code(taxed), half, purchases, true, 2, false, "1080 input 80 on 1000 lost 80"},
		"nothing is lost on a sale": {"-1160", code(taxed), half, sales, true, 2, false, "-1000 output -160 on -1000"},
		"nil rate":                  {"500", code(taxed), none, purchases, true, 2, false, "500 input 0 on 500"},
		"exempt":                    {"-500", code(exempt), TaxRate{}, sales, true, 2, false, "-500 output 0 on -500"},
		"reverse charge":            {"1000", code(reverseCharge), full, purchases, true, 2, false, "1000 input 160 on 1000 output -160 on -1000"},
		"reverse charge, half back": {"1000", code(reverseCharge), half, purchases, true, 2, false, "1080 input 80 on 1000 lost 80 output -160 on -1000"},
		"half a cent":               {"0.5", code(taxed), TaxRate{Rate: number("25"), Recoverable: hundred}, purchases, false, 2, false, "0.5 input 0.13 on 0.5"},
		"no cents":                  {"1000", code(taxed), full, purchases, true, 0, false, "862 input 138 on 862"},
		"three lines, by line":      {"0.1 0.1 0.1", code(taxed), full, purchases, false, 2, false, "0.1 input 0.02 on 0.1; 0.1 input 0.02 on 0.1; 0.1 input 0.02 on 0.1"},
		"three lines, by document":  {"0.1 0.1 0.1", code(taxed), full, purchases, false, 2, true, "0.1 input 0.02 on 0.1; 0.1 input 0.01 on 0.1; 0.1 input 0.02 on 0.1"},
		"without a code":            {"5", nil, TaxRate{}, "", true, 2, false, "5"},
	} {
		var lines []taxedAmount
		for _, a := range strings.Fields(c.amounts) {
			lines = append(lines, taxedAmount{number(a), c.code, c.rate, c.side})
		}
		if got := writtenSplits(splitTax(lines, c.included, c.places, c.byDocument)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
	if decimalsOf("KES") != 2 || decimalsOf("JPY") != 0 {
		t.Error("wrong decimals of a currency")
	}
}

// TestSplitTaxAddsUp tries random documents. Whatever the rounding, nothing of the typed amounts is lost.
func TestSplitTaxAddsUp(t *testing.T) {
	account, random := int32(1), rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		code := &TaxCode{ID: 1, Kind: taxed, OutputAccountID: &account, InputAccountID: &account, Active: true}
		if random.IntN(3) == 0 {
			code.Kind = reverseCharge
		}
		rate := TaxRate{Rate: decimal.New(random.Int64N(300000), -4), Recoverable: decimal.New(random.Int64N(1000001), -4)}
		byDocument, included := random.IntN(2) == 0, random.IntN(2) == 0
		var lines []taxedAmount
		typed := decimal.Zero
		for range 1 + random.IntN(20) {
			amount := decimal.New(random.Int64N(1_000_000)-300_000, -2)
			lines, typed = append(lines, taxedAmount{amount, code, rate, purchases}), typed.Add(amount)
		}
		ledger, tax := decimal.Zero, decimal.Zero
		for i, s := range splitTax(lines, included, 2, byDocument) {
			ledger = ledger.Add(s.own)
			for _, p := range s.taxes {
				ledger = ledger.Add(p.amount)
			}
			in := s.taxes[0]
			tax = tax.Add(in.amount).Add(in.notTaken)
			if exact := in.base.Mul(rate.Rate).Div(hundred); exact.Sub(in.amount).Sub(in.notTaken).Abs().GreaterThan(number("0.0131")) {
				t.Fatalf("line %d of %v at %s: tax %s and %s on %s", i, lines[i].amount, rate.Rate, in.amount, in.notTaken, in.base)
			}
		}
		want := typed
		if !included && code.Kind == taxed {
			want = typed.Add(tax)
		}
		if !ledger.Equal(want) {
			t.Fatalf("the ledger has %s of %s", ledger, want)
		}
		if exact := typed.Mul(rate.Rate).Div(hundred); byDocument && !(included && code.Kind == taxed) && !tax.Equal(exact.Round(2)) {
			t.Fatalf("by document the tax is %s, not %s", tax, exact)
		}
	}
}

// TestOneWinner makes random rules, keeps those that do not tie, and tries random lines. The order of
// the rules never matters, and no fitting rule is more specific than the winner.
func TestOneWinner(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	up := func(id int32) *int32 { return &id }
	values := tree{} // dimension 1 is the tree 1 > 2 > 3 and 1 > 4, dimension 2 is 5 > 6
	for id, v := range map[int32]financedb.ListValuesRow{1: {DimensionID: 1}, 2: {DimensionID: 1, ParentID: up(1)}, 3: {DimensionID: 1, ParentID: up(2)},
		4: {DimensionID: 1, ParentID: up(1)}, 5: {DimensionID: 2}, 6: {DimensionID: 2, ParentID: up(5)}} {
		values[id] = v
	}
	maybe := func(most int32) *int32 {
		if random.IntN(2) == 0 {
			return nil
		}
		return up(1 + random.Int32N(most))
	}
	documents, found := []string{"sales_invoice", "sales_credit_note"}, 0
	for range 3000 {
		var rules []AccountRule
		for id := range int32(12) {
			r := AccountRule{ID: id + 1, Role: "income", GroupID: maybe(2), CategoryID: maybe(2), ValueID: maybe(6), Priority: int16(random.IntN(3))}
			if random.IntN(3) == 0 {
				r.Document = &documents[random.IntN(2)]
			}
			if !slices.ContainsFunc(rules, func(o AccountRule) bool { return o.ties(r, values) }) {
				rules = append(rules, r)
			}
		}
		c := accountCase{"income", documents[random.IntN(2)], 1 + random.Int32N(2), maybe(2), []int32{2 + random.Int32N(3), 6}}
		won, tied := chooseAccount(rules, values, c)
		if tied != nil {
			t.Fatalf("a tie that saving did not find: %+v and %+v", *won, *tied)
		}
		random.Shuffle(len(rules), func(i, j int) { rules[i], rules[j] = rules[j], rules[i] })
		again, _ := chooseAccount(rules, values, c)
		if (won == nil) != (again == nil) || (won != nil && won.ID != again.ID) {
			t.Fatalf("another order gives another rule")
		}
		if won != nil {
			found++
			if won.GroupID != nil && *won.GroupID != c.groupID {
				t.Fatalf("a rule for another group won")
			}
		}
	}
	if found < 1000 {
		t.Errorf("only %d of the tries had a rule", found)
	}
}

// newTaxLedger adds tax accounts and the code VAT, with 16% from January and 14% from February.
func newTaxLedger(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	l.admin(`
		INSERT INTO accounts (tenant_id, company_id, code, name, is_group, category_id, kind, account_type)
		  SELECT 1, 1, v.code, v.code, false, c.category_id, c.kind, 'tax' FROM (VALUES ('VATIN', 'A'), ('VATOUT', 'L')) v (code, category)
		  JOIN account_categories c ON c.code = v.category;
		INSERT INTO tax_codes (tenant_id, company_id, code, name, kind, input_account_id, output_account_id)
		  SELECT 1, 1, v.code, v.code, v.kind, i.account_id, o.account_id FROM (VALUES ('VAT', 'taxed'), ('REV', 'reverse')) v (code, kind),
		    accounts i, accounts o WHERE i.code = 'VATIN' AND o.code = 'VATOUT';
		INSERT INTO tax_codes (tenant_id, company_id, code, name, kind) VALUES (1, 1, 'EXEMPT', 'EXEMPT', 'exempt');
		INSERT INTO tax_rates SELECT 1, 1, tax_code_id, d::date, r, 100 FROM tax_codes, (VALUES ('2026-01-01', 16), ('2026-02-01', 14)) v (d, r) WHERE kind <> 'exempt'`)
	l.accounts = l.numbers("SELECT code, account_id FROM accounts")
	return l
}

// taxed is a line on rent with a tax that is right for a posting in January, unless more changes it.
func (l *ledger) taxed(base, amount string, more fields) fields {
	tax := fields{"code": l.numbers("SELECT code, tax_code_id FROM tax_codes")["VAT"], "direction": "input", "line": 2, "validFrom": "2026-01-01",
		"base": base, "amount": amount, "notRecoverable": "0"}
	for name, value := range more {
		tax[name] = value
	}
	return l.line("RENT "+base, fields{"taxes": []fields{tax}})
}

func TestTaxEntriesFitTheLedger(t *testing.T) {
	l := newTaxLedger(t)
	codes := l.numbers("SELECT code, tax_code_id FROM tax_codes")
	batch, err := l.send(l.request(l.taxed("100", "16", fields{}), l.line("VATIN 16"), l.line("BANK -116")))
	l.must(err)
	const read = "SELECT coalesce(string_agg(concat_ws(' ', line_no, tax_line_no, kind, direction, tax_date, rate, base, amount), '; ' ORDER BY entry_no), '') FROM tax_entries WHERE batch_id = $1"
	l.same("the tax", l.text(read, batch), "1 2 taxed input 2026-01-15 16.0000 100.0000 16.0000")

	for name, r := range map[string]request{
		"another amount than the line":  l.request(l.taxed("100", "15", fields{}), l.line("VATIN 16"), l.line("BANK -116")),
		"another account":               l.request(l.taxed("100", "16", fields{}), l.line("VATOUT 16"), l.line("BANK -116")),
		"another base than the line":    l.request(l.taxed("100", "16", fields{"base": "101"}), l.line("VATIN 16"), l.line("BANK -116")),
		"another rate":                  l.request(l.taxed("100", "14", fields{}), l.line("VATIN 14"), l.line("BANK -114")),
		"a rate that is not used yet":   l.request(l.taxed("100", "14", fields{"validFrom": "2026-02-01"}), l.line("VATIN 14"), l.line("BANK -114")),
		"no rate":                       l.request(l.taxed("100", "16", fields{"validFrom": nil}), l.line("VATIN 16"), l.line("BANK -116")),
		"no such code":                  l.request(l.taxed("100", "16", fields{"code": 999}), l.line("VATIN 16"), l.line("BANK -116")),
		"an amount without a line":      l.request(l.taxed("100", "16", fields{"line": nil}), l.line("VATIN 16"), l.line("BANK -116")),
		"tax on an exempt line":         l.request(l.taxed("100", "16", fields{"code": codes["EXEMPT"], "validFrom": nil}), l.line("VATIN 16"), l.line("BANK -116")),
		"tax lost that should be taken": l.request(l.taxed("100", "10", fields{"notRecoverable": "6", "base": "94"}), l.line("VATIN 10"), l.line("BANK -110")),
	} {
		if _, err := l.send(r); err == nil {
			t.Errorf("%s was accepted", name)
		} else {
			l.refused(err, "posting_tax")
		}
	}

	// A posting by a later tax date uses the rate of that day.
	later := l.request(l.taxed("100", "14", fields{"validFrom": "2026-02-01", "taxDate": "2026-02-03"}), l.line("VATIN 14"), l.line("BANK -114"))
	_, err = l.send(later)
	l.must(err)

	reversal := l.text("SELECT reverse_batch(1, NULL, 'back', $1, '2026-02-10', 'normal', NULL, 'Wrong')::text", batch)
	l.same("the reversed tax", l.text("SELECT concat_ws(' ', tax_date, rate, base, amount) FROM tax_entries WHERE batch_id = $1::text::bigint", reversal),
		"2026-02-10 16.0000 -100.0000 -16.0000")

	for sql, reason := range map[string]string{
		"UPDATE tax_rates SET rate = 15 WHERE valid_from = '2026-01-01' AND tax_code_id = (SELECT tax_code_id FROM tax_codes WHERE code = 'VAT')": "tax_entries_rate",
		"DELETE FROM tax_rates WHERE tax_code_id = (SELECT tax_code_id FROM tax_codes WHERE code = 'VAT')":                                        "tax_entries_rate",
		"UPDATE tax_codes SET kind = 'reverse' WHERE code = 'VAT'":                                                                                "tax_entries_code",
		"INSERT INTO tax_entries SELECT * FROM tax_entries":                                                                                       "permission denied",
		"DELETE FROM tax_entries": "permission denied",
	} {
		if err := l.exec(sql); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: got %v", sql, err)
		}
	}
	l.agrees()
}

func TestRulesByDocument(t *testing.T) {
	l := newTaxLedger(t)
	l.admin(`INSERT INTO dimension_rules (tenant_id, company_id, account_id, dimension_id, rule, document)
		SELECT 1, 1, a.account_id, d.dimension_id, v.rule, v.document FROM (VALUES ('RENT', 'required', 'journal'), ('RENT', 'blocked', 'purchase_invoice'), ('VATIN', 'blocked', NULL)) v (account, rule, document)
		JOIN accounts a ON a.code = v.account JOIN dimensions d ON d.code = 'PRODUCT'`)
	send := func(source string, lines ...fields) (int64, error) {
		r := l.request(lines...)
		r.src = source
		return l.send(r)
	}
	_, err := send("journal", l.lines("RENT 10", "BANK -10")...)
	l.refused(err, "posting_value_required")
	_, err = send("purchase_invoice", l.lines("RENT 10", "BANK -10")...)
	l.must(err)
	_, err = send("purchase_invoice", l.lines("RENT 10 LOANS", "BANK -10")...)
	l.refused(err, "posting_value_blocked")
	_, err = send("other", l.lines("RENT 10", "BANK -10")...)
	l.must(err)
	// A tax line drops what its account does not take. A line that someone typed is refused.
	batch, err := send("journal", l.taxed("100", "16", fields{}), l.line("VATIN 16 LOANS NBO"), l.line("BANK -116"))
	l.refused(err, "posting_value_required")
	first := l.taxed("100", "16", fields{})
	first["values"] = []int32{l.values["LOANS"], l.values["NBO"]}
	batch, err = send("journal", first, l.line("VATIN 16 LOANS NBO"), l.line("BANK -116"))
	l.must(err)
	l.same("the values of the tax line", l.text(`SELECT string_agg(v.code, ' ') FROM gl_entries e JOIN dimension_set_entries s USING (tenant_id, dimension_set_id)
		JOIN dimension_values v ON v.tenant_id = s.tenant_id AND v.value_id = s.value_id WHERE e.batch_id = $1 AND e.line_no = 2`, batch), "NBO")
	_, err = send("journal", l.lines("VATIN 16 LOANS", "BANK -16")...)
	l.refused(err, "posting_value_blocked")
}
