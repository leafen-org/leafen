package app

import (
	"context"
	"database/sql/driver"
)

// writeConnectionStatement is a statement prepared on the write connection,
// run as its holder runs the rest (statementContext).
type writeConnectionStatement struct {
	driver.Stmt
	holder *writeConnectionHolder
	query  string
	writes bool
}

func (stmt *writeConnectionStatement) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	execer, ok := stmt.Stmt.(driver.StmtExecContext)
	if !ok {
		return stmt.Stmt.Exec(statementValues(args)) //nolint:staticcheck // a driver without contexts
	}
	ctx = stmt.holder.statementContext(ctx)
	result, err := onceFree(stmt.holder, ctx, func() (driver.Result, error) { return execer.ExecContext(ctx, args) })
	stmt.holder.ran(stmt.writes, result, err)
	return result, stmt.holder.noted(err)
}

func (stmt *writeConnectionStatement) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	queryer, ok := stmt.Stmt.(driver.StmtQueryContext)
	if !ok {
		return stmt.Stmt.Query(statementValues(args)) //nolint:staticcheck // a driver without contexts
	}
	ctx = stmt.holder.statementContext(ctx)
	rows, err := onceFree(stmt.holder, ctx, func() (driver.Rows, error) { return queryer.QueryContext(ctx, args) })
	stmt.holder.asked(stmt.query, stmt.writes, err)
	return rows, stmt.holder.noted(err)
}

func statementValues(args []driver.NamedValue) []driver.Value {
	values := make([]driver.Value, len(args))
	for index, arg := range args {
		values[index] = arg.Value
	}
	return values
}
