package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the server reads of a page on its own — the page's search entry, its
// reminders and mentions, a reminder's or a notice's line — it doesn't read
// from a text document stored larger than ygoDocumentHeldMost: read whole, a
// document takes about seven times its stored size, and two of those works
// reading a page of 33 million characters (35 MB stored) as a server of
// 512 MiB started took it past its memory, at each start again
// (2026-12-22). Such a page is found by its title and its sub-pages'
// titles, marked partial, its reminders and mentions stay as they were made
// before, and the lines go without its words; a person opening it, or the
// server given more memory, reads it as any other. A database page's body
// and a template's are kept to it as a page's is: the item is found by all
// but its body's text (appendSearchRowPageBody), and an export holding it
// stops, saying so (workspaceExportRowPageWithinReach).

// ygoDocumentHeldMost is the largest stored text document the server takes
// whole on its own: a sixteenth of the memory it plans for (32 MiB on
// 512 MiB, 128 MiB on 2 GiB), never under 4 MiB — as large as a workspace
// moving in may bring.
func ygoDocumentHeldMost() int64 {
	limit, _ := serverMemoryLimit()
	return max(limit/16, workspaceImportArchiveDirectBytes/2)
}

// ygoDocumentBeyondReach says whether a page's stored document — its
// snapshot and the updates after it — is larger than the server takes whole
// on its own; false for one not stored.
func ygoDocumentBeyondReach(app core.App, stream ygoStreamTables, room string) (bool, error) {
	stored, err := ygoDocumentStoredBytes(app, stream, room)
	return err == nil && stored > ygoDocumentHeldMost(), err
}

// ygoDocumentStoredBytes is how large a page's stored document is, its
// snapshot and the updates after it; 0 for one not stored.
func ygoDocumentStoredBytes(app core.App, stream ygoStreamTables, room string) (int64, error) {
	var stored int64
	err := app.DB().NewQuery(`
		SELECT LENGTH([[stored]].[[state]]) + [[head]].[[pending_bytes]]
		FROM {{` + stream.head + `}} [[head]] JOIN {{` + stream.states + `}} [[stored]] USING ([[room]])
		WHERE [[head]].[[room]] = {:room}
	`).Bind(dbx.Params{"room": room}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return stored, err
}
