package database

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/nyarunda/erp-platform/db"
)

const (
	// maxBusy is how many transactions run at once over all clients. Connections are kept for the
	// next request up to maxKept. So there are never more than maxBusy + maxKept, which fits
	// PostgreSQL's usual limit of 100.
	maxBusy       = 30
	maxKept       = 50
	maxForClient  = 8
	spareTime     = time.Minute
	spareCheckGap = 15 * time.Second
	connectTime   = 5 * time.Second
)

var (
	// ErrNoTenant means that the directory has no such client, or that it is not ready.
	ErrNoTenant = errors.New("there is no such tenant")
	// ErrBehind means that the client's database is older than the program.
	ErrBehind = errors.New(`the client's database is not up to date; run "erp migrate"`)
	// ErrWrongDatabase means that the directory leads to a database of another client.
	ErrWrongDatabase = errors.New("the database does not belong to this tenant")
)

// Clients opens the database of each client. The directory database says which one that is.
type Clients struct {
	directory *pgxpool.Pool
	asOwner   bool
	version   int64         // the newest migration in this program
	busy      chan struct{} // one place for each running transaction
	connected atomic.Int64  // open connections to clients' databases

	mu      sync.Mutex
	open    map[int32]*clientDB
	opening map[int32]chan struct{} // closed when the attempt has ended
}

// clientDB has one place for each of the client's transactions, so that one busy client cannot
// take every place in Clients.busy while it waits for its own connections.
type clientDB struct {
	*DB
	places chan struct{}
}

// OpenClients connects to the directory for the server. It refuses a role that is not limited
// by row security, there and in every client's database.
func OpenClients(ctx context.Context, directoryURL string) (*Clients, error) {
	return openClients(ctx, directoryURL, false)
}

// OpenClientsAsOwner connects as the owner role, for commands on the server only. Row security
// still applies, because it is forced on the owner.
func OpenClientsAsOwner(ctx context.Context, directoryURL string) (*Clients, error) {
	return openClients(ctx, directoryURL, true)
}

func openClients(ctx context.Context, directoryURL string, asOwner bool) (*Clients, error) {
	version, err := newestVersion()
	if err != nil {
		return nil, err
	}
	directory, err := pgxpool.New(ctx, directoryURL)
	if err != nil {
		return nil, fmt.Errorf("connect to the directory: %w", err)
	}
	if !asOwner {
		if err := checkRole(ctx, directory); err != nil {
			directory.Close()
			return nil, err
		}
	}
	return &Clients{
		directory: directory,
		asOwner:   asOwner,
		version:   version,
		busy:      make(chan struct{}, maxBusy),
		open:      map[int32]*clientDB{},
		opening:   map[int32]chan struct{}{},
	}, nil
}

// Close closes all connections.
func (c *Clients) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, client := range c.open {
		client.Close()
	}
	clear(c.open)
	c.directory.Close()
}

// Ping reports whether the directory answers. One client's database being down does not count.
func (c *Clients) Ping(ctx context.Context) error { return c.directory.Ping(ctx) }

// TenantByCode finds the tenant that a person signs in to, or returns 0.
func (c *Clients) TenantByCode(ctx context.Context, code string) (int32, error) {
	var id int32
	err := c.directory.QueryRow(ctx, "SELECT tenant_id FROM clients WHERE code = $1 AND is_ready", code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find the tenant: %w", err)
	}
	return id, nil
}

// Tenants lists the tenants whose databases are ready.
func (c *Clients) Tenants(ctx context.Context) ([]int32, error) {
	rows, _ := c.directory.Query(ctx, "SELECT tenant_id FROM clients WHERE is_ready ORDER BY tenant_id")
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[int32])
	if err != nil {
		return nil, fmt.Errorf("list the tenants: %w", err)
	}
	return tenants, nil
}

// InTenant runs work in one transaction in the tenant's own database.
func (c *Clients) InTenant(ctx context.Context, tenantID int32, work func(pgx.Tx) error) error {
	client, err := c.client(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, places := range []chan struct{}{client.places, c.busy} {
		leave, err := enter(ctx, places)
		if err != nil {
			return err
		}
		defer leave()
	}
	return client.InTenant(ctx, tenantID, work)
}

func enter(ctx context.Context, places chan struct{}) (leave func(), err error) {
	select {
	case places <- struct{}{}:
		return func() { <-places }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// client returns the tenant's open database, or opens it. Requests that arrive meanwhile wait
// for the first one, so that a client's first users do not all open it at once.
func (c *Clients) client(ctx context.Context, tenantID int32) (*clientDB, error) {
	for {
		c.mu.Lock()
		if client := c.open[tenantID]; client != nil {
			c.mu.Unlock()
			return client, nil
		}
		attempt := c.opening[tenantID]
		if attempt == nil {
			break // this request opens it, and still holds the lock
		}
		c.mu.Unlock()
		select {
		case <-attempt: // look again; if it failed, the next request tries for itself
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	attempt := make(chan struct{})
	c.opening[tenantID] = attempt
	c.mu.Unlock()

	client, err := c.openClient(ctx, tenantID)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.open[tenantID] = client
	}
	delete(c.opening, tenantID)
	close(attempt)
	return client, err
}

// openClient finds, connects and checks. A database that fails is not kept, so it works as soon
// as it is repaired.
func (c *Clients) openClient(ctx context.Context, tenantID int32) (*clientDB, error) {
	var name string
	err := c.directory.QueryRow(ctx, "SELECT database_name FROM clients WHERE tenant_id = $1 AND is_ready", tenantID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoTenant
	}
	if err != nil {
		return nil, fmt.Errorf("find the tenant's database: %w", err)
	}
	leave, err := enter(ctx, c.busy)
	if err != nil {
		return nil, err
	}
	defer leave()
	client, err := c.connect(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := c.check(ctx, client.DB, tenantID); err != nil {
		client.Close()
		return nil, fmt.Errorf("database %s: %w", name, err)
	}
	return client, nil
}

func (c *Clients) connect(ctx context.Context, name string) (*clientDB, error) {
	settings := c.directory.Config()
	settings.ConnConfig.Database = name
	settings.ConnConfig.ConnectTimeout = connectTime // a database that hangs must not hold requests
	settings.MaxConns = maxForClient
	settings.MinConns, settings.MinIdleConns = 0, 0
	settings.MaxConnIdleTime = spareTime
	settings.HealthCheckPeriod = spareCheckGap
	settings.AfterConnect = func(context.Context, *pgx.Conn) error { c.connected.Add(1); return nil }
	settings.BeforeClose = func(*pgx.Conn) { c.connected.Add(-1) }
	settings.AfterRelease = func(*pgx.Conn) bool { return c.connected.Load() <= maxKept }
	pool, err := pgxpool.NewWithConfig(ctx, settings)
	if err != nil {
		return nil, fmt.Errorf("connect to database %s: %w", name, err)
	}
	return &clientDB{&DB{pool: pool}, make(chan struct{}, maxForClient)}, nil
}

func (c *Clients) check(ctx context.Context, client *DB, tenantID int32) error {
	if !c.asOwner {
		if err := checkRole(ctx, client.pool); err != nil {
			return err
		}
	}
	return client.InTenant(ctx, tenantID, func(tx pgx.Tx) error {
		var upToDate, belongs bool
		// The last row for a migration says whether it is applied now.
		err := tx.QueryRow(ctx, `SELECT coalesce((SELECT is_applied FROM goose_db_version
			WHERE version_id = $1 ORDER BY id DESC LIMIT 1), false)`, c.version).Scan(&upToDate)
		if err != nil {
			return err
		}
		if !upToDate {
			return ErrBehind
		}
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM tenants)").Scan(&belongs); err != nil {
			return err
		}
		if !belongs {
			return ErrWrongDatabase
		}
		return nil
	})
}

// newestVersion is the number of the newest migration for clients' databases.
func newestVersion() (int64, error) {
	files, err := fs.Glob(db.Migrations(), "*.sql")
	if err != nil {
		return 0, fmt.Errorf("list the migrations: %w", err)
	}
	var newest int64
	for _, file := range files {
		version, err := goose.NumericComponent(file)
		if err != nil {
			return 0, fmt.Errorf("read the migrations: %w", err)
		}
		newest = max(newest, version)
	}
	return newest, nil
}

// clientDatabase names a client's database after the directory, so that several systems can
// share one PostgreSQL server.
func clientDatabase(directory string, tenantID int32) string {
	return directory + "_client_" + strconv.Itoa(int(tenantID))
}
