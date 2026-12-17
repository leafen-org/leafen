package store

// vault is what keeps files from going for good, as Google Vault does for
// Drive, and what is found and exported for a legal matter: the matters, the
// holds each places on people's files, the retention rules, and the
// searches and exports.
//
// What is deleted for good is kept 25 days whole (purged_files); where a hold
// or a rule keeps it, it stays there past them, and vault_kept says until when
// it needn't be asked of again. A version a person deletes, or one that comes
// due, goes to vault_revisions where its file is kept.
const vault = `
CREATE TABLE vault_matters (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	description  TEXT NOT NULL DEFAULT '',
	state        TEXT NOT NULL DEFAULT 'OPEN' CHECK (state IN ('OPEN', 'CLOSED', 'DELETED')),
	created_by   TEXT NOT NULL,
	created_time TEXT NOT NULL,
	deleted_time TEXT
);
-- A hold names people, or a unit and all below it: accounts is a JSON list of
-- their IDs, empty for a unit's.
CREATE TABLE vault_holds (
	id           TEXT PRIMARY KEY,
	matter_id    TEXT NOT NULL REFERENCES vault_matters(id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	accounts     TEXT NOT NULL DEFAULT '[]',
	unit_id      TEXT NOT NULL DEFAULT '',
	shared       INTEGER NOT NULL DEFAULT 0,
	created_time TEXT NOT NULL,
	updated_time TEXT NOT NULL
);
CREATE INDEX vault_holds_matter ON vault_holds(matter_id);
-- A rule with no days keeps without end; drives is a JSON list of shared
-- drives' IDs; condition asks for labels in the words of the data protection
-- rules' conditions.
CREATE TABLE vault_rules (
	id           TEXT PRIMARY KEY,
	scope        TEXT NOT NULL CHECK (scope IN ('DEFAULT', 'ORG_UNIT', 'ALL_SHARED_DRIVES', 'SHARED_DRIVES')),
	unit_id      TEXT NOT NULL DEFAULT '',
	drives       TEXT NOT NULL DEFAULT '[]',
	shared       INTEGER NOT NULL DEFAULT 0,
	condition    TEXT NOT NULL DEFAULT '',
	days         INTEGER,
	starts       TEXT NOT NULL DEFAULT 'MODIFIED' CHECK (starts IN ('CREATED', 'MODIFIED', 'TRASHED', 'LABEL')),
	label_field  TEXT NOT NULL DEFAULT '',
	expire_all   INTEGER NOT NULL DEFAULT 0,
	created_time TEXT NOT NULL,
	updated_time TEXT NOT NULL
);
CREATE UNIQUE INDEX vault_rules_default ON vault_rules(scope) WHERE scope = 'DEFAULT';
CREATE TABLE vault_state (
	id            INTEGER PRIMARY KEY CHECK (id = 1),
	collaborators INTEGER NOT NULL DEFAULT 1,
	walk          TEXT NOT NULL DEFAULT ''
);
INSERT INTO vault_state (id) VALUES (1);
CREATE TABLE vault_kept (
	id    TEXT PRIMARY KEY,
	again TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE vault_revisions (
	id                     TEXT PRIMARY KEY,
	file_id                TEXT NOT NULL,
	modified_time          TEXT NOT NULL,
	last_modifying_user_id TEXT,
	mime_type              TEXT NOT NULL,
	size                   INTEGER NOT NULL,
	original_filename      TEXT,
	blob                   TEXT NOT NULL,
	removed_time           TEXT NOT NULL
);
CREATE INDEX vault_revisions_file ON vault_revisions(file_id, modified_time);
CREATE INDEX vault_revisions_blob ON vault_revisions(blob);
-- The words read of a file deleted for good, which a matter's search finds it by.
CREATE TABLE purged_texts (
	file_id TEXT PRIMARY KEY,
	text    TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE vault_queries (
	id           TEXT PRIMARY KEY,
	matter_id    TEXT NOT NULL REFERENCES vault_matters(id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	query        TEXT NOT NULL,
	created_time TEXT NOT NULL
);
CREATE INDEX vault_queries_matter ON vault_queries(matter_id);
CREATE TABLE vault_exports (
	id           TEXT PRIMARY KEY,
	matter_id    TEXT NOT NULL REFERENCES vault_matters(id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	query        TEXT NOT NULL,
	created_by   TEXT NOT NULL,
	created_time TEXT NOT NULL,
	files        INTEGER NOT NULL DEFAULT 0,
	bytes        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX vault_exports_matter ON vault_exports(matter_id);
-- What an export holds, as it was when it was made: the version of each file.
CREATE TABLE vault_export_files (
	export_id     TEXT NOT NULL REFERENCES vault_exports(id) ON DELETE CASCADE,
	seq           INTEGER NOT NULL,
	file_id       TEXT NOT NULL,
	blob          TEXT NOT NULL DEFAULT '',
	facts         TEXT NOT NULL,
	PRIMARY KEY (export_id, seq)
) WITHOUT ROWID;
CREATE INDEX vault_export_files_blob ON vault_export_files(blob) WHERE blob <> '';
`
