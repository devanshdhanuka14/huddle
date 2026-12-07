// server/internal/store/tx.go
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

// InTx runs fn inside one database transaction.
// If fn returns an error, everything it did is rolled back; otherwise it is committed.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *db.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) // safety net: does nothing if Commit already succeeded

	if err := fn(db.New(tx)); err != nil {
		return err // the deferred Rollback undoes everything fn did
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}