package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1083 adds what one Leafen gives another by a link
// (internal/bringin): the links people made and the file each gives
// (take_links.go), what people brought in, with its parts
// (bring_in_routes.go), the signed lists of what Leafen reviewed, what of a page
// came in shut, whose address or value is kept here alone (held_things.go), and
// which pages came from outside and when an agent last read one.
const nativeShareByLinkChecksum = "1fe245f8c61a597f51484945d056be439f3d33d9c9986246f8d3fdedc5e1cfb8"

const (
	takeLinksTable    = "leafen_take_links"
	takeLinkKeptTable = "leafen_take_link_kept"
	bringInsTable     = "leafen_bring_ins"
	bringInPartsTable = "leafen_bring_in_parts"
	sharedListsTable  = "leafen_shared_lists"
	heldThingsTable   = "leafen_held_things"
	broughtPagesTable = "leafen_brought_pages"
	outsideReadsTable = "leafen_outside_reads"
)

// bringInPartOfWorkspaceSQL is a part that came to its end in the workspace being deleted (OLD).
const bringInPartOfWorkspaceSQL = `([[part]].[[kind]] GLOB 'pages.*' AND [[part]].[[state]] IN ('in','left','undone')
	AND (substr([[part]].[[place]], 1, length(OLD.[[id]]) + 1) = OLD.[[id]] || '/'
		OR COALESCE(CASE WHEN json_valid([[part]].[[brought_json]]) THEN json_extract([[part]].[[brought_json]], '$.ref.workspace') END, '') = OLD.[[id]]))`

func ensureNativeShareByLinkSchema(app core.App) error {
	for _, statement := range []string{
		// A link's token is kept as its digest, and sealed with this server's
		// key for its maker to copy again. follows is whether it gives what its
		// things were when it was made, what they are now as its maker asked
		// ('on'), or what their site shows now ('site'). role_of_json keeps each
		// person the same role from one file to the next, by a digest of the
		// link's ID and theirs. The file_ columns, reach and mark are the file it
		// gives and how its things stood just before it was made
		// (bringin.Standing); failed, it has no file, and mark is of what
		// couldn't be packed. told_at is when its maker heard that.
		`CREATE TABLE {{leafen_take_links}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[owner]] TEXT NOT NULL,
			[[share_id]] TEXT NOT NULL,
			[[token_sha256]] TEXT NOT NULL UNIQUE,
			[[token_sealed]] TEXT NOT NULL,
			[[things_json]] TEXT NOT NULL CHECK (json_valid([[things_json]])),
			[[roles_json]] TEXT NOT NULL DEFAULT '[]' CHECK (json_valid([[roles_json]])),
			[[title]] TEXT NOT NULL,
			[[words]] TEXT NOT NULL DEFAULT '',
			[[shape_only]] INTEGER NOT NULL DEFAULT 0,
			[[follows]] TEXT NOT NULL DEFAULT 'made' CHECK ([[follows]] IN ('made','on','site')),
			[[role_of_json]] TEXT NOT NULL DEFAULT '{}' CHECK (json_valid([[role_of_json]])),
			[[state]] TEXT NOT NULL CHECK ([[state]] IN ('packing','on','failed','off')),
			[[error_code]] TEXT NOT NULL DEFAULT '',
			[[about_json]] TEXT NOT NULL DEFAULT '',
			[[file_key]] TEXT NOT NULL DEFAULT '',
			[[file_bytes]] INTEGER NOT NULL DEFAULT 0,
			[[file_sha256]] TEXT NOT NULL DEFAULT '',
			[[reach]] TEXT NOT NULL DEFAULT '',
			[[mark]] TEXT NOT NULL DEFAULT '',
			[[told_at]] INTEGER NOT NULL DEFAULT 0,
			[[made_at]] INTEGER NOT NULL DEFAULT 0,
			[[created]] INTEGER NOT NULL,
			[[updated]] INTEGER NOT NULL
		) STRICT`,
		`CREATE INDEX [[idx_leafen_take_links_owner]] ON {{leafen_take_links}} ([[owner]], [[created]])`,
		// The files a link gave before the one it gives now, for an hour, so that
		// someone takes what their window showed: only while reach is what it was.
		`CREATE TABLE {{leafen_take_link_kept}} (
			[[link]] TEXT NOT NULL REFERENCES {{leafen_take_links}} ([[id]]) ON DELETE CASCADE,
			[[sha256]] TEXT NOT NULL,
			[[reach]] TEXT NOT NULL,
			[[file_key]] TEXT NOT NULL,
			[[file_bytes]] INTEGER NOT NULL,
			[[until]] INTEGER NOT NULL,
			PRIMARY KEY ([[link]], [[sha256]])
		) STRICT`,
		`CREATE INDEX [[idx_leafen_take_link_kept_until]] ON {{leafen_take_link_kept}} ([[until]])`,
		// owner is '' once the account that brought it in is deleted: its parts'
		// digests are how what the list takes back later is found. link_cipher is
		// where its file comes from, a link's token in it, sealed with this server's
		// key; failure_json, here and of a part, why it didn't come in; before_json what
		// its window showed, where what the link gives changed since.
		`CREATE TABLE {{leafen_bring_ins}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[owner]] TEXT NOT NULL,
			[[job_id]] TEXT NOT NULL DEFAULT '',
			[[from_origin]] TEXT NOT NULL DEFAULT '',
			[[link_cipher]] TEXT NOT NULL DEFAULT '',
			[[share_id]] TEXT NOT NULL DEFAULT '',
			[[about_json]] TEXT NOT NULL DEFAULT '',
			[[before_json]] TEXT NOT NULL DEFAULT '',
			[[state]] TEXT NOT NULL CHECK ([[state]] IN
				('reading','asking','running','waiting','done','failed','canceled','undoing','undone')),
			[[people_json]] TEXT NOT NULL DEFAULT '{}' CHECK (json_valid([[people_json]])),
			[[file_key]] TEXT NOT NULL DEFAULT '',
			[[file_sha256]] TEXT NOT NULL DEFAULT '',
			[[failure_json]] TEXT NOT NULL DEFAULT '',
			[[created]] INTEGER NOT NULL,
			[[updated]] INTEGER NOT NULL,
			[[ended]] INTEGER NOT NULL DEFAULT 0
		) STRICT`,
		`CREATE INDEX [[idx_leafen_bring_ins_owner]] ON {{leafen_bring_ins}} ([[owner]], [[created]])`,
		`CREATE INDEX [[idx_leafen_bring_ins_share]] ON {{leafen_bring_ins}} ([[owner]], [[share_id]]) WHERE [[share_id]] != ''`,
		// A part's digest is what this server counted of its bytes, and
		// reviewed_id and reviewed_version what of Leafen's signed list it was
		// found as by its fingerprint (bringin.Fingerprint), '' for one no list
		// has: never what the file says of itself. opened_at is when the server
		// opened, for that, what came in shut; revoked_at and revoked_why are the
		// list's taking it back, and revoked_told_at when the administrators heard.
		`CREATE TABLE {{leafen_bring_in_parts}} (
			[[bring_in]] TEXT NOT NULL REFERENCES {{leafen_bring_ins}} ([[id]]) ON DELETE CASCADE,
			[[n]] INTEGER NOT NULL,
			[[kind]] TEXT NOT NULL,
			[[version]] INTEGER NOT NULL DEFAULT 0,
			[[sha256]] TEXT NOT NULL DEFAULT '',
			[[place]] TEXT NOT NULL DEFAULT '',
			[[take_json]] TEXT NOT NULL DEFAULT '[]' CHECK (json_valid([[take_json]])),
			[[state]] TEXT NOT NULL CHECK ([[state]] IN ('chosen','left','running','waiting','in','undone')),
			[[waits_json]] TEXT NOT NULL DEFAULT '',
			[[turn_state]] TEXT NOT NULL DEFAULT '',
			[[brought_json]] TEXT NOT NULL DEFAULT '',
			[[failure_json]] TEXT NOT NULL DEFAULT '',
			[[done]] INTEGER NOT NULL DEFAULT 0,
			[[total]] INTEGER NOT NULL DEFAULT 0,
			[[reviewed_id]] TEXT NOT NULL DEFAULT '',
			[[reviewed_version]] TEXT NOT NULL DEFAULT '',
			[[opened_at]] INTEGER NOT NULL DEFAULT 0,
			[[revoked_at]] INTEGER NOT NULL DEFAULT 0,
			[[revoked_why]] TEXT NOT NULL DEFAULT '',
			[[revoked_told_at]] INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY ([[bring_in]], [[n]])
		) STRICT`,
		`CREATE INDEX [[idx_leafen_bring_in_parts_of]] ON {{leafen_bring_in_parts}} ([[sha256]]) WHERE [[sha256]] != ''`,
		// A page's part is of the workspace it was put in, by its place or by what it
		// became, and goes with it; what was brought in goes with the last of its
		// parts. One on its way ends by itself, as its place is gone.
		`CREATE TRIGGER [[trg_leafen_bring_ins_workspace_delete]] AFTER DELETE ON {{leafen_workspaces}} BEGIN
			DELETE FROM {{leafen_bring_ins}} WHERE [[id]] IN (SELECT [[part]].[[bring_in]] FROM {{leafen_bring_in_parts}} [[part]] WHERE ` + bringInPartOfWorkspaceSQL + `)
				AND NOT EXISTS (SELECT 1 FROM {{leafen_bring_in_parts}} [[part]] WHERE [[part]].[[bring_in]] = {{leafen_bring_ins}}.[[id]] AND NOT (` + bringInPartOfWorkspaceSQL + `));
			DELETE FROM {{leafen_bring_in_parts}} WHERE [[rowid]] IN (SELECT [[part]].[[rowid]] FROM {{leafen_bring_in_parts}} [[part]] WHERE ` + bringInPartOfWorkspaceSQL + `);
		END`,
		// Leafen's signed lists of what anyone may share, as last fetched: apart from
		// the platform's of apps.
		`CREATE TABLE {{leafen_shared_lists}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[url]] TEXT NOT NULL,
			[[public_key]] TEXT NOT NULL,
			[[list_json]] TEXT NOT NULL DEFAULT '',
			[[serial]] INTEGER NOT NULL DEFAULT 0,
			[[made_at]] INTEGER NOT NULL DEFAULT 0,
			[[fetched_at]] INTEGER NOT NULL DEFAULT 0,
			[[last_error]] TEXT NOT NULL DEFAULT ''
		) STRICT`,
		// The pages' alone: an app and the messenger keep theirs in their own data.
		// bring_in is no foreign key: a page copied to another workspace has rows
		// of its own here, which outlive the row it was brought in by.
		`CREATE TABLE {{leafen_held_things}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[bring_in]] TEXT NOT NULL,
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[what]] TEXT NOT NULL CHECK ([[what]] IN ('automation','sends','frame')),
			[[digest]] TEXT NOT NULL,
			[[value_json]] TEXT NOT NULL CHECK (json_valid([[value_json]])),
			[[to_json]] TEXT NOT NULL DEFAULT '[]' CHECK (json_valid([[to_json]])),
			[[name]] TEXT NOT NULL DEFAULT '',
			[[page_id]] TEXT NOT NULL DEFAULT '',
			[[block_id]] TEXT NOT NULL DEFAULT '',
			[[field]] TEXT NOT NULL DEFAULT '',
			[[state]] TEXT NOT NULL CHECK ([[state]] IN ('shut','open','blank')),
			[[opened_by]] TEXT NOT NULL DEFAULT '',
			[[opened_at]] INTEGER NOT NULL DEFAULT 0
		) STRICT`,
		`CREATE INDEX [[idx_leafen_held_things_of]] ON {{leafen_held_things}} ([[workspace_id]], [[what]], [[digest]])`,
		`CREATE INDEX [[idx_leafen_held_things_bring_in]] ON {{leafen_held_things}} ([[bring_in]])`,
		`CREATE INDEX [[idx_leafen_held_things_page]] ON {{leafen_held_things}} ([[page_id]]) WHERE [[page_id]] != ''`,
		`CREATE INDEX [[idx_leafen_held_things_opened_by]] ON {{leafen_held_things}} ([[opened_by]]) WHERE [[opened_by]] != ''`,
		// The pages that came from outside, which an agent is told of as it reads one.
		`CREATE TABLE {{leafen_brought_pages}} (
			[[page_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[bring_in]] TEXT NOT NULL
		) STRICT`,
		`CREATE INDEX [[idx_leafen_brought_pages_bring_in]] ON {{leafen_brought_pages}} ([[bring_in]])`,
		// When an agent's connection last read one of those pages, and which: for a day
		// after, through a restart too, its person is asked of what it sends outside. A
		// connection is any key a person's agent has, so it is named by no table's row.
		`CREATE TABLE {{leafen_outside_reads}} (
			[[connection_id]] TEXT PRIMARY KEY NOT NULL,
			[[read_at]] INTEGER NOT NULL,
			[[page_id]] TEXT NOT NULL
		) STRICT, WITHOUT ROWID`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, bringInsTable, bringInPartsTable, heldThingsTable, broughtPagesTable); err != nil {
		return err
	}
	return validateNativeShareByLinkSchema(app)
}

func validateNativeShareByLinkSchema(app core.App) error {
	for table, columns := range map[string]int{
		takeLinksTable: 24, takeLinkKeptTable: 6, bringInsTable: 16, bringInPartsTable: 20, sharedListsTable: 8, heldThingsTable: 14, broughtPagesTable: 2, outsideReadsTable: 3,
	} {
		var kept int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info(` + sqlStringLiteral(table) + `) WHERE [[notnull]] = 1`).Row(&kept); err != nil {
			return err
		}
		if kept != columns {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
