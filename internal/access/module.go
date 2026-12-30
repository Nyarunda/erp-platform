package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The other modules use these to work inside a session.

// Work is one transaction in one tenant: a user's session, or the server's own Background work.
type Work interface {
	Context() context.Context
	Tx() pgx.Tx
	Record(action, format string, values ...any) error
}

// Context is the context of the request.
func (s *scope) Context() context.Context { return s.ctx }

// Tx is the transaction of the request. It sees the user's tenant only.
func (s *scope) Tx() pgx.Tx { return s.tx }

// Record adds to the activity records.
func (s *scope) Record(action, format string, values ...any) error {
	return s.record(action, format, values...)
}

// Try does the work and then undoes all of it, also what it recorded. It returns the work's error.
func (s *Session) Try(work func() error) error {
	trial, err := s.tx.Begin(s.ctx) // a savepoint
	if err != nil {
		return err
	}
	recorded := len(s.recorded)
	if err := work(); err != nil {
		return err // the whole request is undone
	}
	s.recorded = s.recorded[:recorded]
	return trial.Rollback(s.ctx)
}

// Refuse makes an answer that the user may read.
func Refuse(reason Reason, format string, values ...any) error {
	return refuse(reason, format, values...)
}

// CleanName trims a name and checks it.
func CleanName(name string) (string, error) { return cleanName(name) }

// Background is work that the server does by itself in one tenant, without a user.
type Background struct{ *scope }

// EachTenant does the work in every tenant, each in its own transaction. A tenant that fails does
// not stop the others.
func (s *Service) EachTenant(ctx context.Context, work func(*Background) error) error {
	tenants, err := s.db.Tenants(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range tenants {
		if err := inTenant(ctx, s.db, id, func(sc *scope) error { return work(&Background{sc}) }); err != nil {
			failed = append(failed, fmt.Errorf("tenant %d: %w", id, err))
		}
	}
	return errors.Join(failed...)
}
