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

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/config"
	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/server"
	"github.com/nyarunda/erp-platform/web"
)

const usage = `Usage:
  erp migrate          update the directory and every client's database
  erp serve            start the server
  erp new-key          make a value for ERP_SECRET_KEY
  erp list-tenants     show each organisation and its database
  erp check-ledger     compare the balances of every organisation with its ledger entries
  erp create-tenant    add an organisation with its own database, and print a link for its administrator
  erp reset-sign-in    print a new link for a user, when no administrator can

Add -h after a command to see its settings.`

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
	if len(args) == 0 {
		return errors.New(usage)
	}
	command, args := args[0], args[1:]
	switch command {
	case "create-tenant":
		return createTenant(ctx, args)
	case "reset-sign-in":
		return resetSignIn(ctx, args)
	}
	if len(args) != 0 {
		return errors.New(usage)
	}
	switch command {
	case "list-tenants":
		return listTenants(ctx)
	case "check-ledger":
		return checkLedger(ctx)
	case "new-key":
		return newKey()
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
	return database.MigrateAll(ctx, url)
}

func serve(ctx context.Context) error {
	url, err := config.AppDatabaseURL()
	if err != nil {
		return err
	}
	key, err := config.SecretKey()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	data, err := database.OpenClients(ctx, url)
	if err != nil {
		return err
	}
	defer data.Close()
	users, err := access.New(data, key)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              config.Address(),
		Handler:           server.New(data, users, web.Pages()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("the server is running", "address", srv.Addr)
	reminders := make(chan struct{})
	go func() { defer close(reminders); sendReminders(ctx, users) }()
	defer func() { <-reminders }() // before the databases close

	select {
	case err := <-failed:
		stop()
		return fmt.Errorf("start the server: %w", err)
	case <-ctx.Done():
	}
	// Let requests in progress finish.
	slog.Info("the server is stopping")
	stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(stopCtx)
}

const (
	firstReminders = time.Minute // after the start
	reminderGap    = time.Hour
)

// sendReminders does the hourly work for approvals, until the server stops. Several servers can do
// it side by side.
func sendReminders(ctx context.Context, users *access.Service) {
	next := time.NewTimer(firstReminders)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-next.C:
		}
		err := users.EachTenant(ctx, func(w *access.Background) error { return approval.Remind(w) })
		if err != nil && ctx.Err() == nil {
			slog.Error("some reminders were not sent", "error", err)
		}
		next.Reset(reminderGap)
	}
}
