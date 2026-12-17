package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/searchengine"
)

// A migration brings the drive's tables from the version before it to its
// own. The drive's versions are its own, counted in drive.db alone: they
// share nothing with the documents' migrations in data.db.
type migration struct {
	version int
	sql     string
	// first, when set, runs before the migration's own transaction, which
	// starts only once it is done: what another file must hold before this
	// one lets go of it.
	first func(context.Context, queryer, *directory.Directory) error
	// rebuilds are the tables it makes anew to change them (SQLite's way of
	// changing what ALTER TABLE can't): references wait while it does, and
	// these tables' own are checked before it commits.
	rebuilds []string
}

// migrations are applied in order, each once, each in a transaction of its
// own. A released migration is never edited; a change is a new one, in the
// last of the files they are kept in. A number left out for one made
// elsewhere may come later: a file goes through every one it hasn't had, not
// only those past its newest, so none is passed over in silence.
var migrations = slices.Concat(migrationsFrom1, migrationsFrom13)

var migrationsFrom1 = []migration{
	{version: 1, sql: `
-- The organization the Google Workspace-like family (drive, office, later
-- mail) shares on a server. A server has one, made when the drive is first
-- turned on; the table keeps room for more.
CREATE TABLE organizations (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	created_time TEXT NOT NULL
);

-- Organizational units: a tree under each organization, its root first.
CREATE TABLE org_units (
	id              TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	parent_id       TEXT REFERENCES org_units(id),
	name            TEXT NOT NULL,
	created_time    TEXT NOT NULL
);
CREATE INDEX org_units_parent ON org_units(organization_id, parent_id);

-- People of an organization. An account belongs to one organization, as a
-- Google account belongs to one customer; root_folder_id is the person's My
-- Drive.
CREATE TABLE members (
	user_id         TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	org_unit_id     TEXT NOT NULL REFERENCES org_units(id),
	root_folder_id  TEXT NOT NULL,
	joined_time     TEXT NOT NULL
);

-- Shared drives: files belong to the team, not to a person.
CREATE TABLE drives (
	id                                            TEXT PRIMARY KEY,
	organization_id                               TEXT NOT NULL REFERENCES organizations(id),
	org_unit_id                                   TEXT REFERENCES org_units(id),
	name                                          TEXT NOT NULL,
	color_rgb                                     TEXT,
	theme_id                                      TEXT,
	created_time                                  TEXT NOT NULL,
	deleted_time                                  TEXT,
	admin_managed_restrictions                    INTEGER NOT NULL DEFAULT 0,
	copy_requires_writer_permission               INTEGER NOT NULL DEFAULT 0,
	domain_users_only                             INTEGER NOT NULL DEFAULT 0,
	drive_members_only                            INTEGER NOT NULL DEFAULT 0,
	sharing_folders_requires_organizer_permission INTEGER NOT NULL DEFAULT 0,
	download_restriction                          TEXT
);

-- What each person keeps about a shared drive: whether it is hidden.
CREATE TABLE drive_user_state (
	drive_id TEXT NOT NULL REFERENCES drives(id) ON DELETE CASCADE,
	user_id  TEXT NOT NULL,
	hidden   INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (drive_id, user_id)
);

-- Files and folders. A folder or a shortcut is a file of Google's MIME type
-- for it. An item has one parent; elsewhere a shortcut points at it. The ID
-- stays when an item moves, and the origin_ columns keep where an item came
-- from when it was brought from another drive.
CREATE TABLE files (
	id                              TEXT PRIMARY KEY,
	organization_id                 TEXT NOT NULL REFERENCES organizations(id),
	drive_id                        TEXT REFERENCES drives(id),
	parent_id                       TEXT REFERENCES files(id),
	name                            TEXT NOT NULL,
	mime_type                       TEXT NOT NULL,
	description                     TEXT NOT NULL DEFAULT '',
	owner_id                        TEXT,
	created_time                    TEXT NOT NULL,
	modified_time                   TEXT NOT NULL,
	last_modifying_user_id          TEXT,
	size                            INTEGER,
	md5_checksum                    TEXT,
	sha256_checksum                 TEXT,
	head_revision_id                TEXT,
	version                         INTEGER NOT NULL DEFAULT 1,
	trashed                         INTEGER NOT NULL DEFAULT 0,
	explicitly_trashed              INTEGER NOT NULL DEFAULT 0,
	trashed_time                    TEXT,
	trashing_user_id                TEXT,
	shortcut_target_id              TEXT,
	folder_color_rgb                TEXT,
	writers_can_share               INTEGER NOT NULL DEFAULT 1,
	copy_requires_writer_permission INTEGER NOT NULL DEFAULT 0,
	inherited_permissions_disabled  INTEGER NOT NULL DEFAULT 0,
	content_restrictions            TEXT,
	properties                      TEXT,
	app_properties                  TEXT,
	origin_source                   TEXT,
	origin_id                       TEXT,
	origin_path                     TEXT,
	origin_owner                    TEXT,
	origin_created_time             TEXT,
	origin_modified_time            TEXT
);
CREATE INDEX files_parent ON files(parent_id, name);
CREATE INDEX files_owner ON files(owner_id, modified_time);
CREATE INDEX files_drive ON files(drive_id, modified_time);
CREATE INDEX files_trashed ON files(trashed, trashed_time);
CREATE INDEX files_origin ON files(origin_source, origin_id);

-- What each person keeps about a file: a star, and when they last saw,
-- changed or were given it.
CREATE TABLE file_user_state (
	file_id             TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id             TEXT NOT NULL,
	starred             INTEGER NOT NULL DEFAULT 0,
	viewed_by_me_time   TEXT,
	modified_by_me_time TEXT,
	shared_with_me_time TEXT,
	PRIMARY KEY (file_id, user_id)
);
CREATE INDEX file_user_state_user ON file_user_state(user_id);

-- Who may do what with a file, or with a whole shared drive (its members),
-- in Google Drive's roles. A person or group is named by the server's ID.
CREATE TABLE permissions (
	id                   TEXT PRIMARY KEY,
	file_id              TEXT REFERENCES files(id) ON DELETE CASCADE,
	drive_id             TEXT REFERENCES drives(id) ON DELETE CASCADE,
	type                 TEXT NOT NULL CHECK (type IN ('user', 'group', 'domain', 'anyone')),
	role                 TEXT NOT NULL CHECK (role IN ('owner', 'organizer', 'fileOrganizer', 'writer', 'commenter', 'reader')),
	user_id              TEXT,
	group_id             TEXT,
	domain               TEXT,
	allow_file_discovery INTEGER NOT NULL DEFAULT 0,
	expiration_time      TEXT,
	pending_owner        INTEGER NOT NULL DEFAULT 0,
	view                 TEXT,
	created_time         TEXT NOT NULL,
	CHECK ((file_id IS NULL) <> (drive_id IS NULL))
);
CREATE INDEX permissions_file ON permissions(file_id);
CREATE INDEX permissions_drive ON permissions(drive_id);
CREATE INDEX permissions_user ON permissions(user_id);

-- Versions of a file's content. Every save keeps the one before; blob names
-- where its bytes are in the server's stored files.
CREATE TABLE revisions (
	id                     TEXT PRIMARY KEY,
	file_id                TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	modified_time          TEXT NOT NULL,
	last_modifying_user_id TEXT,
	mime_type              TEXT NOT NULL,
	size                   INTEGER NOT NULL,
	md5_checksum           TEXT,
	sha256_checksum        TEXT,
	original_filename      TEXT,
	keep_forever           INTEGER NOT NULL DEFAULT 0,
	blob                   TEXT NOT NULL
);
CREATE INDEX revisions_file ON revisions(file_id, modified_time);

-- The change log: every change to a file or a shared drive, in order. A
-- client reads on from the change after the last one it saw (a page token).
CREATE TABLE changes (
	change_id   INTEGER PRIMARY KEY AUTOINCREMENT,
	change_type TEXT NOT NULL CHECK (change_type IN ('file', 'drive')),
	file_id     TEXT,
	drive_id    TEXT,
	removed     INTEGER NOT NULL DEFAULT 0,
	time        TEXT NOT NULL
);
CREATE INDEX changes_file ON changes(file_id);
CREATE INDEX changes_drive ON changes(drive_id);
`},
	{version: 2, sql: `
-- A member's name and address as the server last told the drive, so the
-- drive can name the owner of a file to the people it is shared with.
ALTER TABLE members ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN email_address TEXT NOT NULL DEFAULT '';

-- Each person's drive settings, as Google Drive's settings page keeps them.
CREATE TABLE user_settings (
	user_id             TEXT PRIMARY KEY,
	start_page          TEXT NOT NULL DEFAULT 'home' CHECK (start_page IN ('home', 'my-drive')),
	appearance          TEXT NOT NULL DEFAULT 'system' CHECK (appearance IN ('light', 'dark', 'system')),
	density             TEXT NOT NULL DEFAULT 'comfortable' CHECK (density IN ('comfortable', 'cozy', 'compact')),
	open_pdfs           TEXT NOT NULL DEFAULT 'new-tab' CHECK (open_pdfs IN ('new-tab', 'preview')),
	show_workspaces     INTEGER NOT NULL DEFAULT 1,
	hover_cards         INTEGER NOT NULL DEFAULT 1,
	sounds              INTEGER NOT NULL DEFAULT 0,
	sharing_suggestions INTEGER NOT NULL DEFAULT 1,
	folders_first       INTEGER NOT NULL DEFAULT 1,
	modified_time       TEXT NOT NULL
);

-- Workspaces: a person's sets of files they are working on. A file stays in
-- its one place; a workspace only points at it.
CREATE TABLE workspaces (
	id            TEXT PRIMARY KEY,
	user_id       TEXT NOT NULL,
	name          TEXT NOT NULL,
	hidden        INTEGER NOT NULL DEFAULT 0,
	created_time  TEXT NOT NULL,
	modified_time TEXT NOT NULL
);
CREATE INDEX workspaces_user ON workspaces(user_id, modified_time);
CREATE TABLE workspace_items (
	workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	added_time   TEXT NOT NULL,
	PRIMARY KEY (workspace_id, file_id)
);

-- Resumable uploads in progress: what the upload will make, and how many
-- bytes of it have arrived in its part file, in the server's temporary
-- folder (never in the data folder, so no backup carries half an upload).
CREATE TABLE uploads (
	id             TEXT PRIMARY KEY,
	user_id        TEXT NOT NULL,
	file_id        TEXT,
	metadata       TEXT NOT NULL,
	content_type   TEXT NOT NULL,
	content_length INTEGER,
	received       INTEGER NOT NULL DEFAULT 0,
	created_time   TEXT NOT NULL
);

CREATE INDEX revisions_blob ON revisions(blob);
`},
	{version: 3, sql: `
-- A permission given to an address no member of the drive has yet: it waits
-- for the account with that address and becomes theirs when they first come
-- to the drive.
ALTER TABLE permissions ADD COLUMN email_address TEXT;
CREATE INDEX permissions_email ON permissions(email_address);

-- Requests for access to a file someone can't open, until its owner, or an
-- editor who may share it, answers.
CREATE TABLE access_proposals (
	id            TEXT PRIMARY KEY,
	file_id       TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	requester_id  TEXT NOT NULL,
	role          TEXT NOT NULL CHECK (role IN ('writer', 'commenter', 'reader')),
	message       TEXT NOT NULL DEFAULT '',
	created_time  TEXT NOT NULL,
	resolved_time TEXT,
	resolution    TEXT CHECK (resolution IN ('accepted', 'denied'))
);
CREATE INDEX access_proposals_file ON access_proposals(file_id, resolved_time);
`},
	{version: 4, sql: `
-- A shared drive made again with the same request ID is the one made the
-- first time, as Google's drives.create keeps it; who made it is kept for
-- the administrator's list.
ALTER TABLE drives ADD COLUMN request_id TEXT;
ALTER TABLE drives ADD COLUMN created_by TEXT;
CREATE UNIQUE INDEX drives_request ON drives(created_by, request_id) WHERE request_id IS NOT NULL;
`},
	{version: 5, sql: `
-- What people did to items, as Google's Drive Activity API answers it: one
-- row an action, its detail as the API's action detail. It outlives the
-- item, so a folder's history keeps what was deleted from it.
CREATE TABLE activities (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	time      TEXT NOT NULL,
	actor_id  TEXT,
	file_id   TEXT NOT NULL,
	parent_id TEXT,
	drive_id  TEXT,
	title     TEXT NOT NULL,
	mime_type TEXT NOT NULL,
	action    TEXT NOT NULL,
	detail    TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX activities_file ON activities(file_id, time);
CREATE INDEX activities_parent ON activities(parent_id, time);

-- Approvals, as Google's approvals resource: reviewers who must all
-- approve, what happens when the content changes, and the approval's log.
CREATE TABLE approvals (
	id                   TEXT PRIMARY KEY,
	file_id              TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	initiator_id         TEXT NOT NULL,
	status               TEXT NOT NULL CHECK (status IN ('IN_PROGRESS', 'APPROVED', 'CANCELLED', 'DECLINED')),
	behavior             TEXT NOT NULL DEFAULT 'RESET_APPROVAL',
	lock_file            INTEGER NOT NULL DEFAULT 0,
	create_time          TEXT NOT NULL,
	modify_time          TEXT NOT NULL,
	complete_time        TEXT,
	due_time             TEXT,
	approved_revision_id TEXT
);
CREATE INDEX approvals_file ON approvals(file_id, create_time);
CREATE TABLE approval_reviewers (
	approval_id TEXT NOT NULL REFERENCES approvals(id) ON DELETE CASCADE,
	reviewer_id TEXT NOT NULL,
	response    TEXT NOT NULL DEFAULT 'NO_RESPONSE' CHECK (response IN ('NO_RESPONSE', 'APPROVED', 'DECLINED')),
	PRIMARY KEY (approval_id, reviewer_id)
);
CREATE TABLE approval_log (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	approval_id TEXT NOT NULL REFERENCES approvals(id) ON DELETE CASCADE,
	time        TEXT NOT NULL,
	user_id     TEXT NOT NULL,
	kind        TEXT NOT NULL,
	message     TEXT NOT NULL DEFAULT ''
);
`},
	{version: 6, sql: searchTable() + `;
-- Where the search index has read the drive's changes up to, and the text
-- read out of each file's current version for it.
CREATE TABLE search_state (
	id     INTEGER PRIMARY KEY CHECK (id = 1),
	cursor INTEGER NOT NULL
);
INSERT INTO search_state (id, cursor) VALUES (1, 0);
CREATE TABLE file_texts (
	file_id     TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	revision_id TEXT NOT NULL,
	text        TEXT NOT NULL,
	cut         INTEGER NOT NULL DEFAULT 0
);
`},
	{version: 7, sql: `
-- What the drive tells a person: an item shared with them, a request for
-- access to theirs, an approval to give or one that ended. Their Activity
-- page lists them; queued says it went to the mail and push outboxes.
CREATE TABLE notifications (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL,
	kind         TEXT NOT NULL CHECK (kind IN ('share', 'accessRequest', 'approvalRequest', 'approvalResult')),
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	actor_id     TEXT,
	role         TEXT NOT NULL DEFAULT '',
	message      TEXT NOT NULL DEFAULT '',
	ref_id       TEXT,
	created_time TEXT NOT NULL,
	queued       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX notifications_user ON notifications(user_id, created_time);
CREATE INDEX notifications_queued ON notifications(queued) WHERE queued = 0;
ALTER TABLE user_settings ADD COLUMN notify_browser INTEGER NOT NULL DEFAULT 1;
ALTER TABLE user_settings ADD COLUMN notify_email INTEGER NOT NULL DEFAULT 1;
` + delivery.MailOutboxTable("drive_mail_outbox") + delivery.PushOutboxTable("drive_push_outbox")},
	{version: 8, sql: `
-- An editor's access to one file for one person (WOPI's access token, kept
-- as its hash), and the lock an editor holds on a file while it edits it.
CREATE TABLE editor_tokens (
	token_hash   TEXT PRIMARY KEY,
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id      TEXT NOT NULL,
	expires_time TEXT NOT NULL
);
CREATE INDEX editor_tokens_expires ON editor_tokens(expires_time);
CREATE TABLE editor_locks (
	file_id      TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	lock_id      TEXT NOT NULL,
	user_id      TEXT NOT NULL,
	expires_time TEXT NOT NULL
);
`},
	{version: 9, sql: `
-- A version an editor saved: the version before a file's first such save
-- is kept forever, so the file as it came is always there to go back to.
ALTER TABLE revisions ADD COLUMN editor_saved INTEGER NOT NULL DEFAULT 0;
`},
	{version: 10, sql: `
-- A file's bytes as pieces cut where the content says, each piece kept once
-- however many versions and copies hold it; a content is a version's bytes,
-- its pieces in order. A version's blob names its content as 'c:' and the
-- content's ID.
CREATE TABLE chunks (
	hash         TEXT PRIMARY KEY,
	key          TEXT NOT NULL,
	size         INTEGER NOT NULL,
	created_time TEXT NOT NULL
);
CREATE INDEX chunks_key ON chunks(key);
CREATE TABLE contents (
	id           TEXT PRIMARY KEY,
	size         INTEGER NOT NULL,
	md5          TEXT NOT NULL,
	sha256       TEXT NOT NULL,
	created_time TEXT NOT NULL
);
CREATE TABLE content_chunks (
	content_id TEXT NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
	seq        INTEGER NOT NULL,
	hash       TEXT NOT NULL,
	PRIMARY KEY (content_id, seq)
);
CREATE INDEX content_chunks_hash ON content_chunks(hash);
`},
	{version: 11, sql: `
-- The admin console's settings, by organizational unit: a unit holds only
-- the settings set on it, each a type as Google's policies name them
-- ("drive_and_docs.external_sharing") with its value as JSON; every other
-- setting comes from the unit above it, the root's from Google's defaults.
CREATE TABLE org_unit_settings (
	org_unit_id  TEXT NOT NULL REFERENCES org_units(id) ON DELETE CASCADE,
	setting_type TEXT NOT NULL,
	value        TEXT NOT NULL,
	updated_time TEXT NOT NULL,
	PRIMARY KEY (org_unit_id, setting_type)
);

-- The mail domains an organization lets its people share with when sharing
-- outside it is limited to allowlisted domains.
CREATE TABLE allowed_domains (
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	domain          TEXT NOT NULL,
	PRIMARY KEY (organization_id, domain)
);

ALTER TABLE org_units ADD COLUMN description TEXT NOT NULL DEFAULT '';
`},
	{version: 12, sql: `
-- Items deleted for good, kept 25 days for the administrator to bring back,
-- as Google's admin console restores a person's deleted data: the item as
-- it was, its permissions and its versions, whose content stays held. Each
-- copies its table's columns as they are now, the item's three of its own
-- last: a migration that adds a column to files, permissions or revisions
-- adds it here too.
CREATE TABLE purged_files AS SELECT * FROM files WHERE 0;
ALTER TABLE purged_files ADD COLUMN purged_time TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_files ADD COLUMN purge_root TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_files ADD COLUMN purge_depth INTEGER NOT NULL DEFAULT 0;
CREATE INDEX purged_files_owner ON purged_files(owner_id, purged_time);
CREATE INDEX purged_files_drive ON purged_files(drive_id, purged_time);
CREATE INDEX purged_files_id ON purged_files(id);
CREATE TABLE purged_permissions AS SELECT * FROM permissions WHERE 0;
CREATE INDEX purged_permissions_file ON purged_permissions(file_id);
CREATE TABLE purged_revisions AS SELECT * FROM revisions WHERE 0;
CREATE INDEX purged_revisions_file ON purged_revisions(file_id);
CREATE INDEX purged_revisions_blob ON purged_revisions(blob);
`},
}

// SearchTable is the drive's search index table, made by the shared search
// engine's statement.
const SearchTable = "drive_search"

func searchTable() string {
	statement, err := searchengine.FTS5Table(SearchTable)
	if err != nil {
		panic(err)
	}
	return statement
}

// migrate applies the migrations the database hasn't had.
func (store *Store) migrate(ctx context.Context, shared *directory.Directory) error {
	if _, err := store.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS drive_migrations (
		version      INTEGER PRIMARY KEY,
		applied_time TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("drive: migrations table: %w", err)
	}
	current, err := store.Version(ctx)
	if err != nil {
		return fmt.Errorf("drive: migrations: %w", err)
	}
	if latest := Newest(); current > latest {
		return fmt.Errorf("drive: %s is at version %d, newer than this build's %d", FileName, current, latest)
	}
	had, err := store.had(ctx)
	if err != nil {
		return fmt.Errorf("drive: migrations: %w", err)
	}
	for _, step := range migrations {
		if had[step.version] {
			continue
		}
		if err := store.apply(ctx, step, shared); err != nil {
			return fmt.Errorf("drive: migration %d: %w", step.version, err)
		}
	}
	return nil
}

// had are the migrations the database has had.
func (store *Store) had(ctx context.Context) (map[int]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT version FROM drive_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	had := map[int]bool{}
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		had[version] = true
	}
	return had, rows.Err()
}

// apply applies one migration, whole or not at all.
func (store *Store) apply(ctx context.Context, step migration, shared *directory.Directory) error {
	conn, err := store.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if step.first != nil {
		if err := step.first(ctx, conn, shared); err != nil {
			return err
		}
	}
	if len(step.rebuilds) > 0 {
		// Off, a table made anew doesn't take what refers to it away as it is
		// dropped; SQLite reads this outside a transaction only.
		if err := setForeignKeys(ctx, conn, false); err != nil {
			return err
		}
		defer func() { _ = setForeignKeys(context.WithoutCancel(ctx), conn, true) }()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, step.sql); err != nil {
		return err
	}
	for _, table := range step.rebuilds {
		if err := checkReferences(ctx, tx, table); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO drive_migrations (version, applied_time) VALUES (?, ?)`,
		step.version, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

// setForeignKeys turns the connection's checking of references on or off,
// and makes sure it took.
func setForeignKeys(ctx context.Context, conn *sql.Conn, on bool) error {
	wanted := 0
	if on {
		wanted = 1
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`PRAGMA foreign_keys = %d`, wanted)); err != nil {
		return err
	}
	var is int
	if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&is); err != nil {
		return err
	}
	if is != wanted {
		return errors.New("the database keeps its references' checking as it is")
	}
	return nil
}

// checkReferences refuses a table some row of which names one that isn't there.
func checkReferences(ctx context.Context, tx *sql.Tx, table string) error {
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check(`+table+`)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var parent string
		var row, key sql.NullInt64
		if err := rows.Scan(&table, &row, &parent, &key); err != nil {
			return err
		}
		return fmt.Errorf("row %d of %s names a row of %s that isn't there", row.Int64, table, parent)
	}
	return rows.Err()
}
