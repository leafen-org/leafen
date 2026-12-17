package app

import (
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A statement a transaction runs again and again is prepared once in it
// (2026-10-14: SQLite compiled a database row's write, its triggers
// included, for every row a CSV import wrote — most of the import's time).
// The statements a transaction prepared close when it ends.

var preparedStatements transactionKept[*transactionStatements]

type transactionStatements struct {
	mu      sync.Mutex
	queries map[string]*dbx.Query
}

// preparedQuery is the statement prepared in the transaction app runs in,
// bound afresh by its caller; outside a transaction, a query of its own.
func preparedQuery(app core.App, statement string) *dbx.Query {
	transaction := app.TxInfo()
	if transaction == nil {
		return app.DB().NewQuery(statement)
	}
	statements, known := preparedStatements.find(transaction)
	if !known {
		statements, _ = preparedStatements.keep(transaction, &transactionStatements{queries: map[string]*dbx.Query{}})
		transaction.OnComplete(func(error) error {
			statements.mu.Lock()
			defer statements.mu.Unlock()
			for _, query := range statements.queries {
				_ = query.Close()
			}
			return nil
		})
	}
	statements.mu.Lock()
	defer statements.mu.Unlock()
	query := statements.queries[statement]
	if query != nil {
		return query
	}
	query = app.DB().NewQuery(statement).Prepare()
	if query.LastError != nil {
		return app.DB().NewQuery(statement)
	}
	statements.queries[statement] = query
	return query
}
