package datafiles

import (
	"context"
	"database/sql"
	"database/sql/driver"

	"modernc.org/sqlite"
)

// OpenDatabase opens a live database, one the server or a command may have open
// beside this process, as sql.Open does, with the files SQLite keeps beside it
// made before each connection (makeBeside). Whatever opens a database of the
// data folder opens it with this, to read it as well: a connection that only
// reads makes the two files too. A copy, which no one else has open, is opened
// with sql.Open, and nothing is left beside it.
func OpenDatabase(dsn string) (*sql.DB, error) {
	connector, err := NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}

// NewConnector is what OpenDatabase opens its connections with, for one that
// keeps something of its own on each.
func NewConnector(dsn string) (driver.Connector, error) {
	opens, err := sqlite.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	return besideConnector{Connector: opens, dsn: dsn}, nil
}

type besideConnector struct {
	driver.Connector
	dsn string
}

// Connect makes the files for every connection, not the first alone: those that
// rest are closed, and the last of them takes the files with it — but the log
// of a file the replica sends from (replica_log.go).
func (connector besideConnector) Connect(ctx context.Context) (driver.Conn, error) {
	makeBeside(connector.dsn)
	conn, err := connector.Connector.Connect(ctx)
	if err == nil && replicaSendsFrom(connector.dsn) {
		// One that can't keep it takes it with it, as before: the replica then
		// sends the whole file at its next start.
		if control, ok := conn.(sqlite.FileControl); ok {
			_, _ = control.FileControlPersistWAL("main", 1)
		}
	}
	return conn, err
}
