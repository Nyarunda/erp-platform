package finance

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"

	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

var ctx = context.Background()

// setup makes a client with the branches MSA and NBO, the group COAST and the product LOANS.
func setup(t *testing.T) (*database.DB, map[string]int32) {
	t.Helper()
	urls := testdb.New(t)
	conn, err := pgx.Connect(ctx, urls.Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `
		INSERT INTO tenants (tenant_id, code, name) VALUES (1, 'alpha', 'Alpha');
		INSERT INTO dimensions (tenant_id, code, name) SELECT 1, d, d FROM unnest(ARRAY['BRANCH', 'PRODUCT']) d;
		INSERT INTO dimension_values (tenant_id, dimension_id, code, name, is_group)
		  SELECT 1, dimension_id, v, v, v = 'COAST' FROM dimensions, unnest(ARRAY['MSA', 'NBO', 'COAST', 'LOANS']) v
		  WHERE (v = 'LOANS') = (code = 'PRODUCT')`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := conn.Query(ctx, "SELECT code, value_id FROM dimension_values")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]int32{}
	var code string
	var id int32
	if _, err := pgx.ForEachRow(rows, []any{&code, &id}, func() error { values[code] = id; return nil }); err != nil {
		t.Fatal(err)
	}
	return testdb.Open(t, urls, "12"), values
}

func dimensionSet(db *database.DB, tenant int32, values ...int32) (id int64, err error) {
	err = db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT get_dimension_set($1)", append([]int32{}, values...)).Scan(&id)
	})
	return id, err
}

func TestDimensionSets(t *testing.T) {
	db, v := setup(t)
	branch, product := v["MSA"], v["LOANS"]
	want, err := dimensionSet(db, 1, branch, product)
	if err != nil {
		t.Fatal(err)
	}
	for name, values := range map[string][]int32{"again": {branch, product}, "in another order": {product, branch}, "with a repeat": {branch, product, branch}} {
		if got, err := dimensionSet(db, 1, values...); err != nil || got != want {
			t.Errorf("%s: got %d, %v, want %d", name, got, err, want)
		}
	}
	ids := []int64{want}
	for name, values := range map[string][]int32{"one value": {branch}, "another branch": {v["NBO"], product}, "no values": {}} {
		got, err := dimensionSet(db, 1, values...)
		if err != nil || slices.Contains(ids, got) {
			t.Errorf("%s: got %d, %v", name, got, err)
		}
		ids = append(ids, got)
	}
	for name, values := range map[string][]int32{
		"a group": {v["COAST"]}, "unknown": {9999},
		"two branches": {branch, v["NBO"]},
	} {
		if id, err := dimensionSet(db, 1, values...); err == nil {
			t.Errorf("%s: got set %d", name, id)
		}
	}
	// The second safeguard: in the wrong database, a tenant cannot use the values.
	if id, err := dimensionSet(db, 2, branch); err == nil {
		t.Errorf("another client's value: got set %d", id)
	}
	if err := db.InTenant(ctx, 1, func(tx pgx.Tx) error {
		var values []int32
		err := tx.QueryRow(ctx, "SELECT array_agg(value_id ORDER BY value_id) FROM dimension_set_entries WHERE dimension_set_id = $1", want).Scan(&values)
		if !slices.Equal(values, []int32{min(branch, product), max(branch, product)}) {
			t.Errorf("the set holds %v", values)
		}
		return err
	}); err != nil {
		t.Error(err)
	}

	for sql, reason := range map[string]string{
		"INSERT INTO dimension_sets (tenant_id, value_ids) VALUES (1, '{5}')": "permission denied",
		"UPDATE dimension_set_entries SET value_id = 1":                       "permission denied",
		"DELETE FROM dimension_set_entries":                                   "permission denied",
		"DELETE FROM dimension_sets":                                          "permission denied",
		"UPDATE dimension_values SET is_group = true WHERE code = 'MSA'":      "dimension_set_entries_value",
		"DELETE FROM dimension_values WHERE code = 'MSA'":                     "dimension_set_entries_value",
	} {
		err := db.InTenant(ctx, 1, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql); return err })
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: got %v", sql, err)
		}
	}
}

func TestDimensionSetsAtOnce(t *testing.T) {
	db, v := setup(t)
	for range 20 {
		if err := db.InTenant(ctx, 1, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO dimension_values (tenant_id, dimension_id, code, name, is_group) SELECT 1, dimension_id, 'B' || (SELECT count(*) FROM dimension_values), 'x', false FROM dimensions WHERE code = 'BRANCH'")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		var branch int32
		if err := db.InTenant(ctx, 1, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT max(value_id) FROM dimension_values").Scan(&branch)
		}); err != nil {
			t.Fatal(err)
		}
		ids := make([]int64, 12)
		var group errgroup.Group
		for i := range ids {
			group.Go(func() (err error) { ids[i], err = dimensionSet(db, 1, v["LOANS"], branch); return err })
		}
		if err := group.Wait(); err != nil {
			t.Fatal(err)
		}
		if slices.Min(ids) != slices.Max(ids) {
			t.Fatalf("one combination got several sets: %v", ids)
		}
	}
}
