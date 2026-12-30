package finance

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"

	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

// books are the years and periods of companies 1 and 2 of one client.
type books struct {
	t    *testing.T
	db   *database.DB
	urls testdb.URLs
}

func newBooks(t *testing.T) books {
	t.Helper()
	urls := testdb.New(t)
	b := books{t, testdb.Open(t, urls, "12"), urls}
	b.admin(`INSERT INTO tenants (tenant_id, code, name) VALUES (1, 'alpha', 'Alpha');
		INSERT INTO companies (tenant_id, code, name, currency) VALUES (1, 'ONE', 'One', 'KES'), (1, 'TWO', 'Two', 'KES')`)
	return b
}

func (b books) admin(sql string) {
	b.t.Helper()
	conn, err := pgx.Connect(ctx, b.urls.Admin)
	if err != nil {
		b.t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql); err != nil {
		b.t.Fatal(err)
	}
}

func (b books) exec(sql string, values ...any) error {
	return b.db.InTenant(ctx, 1, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, values...); return err })
}

func (b books) addYear(company int, starts string, months int) error {
	return b.exec("SELECT add_fiscal_year($1, $2::text::date, $3)", company, starts, months)
}

func (b books) removeYear(company int, starts string) error {
	return b.exec("SELECT remove_fiscal_year($1, coalesce((SELECT year_id FROM fiscal_years WHERE starts = $2::text::date AND company_id = $1), 999))", company, starts)
}

// set changes the period of company 1 that starts in the month.
func (b books) set(month, status, reason string) error {
	return b.exec("SELECT set_period_status(1, (SELECT period_id FROM periods WHERE starts = $1::text::date AND company_id = 1), $2, $3)", month+"-01", status, reason)
}

func (b books) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b books) refused(err error, rule string) {
	b.t.Helper()
	if err == nil || !strings.Contains(err.Error(), "refused by the rule "+rule+" ") {
		b.t.Errorf("got %v, want the rule %s", err, rule)
	}
}

// statuses gives the first letter of each status of company 1, in order.
func (b books) statuses() (text string) {
	b.t.Helper()
	b.must(b.db.InTenant(ctx, 1, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT coalesce(string_agg(left(status, 1), '' ORDER BY starts), '') FROM periods WHERE company_id = 1").Scan(&text)
	}))
	return text
}

func (b books) want(statuses string) {
	b.t.Helper()
	if got := b.statuses(); got != statuses {
		b.t.Errorf("got the statuses %s, want %s", got, statuses)
	}
}

func TestYearFromAnyMonth(t *testing.T) {
	b := newBooks(t)
	for first := 1; first <= 12; first++ {
		start := time.Date(2027, time.Month(first), 1, 0, 0, 0, 0, time.UTC) // 2028 has a leap day
		b.must(b.addYear(1, start.Format(time.DateOnly), 12))
		b.must(b.addYear(1, start.AddDate(1, 0, 0).Format(time.DateOnly), 12))
		b.must(b.db.InTenant(ctx, 1, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT p.starts, p.ends, p.period_no, y.starts, y.ends
				FROM periods p JOIN fiscal_years y USING (tenant_id, company_id, year_id) ORDER BY p.starts`)
			if err != nil {
				return err
			}
			n := 0
			var from, to, yearFrom, yearTo time.Time
			var number int
			_, err = pgx.ForEachRow(rows, []any{&from, &to, &number, &yearFrom, &yearTo}, func() error {
				year := start.AddDate(n/12, 0, 0)
				if !from.Equal(start.AddDate(0, n, 0)) || !to.Equal(start.AddDate(0, n+1, -1)) || number != n%12+1 ||
					!yearFrom.Equal(year) || !yearTo.Equal(year.AddDate(1, 0, -1)) {
					t.Errorf("start in %s, period %d: %s to %s, number %d, year %s to %s", start.Month(), n, from, to, number, yearFrom, yearTo)
				}
				n++
				return nil
			})
			if n != 24 {
				t.Errorf("start in %s: %d periods", start.Month(), n)
			}
			return err
		}))
		b.want(strings.Repeat("f", 24))
		b.must(b.removeYear(1, start.AddDate(1, 0, 0).Format(time.DateOnly)))
		b.must(b.removeYear(1, start.Format(time.DateOnly)))
	}
}

func TestYearsFollowOn(t *testing.T) {
	b := newBooks(t)
	b.refused(b.addYear(1, "2026-07-02", 12), "fiscal_years_first_day")
	b.refused(b.exec("SELECT add_fiscal_year(1, NULL, 12)"), "fiscal_years_first_day")
	b.refused(b.addYear(1, "2026-07-01", 0), "fiscal_years_length")
	b.refused(b.addYear(1, "2026-07-01", 19), "fiscal_years_length")
	b.refused(b.exec("SELECT add_fiscal_year(1, '2026-07-01', NULL)"), "fiscal_years_length")
	b.refused(b.addYear(999, "2026-07-01", 12), "periods_company")

	b.must(b.addYear(1, "2026-07-01", 6)) // a short year moves the year end to December
	for _, starts := range []string{"2026-07-01", "2026-12-01", "2027-02-01", "2025-07-01"} {
		b.refused(b.addYear(1, starts, 12), "fiscal_years_follow_on")
	}
	b.must(b.addYear(1, "2027-01-01", 18))
	b.must(b.addYear(2, "2020-04-01", 12)) // another company is free to choose
	b.want(strings.Repeat("f", 24))

	b.refused(b.removeYear(1, "2026-07-01"), "fiscal_years_last")
	b.refused(b.removeYear(1, "2020-04-01"), "fiscal_years_unknown")
	b.must(b.removeYear(1, "2027-01-01"))
	b.must(b.set("2026-08", "open", ""))
	b.must(b.set("2026-07", "closed", ""))
	b.refused(b.removeYear(1, "2026-07-01"), "fiscal_years_closed")
	b.must(b.set("2026-07", "adjusting", "wrong start month"))
	b.must(b.removeYear(1, "2026-07-01"))
	b.want("")
}

func TestPeriodsCloseInOrder(t *testing.T) {
	b := newBooks(t)
	b.must(b.addYear(1, "2026-01-01", 3))
	b.must(b.addYear(1, "2026-04-01", 3))
	b.must(b.addYear(2, "2026-01-01", 3)) // never opened, and does not get in the way
	for _, step := range []struct{ month, status, reason, refused, after string }{
		{"2026-01", "closed", "", "periods_move", "ffffff"},
		{"2026-01", "adjusting", "", "periods_move", "ffffff"},
		{"2026-02", "open", "", "", "ooffff"},
		{"2026-02", "open", "", "periods_move", "ooffff"},
		{"2026-02", "closed", "", "periods_close_in_order", "ooffff"},
		{"2026-01", "adjusting", "", "", "aoffff"},
		{"2026-02", "closed", "", "periods_close_in_order", "aoffff"},
		{"2026-01", "open", "", "", "ooffff"},
		{"2026-01", "closed", "", "", "coffff"},
		{"2026-04", "open", "", "", "coooff"}, // the next year starts before this one is closed
		{"2026-04", "closed", "", "periods_close_in_order", "coooff"},
		{"2026-02", "closed", "", "", "ccooff"},
		{"2026-03", "adjusting", "", "", "ccaoff"},
		{"2026-03", "closed", "", "", "cccoff"},
		{"2026-04", "closed", "", "", "ccccff"},
		{"2026-04", "closed", "", "periods_move", "ccccff"},
		{"2026-04", "open", "a reason", "periods_move", "ccccff"},
		{"2026-04", "adjusting", " ", "periods_reason", "ccccff"},
		{"2026-03", "adjusting", "a reason", "periods_reopen_in_order", "ccccff"},
		{"2026-04", "adjusting", "a reason", "", "cccaff"},
		{"2026-03", "adjusting", "a reason", "", "ccaaff"},
		{"2026-04", "closed", "", "periods_close_in_order", "ccaaff"},
		{"2026-04", "future", "", "periods_move", "ccaaff"},
		{"2026-05", "closed", "", "periods_move", "ccaaff"},
		{"2026-09", "open", "", "periods_unknown", "ccaaff"},
	} {
		err := b.set(step.month, step.status, step.reason)
		if step.refused == "" && err != nil {
			t.Errorf("%s to %s: %v", step.month, step.status, err)
		} else if step.refused != "" {
			b.refused(err, step.refused)
		}
		b.want(step.after)
	}
	b.refused(b.exec("SELECT set_period_status(1, (SELECT min(period_id) FROM periods WHERE company_id = 1), NULL, '')"), "periods_move")
	b.refused(b.exec("SELECT set_period_status(1, (SELECT min(period_id) FROM periods WHERE company_id = 2), 'open', '')"), "periods_unknown")
}

// TestClosingWaitsForPosting plays the part of the posting service, which locks the period first.
func TestClosingWaitsForPosting(t *testing.T) {
	b := newBooks(t)
	b.must(b.addYear(1, "2026-01-01", 12))
	b.must(b.set("2026-01", "open", ""))
	conn, err := pgx.Connect(ctx, b.urls.Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	posting, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The key from a batch to its company takes the second lock.
	if _, err := posting.Exec(ctx, "SELECT FROM periods WHERE period_no = 1 FOR SHARE"); err != nil {
		t.Fatal(err)
	}
	if _, err := posting.Exec(ctx, "SELECT FROM companies FOR KEY SHARE"); err != nil {
		t.Fatal(err)
	}

	closed := make(chan error, 1)
	go func() { closed <- b.set("2026-01", "closed", "") }()
	watcher, err := pgx.Connect(ctx, b.urls.Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close(ctx)
	waiting := false
	for deadline := time.Now().Add(10 * time.Second); !waiting && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		err := watcher.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%set_period_status%')`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !waiting {
		t.Error("closing did not wait for the posting")
	}
	// While closing waits, a posting can still refer to the company.
	quick, err := watcher.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := quick.Exec(ctx, "SELECT FROM companies FOR KEY SHARE NOWAIT"); err != nil {
		t.Errorf("a posting waits for closing: %v", err)
	}
	b.must(quick.Rollback(ctx))
	b.must(posting.Commit(ctx))
	b.must(<-closed)
	b.want("c" + strings.Repeat("f", 11))
}

func TestChangesAtOnce(t *testing.T) {
	b := newBooks(t)
	atOnce := func(work func() error) (succeeded int) {
		results := make([]error, 8)
		var group errgroup.Group
		for i := range results {
			group.Go(func() error { results[i] = work(); return nil })
		}
		_ = group.Wait()
		for _, err := range results {
			if err == nil {
				succeeded++
			} else if !strings.Contains(err.Error(), "refused by the rule") {
				t.Error(err)
			}
		}
		return succeeded
	}
	if n := atOnce(func() error { return b.addYear(1, "2026-01-01", 12) }); n != 1 {
		t.Errorf("the first year was added %d times", n)
	}
	b.must(b.set("2026-12", "open", ""))
	if n := atOnce(func() error { return b.set("2026-01", "closed", "") }); n != 1 {
		t.Errorf("one period was closed %d times", n)
	}
	b.want("c" + strings.Repeat("o", 11))
}

func TestPeriodTablesAreProtected(t *testing.T) {
	b := newBooks(t)
	b.must(b.addYear(1, "2026-01-01", 12))
	for _, sql := range []string{
		"UPDATE periods SET status = 'open'", "DELETE FROM periods", "DELETE FROM fiscal_years", "UPDATE fiscal_years SET ends = '2030-01-01'",
		"INSERT INTO fiscal_years (tenant_id, company_id, starts, ends) VALUES (1, 1, '2030-01-01', '2030-12-31')",
		"INSERT INTO periods (tenant_id, company_id, year_id, period_no, starts, ends) VALUES (1, 1, 1, 13, '2030-01-01', '2030-01-31')",
		"SELECT lock_periods(1)",
	} {
		if err := b.exec(sql); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: got %v", sql, err)
		}
	}
	// The second safeguard: in the wrong database, a tenant cannot use the functions.
	for _, call := range []string{"add_fiscal_year(1, '2027-01-01', 12)", "remove_fiscal_year(1, 1)", "set_period_status(1, 1, 'open', '')"} {
		err := b.db.InTenant(ctx, 2, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, fmt.Sprint("SELECT ", call)); return err })
		b.refused(err, "periods_company")
	}
	b.want(strings.Repeat("f", 12))
}
