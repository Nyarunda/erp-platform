package finance

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/nyarunda/erp-platform/internal/testdb"
)

// ledger is company 1 with accounts, two dimensions and January to March 2026 open.
type ledger struct {
	books
	accounts, values map[string]int32
	keys             int
}

func newLedger(t *testing.T) *ledger {
	t.Helper()
	l := &ledger{books: newBooks(t)}
	l.admin(`
		INSERT INTO account_categories (tenant_id, code, name, kind) VALUES (1, 'A', 'Assets', 'asset'), (1, 'L', 'Debts', 'liability'), (1, 'E', 'Costs', 'expense');
		INSERT INTO accounts (tenant_id, company_id, code, name, is_group, category_id, kind, account_type, currency, is_active)
		  SELECT 1, v.company, v.code, v.name, v.is_group, c.category_id, c.kind, v.type, v.currency, v.is_active
		  FROM (VALUES (1, 'BANK', 'Bank', false, 'A', 'bank', NULL, true), (1, 'USD', 'Dollar bank', false, 'A', 'bank', 'USD', true),
		    (1, 'DEBTORS', 'Customers', false, 'A', 'receivable', NULL, true), (1, 'OLD', 'Old bank', false, 'A', 'bank', NULL, false),
		    (1, 'CLEARING', 'Branch clearing', false, 'L', 'general', NULL, true),
		    (1, 'COSTS', 'All costs', true, 'E', 'general', NULL, true), (1, 'RENT', 'Rent', false, 'E', 'general', NULL, true),
		    (1, 'PAY', 'Salaries', false, 'E', 'general', NULL, true),
		    (2, 'THEIRS', 'Other company', false, 'A', 'bank', NULL, true)) v (company, code, name, is_group, category, type, currency, is_active)
		  JOIN account_categories c ON c.code = v.category;
		UPDATE accounts SET parent_id = (SELECT account_id FROM accounts WHERE code = 'COSTS') WHERE code IN ('RENT', 'PAY');
		INSERT INTO dimensions (tenant_id, code, name) VALUES (1, 'BRANCH', 'Branch'), (1, 'PRODUCT', 'Product'), (1, 'FUND', 'Fund');
		INSERT INTO dimension_companies SELECT 1, dimension_id, 1 FROM dimensions WHERE code <> 'FUND';
		INSERT INTO dimension_values (tenant_id, dimension_id, code, name, is_group, is_active)
		  SELECT 1, d.dimension_id, v.code, v.code, v.is_group, v.is_active
		  FROM (VALUES ('BRANCH', 'COAST', true, true), ('BRANCH', 'MSA', false, true), ('BRANCH', 'NBO', false, true), ('BRANCH', 'SHUT', false, false),
		    ('PRODUCT', 'LOANS', false, true), ('FUND', 'GRANT', false, true)) v (dimension, code, is_group, is_active)
		  JOIN dimensions d ON d.code = v.dimension;
		UPDATE dimension_values SET parent_id = (SELECT value_id FROM dimension_values WHERE code = 'COAST') WHERE code = 'MSA'`)
	l.must(l.addYear(1, "2026-01-01", 12))
	l.must(l.set("2026-03", "open", ""))
	l.accounts, l.values = l.numbers("SELECT code, account_id FROM accounts"), l.numbers("SELECT code, value_id FROM dimension_values")
	return l
}

func (l *ledger) numbers(sql string) map[string]int32 {
	l.t.Helper()
	out := map[string]int32{}
	l.must(l.db.InTenant(ctx, 1, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, sql)
		var name string
		var number int32
		_, err := pgx.ForEachRow(rows, []any{&name, &number}, func() error { out[name] = number; return nil })
		return err
	}))
	return out
}

// text runs a query that returns one text.
func (l *ledger) text(sql string, values ...any) (out string) {
	l.t.Helper()
	l.must(l.db.InTenant(ctx, 1, func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql, values...).Scan(&out) }))
	return out
}

func (l *ledger) same(what, got, want string) {
	l.t.Helper()
	if got != want {
		l.t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

type fields = map[string]any

// line is written as "BANK 100 MSA LOANS": an account, an amount and dimension values.
func (l *ledger) line(text string, more ...fields) fields {
	parts := strings.Fields(text)
	values := []int32{}
	for _, code := range parts[2:] {
		value, ok := l.values[code]
		if !ok {
			value = 9999
		}
		values = append(values, value)
	}
	out := fields{"account": l.accounts[parts[0]], "amount": parts[1], "values": values}
	for _, m := range more {
		for name, value := range m {
			out[name] = value
		}
	}
	return out
}

func (l *ledger) lines(texts ...string) (out []fields) {
	for _, text := range texts {
		out = append(out, l.line(text))
	}
	return out
}

// request is a posting that is right unless a test changes it.
type request struct {
	company               int
	key, date, class, src string
	number                *string
	lines                 []fields
}

func (l *ledger) request(lines ...fields) request {
	l.keys++
	return request{1, fmt.Sprint("key-", l.keys), "2026-01-15", "normal", "journal", nil, lines}
}

func (l *ledger) send(r request) (batch int64, err error) {
	lines, err := json.Marshal(r.lines)
	if err != nil {
		return 0, err
	}
	err = l.db.InTenant(ctx, 1, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT post_batch($1, NULL, $2, $3::text::date, $4, $5, $6, 'REF', 'Why', $7)",
			r.company, r.key, r.date, r.class, r.src, r.number, lines).Scan(&batch)
	})
	return batch, err
}

func (l *ledger) post(texts ...string) int64 {
	l.t.Helper()
	batch, err := l.send(l.request(l.lines(texts...)...))
	l.must(err)
	return batch
}

func (l *ledger) reverse(batch int64, date, class string) (reversal int64, err error) {
	l.keys++
	return reversal, l.db.InTenant(ctx, 1, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT reverse_batch(1, NULL, $1, $2, $3::text::date, $4, NULL, 'Wrong')", fmt.Sprint("key-", l.keys), batch, date, class).Scan(&reversal)
	})
}

const entriesOf = `SELECT coalesce(string_agg(concat_ws(' ', a.code, trim_scale(e.amount),
	(SELECT string_agg(v.code, ' ' ORDER BY v.code) FROM dimension_set_entries s JOIN dimension_values v USING (tenant_id, value_id) WHERE s.dimension_set_id = e.dimension_set_id),
	CASE WHEN e.is_automatic THEN '(automatic)' END), '; ' ORDER BY e.line_no), '')
	FROM gl_entries e JOIN accounts a USING (tenant_id, company_id, account_id) WHERE e.batch_id = $1`

// balances gives the net balance of each account that is not nil, over all periods and rows.
func (l *ledger) balances() string {
	l.t.Helper()
	return l.text(`SELECT coalesce(string_agg(code || ' ' || trim_scale(net), '; ' ORDER BY code), '') FROM (
		SELECT a.code, sum(b.debit - b.credit) AS net FROM gl_balances b JOIN accounts a USING (tenant_id, company_id, account_id) GROUP BY a.code) x WHERE net <> 0`)
}

// agrees checks that the balances and the ledger are the same.
func (l *ledger) agrees() {
	l.t.Helper()
	conn, err := pgx.Connect(ctx, l.urls.Admin)
	l.must(err)
	defer conn.Close(ctx)
	var found string
	l.must(conn.QueryRow(ctx, "SELECT coalesce(string_agg(what || ' ' || difference, '; '), '') FROM ledger_differences()").Scan(&found))
	l.same("differences between balances and ledger", found, "")
}

func (l *ledger) count(table string) string {
	l.t.Helper()
	return l.text("SELECT count(*)::text FROM " + table)
}

func TestPost(t *testing.T) {
	l := newLedger(t)
	first := l.post("RENT 180 NBO", "RENT 95 MSA LOANS", "BANK -275 NBO")
	l.same("entries", l.text(entriesOf, first), "RENT 180 NBO; RENT 95 LOANS MSA; BANK -275 NBO")
	l.same("batch", l.text(`SELECT concat_ws(' ', source_type, source_id, posting_date, batch_class, reference, description, currency,
		(SELECT period_no FROM periods p WHERE p.period_id = b.period_id)) FROM gl_batches b WHERE batch_id = $1`, first), "journal 1 2026-01-15 normal REF Why KES 1")
	l.post("RENT 5", "BANK -5")
	l.same("the next number", l.text("SELECT max(source_id) FROM gl_batches"), "2")
	module := l.request(l.lines("DEBTORS 10", "BANK -10")...) // a module may use its control account
	number := "INV-7"
	module.src, module.number = "invoice", &number
	_, err := l.send(module)
	l.must(err)
	l.same("the number of a module", l.text("SELECT source_id FROM gl_batches WHERE source_type = 'invoice'"), "INV-7")
	l.same("balances", l.balances(), "BANK -290; DEBTORS 10; RENT 280")
	l.agrees()
}

func TestAmountsAreExact(t *testing.T) {
	l := newLedger(t)
	// float64 holds about 16 digits, and cannot hold 0.1 or 0.2 exactly.
	batch := l.post("BANK 9999999999999999.9999", "RENT 0.1", "RENT 0.2000000", "PAY -0.3", "PAY -9999999999999999.9999")
	l.post("BANK 9999999999999999.9999", "PAY -9999999999999999.9999") // the total needs more digits than one amount
	want := []string{"9999999999999999.9999", "0.1", "0.2", "-0.3", "-9999999999999999.9999"}
	var got []decimal.Decimal
	l.must(l.db.InTenant(ctx, 1, func(tx pgx.Tx) (err error) {
		rows, _ := tx.Query(ctx, "SELECT amount FROM gl_entries WHERE batch_id = $1 ORDER BY line_no", batch)
		got, err = pgx.CollectRows(rows, pgx.RowTo[decimal.Decimal])
		return err
	}))
	for i, amount := range got {
		if text, _ := json.Marshal(amount); string(text) != `"`+want[i]+`"` {
			t.Errorf("line %d is %s, want %s", i+1, text, want[i])
		}
	}
	l.same("balances", l.balances(), "BANK 19999999999999999.9998; PAY -20000000000000000.2998; RENT 0.3")
	l.agrees()
}

func TestCurrencyAmounts(t *testing.T) {
	l := newLedger(t)
	usd := func(amount string) fields { return fields{"currency": "USD", "currencyAmount": amount} }
	batch, err := l.send(l.request(
		l.line("USD 1300", usd("10")), l.line("BANK -1300", usd("-10")), // paid in dollars, from each kind of account
		l.line("USD 140", fields{"currency": "EUR", "currencyAmount": "1", "accountAmount": "1.08"}), l.line("RENT -140"),
		l.line("USD 5", usd("0")), l.line("RENT -5"))) // only the value has changed
	l.must(err)
	l.same("amounts", l.text(`SELECT string_agg(concat_ws(' ', trim_scale(amount), txn_currency, trim_scale(txn_amount), trim_scale(account_amount)), '; ' ORDER BY line_no)
		FROM gl_entries WHERE batch_id = $1`, batch), "1300 USD 10 10; -1300 USD -10 -1300; 140 EUR 1 1.08; -140 KES -140 -140; 5 USD 0 0; -5 KES -5 -5")
	cases := map[string]struct {
		rule string
		line fields
	}{
		"no dollars":          {"posting_currency_missing", l.line("USD 100")},
		"other currency":      {"posting_currency_missing", l.line("USD 100", fields{"currency": "EUR", "currencyAmount": "1"})},
		"currency, no amount": {"posting_currency_missing", l.line("RENT 100", fields{"currency": "USD"})},
		"opposite signs":      {"posting_currency_differs", l.line("USD 100", usd("-1"))},
		"own currency":        {"posting_currency_differs", l.line("RENT 100", fields{"currencyAmount": "99"})},
		"own account":         {"posting_currency_differs", l.line("RENT 100", fields{"accountAmount": "99"})},
		"two dollar amounts":  {"posting_currency_differs", l.line("USD 100", usd("1"), fields{"accountAmount": "2"})},
		"unknown currency":    {"posting_currency_differs", l.line("RENT 100", fields{"currency": "dollars", "currencyAmount": "1"})},
		"too many decimals":   {"posting_amount_decimals", l.line("USD 100", usd("0.00001"))},
	}
	for text, r := range cases {
		if _, err := l.send(l.request(l.line("BANK -100"), r.line)); err == nil || !strings.Contains(err.Error(), r.rule) {
			t.Errorf("%s: got %v, want %s", text, err, r.rule)
		}
	}
}

func TestInvalidPostingsAreRefused(t *testing.T) {
	l := newLedger(t)
	l.admin("INSERT INTO journal_limits VALUES (1, 1, 1000)")
	l.must(l.set("2026-01", "closed", ""))
	l.must(l.set("2026-02", "adjusting", ""))
	good := l.lines("RENT 10", "BANK -10")
	for _, c := range []struct {
		name, rule, detail string
		change             func(*request)
	}{
		{"no lines", "posting_two_lines", "", func(r *request) { r.lines = []fields{} }},
		{"null lines", "posting_two_lines", "", func(r *request) { r.lines = nil }},
		{"one line", "posting_two_lines", "", func(r *request) { r.lines = l.lines("RENT 10") }},
		{"not balanced", "posting_balance", "", func(r *request) { r.lines = l.lines("RENT 10", "BANK -9.9999") }},
		{"other company", "posting_company", "", func(r *request) { r.company = 99 }},
		{"closing class", "posting_class", "", func(r *request) { r.class = "closing" }},
		{"unknown class", "posting_class", "", func(r *request) { r.class = "x" }},
		{"no year", "posting_no_period", "", func(r *request) { r.date = "2027-01-01" }},
		{"day before", "posting_no_period", "", func(r *request) { r.date = "2025-12-31" }},
		{"closed", "posting_period_closed", "", func(r *request) { r.date = "2026-01-31" }},
		{"closed, adjustment", "posting_period_closed", "", func(r *request) { r.date, r.class = "2026-01-31", "adjustment" }},
		{"adjusting", "posting_period_adjusting", "", func(r *request) { r.date = "2026-02-01" }},
		{"not open yet", "posting_period_future", "", func(r *request) { r.date = "2026-04-01" }},
		{"no account", "posting_account_unknown", `"line": "2"`, func(r *request) { r.lines = l.lines("RENT 10", "NONE -10") }},
		{"account of another company", "posting_account_unknown", `"line": "1"`, func(r *request) { r.lines = l.lines("THEIRS 10", "BANK -10") }},
		{"group", "posting_account_group", `"account": "COSTS All costs"`, func(r *request) { r.lines = l.lines("COSTS 10", "BANK -10") }},
		{"switched off", "posting_account_off", "OLD Old bank", func(r *request) { r.lines = l.lines("RENT 10", "OLD -10") }},
		{"control account", "posting_account_control", "DEBTORS Customers", func(r *request) { r.lines = l.lines("DEBTORS 10", "BANK -10") }},
		{"zero", "posting_amount_zero", `"line": "3"`, func(r *request) { r.lines = l.lines("RENT 10", "BANK -10", "BANK 0.0") }},
		{"no amount", "posting_amount_zero", `"line": "1"`, func(r *request) { r.lines[0] = fields{"account": l.accounts["BANK"]} }},
		{"decimals", "posting_amount_decimals", `"line": "1"`, func(r *request) { r.lines = l.lines("RENT 0.00005", "BANK -0.00005") }},
		{"decimals that round to a balance", "posting_amount_decimals", `"line": "1"`, func(r *request) { r.lines = l.lines("RENT 1.00005", "RENT 1.00005", "BANK -2.0001") }},
		{"too large", "posting_amount_large", `"line": "1"`, func(r *request) { r.lines = l.lines("RENT 10000000000000000", "BANK -10000000000000000") }},
		{"not a number", "posting_amount_large", `"line": "1"`, func(r *request) { r.lines = l.lines("RENT NaN", "BANK NaN") }},
		{"infinite", "posting_amount_large", `"line": "1"`, func(r *request) { r.lines = l.lines("RENT Infinity", "BANK -Infinity") }},
		{"above the limit", "posting_journal_limit", "", func(r *request) { r.lines = l.lines("RENT 600", "RENT 400.0001", "BANK -1000.0001") }},
		{"unknown value", "posting_value_unknown", `"line": "1"`, func(r *request) { r.lines = l.lines("RENT 10 NONE", "BANK -10") }},
		{"value group", "posting_value_group", `"subject": "COAST"`, func(r *request) { r.lines = l.lines("RENT 10 COAST", "BANK -10") }},
		{"value switched off", "posting_value_off", `"dimension": "Branch"`, func(r *request) { r.lines = l.lines("RENT 10 SHUT", "BANK -10") }},
		{"dimension of another company", "posting_value_company", `"dimension": "Fund"`, func(r *request) { r.lines = l.lines("RENT 10 GRANT", "BANK -10") }},
		{"two branches", "posting_value_twice", `"dimension": "Branch"`, func(r *request) { r.lines = l.lines("RENT 10 MSA NBO", "BANK -10") }},
	} {
		r := l.request(slices.Clone(good)...)
		r.date = "2026-03-15"
		c.change(&r)
		_, err := l.send(r)
		var broken *pgconn.PgError
		if err != nil {
			broken, _ = err.(*pgconn.PgError)
		}
		if broken == nil || broken.ConstraintName != c.rule || !strings.Contains(broken.Detail, c.detail) {
			t.Errorf("%s: got %v, want the rule %s with %s", c.name, err, c.rule, c.detail)
			continue
		}
		if postingRules[c.rule] == "" && c.rule != "posting_company" && c.rule != "posting_class" {
			t.Errorf("%s has no words for the user", c.rule)
		}
	}
	for _, table := range []string{"gl_batches", "gl_entries", "gl_balances", "document_numbers"} {
		conn, err := pgx.Connect(ctx, l.urls.Admin)
		l.must(err)
		var n int
		l.must(conn.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n))
		conn.Close(ctx)
		if n != 0 {
			t.Errorf("%d rows were written to %s", n, table)
		}
	}
	// What is just inside the rules.
	r := l.request(l.lines("RENT 1000", "BANK -1000")...)
	r.date = "2026-03-31"
	_, err := l.send(r)
	l.must(err)
	r = l.request(good...)
	r.date, r.class = "2026-02-28", "adjustment"
	_, err = l.send(r)
	l.must(err)
	r = l.request(l.lines("DEBTORS 5000", "BANK -5000")...) // the limit is for journals
	r.date, r.src = "2026-03-01", "invoice"
	_, err = l.send(r)
	l.must(err)
	l.same("the first number, after all refusals", l.text("SELECT min(source_id) FROM gl_batches"), "1")
}

func TestRepeatedRequestPostsOnce(t *testing.T) {
	l := newLedger(t)
	r := l.request(l.lines("RENT 10 MSA", "BANK -10")...)
	ids := make([]int64, 12)
	var group errgroup.Group
	for i := range ids {
		group.Go(func() (err error) { ids[i], err = l.send(r); return err })
	}
	l.must(group.Wait())
	if slices.Min(ids) != slices.Max(ids) {
		t.Errorf("one request made several batches: %v", ids)
	}
	l.must(l.set("2026-01", "closed", ""))
	if again, err := l.send(r); err != nil || again != ids[0] {
		t.Errorf("after closing: got %d, %v, want %d", again, err, ids[0])
	}
	l.same("batches", l.count("gl_batches"), "1")
	l.same("balances", l.balances(), "BANK -10; RENT 10")

	other := r
	other.lines = l.lines("RENT 11 MSA", "BANK -11")
	_, err := l.send(other)
	l.refused(err, "posting_key_used")
	other = l.request(l.lines("RENT 1", "BANK -1")...)
	other.date = "2026-02-01"
	_, err = l.send(other)
	l.must(err)
	l.same("numbers without a gap", l.text("SELECT string_agg(source_id, ' ' ORDER BY batch_id) FROM gl_batches"), "1 2")
}

func TestReverse(t *testing.T) {
	l := newLedger(t)
	l.admin("INSERT INTO balancing_dimensions (tenant_id, company_id, dimension_id, clearing_account_id) SELECT 1, 1, dimension_id, (SELECT account_id FROM accounts WHERE code = 'CLEARING') FROM dimensions WHERE code = 'BRANCH'")
	l.post("RENT 7 NBO", "BANK -7 NBO")
	before := l.balances()
	batch := l.post("RENT 95 MSA LOANS", "BANK -95 NBO")
	original := l.text(entriesOf, batch)
	l.same("entries", original, "RENT 95 LOANS MSA; BANK -95 NBO; CLEARING -95 MSA (automatic); CLEARING 95 NBO (automatic)")

	// Everything the journal used is switched off, and a rule now forbids it.
	l.must(l.exec("UPDATE accounts SET is_active = false WHERE code IN ('RENT', 'CLEARING')"))
	l.must(l.exec("UPDATE dimension_values SET is_active = false WHERE code = 'MSA'"))
	l.must(l.exec("INSERT INTO dimension_rules (tenant_id, company_id, dimension_id, rule) SELECT 1, 1, dimension_id, 'blocked' FROM dimensions WHERE code = 'PRODUCT'"))
	_, err := l.reverse(batch, "2026-01-14", "normal")
	l.refused(err, "posting_reversal_early")
	_, err = l.reverse(batch, "2026-04-14", "normal")
	l.refused(err, "posting_period_future")
	_, err = l.reverse(batch, "2026-02-14", "closing")
	l.refused(err, "posting_class")
	_, err = l.reverse(999, "2026-02-14", "normal")
	l.refused(err, "posting_batch_unknown")

	reversal, err := l.reverse(batch, "2026-02-01", "normal")
	l.must(err)
	l.same("the original", l.text(entriesOf, batch), original)
	l.same("the reversal", l.text(entriesOf, reversal), "RENT -95 LOANS MSA; BANK 95 NBO; CLEARING 95 MSA (automatic); CLEARING -95 NBO (automatic)")
	l.same("the link", l.text("SELECT reverses_batch_id || ' ' || source_type || ' ' || source_id || ' ' || description FROM gl_batches WHERE batch_id = $1", reversal), fmt.Sprint(batch, " journal 3 Wrong"))
	l.same("balances", l.balances(), before)
	_, err = l.reverse(batch, "2026-02-01", "normal")
	l.refused(err, "posting_reversed_already")
	_, err = l.reverse(reversal, "2026-02-01", "normal")
	l.refused(err, "posting_reversal_itself")
	l.agrees()
}

func TestReverseOnce(t *testing.T) {
	l := newLedger(t)
	batch := l.post("RENT 10", "BANK -10")
	results := make([]error, 8)
	var group errgroup.Group
	for i := range results {
		group.Go(func() error {
			results[i] = l.exec("SELECT reverse_batch(1, NULL, $1, $2, '2026-01-20', 'normal', NULL, 'Wrong')", fmt.Sprint("at-once-", i), batch)
			return nil
		})
	}
	_ = group.Wait()
	succeeded := 0
	for _, err := range results {
		if err == nil {
			succeeded++
		} else {
			l.refused(err, "posting_reversed_already")
		}
	}
	if succeeded != 1 {
		t.Errorf("reversed %d times", succeeded)
	}
	l.same("balances", l.balances(), "")
}

// Two postings that make the same two sets in opposite order must not each wait for the other.
func TestNewSetsInOppositeOrder(t *testing.T) {
	l := newLedger(t)
	a, b := []int32{l.values["MSA"], l.values["LOANS"]}, []int32{l.values["NBO"], l.values["LOANS"]}
	set := func(tx pgx.Tx, values []int32) error {
		_, err := tx.Exec(ctx, "SELECT get_dimension_set($1)", values)
		return err
	}
	var other errgroup.Group
	err := l.db.InTenant(ctx, 1, func(first pgx.Tx) error {
		if err := set(first, a); err != nil {
			return err
		}
		process := make(chan int32, 1)
		other.Go(func() error {
			return l.db.InTenant(ctx, 1, func(second pgx.Tx) error {
				var pid int32
				err := second.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid)
				process <- pid
				if err != nil {
					return err
				}
				if err := set(second, b); err != nil {
					return err
				}
				return set(second, a)
			})
		})
		pid := <-process
		waits := false
		for start := time.Now(); !waits; time.Sleep(5 * time.Millisecond) {
			if time.Since(start) > 10*time.Second {
				return fmt.Errorf("the second posting does not wait for the first")
			}
			if err := first.QueryRow(ctx, "SELECT cardinality(pg_blocking_pids($1)) > 0", pid).Scan(&waits); err != nil {
				return err
			}
		}
		return set(first, b)
	})
	l.must(err)
	l.must(other.Wait())
	l.same("sets", l.text("SELECT count(*)::text FROM dimension_sets"), "2")
}

func (l *ledger) rule(account, dimension, rule, value string) {
	l.t.Helper()
	l.must(l.exec(`INSERT INTO dimension_rules (tenant_id, company_id, account_id, dimension_id, rule, value_id)
		VALUES (1, 1, (SELECT account_id FROM accounts WHERE code = $1), (SELECT dimension_id FROM dimensions WHERE code = $2), $3, (SELECT value_id FROM dimension_values WHERE code = $4))`,
		account, dimension, rule, value))
}

func TestDimensionRules(t *testing.T) {
	l := newLedger(t)
	l.rule("", "BRANCH", "required", "") // every account
	l.rule("BANK", "BRANCH", "optional", "")
	l.rule("BANK", "PRODUCT", "blocked", "")
	l.rule("COSTS", "PRODUCT", "default", "LOANS") // the group above RENT and PAY
	l.rule("PAY", "BRANCH", "within", "COAST")
	l.rule("PAY", "PRODUCT", "optional", "")
	for _, c := range []struct {
		line, rule, detail, posted string
	}{
		{"RENT 10", "posting_value_required", `"dimension": "Branch"`, ""},
		{"RENT 10 NBO", "", "", "RENT 10 LOANS NBO"},
		{"RENT 10 NBO LOANS", "", "", "RENT 10 LOANS NBO"},
		{"PAY 10 MSA", "", "", "PAY 10 MSA"},
		{"PAY 10 NBO", "posting_value_within", `"subject": "COAST"`, ""},
		{"PAY 10", "posting_value_required", "", ""},
		{"BANK 10 LOANS", "posting_value_blocked", `"account": "BANK Bank"`, ""},
		{"BANK 10 MSA", "", "", "BANK 10 MSA"},
		{"CLEARING 10", "posting_value_required", "", ""},
	} {
		batch, err := l.send(l.request(l.lines("BANK -10", c.line)...))
		if c.rule != "" {
			l.refused(err, c.rule)
			if broken, ok := err.(*pgconn.PgError); !ok || !strings.Contains(broken.Detail, c.detail) || !strings.Contains(broken.Detail, `"line": "2"`) {
				t.Errorf("%s: got %+v", c.line, broken)
			}
			continue
		}
		l.must(err)
		l.same(c.line, l.text(entriesOf, batch), "BANK -10; "+c.posted)
	}
	l.must(l.exec("UPDATE dimension_values SET is_active = false WHERE code = 'LOANS'"))
	_, err := l.send(l.request(l.lines("BANK -10", "RENT 10 NBO")...))
	l.refused(err, "posting_value_off") // a default is checked too
}

func (l *ledger) stop(first, firstValue, second, secondValue string) {
	l.t.Helper()
	l.must(l.exec(`INSERT INTO dimension_combinations (tenant_id, first_dimension_id, first_value_id, second_dimension_id, second_value_id)
		SELECT 1, (SELECT dimension_id FROM dimensions WHERE code = $1), (SELECT value_id FROM dimension_values WHERE code = $2),
		  (SELECT dimension_id FROM dimensions WHERE code = $3), (SELECT value_id FROM dimension_values WHERE code = $4)`,
		first, firstValue, second, secondValue))
}

func TestCombinations(t *testing.T) {
	l := newLedger(t)
	l.must(l.exec("INSERT INTO dimension_companies SELECT 1, dimension_id, 1 FROM dimensions WHERE code = 'FUND'"))
	l.rule("PAY", "PRODUCT", "default", "LOANS")
	old := l.post("BANK -10", "RENT 10 MSA LOANS")
	l.stop("BRANCH", "COAST", "PRODUCT", "LOANS") // everything on the coast
	l.stop("PRODUCT", "", "FUND", "")             // never both
	for _, c := range []struct{ line, names string }{
		{"RENT 10 MSA LOANS", "MSA (Branch) and LOANS (Product)"}, // this set was used before
		{"PAY 10 MSA", "MSA (Branch) and LOANS (Product)"},        // by a default
		{"RENT 10 NBO LOANS GRANT", "GRANT (Fund) and LOANS (Product)"},
		{"RENT 10 NBO LOANS", ""},
		{"RENT 10 MSA GRANT", ""},
		{"RENT 10 MSA", ""},
	} {
		_, err := l.send(l.request(l.lines("BANK -10", c.line)...))
		if c.names == "" {
			l.must(err)
			continue
		}
		l.refused(err, "posting_combination")
		if broken, ok := err.(*pgconn.PgError); !ok || !strings.Contains(broken.Detail, `"`+c.names+`"`) {
			t.Errorf("%s: got %+v", c.line, broken)
		}
	}
	_, err := l.reverse(old, "2026-01-20", "normal")
	l.must(err)
	l.agrees()

	// Another organisation sees nothing of it.
	l.must(l.db.InTenant(ctx, 2, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM dimension_combinations").Scan(&n); err != nil || n != 0 {
			t.Errorf("got %d combinations, %v", n, err)
		}
		return nil
	}))
}

func TestBalancingDimension(t *testing.T) {
	l := newLedger(t)
	l.must(l.exec("INSERT INTO balancing_dimensions (tenant_id, company_id, dimension_id, clearing_account_id) SELECT 1, 1, dimension_id, $1 FROM dimensions WHERE code = 'BRANCH'", l.accounts["CLEARING"]))
	l.rule("CLEARING", "PRODUCT", "required", "") // a rule does not get in the way of the automatic lines
	same := l.post("RENT 10 MSA", "BANK -10 MSA")
	l.same("inside one branch", l.text(entriesOf, same), "RENT 10 MSA; BANK -10 MSA")
	across := l.post("RENT 180 NBO LOANS", "RENT 95 MSA", "BANK -275 NBO")
	l.same("across branches", l.text(entriesOf, across), "RENT 180 LOANS NBO; RENT 95 MSA; BANK -275 NBO; CLEARING -95 MSA (automatic); CLEARING 95 NBO (automatic)")
	l.same("each branch", l.text(`SELECT string_agg(code || ' ' || trim_scale(net), '; ' ORDER BY code) FROM (
		SELECT v.code, sum(b.debit - b.credit) AS net FROM gl_balances b JOIN dimension_set_entries s USING (tenant_id, dimension_set_id)
		JOIN dimension_values v USING (tenant_id, value_id) WHERE v.code IN ('MSA', 'NBO') GROUP BY v.code) x`), "MSA 0; NBO 0")
	_, err := l.send(l.request(l.lines("RENT 10 MSA", "BANK -10")...))
	l.refused(err, "posting_value_required")
	// Clearing lines must not hide a journal that does not balance.
	_, err = l.send(l.request(l.lines("RENT 10 MSA", "BANK -9 NBO")...))
	l.refused(err, "posting_balance")
	l.must(l.exec("UPDATE accounts SET is_active = false WHERE code = 'CLEARING'"))
	l.post("RENT 10 MSA", "BANK -10 MSA")
	_, err = l.send(l.request(l.lines("RENT 10 MSA", "BANK -10 NBO")...))
	l.refused(err, "posting_clearing_account")
	l.agrees()
}

func TestLedgerCannotBeChanged(t *testing.T) {
	l := newLedger(t)
	batch := l.post("RENT 10", "BANK -10")
	before := l.text(entriesOf, batch) + l.balances()
	for _, table := range []string{"gl_batches", "gl_entries", "gl_balances", "document_numbers"} {
		for _, sql := range []string{"INSERT INTO %s DEFAULT VALUES", "UPDATE %s SET tenant_id = 1", "DELETE FROM %s", "TRUNCATE %s"} {
			if err := l.exec(fmt.Sprintf(sql, table)); err == nil || !strings.Contains(err.Error(), "permission denied") {
				t.Errorf("the application: "+sql+": got %v", table, err)
			}
		}
	}
	for _, call := range []string{
		"write_batch(1, NULL, 'x', '', '2026-01-15', 'closing', 'x', 'x', '', '', NULL, NULL)", "find_posted(1, 'x', '')", "ledger_differences()",
	} {
		if err := l.exec("SELECT " + call); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("the application: %s: got %v", call, err)
		}
	}
	owner, err := pgx.Connect(ctx, l.urls.Owner)
	l.must(err)
	defer owner.Close(ctx)
	_, err = owner.Exec(ctx, "SET app.tenant_id = '1'")
	l.must(err)
	for _, table := range []string{"gl_batches", "gl_entries"} {
		for _, sql := range []string{"UPDATE %s SET posting_date = '2026-01-01'", "DELETE FROM %s", "TRUNCATE %s CASCADE"} {
			if _, err := owner.Exec(ctx, fmt.Sprintf(sql, table)); err == nil || !strings.Contains(err.Error(), "cannot be changed") {
				t.Errorf("the owner: "+sql+": got %v", table, err)
			}
		}
	}
	l.same("the ledger", l.text(entriesOf, batch)+l.balances(), before)
}

// TestClosingWaitsForPosting closes a period while a posting is in progress, and posts while it closes.
func TestClosingWaitsForPosting(t *testing.T) {
	l := newLedger(t)
	l.post("RENT 1", "BANK -1") // a combination of dimension values that is new waits for the first posting with it
	conn, err := pgx.Connect(ctx, l.urls.App)
	l.must(err)
	defer conn.Close(ctx)
	posting, err := conn.Begin(ctx)
	l.must(err)
	_, err = posting.Exec(ctx, "SELECT set_config('app.tenant_id', '1', true)")
	l.must(err)
	lines, _ := json.Marshal(l.lines("RENT 10", "BANK -10"))
	_, err = posting.Exec(ctx, "SELECT post_batch(1, NULL, 'slow', '2026-01-15', 'normal', 'journal', NULL, '', '', $1)", lines)
	l.must(err)

	closed, late := make(chan error, 1), make(chan error, 1)
	go func() { closed <- l.set("2026-01", "closed", "") }()
	l.waits("set_period_status")
	other := l.request(l.lines("RENT 10", "BANK -10")...)
	other.src, other.number = "invoice", new(string)
	*other.number = "1" // so that it does not wait for the journal number
	go func() { _, err := l.send(other); late <- err }()
	february := l.request(l.lines("RENT 1", "BANK -1")...) // another period is not held up
	february.date, february.src, february.number = "2026-02-01", "invoice", other.number
	_, err = l.send(february)
	l.must(err)
	l.must(posting.Commit(ctx))
	l.must(<-closed)
	if err := <-late; err != nil { // it may have been in time
		l.refused(err, "posting_period_closed")
	}
	l.want("coo" + strings.Repeat("f", 9))
	_, err = l.send(l.request(l.lines("RENT 10", "BANK -10")...))
	l.refused(err, "posting_period_closed")
	l.agrees()
}

// waits returns when a query with this text waits for a lock.
func (l *ledger) waits(text string) {
	l.t.Helper()
	conn, err := pgx.Connect(ctx, l.urls.Admin)
	l.must(err)
	defer conn.Close(ctx)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		var waiting bool
		l.must(conn.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%' || $1 || '%')`, text).Scan(&waiting))
		if waiting {
			return
		}
	}
	l.t.Fatalf("%s did not wait", text)
}

func TestManyUsersPostAtOnce(t *testing.T) {
	l := newLedger(t)
	const users, each = 12, 40
	var group errgroup.Group
	for user := range users {
		group.Go(func() error {
			for n := range each {
				// The accounts come in another order for each user, which is how two could block each other.
				texts := []string{"RENT 1.5 MSA", "PAY 0.5 NBO", "BANK -2"}
				if user%2 == 1 {
					slices.Reverse(texts)
				}
				number := fmt.Sprint(user, "-", n)
				_, err := l.send(request{1, "many-" + number, "2026-01-15", "normal", "receipt", &number, l.lines(texts...)})
				if err != nil {
					return err
				}
			}
			return nil
		})
	}
	l.must(group.Wait())
	l.same("balances", l.balances(), "BANK -960; PAY 240; RENT 720")
	if rows := l.text("SELECT count(*)::text FROM gl_balances b JOIN accounts a USING (tenant_id, company_id, account_id) WHERE a.code = 'BANK'"); rows < "2" || rows > "4" {
		t.Errorf("the balance of the bank account has %s rows, want 2 to 4", rows)
	}
	l.agrees()
}

func TestFirstPostingLocksSetup(t *testing.T) {
	l := newLedger(t)
	l.must(l.exec("UPDATE accounts SET account_type = 'general' WHERE code = 'BANK'"))
	l.post("RENT 10", "BANK -10")
	for sql, reason := range map[string]string{
		"UPDATE accounts SET account_type = 'cash' WHERE code = 'BANK'":                     "the account has entries",
		"UPDATE accounts SET currency = 'USD' WHERE code = 'BANK'":                          "the account has entries",
		"UPDATE accounts SET is_group = true, account_type = 'general' WHERE code = 'BANK'": "gl_entries_account",
		"DELETE FROM accounts WHERE code = 'BANK'":                                          "gl_",
		"UPDATE companies SET currency = 'USD' WHERE code = 'ONE'":                          "gl_batches_currency",
		"SELECT remove_fiscal_year(1, (SELECT year_id FROM fiscal_years))":                  "gl_",
	} {
		err := l.exec(sql)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: got %v", sql, err)
		}
	}
	l.must(l.exec("UPDATE accounts SET name = 'Main bank', is_active = false, code = 'MAIN' WHERE code = 'BANK'"))
	l.must(l.exec("UPDATE accounts SET account_type = 'cash' WHERE code = 'OLD'"))
	l.must(l.exec("UPDATE companies SET name = 'New name' WHERE code = 'ONE'"))
}

func TestTenantsAreSeparate(t *testing.T) {
	l := newTaxLedger(t)
	l.post("RENT 10", "BANK -10")
	l.admin(`INSERT INTO tax_settings VALUES (1, 1, 'document');
		INSERT INTO tax_groups (tenant_id, kind, code, name) VALUES (1, 'party', 'P', 'P');
		INSERT INTO item_categories (tenant_id, code, name) VALUES (1, 'C', 'C');
		INSERT INTO tax_rules (tenant_id, company_id, side) VALUES (1, 1, 'sales');
		INSERT INTO account_rules (tenant_id, company_id, role, account_id) SELECT 1, 1, 'cost', account_id FROM accounts WHERE code = 'RENT'`)
	if _, err := l.send(l.request(l.taxed("100", "16", fields{}), l.line("VATIN 16"), l.line("BANK -116"))); err != nil {
		t.Fatal(err)
	}
	l.must(l.db.InTenant(ctx, 2, func(tx pgx.Tx) error {
		for _, table := range []string{"gl_batches", "gl_entries", "gl_balances", "dimension_rules", "journal_drafts", "tax_codes", "tax_rates", "tax_settings",
			"tax_groups", "item_categories", "tax_rules", "account_rules", "tax_entries"} {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("another tenant sees %d rows of %s", n, table)
			}
		}
		return nil
	}))
	lines, _ := json.Marshal(l.lines("RENT 10", "BANK -10"))
	for _, tenant := range []string{"2", ""} { // another tenant, and none
		conn, err := pgx.Connect(ctx, l.urls.App)
		l.must(err)
		defer conn.Close(ctx)
		_, err = conn.Exec(ctx, "SELECT set_config('app.tenant_id', $1, false)", tenant)
		l.must(err)
		_, err = conn.Exec(ctx, "SELECT post_batch(1, NULL, 'x', '2026-01-15', 'normal', 'journal', NULL, '', '', $1)", lines)
		l.refused(err, "posting_company")
		_, err = conn.Exec(ctx, "SELECT reverse_batch(1, NULL, 'y', 1, '2026-01-15', 'normal', NULL, '')")
		l.refused(err, "posting_batch_unknown")
	}
}

// TestTenantDoesNotCarryOver uses one connection for every step.
func TestTenantDoesNotCarryOver(t *testing.T) {
	l := newLedger(t)
	l.post("RENT 10", "BANK -10")
	db := testdb.Open(t, l.urls, "1")
	for name, end := range map[string]error{"success": nil, "failure": fmt.Errorf("the request failed")} {
		var raw *pgx.Conn
		if err := db.InTenant(ctx, 1, func(tx pgx.Tx) error { raw = tx.Conn(); return end }); err != end {
			t.Fatal(err)
		}
		// The pool has the connection back, and nothing else uses it in this test.
		var n int
		l.must(raw.QueryRow(ctx, "SELECT count(*) FROM gl_entries").Scan(&n))
		if n != 0 {
			t.Errorf("after %s the connection still sees %d rows", name, n)
		}
	}
}

// customers adds a group on DEBTORS with C1, C2 and one that is switched off, and returns their numbers.
func (l *ledger) customers() map[string]int32 {
	l.t.Helper()
	l.must(l.exec(`INSERT INTO posting_groups (tenant_id, company_id, sub_type, name, account_id, account_type)
		SELECT 1, 1, 'customer', 'Shops', account_id, account_type FROM accounts WHERE code = 'DEBTORS'`))
	l.must(l.exec(`INSERT INTO sub_accounts (tenant_id, company_id, sub_type, group_id, code, name, is_active)
		SELECT 1, 1, 'customer', group_id, v.code, 'Shop ' || v.code, v.code <> 'C3' FROM posting_groups, (VALUES ('C1'), ('C2'), ('C3')) v (code) WHERE name = 'Shops'`))
	return l.numbers("SELECT code, sub_account_id FROM sub_accounts")
}

// on is a line on a sub-account.
func on(sub int32, amount string) fields { return fields{"subAccount": sub, "amount": amount} }

const subBalances = `SELECT coalesce(string_agg(code || ' ' || trim_scale(net), '; ' ORDER BY code), '') FROM (
	SELECT s.code, sum(e.amount) AS net FROM gl_entries e JOIN sub_accounts s USING (tenant_id, company_id, sub_account_id) GROUP BY s.code) x`

func TestSubAccountLines(t *testing.T) {
	l := newLedger(t)
	c := l.customers()
	first, err := l.send(l.request(on(c["C1"], "100"), on(c["C2"], "50"), l.line("BANK -150")))
	l.must(err)
	l.same("entries", l.text(entriesOf, first), "DEBTORS 100; DEBTORS 50; BANK -150")
	l.same("customers", l.text(subBalances), "C1 100; C2 50")

	module := l.request(l.line("DEBTORS 10"), l.line("BANK -10"))
	module.src = "invoice" // nobody may leave out the customer, not even a module
	for _, x := range []struct {
		in     request
		rule   string
		detail string
	}{
		{module, "posting_account_detail", `"subject": "customer"`},
		{l.request(l.line("BANK -10"), l.line("DEBTORS 10")), "posting_account_detail", `"line": "2"`},
		{l.request(l.line("BANK -10"), on(c["C3"], "10")), "posting_sub_account_off", `"subject": "C3 Shop C3"`},
		{l.request(l.line("BANK -10"), on(9999, "10")), "posting_sub_account_unknown", `"line": "2"`},
	} {
		_, err := l.send(x.in)
		l.refused(err, x.rule)
		if broken, ok := err.(*pgconn.PgError); !ok || !strings.Contains(broken.Detail, x.detail) {
			t.Errorf("%s: got %+v", x.rule, broken)
		}
	}

	// The rules of the control account count for its customers.
	l.rule("DEBTORS", "PRODUCT", "default", "LOANS")
	batch, err := l.send(l.request(on(c["C1"], "10"), l.line("BANK -10")))
	l.must(err)
	l.same("a default", l.text(entriesOf, batch), "DEBTORS 10 LOANS; BANK -10")

	l.must(l.exec("UPDATE sub_accounts SET is_active = false WHERE code = 'C1'"))
	for _, b := range []int64{first, batch} {
		_, err = l.reverse(b, "2026-01-20", "normal")
		l.must(err)
	}
	l.same("customers", l.text(subBalances), "C1 0; C2 0")
	l.agrees()
}

func TestPostedSubAccountsStay(t *testing.T) {
	l := newLedger(t)
	broken := func(err error, constraint string) {
		t.Helper()
		if e, ok := err.(*pgconn.PgError); !ok || e.ConstraintName != constraint {
			t.Errorf("got %v, want %s", err, constraint)
		}
	}
	l.admin(`INSERT INTO accounts (tenant_id, company_id, code, name, is_group, category_id, kind, account_type)
		SELECT 1, 1, 'TILL', 'Till', false, category_id, kind, 'cash' FROM account_categories WHERE code = 'A'`)
	l.accounts = l.numbers("SELECT code, account_id FROM accounts")
	l.post("RENT 10", "BANK -10")
	newGroup := `INSERT INTO posting_groups (tenant_id, company_id, sub_type, name, account_id, account_type)
		SELECT 1, 1, 'bank', name, account_id, account_type FROM accounts WHERE code = $1`
	broken(l.exec(newGroup, "BANK"), "posting_groups_account_used") // it has lines without a bank account
	l.must(l.exec(newGroup, "USD"))
	c := l.customers()
	l.must(l.exec(`INSERT INTO posting_groups (tenant_id, company_id, sub_type, name, account_id, account_type) SELECT 1, 1, 'customer', 'Schools', account_id, account_type FROM posting_groups WHERE name = 'Shops'`))
	_, err := l.send(l.request(on(c["C1"], "10"), l.line("BANK -10")))
	l.must(err)

	move := "UPDATE sub_accounts SET group_id = (SELECT group_id FROM posting_groups WHERE name = 'Schools') WHERE code = $1"
	broken(l.exec(move, "C1"), "sub_accounts_posted")
	l.must(l.exec(move, "C2"))
	broken(l.exec("DELETE FROM sub_accounts WHERE code = 'C1'"), "gl_entries_sub_account")
	broken(l.exec("DELETE FROM posting_groups WHERE name = 'Shops'"), "sub_accounts_group")
	repoint := "UPDATE posting_groups SET (account_id, account_type) = (SELECT account_id, account_type FROM accounts WHERE code = 'OLD') WHERE name = $1"
	broken(l.exec(repoint, "Shops"), "posting_groups_posted")
	l.must(l.exec(repoint, "Schools"))
	broken(l.exec("UPDATE accounts SET account_type = 'general' WHERE code = 'OLD'"), "posting_groups_account")

	// A change that comes while a posting is being saved waits for it, and is then refused.
	during := func(line fields, constraint, sql string, values ...any) {
		t.Helper()
		changed := make(chan error, 1)
		l.must(l.db.InTenant(ctx, 1, func(tx pgx.Tx) error {
			lines, err := json.Marshal([]fields{line, l.line("BANK -10")})
			if err != nil {
				return err
			}
			l.keys++
			if _, err := tx.Exec(ctx, "SELECT post_batch(1, NULL, $1, '2026-01-15', 'normal', 'journal', NULL, '', '', $2)", fmt.Sprint("key-", l.keys), lines); err != nil {
				return err
			}
			go func() { changed <- l.exec(sql, values...) }()
			select {
			case err := <-changed:
				return fmt.Errorf("the change did not wait: %v", err)
			case <-time.After(200 * time.Millisecond):
				return nil
			}
		}))
		broken(<-changed, constraint)
	}
	d := l.numbers("SELECT code, sub_account_id FROM sub_accounts")
	l.must(l.exec("UPDATE posting_groups SET (account_id, account_type) = (SELECT account_id, account_type FROM accounts WHERE code = 'DEBTORS') WHERE name = 'Schools'"))
	l.must(l.exec("UPDATE sub_accounts SET is_active = true, group_id = (SELECT group_id FROM posting_groups WHERE name = 'Schools') WHERE code = 'C3'"))
	during(on(d["C2"], "10"), "posting_groups_posted", repoint, "Schools")
	during(on(d["C3"], "10"), "sub_accounts_posted", "UPDATE sub_accounts SET group_id = (SELECT group_id FROM posting_groups WHERE name = 'Shops') WHERE code = 'C3'")
	during(l.line("TILL 10"), "posting_groups_account_used", newGroup, "TILL")
	l.agrees()
}
