package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/config"
	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/finance"
)

func newKey() error {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails
	fmt.Println(base64.StdEncoding.EncodeToString(key))
	return nil
}

func listTenants(ctx context.Context) error {
	url, err := config.OwnerDatabaseURL()
	if err != nil {
		return err
	}
	clients, err := database.ListClients(ctx, url)
	if err != nil {
		return err
	}
	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "CODE\tDATABASE\tSTATE")
	for _, c := range clients {
		state := "ready"
		if !c.Ready {
			state = "not finished; run create-tenant again"
		}
		fmt.Fprintf(table, "%s\t%s\t%s\n", c.Code, c.Database, state)
	}
	return table.Flush()
}

// checkLedger fails when anything is wrong, so that whatever runs it every night can raise an alert.
func checkLedger(ctx context.Context) error {
	url, err := config.OwnerDatabaseURL()
	if err != nil {
		return err
	}
	differences, err := finance.CheckLedger(ctx, url)
	for _, d := range differences {
		fmt.Println(d)
	}
	if err != nil {
		return err
	}
	if len(differences) > 0 {
		return errors.New("the ledger and its balances do not agree")
	}
	fmt.Println("Every balance agrees with the ledger.")
	return nil
}

func createTenant(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("create-tenant", flag.ContinueOnError)
	code := flags.String("code", "", "short organisation `code`, typed at sign-in, such as demo")
	name := flags.String("name", "", "organisation `name`")
	adminName := flags.String("admin-name", "", "`name` of the first administrator")
	adminEmail := flags.String("admin-email", "", "`email` of the first administrator")
	return withLink(ctx, flags, args, func(url string) (string, error) {
		return access.CreateTenant(ctx, url, *code, *name, *adminName, *adminEmail)
	})
}

func resetSignIn(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("reset-sign-in", flag.ContinueOnError)
	code := flags.String("code", "", "organisation `code`")
	email := flags.String("email", "", "the user's `email`")
	return withLink(ctx, flags, args, func(url string) (string, error) {
		db, err := database.OpenClientsAsOwner(ctx, url)
		if err != nil {
			return "", err
		}
		defer db.Close()
		return access.ResetFromServer(ctx, db, *code, *email)
	})
}

// withLink runs a command as the owner role and prints the set-up link that it returns.
func withLink(ctx context.Context, flags *flag.FlagSet, args []string, work func(directoryURL string) (string, error)) error {
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("%q is not expected; put names with spaces in quotes", flags.Arg(0))
	}
	url, err := config.OwnerDatabaseURL()
	if err != nil {
		return err
	}
	token, err := work(url)
	if err != nil {
		return err
	}
	fmt.Println("Give this link to the user. It works once, for 72 hours:")
	fmt.Println(config.PublicAddress() + "/set-up#" + token)
	return nil
}
