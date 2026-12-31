package app

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server opens its databases with SQLite's defense on (_defensive, as
// PocketBase does): no statement, however it came to be run, changes the text
// SQLite keeps of the schema or anything else that could leave a file that
// doesn't open. One migration changes such text (time_order_checks_schema.go).
// It is the only time the defense is off: for the data's write connection
// alone, while the migrations it is among are applied, before the server
// serves anyone. Whether it is among them is read with the defense on, and a
// new data folder, which is made as that migration leaves one, never has it
// off. As they end, however they do, the connection is closed, and the one the
// server goes on with is asked whether the defense is on: until it says so,
// the data isn't written at all.

const (
	sqliteDefenseOn  = "&_defensive=1"
	sqliteDefenseOff = "&_defensive=0"
	// defenseProofWait is how long the write connection is waited for to be asked.
	defenseProofWait = 30 * time.Second
)

// changesTableTexts says whether applying the pending migrations changes the
// text SQLite keeps of a table; fresh is a new data folder.
func changesTableTexts(app core.App, pending []productMigration, fresh bool) (bool, error) {
	among := func(pending []productMigration) bool {
		return slices.ContainsFunc(pending, func(migration productMigration) bool { return migration.version == nativeTimeOrderChecksVersion })
	}
	if !fresh || !among(pending) {
		return among(pending), nil
	}
	held, err := schemaFreshBaselineTakes(app, pending)
	return among(pending[held:]), err
}

// withTableTextsOpen runs what changes the text SQLite keeps of the schema,
// with the write connection's defense off until it ends.
func withTableTextsOpen(app core.App, run func() error) error {
	gate := writeConnectionGateOf(app)
	if gate == nil {
		// Not a connection of the server's own: its defense stays, and SQLite refuses the change.
		return run()
	}
	return gate.withoutDefense(run)
}

func (gate *writeConnectionGate) withoutDefense(run func() error) (err error) {
	defended := gate.opener
	if !strings.Contains(defended.dsn, sqliteDefenseOn) {
		return errors.New("the write connection isn't opened with SQLite's defense on")
	}
	open, err := newStatementCachingConnector(strings.Replace(defended.dsn, sqliteDefenseOn, sqliteDefenseOff, 1), defended.size)
	if err != nil {
		return err
	}
	defer func() {
		// However it ends, before it began too: until the new connection says
		// its defense is on, no one is lent it.
		closed := gate.openAnew(defended, true)
		if closed == nil {
			closed = gate.proveDefense()
		}
		if closed != nil {
			err = errors.Join(err, fmt.Errorf("the data isn't opened: %w", closed))
		}
	}()
	// The pool keeps no connection of its own past its holder's turn.
	gate.db.SetMaxIdleConns(0)
	if err := gate.openAnew(open, false); err != nil {
		return err
	}
	return run()
}

var errDefenseUnproved = errors.New("leafen: the write connection wasn't found with SQLite's defense on")

// openAnew closes the write connection, which no one holds, and has the next
// opened by opener; unproved has it lent to no one before proveDefense. Held
// by someone it is an error: an unproved one is opened so all the same, once
// they give theirs back, and one without its defense isn't opened at all.
func (gate *writeConnectionGate) openAnew(opener *statementCachingConnector, unproved bool) error {
	gate.mu.Lock()
	conn, held := gate.conn, gate.held
	if !held || unproved {
		gate.opener, gate.unproved = opener, unproved
	}
	if !held {
		gate.conn = nil
	} else if unproved && gate.holder != nil {
		gate.holder.bad = true // closed as it is given back
	}
	gate.mu.Unlock()
	if held {
		return errors.New("the write connection is in use and could not be closed")
	}
	if conn != nil {
		return conn.Close()
	}
	return nil
}

// proveDefense opens the write connection and asks SQLite to have the schema's
// text writable: with the defense on it stays as it was. Only then is the
// connection lent again.
func (gate *writeConnectionGate) proveDefense() error {
	conn, err := gate.opener.open()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defenseProofWait)
	defer cancel()
	writable, err := conn.schemaTextWritable(ctx)
	if err == nil && writable {
		err = errDefenseUnproved
	}
	if err == nil {
		err = besideServerAsksOften(conn)
	}
	if err != nil {
		_ = conn.Close()
		return err
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.conn, gate.unproved = conn, false
	return nil
}

// schemaTextWritable says whether SQLite takes the asking to have the
// schema's text writable on this connection, and has it not so again.
func (conn *statementCachingConn) schemaTextWritable(ctx context.Context) (bool, error) {
	if _, err := conn.ExecContext(ctx, "PRAGMA writable_schema = ON", nil); err != nil {
		return false, err
	}
	rows, err := conn.QueryContext(ctx, "PRAGMA writable_schema", nil)
	if err != nil {
		return false, err
	}
	said := make([]driver.Value, len(rows.Columns()))
	if err := errors.Join(rows.Next(said), rows.Close()); err != nil {
		return false, err
	}
	if len(said) == 1 && said[0] == int64(0) {
		return false, nil
	}
	_, err = conn.ExecContext(ctx, "PRAGMA writable_schema = OFF", nil)
	return true, err
}
