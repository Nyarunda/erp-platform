// Command erp is the whole product in one file: the server, the pages and the database migrations.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nyarunda/erp-platform/db"
	"github.com/nyarunda/erp-platform/internal/config"
	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/server"
	"github.com/nyarunda/erp-platform/web"
)

const usage = `Usage:
  erp migrate   update the database
  erp serve     start the server`

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "migrate":
		return migrate(ctx)
	case "serve":
		return serve(ctx)
	default:
		return errors.New(usage)
	}
}

func migrate(ctx context.Context) error {
	url, err := config.OwnerDatabaseURL()
	if err != nil {
		return err
	}
	applied, err := database.Migrate(ctx, url, db.Migrations())
	if err != nil {
		return err
	}
	slog.Info("the database is up to date", "applied", applied)
	return nil
}

func serve(ctx context.Context) error {
	url, err := config.AppDatabaseURL()
	if err != nil {
		return err
	}
	data, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer data.Close()

	srv := &http.Server{
		Addr:              config.Address(),
		Handler:           server.New(data, web.Pages()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("the server is running", "address", srv.Addr)

	select {
	case err := <-failed:
		return fmt.Errorf("start the server: %w", err)
	case <-ctx.Done():
	}
	// Let requests in progress finish.
	slog.Info("the server is stopping")
	stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(stopCtx)
}
