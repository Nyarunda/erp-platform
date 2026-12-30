package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nyarunda/erp-platform/db"
)

// Client is one line of the directory.
type Client struct {
	TenantID int32
	Code     string
	Database string // empty when creating it did not get that far
	Ready    bool
}

// ErrCodeTaken means that another tenant has the code.
var ErrCodeTaken = errors.New("another organisation has this code")

// setupLock keeps commands that create or update databases from working at the same time.
const setupLock = 7303

// MigrateAll updates the directory and the database of every client. One failure does not stop
// the others; the error names every client that failed.
func MigrateAll(ctx context.Context, directoryURL string) error {
	applied, err := migrate(ctx, directoryURL, db.Directory(), directoryVersions)
	if err != nil {
		return fmt.Errorf("directory: %w", err)
	}
	slog.Info("the directory is up to date", "applied", applied)
	return withSetupLock(ctx, directoryURL, func(conn *pgx.Conn) error {
		clients, err := listClients(ctx, conn)
		if err != nil {
			return err
		}
		var failed []error
		for _, c := range clients {
			if !c.Ready {
				slog.Warn("skipped an organisation that was not finished; run create-tenant for it again", "code", c.Code)
				continue
			}
			address, err := withDatabase(directoryURL, c.Database)
			if err == nil {
				applied, err = Migrate(ctx, address, db.Migrations())
			}
			if err != nil {
				failed = append(failed, fmt.Errorf("organisation %s, database %s: %w", c.Code, c.Database, err))
				continue
			}
			slog.Info("a client's database is up to date", "code", c.Code, "database", c.Database, "applied", applied)
		}
		return errors.Join(failed...)
	})
}

// CreateClient makes the database of a new tenant. fill adds the first rows. The tenant can be
// used only when everything has worked. After a failure, calling it again starts afresh.
func CreateClient(ctx context.Context, directoryURL, code string, fill func(client *DB, tenantID int32) error) error {
	return withSetupLock(ctx, directoryURL, func(conn *pgx.Conn) error {
		var id int32
		var ready bool
		err := conn.QueryRow(ctx, "SELECT tenant_id, is_ready FROM clients WHERE code = $1", code).Scan(&id, &ready)
		if errors.Is(err, pgx.ErrNoRows) {
			err = conn.QueryRow(ctx, "INSERT INTO clients (code) VALUES ($1) RETURNING tenant_id", code).Scan(&id)
		}
		if err != nil {
			return fmt.Errorf("add the client to the directory: %w", err)
		}
		if ready {
			return ErrCodeTaken
		}

		name := clientDatabase(conn.Config().Database, id)
		quoted := pgx.Identifier{name}.Sanitize()
		// Nobody has used a database that was never ready, so an unfinished one can go.
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+quoted); err != nil {
			return fmt.Errorf("remove the unfinished database %s: %w", name, err)
		}
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+quoted+" TEMPLATE template0"); err != nil {
			return fmt.Errorf("create the database %s: %w", name, err)
		}
		address, err := withDatabase(directoryURL, name)
		if err != nil {
			return err
		}
		if _, err := Migrate(ctx, address, db.Migrations()); err != nil {
			return err
		}
		if err := fillClient(ctx, address, id, fill); err != nil {
			return err
		}
		_, err = conn.Exec(ctx, "UPDATE clients SET database_name = $1, is_ready = true WHERE tenant_id = $2", name, id)
		if err != nil {
			return fmt.Errorf("mark the client as ready: %w", err)
		}
		return nil
	})
}

func fillClient(ctx context.Context, address string, id int32, fill func(*DB, int32) error) error {
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return fmt.Errorf("connect to the new database: %w", err)
	}
	defer pool.Close()
	return fill(&DB{pool: pool}, id)
}

// ListClients reads the directory with the owner role.
func ListClients(ctx context.Context, directoryURL string) ([]Client, error) {
	conn, err := pgx.Connect(ctx, directoryURL)
	if err != nil {
		return nil, fmt.Errorf("connect to the directory: %w", err)
	}
	defer conn.Close(ctx)
	return listClients(ctx, conn)
}

func listClients(ctx context.Context, conn *pgx.Conn) ([]Client, error) {
	rows, _ := conn.Query(ctx, "SELECT tenant_id, code, coalesce(database_name, ''), is_ready FROM clients ORDER BY tenant_id")
	clients, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Client])
	if err != nil {
		return nil, fmt.Errorf("read the directory: %w", err)
	}
	return clients, nil
}

func withSetupLock(ctx context.Context, directoryURL string, work func(*pgx.Conn) error) error {
	conn, err := pgx.Connect(ctx, directoryURL)
	if err != nil {
		return fmt.Errorf("connect to the directory: %w", err)
	}
	defer conn.Close(ctx) // this also gives the lock back
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", setupLock); err != nil {
		return fmt.Errorf("wait for other commands: %w", err)
	}
	return work(conn)
}

// withDatabase changes the database in a connection address.
func withDatabase(address, name string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", errors.New("the database address must look like postgres://user:password@host:port/database")
	}
	u.Path = "/" + name
	return u.String(), nil
}
