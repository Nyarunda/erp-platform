// Package database opens the shared connections and guards how tenant data is reached.
package database

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrUnsafeRole means the role could read every tenant's rows or change the ledger.
var ErrUnsafeRole = errors.New("the server's database role is a superuser, bypasses row security or owns tables; use erp_app")

// DB is the server's shared database access. The pool stays private, so that
// tenant data can only be reached through InTenant.
type DB struct {
	pool *pgxpool.Pool
}

// Open connects and refuses a role that is not limited by row security.
func Open(ctx context.Context, url string) (*DB, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	if err := checkRole(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool}, nil
}

// Close closes all connections.
func (d *DB) Close() { d.pool.Close() }

// Ping reports whether the database answers.
func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

// InTenant runs work in one transaction for one tenant. The setting ends with the
// transaction, so it cannot reach the next request that uses the connection.
func (d *DB) InTenant(ctx context.Context, tenantID int32, work func(pgx.Tx) error) error {
	if tenantID <= 0 {
		return fmt.Errorf("invalid tenant %d", tenantID)
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", strconv.Itoa(int(tenantID)))
		if err != nil {
			return fmt.Errorf("set the tenant: %w", err)
		}
		return work(tx)
	})
}

func checkRole(ctx context.Context, pool *pgxpool.Pool) error {
	var unsafe bool
	// pg_has_role also covers a role that is a member of the owner.
	err := pool.QueryRow(ctx, `
		SELECT r.rolsuper OR r.rolbypassrls OR EXISTS (
		  SELECT FROM pg_class c
		  WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
		    AND pg_has_role(r.oid, c.relowner, 'MEMBER'))
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&unsafe)
	if err != nil {
		return fmt.Errorf("check the database role: %w", err)
	}
	if unsafe {
		return ErrUnsafeRole
	}
	return nil
}
