package access

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// The other modules use these to work inside a session.

// Context is the context of the request.
func (s *Session) Context() context.Context { return s.ctx }

// Tx is the transaction of the request. It sees the user's tenant only.
func (s *Session) Tx() pgx.Tx { return s.tx }

// Record adds to the activity records.
func (s *Session) Record(action, format string, values ...any) error {
	return s.record(action, format, values...)
}

// Refuse makes an answer that the user may read.
func Refuse(reason Reason, format string, values ...any) error {
	return refuse(reason, format, values...)
}

// CleanName trims a name and checks it.
func CleanName(name string) (string, error) { return cleanName(name) }
