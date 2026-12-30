package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/config"
	"github.com/nyarunda/erp-platform/internal/database"
)

func newKey() error {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails
	fmt.Println(base64.StdEncoding.EncodeToString(key))
	return nil
}

func createTenant(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("create-tenant", flag.ContinueOnError)
	code := flags.String("code", "", "short organisation `code`, typed at sign-in, such as demo")
	name := flags.String("name", "", "organisation `name`")
	adminName := flags.String("admin-name", "", "`name` of the first administrator")
	adminEmail := flags.String("admin-email", "", "`email` of the first administrator")
	return withLink(ctx, flags, args, func(db *database.DB) (string, error) {
		return access.CreateTenant(ctx, db, *code, *name, *adminName, *adminEmail)
	})
}

func resetSignIn(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("reset-sign-in", flag.ContinueOnError)
	code := flags.String("code", "", "organisation `code`")
	email := flags.String("email", "", "the user's `email`")
	return withLink(ctx, flags, args, func(db *database.DB) (string, error) {
		return access.ResetFromServer(ctx, db, *code, *email)
	})
}

// withLink runs a command as the owner role and prints the set-up link that it returns.
func withLink(ctx context.Context, flags *flag.FlagSet, args []string, work func(*database.DB) (string, error)) error {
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
	db, err := database.OpenAsOwner(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()
	token, err := work(db)
	if err != nil {
		return err
	}
	fmt.Println("Give this link to the user. It works once, for 72 hours:")
	fmt.Println(config.PublicAddress() + "/set-up#" + token)
	return nil
}
