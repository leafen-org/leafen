package v3

import (
	"context"
	"database/sql"
)

// prepared is a transaction that makes each of its statements once and runs
// it again each time it comes: SQLite took longer to read the two dozen
// statements a new file is written with than to run them, and an import
// writes many files in one transaction. What reads many rows is made anew
// each time, as one may still be reading when it runs again.
type prepared struct {
	*sql.Tx
	made map[string]*sql.Stmt
}

func (tx *prepared) statement(ctx context.Context, query string) (*sql.Stmt, error) {
	if held := tx.made[query]; held != nil {
		return held, nil
	}
	made, err := tx.PrepareContext(ctx, query)
	if err == nil {
		tx.made[query] = made
	}
	return made, err
}

func (tx *prepared) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	made, err := tx.statement(ctx, query)
	if err != nil {
		return nil, err
	}
	return made.ExecContext(ctx, args...)
}

func (tx *prepared) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	made, err := tx.statement(ctx, query)
	if err != nil {
		// The same query made anew says the same error where its row is read.
		return tx.Tx.QueryRowContext(ctx, query, args...)
	}
	return made.QueryRowContext(ctx, args...)
}
