// Package testdb gives each test its own migrated PostgreSQL database.
package testdb

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/db"
	"github.com/nyarunda/erp-platform/db/dev"
	"github.com/nyarunda/erp-platform/internal/database"
)

// URLs are the connections to one test database.
type URLs struct {
	Admin, Owner, App string
}

// New creates one client's database, migrated but without a tenant, and removes it when the test
// ends. It fails, and does not skip, when there is no PostgreSQL to test against.
func New(t testing.TB) URLs {
	t.Helper()
	urls := empty(t)
	if _, err := database.Migrate(context.Background(), urls.Owner, db.Migrations()); err != nil {
		t.Fatal(err)
	}
	return urls
}

// NewSystem creates a directory without clients. access.CreateTenant adds a client with its own
// database. All of them are removed when the test ends.
func NewSystem(t testing.TB) URLs {
	t.Helper()
	urls := empty(t)
	if err := database.MigrateAll(context.Background(), urls.Owner); err != nil {
		t.Fatal(err)
	}
	return urls
}

// OpenSystem connects to the directory and its clients as the application role.
func OpenSystem(t testing.TB, urls URLs) *database.Clients {
	t.Helper()
	c, err := database.OpenClients(context.Background(), urls.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// ClientOf returns the connections to the database of one client of a system.
func ClientOf(t testing.TB, system URLs, code string) URLs {
	t.Helper()
	clients, err := database.ListClients(context.Background(), system.Owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range clients {
		if c.Code == code && c.Ready {
			return URLs{
				Admin: connection(t, system.Admin, c.Database, ""),
				Owner: connection(t, system.Admin, c.Database, "erp_owner"),
				App:   connection(t, system.Admin, c.Database, "erp_app"),
			}
		}
	}
	t.Fatalf("there is no client %s", code)
	return URLs{}
}

func empty(t testing.TB) URLs {
	t.Helper()
	admin := os.Getenv("ERP_TEST_DATABASE_URL")
	if admin == "" {
		t.Fatal("set ERP_TEST_DATABASE_URL to a PostgreSQL superuser connection; see docs/running.md")
	}
	name := "erp_test_" + strings.ToLower(rand.Text())

	// Packages are tested side by side, so only one may create the roles at a time.
	run(t, admin, "SELECT pg_advisory_lock(7301)", dev.Roles, "SELECT pg_advisory_unlock(7301)")
	run(t, admin, "CREATE DATABASE "+name+" OWNER erp_owner")
	t.Cleanup(func() { drop(t, admin, name) })

	return URLs{
		Admin: connection(t, admin, name, ""),
		Owner: connection(t, admin, name, "erp_owner"),
		App:   connection(t, admin, name, "erp_app"),
	}
}

// drop removes the database and those of its clients, whose names start with its own.
func drop(t testing.TB, admin, name string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	rows, _ := conn.Query(ctx, "SELECT datname::text FROM pg_database WHERE starts_with(datname, $1)", name)
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range names {
		if _, err := conn.Exec(ctx, "DROP DATABASE "+one+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	}
}

// Open connects as the application role, with at most maxConns shared connections.
func Open(t testing.TB, urls URLs, maxConns string) *database.DB {
	t.Helper()
	u, err := url.Parse(urls.App)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("pool_max_conns", maxConns)
	u.RawQuery = q.Encode()
	d, err := database.Open(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func connection(t testing.TB, admin, name, role string) string {
	t.Helper()
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal("ERP_TEST_DATABASE_URL must look like postgres://user:password@host:port/database")
	}
	u.Path = "/" + name
	if role != "" {
		u.User = url.UserPassword(role, dev.Password)
	}
	return u.String()
}

func run(t testing.TB, url string, statements ...string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, s := range statements {
		if _, err := conn.Exec(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
}

// TablesWithoutTenantSecurity lists the tables that break the tenant rule: tenant_id in
// the primary key, and row security that is switched on, forced on the owner and has a policy.
func TablesWithoutTenantSecurity(t testing.TB, urls URLs) []string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, urls.Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `
		SELECT c.relname::text FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
		  AND c.relname <> 'goose_db_version'
		  AND NOT (c.relrowsecurity AND c.relforcerowsecurity
		    AND EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid)
		    AND EXISTS (SELECT FROM pg_index i JOIN pg_attribute a
		      ON a.attrelid = c.oid AND a.attnum = ANY (i.indkey)
		      WHERE i.indrelid = c.oid AND i.indisprimary AND a.attname = 'tenant_id'))
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}
