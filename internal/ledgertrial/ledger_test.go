// Package ledgertrial proves the chosen libraries on one ledger-like table.
// Roadmap item 5 replaces it with tests of the real ledger.
package ledgertrial

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/ledgertrial/trialdb"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

//go:embed schema.sql
var schema string

var ctx = context.Background()

func setup(t *testing.T, maxConns string) (*database.DB, testdb.URLs) {
	t.Helper()
	urls := testdb.New(t)
	if err := execAs(t, urls.Owner, schema); err != nil {
		t.Fatal(err)
	}
	return testdb.Open(t, urls, maxConns), urls
}

func execAs(t *testing.T, url, sql string) error {
	t.Helper()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql)
	return err
}

func post(d *database.DB, tenant int32, batch int64, amounts ...string) error {
	list, err := json.Marshal(amounts)
	if err != nil {
		return err
	}
	return d.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := trialdb.New(tx).Post(ctx, trialdb.PostParams{
			CompanyID: 1, BatchID: batch, Amounts: list,
			PostingDate: pgtype.Date{Time: time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC), Valid: true},
		})
		return err
	})
}

func mustPost(t *testing.T, d *database.DB, tenant int32, batch int64, amounts ...string) {
	t.Helper()
	if err := post(d, tenant, batch, amounts...); err != nil {
		t.Fatal(err)
	}
}

func entries(t *testing.T, d *database.DB, tenant int32) []trialdb.TrialLedgerEntry {
	t.Helper()
	var list []trialdb.TrialLedgerEntry
	err := d.InTenant(ctx, tenant, func(tx pgx.Tx) (err error) {
		list, err = trialdb.New(tx).Entries(ctx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// countOn counts rows outside InTenant, as a forgetful developer would.
func countOn(t *testing.T, conn *pgx.Conn) (n int) {
	t.Helper()
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM trial_ledger_entries").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTenantsAreSeparate(t *testing.T) {
	d, urls := setup(t, "2")
	mustPost(t, d, 1, 1, "100", "-100")
	mustPost(t, d, 2, 1, "5", "3", "-8") // the same batch number in another tenant

	for tenant, want := range map[int32]int{1: 2, 2: 3, 3: 0} {
		list := entries(t, d, tenant)
		if len(list) != want {
			t.Errorf("tenant %d sees %d rows, want %d", tenant, len(list), want)
		}
		for _, e := range list {
			if e.TenantID != tenant {
				t.Errorf("tenant %d sees a row of tenant %d", tenant, e.TenantID)
			}
		}
	}

	// Without a tenant, neither the application nor the table owner sees anything.
	for name, url := range map[string]string{"application": urls.App, "owner": urls.Owner} {
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close(ctx)
		if n := countOn(t, conn); n != 0 {
			t.Errorf("%s without a tenant sees %d rows", name, n)
		}
		if _, err := conn.Exec(ctx, `SELECT trial_post(1, 9, '2027-01-31', '["1","-1"]')`); err == nil {
			t.Errorf("%s posted without a tenant", name)
		}
	}
}

func TestTenantDoesNotCarryOver(t *testing.T) {
	d, _ := setup(t, "1") // every call below uses the same connection
	mustPost(t, d, 1, 1, "100", "-100")

	conn := func(tenant int32, end error) (pid uint32) {
		err := d.InTenant(ctx, tenant, func(tx pgx.Tx) error {
			pid = tx.Conn().PgConn().PID()
			return end
		})
		if !errors.Is(err, end) {
			t.Fatal(err)
		}
		return pid
	}
	failed := errors.New("the request failed")
	first := conn(1, nil)
	for name, end := range map[string]error{"success": nil, "failure": failed} {
		var raw *pgx.Conn
		err := d.InTenant(ctx, 1, func(tx pgx.Tx) error { raw = tx.Conn(); return end })
		if !errors.Is(err, end) {
			t.Fatal(err)
		}
		// The pool has the connection back, and nothing else uses it in this test.
		if n := countOn(t, raw); n != 0 {
			t.Errorf("after %s the connection still sees %d rows", name, n)
		}
		if n := len(entries(t, d, 2)); n != 0 {
			t.Errorf("after %s tenant 2 sees %d rows of tenant 1", name, n)
		}
	}
	if last := conn(2, nil); last != first {
		t.Fatalf("the test used connections %d and %d, so it proves nothing", first, last)
	}
}

func TestTenantsAtTheSameTime(t *testing.T) {
	d, _ := setup(t, "4")
	const tenants, rounds = 20, 25
	var g errgroup.Group
	for tenant := int32(1); tenant <= tenants; tenant++ {
		g.Go(func() error {
			for round := 1; round <= rounds; round++ {
				if err := post(d, tenant, int64(round), "1.5", "-1.5"); err != nil {
					return err
				}
				err := d.InTenant(ctx, tenant, func(tx pgx.Tx) error {
					list, err := trialdb.New(tx).Entries(ctx)
					if err != nil {
						return err
					}
					if len(list) != 2*round {
						return errors.New("wrong number of rows")
					}
					for _, e := range list {
						if e.TenantID != tenant {
							return errors.New("a row of another tenant")
						}
					}
					return nil
				})
				if err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestAmountsAreExact(t *testing.T) {
	d, _ := setup(t, "1")
	// float64 holds about 16 digits, and cannot hold 0.1 or 0.2 exactly.
	amounts := []string{"9999999999999999.9999", "0.0001", "-9999999999999999.9999", "-0.0001"}
	mustPost(t, d, 1, 1, amounts...)
	mustPost(t, d, 2, 1, "0.1", "0.2", "-0.3")

	list := entries(t, d, 1)
	if len(list) != len(amounts) {
		t.Fatalf("got %d entries, want %d", len(list), len(amounts))
	}
	for i, e := range list {
		if !e.Amount.Equal(decimal.RequireFromString(amounts[i])) {
			t.Errorf("line %d is %s, want %s", e.LineNo, e.Amount, amounts[i])
		}
		text, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if want := `"amount":"` + amounts[i] + `"`; !strings.Contains(string(text), want) {
			t.Errorf("JSON is %s, want it to contain %s", text, want)
		}
	}
	for tenant, want := range map[int32]string{1: "10000000000000000", 2: "0.3"} {
		err := d.InTenant(ctx, tenant, func(tx pgx.Tx) error {
			total, err := trialdb.New(tx).DebitTotal(ctx)
			if err == nil && !total.Equal(decimal.RequireFromString(want)) {
				t.Errorf("tenant %d total is %s, want %s", tenant, total, want)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// A decimal passed straight to a query keeps its digits too.
	err := d.InTenant(ctx, 1, func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(ctx, "SELECT count(*) FROM trial_ledger_entries WHERE amount = $1",
			decimal.RequireFromString(amounts[0])).Scan(&n)
		if err == nil && n != 1 {
			t.Errorf("found %d rows with the exact amount, want 1", n)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTooManyDecimalsRefused(t *testing.T) {
	d, _ := setup(t, "1")
	if err := post(d, 1, 1, "0.00005", "-0.00005"); err == nil || !strings.Contains(err.Error(), "four decimals") {
		t.Errorf("got %v, want it refused", err)
	}
	mustPost(t, d, 1, 2, "1.500000", "-1.5") // zeros at the end change nothing
}

func TestUnbalancedBatchRefused(t *testing.T) {
	d, _ := setup(t, "1")
	if err := post(d, 1, 1, "100", "-99.9999"); err == nil || !strings.Contains(err.Error(), "balance") {
		t.Errorf("got %v, want it refused", err)
	}
	if n := len(entries(t, d, 1)); n != 0 {
		t.Errorf("%d rows were written", n)
	}
}

func TestLedgerCannotBeChanged(t *testing.T) {
	d, urls := setup(t, "1")
	mustPost(t, d, 1, 1, "100", "-100")
	const tenant = "SET app.tenant_id = '1'; "
	for _, c := range []struct{ role, url, sql, reason string }{
		{"application", urls.App, "INSERT INTO trial_ledger_entries VALUES (1, 1, 2, 1, '2027-01-31', 5)", "permission denied"},
		{"application", urls.App, "UPDATE trial_ledger_entries SET amount = 5", "permission denied"},
		{"application", urls.App, "DELETE FROM trial_ledger_entries", "permission denied"},
		{"application", urls.App, "TRUNCATE trial_ledger_entries", "permission denied"},
		{"owner", urls.Owner, "UPDATE trial_ledger_entries SET amount = 5", "cannot be changed"},
		{"owner", urls.Owner, "DELETE FROM trial_ledger_entries", "cannot be changed"},
		{"owner", urls.Owner, "TRUNCATE trial_ledger_entries", "cannot be changed"},
	} {
		if err := execAs(t, c.url, tenant+c.sql); err == nil || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: %s: got %v, want %q", c.role, c.sql, err, c.reason)
		}
	}
	if list := entries(t, d, 1); len(list) != 2 || !list[0].Amount.Equal(decimal.NewFromInt(100)) {
		t.Errorf("the ledger changed: %v", list)
	}
}

func TestTenantSecurityCheckWorks(t *testing.T) {
	_, urls := setup(t, "1")
	if names := testdb.TablesWithoutTenantSecurity(t, urls); len(names) != 0 {
		t.Errorf("the trial table breaks the tenant rule: %v", names)
	}
	if err := execAs(t, urls.Owner, "CREATE TABLE forgotten (id int PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	if names := testdb.TablesWithoutTenantSecurity(t, urls); len(names) != 1 || names[0] != "forgotten" {
		t.Errorf("got %v, want only the table without tenant security", names)
	}
}
