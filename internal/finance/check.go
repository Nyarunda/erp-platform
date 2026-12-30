package finance

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// CheckLedger compares the period balances of every client with the ledger, and looks for batches
// that do not balance. It needs the owner connection to the directory. Each difference is a line of
// text. A client that cannot be checked is an error, and the others are still checked.
func CheckLedger(ctx context.Context, directoryURL string) (differences []string, err error) {
	clients, err := database.ListClients(ctx, directoryURL)
	if err != nil {
		return nil, err
	}
	db, err := database.OpenClientsAsOwner(ctx, directoryURL)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var failed []error
	for _, c := range clients {
		if !c.Ready {
			continue
		}
		err := db.InTenant(ctx, c.TenantID, func(tx pgx.Tx) error {
			rows, err := financedb.New(tx).ListLedgerDifferences(ctx)
			for _, r := range rows {
				differences = append(differences, fmt.Sprintf("%s, company %s: %s differs by %s", c.Code, r.Code, r.What, r.Difference))
			}
			return err
		})
		if err != nil {
			failed = append(failed, fmt.Errorf("check the ledger of %s: %w", c.Code, err))
		}
	}
	return differences, errors.Join(failed...)
}
