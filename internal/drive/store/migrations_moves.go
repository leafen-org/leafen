package store

// What the 69th migration (migrations_13.go) lays down: an organization's
// move from another drive (v3/data_migration.go).

// dataMigrations is a move an administrator makes of many people's files at
// once: from which drive, whose or which folder there goes to whom or to
// which shared drive here (a line), and who the people there are here
// (people, JSON: address there, address or ID here). Each line is brought by
// imports, the last of them what it stands at.
const dataMigrations = `
CREATE TABLE data_migrations (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	source       TEXT NOT NULL,
	people       TEXT NOT NULL DEFAULT '{}',
	created_by   TEXT NOT NULL,
	created_time TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE data_migration_lines (
	migration_id TEXT NOT NULL REFERENCES data_migrations(id) ON DELETE CASCADE,
	seq          INTEGER NOT NULL,
	source       TEXT NOT NULL,
	user_id      TEXT NOT NULL DEFAULT '',
	drive_id     TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (migration_id, seq)
) WITHOUT ROWID;
ALTER TABLE imports ADD COLUMN migration_id TEXT NOT NULL DEFAULT '';
ALTER TABLE imports ADD COLUMN line INTEGER NOT NULL DEFAULT 0;
CREATE INDEX imports_migration ON imports(migration_id, line, created_time) WHERE migration_id <> '';
`
