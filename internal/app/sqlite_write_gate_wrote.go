package app

import (
	"database/sql/driver"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether anything was written, told without a read: the background's turns
// borrow the write connection to look, some of them every few seconds, so the
// gate counts the holders that changed a row (dataWritten). Work that follows
// what others write asks it first, and reads nothing on a server nothing is
// written on. What another program writes beside the server isn't counted.

// dataWritten is how many times an app's data was written since it started:
// while it stays the same, nothing was.
func dataWritten(app core.App) uint64 {
	gate := writeConnectionGateOf(app)
	if gate == nil {
		return 0
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	return gate.written
}

// statementWrites is whether a statement may change rows. SQLite answers how
// many one that can't changed with what the last that could did.
func statementWrites(query string) bool {
	query = strings.TrimLeft(query, " \t\r\n")
	for _, verb := range []string{"INSERT", "UPDATE", "DELETE", "REPLACE", "WITH", "CREATE", "ALTER", "DROP"} {
		if len(query) > len(verb) && strings.EqualFold(query[:len(verb)], verb) {
			return true
		}
	}
	return false
}

// ran notes what a statement that may change rows did.
func (holder *writeConnectionHolder) ran(writes bool, result driver.Result, err error) {
	if !writes || holder.wrote || err != nil {
		return
	}
	rows, err := result.RowsAffected()
	holder.wrote = err != nil || rows > 0
}

// asked notes one asked for rows: it changed some if it says which (RETURNING).
func (holder *writeConnectionHolder) asked(query string, writes bool, err error) {
	if writes && !holder.wrote && err == nil {
		holder.wrote = strings.Contains(strings.ToUpper(query), "RETURNING")
	}
}
