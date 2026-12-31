package platform

import (
	"context"
	"database/sql"

	"leafen.org/leafen/internal/nothingdone"
)

// recordsFile is platform.db as the platform writes it: a change made, or
// begun, is noted as done by whose request it is, and one the file isn't free
// for in time says so of it (nothingdone), so that the screen asks again where
// nothing was done before.
type recordsFile struct{ *sql.DB }

// ExecContext makes a change of one statement.
func (file *recordsFile) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	result, err := file.DB.ExecContext(ctx, query, args...)
	return result, changedBy(ctx, err)
}

// BeginTx starts a change of several statements.
func (file *recordsFile) BeginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error) {
	tx, err := file.DB.BeginTx(ctx, options)
	return tx, changedBy(ctx, err)
}

// whole is the file as what isn't asked for by a request writes it, nil while it isn't open.
func (file *recordsFile) whole() *sql.DB {
	if file == nil {
		return nil
	}
	return file.DB
}

func changedBy(ctx context.Context, err error) error {
	if err == nil {
		nothingdone.Did(ctx)
	}
	return nothingdone.Held(ctx, err, false)
}
