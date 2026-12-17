package app

import (
	"context"
	"path/filepath"
	"strings"

	sqliteDriver "modernc.org/sqlite"
)

// A connection to the data database reads the whole schema as it is set up
// — some four hundred pages, 1.5 MB — at the first of its settings that
// needs it: the driver applies them in name order, so cache_size comes
// before the memory map (sqlite_statement_cache.go) and the pages go
// through the connection's own page cache. They then stayed there, never
// read again, for as long as the connection was open: about 3 MB of each
// connection with the allocator's rounding, held by every connection a
// server keeps open while it sits idle (2026-12-14: 14 of them in a 1 GiB
// container just started). So each connection to the data database gives
// its page cache back once it is set up. What it reads afterwards comes
// through the memory map, a schema read again after a change too, and what
// it writes fills its cache as before.

func init() {
	sqliteDriver.RegisterConnectionHook(releaseSchemaPages)
}

// releaseSchemaPages empties a data connection's page cache once its
// settings are applied; other databases' connections keep theirs.
func releaseSchemaPages(conn sqliteDriver.ExecQuerierContext, dsn string) error {
	path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
	if filepath.Base(path) != dataDatabaseFile {
		return nil
	}
	// Only memory: a connection that keeps the pages works as before.
	_, _ = conn.ExecContext(context.Background(), "PRAGMA shrink_memory", nil)
	return nil
}
