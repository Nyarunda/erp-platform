package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/db"
	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

func TestMigrateTwice(t *testing.T) {
	urls := testdb.New(t) // the first run
	applied, err := database.Migrate(context.Background(), urls.Owner, db.Migrations())
	if err != nil || applied != 0 {
		t.Fatalf("second run applied %d migrations, error %v", applied, err)
	}
}

func TestCheckRole(t *testing.T) {
	urls := testdb.New(t)
	for name, url := range map[string]string{"superuser": urls.Admin, "table owner": urls.Owner} {
		if _, err := database.Open(context.Background(), url); !errors.Is(err, database.ErrUnsafeRole) {
			t.Errorf("%s: got %v, want it refused", name, err)
		}
	}
	testdb.Open(t, urls, "1") // the application role is accepted
}

func TestInvalidTenantRefused(t *testing.T) {
	d := testdb.Open(t, testdb.New(t), "1")
	for _, tenant := range []int32{0, -1} {
		err := d.InTenant(context.Background(), tenant, func(pgx.Tx) error {
			t.Errorf("work ran for tenant %d", tenant)
			return nil
		})
		if err == nil {
			t.Errorf("tenant %d was accepted", tenant)
		}
	}
}

func TestEveryTableHasTenantSecurity(t *testing.T) {
	if names := testdb.TablesWithoutTenantSecurity(t, testdb.New(t)); len(names) > 0 {
		t.Errorf("tables without tenant_id in the key or forced row security: %v", names)
	}
}

// TestTenantSecurityCheckWorks makes sure that the check above notices a table that breaks the rule.
func TestTenantSecurityCheckWorks(t *testing.T) {
	urls := testdb.New(t)
	conn, err := pgx.Connect(context.Background(), urls.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(context.Background(), "CREATE TABLE forgotten (id int PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	if names := testdb.TablesWithoutTenantSecurity(t, urls); len(names) != 1 || names[0] != "forgotten" {
		t.Errorf("got %v, want only the table without tenant security", names)
	}
}
