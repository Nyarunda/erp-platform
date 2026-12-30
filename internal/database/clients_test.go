package database_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"golang.org/x/sync/errgroup"

	"github.com/nyarunda/erp-platform/db"
	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

var ctx = context.Background()

func exec(t *testing.T, url, sql string, args ...any) {
	t.Helper()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

// addTenant is the smallest content that a client's database can have.
func addTenant(code string) func(*database.DB, int32) error {
	return func(client *database.DB, id int32) error {
		return client.InTenant(ctx, id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO tenants (tenant_id, code, name) VALUES ($1, $2, $2)", id, code)
			return err
		})
	}
}

func create(t *testing.T, system testdb.URLs, codes ...string) {
	t.Helper()
	for _, code := range codes {
		if err := database.CreateClient(ctx, system.Owner, code, addTenant(code)); err != nil {
			t.Fatal(err)
		}
	}
}

// readCode returns the code that the tenant's own database holds.
func readCode(c *database.Clients, id int32) (code string, err error) {
	err = c.InTenant(ctx, id, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT code FROM tenants").Scan(&code)
	})
	return code, err
}

func find(t *testing.T, c *database.Clients, code string) int32 {
	t.Helper()
	id, err := c.TenantByCode(ctx, code)
	if err != nil || id == 0 {
		t.Fatalf("%s was not found: %d, %v", code, id, err)
	}
	return id
}

func TestUnsafeRolesRefusedForClients(t *testing.T) {
	system := testdb.NewSystem(t)
	for name, url := range map[string]string{"superuser": system.Admin, "table owner": system.Owner} {
		if _, err := database.OpenClients(ctx, url); !errors.Is(err, database.ErrUnsafeRole) {
			t.Errorf("%s: got %v, want it refused", name, err)
		}
	}
}

func TestUnfinishedClientIsClosedAndCanStartAgain(t *testing.T) {
	system := testdb.NewSystem(t)
	clients := testdb.OpenSystem(t, system)
	stopped := errors.New("stopped halfway")
	err := database.CreateClient(ctx, system.Owner, "alpha", func(client *database.DB, id int32) error {
		if err := addTenant("alpha")(client, id); err != nil {
			t.Fatal(err)
		}
		return stopped
	})
	if !errors.Is(err, stopped) {
		t.Fatal(err)
	}
	if id, err := clients.TenantByCode(ctx, "alpha"); id != 0 || err != nil {
		t.Errorf("an unfinished client was found: %d, %v", id, err)
	}
	if _, err := readCode(clients, 1); !errors.Is(err, database.ErrNoTenant) {
		t.Errorf("an unfinished client was opened: %v", err)
	}
	if err := database.MigrateAll(ctx, system.Owner); err != nil {
		t.Errorf("an unfinished client stopped the update: %v", err)
	}
	create(t, system, "alpha")
	if code, err := readCode(clients, find(t, clients, "alpha")); code != "alpha" || err != nil {
		t.Errorf("after starting again: %q, %v", code, err)
	}
}

// undoLatest takes back the newest migration of one client.
func undoLatest(t *testing.T, ownerURL string) {
	t.Helper()
	conn, err := sql.Open("pgx", ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, db.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOneBrokenClientDoesNotStopOthers(t *testing.T) {
	system := testdb.NewSystem(t)
	create(t, system, "alpha", "beta", "gamma")
	clients := testdb.OpenSystem(t, system)
	alpha, beta, gamma := find(t, clients, "alpha"), find(t, clients, "beta"), find(t, clients, "gamma")
	name := func(id int32) string {
		u, _, _ := strings.Cut(system.Owner[strings.LastIndex(system.Owner, "/")+1:], "?")
		return fmt.Sprintf("%s_client_%d", u, id)
	}

	// alpha is behind the program, and beta has gone.
	exec(t, testdb.ClientOf(t, system, "alpha").Admin, "DELETE FROM goose_db_version WHERE version_id > 1")
	exec(t, system.Admin, "ALTER DATABASE "+name(beta)+" RENAME TO "+name(beta)+"_away")
	if _, err := readCode(clients, alpha); !errors.Is(err, database.ErrBehind) {
		t.Errorf("a client that is behind: got %v", err)
	}
	if _, err := readCode(clients, beta); err == nil {
		t.Error("a missing database was opened")
	}
	if code, err := readCode(clients, gamma); code != "gamma" || err != nil {
		t.Errorf("the healthy client: %q, %v", code, err)
	}
	if err := clients.Ping(ctx); err != nil {
		t.Errorf("the system is reported as down: %v", err)
	}

	// Updating fails for both, says so, and still reaches gamma.
	undoLatest(t, testdb.ClientOf(t, system, "gamma").Owner)
	err := database.MigrateAll(ctx, system.Owner)
	if err == nil || !strings.Contains(err.Error(), "organisation alpha") || !strings.Contains(err.Error(), "organisation beta") || strings.Contains(err.Error(), "gamma") {
		t.Errorf("got %v, want alpha and beta named", err)
	}
	fresh := testdb.OpenSystem(t, system)
	if code, err := readCode(fresh, gamma); code != "gamma" || err != nil {
		t.Errorf("gamma was not updated: %q, %v", code, err)
	}

	// A repaired client works without restarting the server.
	exec(t, system.Admin, "ALTER DATABASE "+name(beta)+"_away RENAME TO "+name(beta))
	if code, err := readCode(clients, beta); code != "beta" || err != nil {
		t.Errorf("after the repair: %q, %v", code, err)
	}
}

func TestWrongDatabaseIsRefused(t *testing.T) {
	system := testdb.NewSystem(t)
	create(t, system, "alpha", "beta")
	// As if a backup of beta had been restored in alpha's place.
	exec(t, system.Admin, `ALTER TABLE clients DROP CONSTRAINT clients_database_name_key`)
	exec(t, system.Admin, `UPDATE clients SET database_name = (SELECT database_name FROM clients WHERE code = 'beta')`)
	clients := testdb.OpenSystem(t, system)
	if _, err := readCode(clients, find(t, clients, "alpha")); !errors.Is(err, database.ErrWrongDatabase) {
		t.Errorf("got %v, want the wrong database refused", err)
	}
	if code, err := readCode(clients, find(t, clients, "beta")); code != "beta" || err != nil {
		t.Errorf("the right database: %q, %v", code, err)
	}
}

// TestManyClientsAtOnce checks that clients never mix, and that connections stay limited.
func TestManyClientsAtOnce(t *testing.T) {
	system := testdb.NewSystem(t)
	var codes []string
	for i := range 12 {
		codes = append(codes, fmt.Sprintf("client-%d", i))
	}
	create(t, system, codes...)
	clients := testdb.OpenSystem(t, system)
	ids := map[string]int32{}
	for _, code := range codes {
		ids[code] = find(t, clients, code)
	}
	var group errgroup.Group
	for i := range 1200 {
		code := codes[i%len(codes)]
		group.Go(func() error {
			got, err := readCode(clients, ids[code])
			if err == nil && got != code {
				err = fmt.Errorf("%s read the data of %s", code, got)
			}
			return err
		})
	}
	most, started := 0, time.Now()
	done := make(chan error, 1)
	go func() { done <- group.Wait() }()
	watcher, err := pgx.Connect(ctx, system.Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close(ctx)
	count := func() (n int) {
		err := watcher.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE starts_with(datname, current_database() || '_client_')").Scan(&n)
		if err != nil {
			t.Error(err)
		}
		return n
	}
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
			running = false
		default:
			most = max(most, count())
			time.Sleep(5 * time.Millisecond)
		}
	}
	if most == 0 || most > 80 { // the two limits in clients.go
		t.Errorf("at most %d connections were seen, want 1 to 80", most)
	}
	t.Logf("at most %d connections for %d clients, %s", most, len(codes), time.Since(started).Round(time.Millisecond))
}
