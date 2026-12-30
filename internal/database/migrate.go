package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" driver, which goose needs
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// The directory counts its own versions in another table, so that a client's database can never
// be taken for the directory, or the other way round.
const directoryVersions = "directory_version"

// Migrate applies the missing migrations to one client's database and returns how many it applied.
// A database lock keeps two copies of the program from migrating at once.
func Migrate(ctx context.Context, ownerURL string, files fs.FS) (int, error) {
	return migrate(ctx, ownerURL, files, goose.DefaultTablename)
}

func migrate(ctx context.Context, ownerURL string, files fs.FS, versions string) (int, error) {
	conn, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return 0, fmt.Errorf("connect to the database: %w", err)
	}
	defer conn.Close()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, fmt.Errorf("prepare the migration lock: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files, goose.WithSessionLocker(locker), goose.WithTableName(versions))
	if err != nil {
		return 0, fmt.Errorf("read the migrations: %w", err)
	}
	applied, err := provider.Up(ctx)
	if err != nil {
		return len(applied), fmt.Errorf("apply the migrations: %w", err)
	}
	return len(applied), nil
}
