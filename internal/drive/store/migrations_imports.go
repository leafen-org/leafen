package store

// imports keeps what people bring in from other drives: each import and its
// archives, what it left out, what came from where, and what the source
// said of it.
const imports = `
-- What a person imports from another drive: an import, which the server
-- runs on its own (v3/import_run.go) while its window is closed and after a
-- restart, from where it was. What it brings comes as ZIPs (way archives) or
-- one by one from a list of what there is (way list), by the person's window
-- or an address that takes it with no login (door, its mark). It goes in a
-- folder of its own, named before it is made (made). products are the
-- folders of a Takeout met so far, had_shares whether what it brought was
-- shared at the source, shares_wanted the sharing asked to be made
-- again and shares_after how far that is, as JSON and a path.
CREATE TABLE imports (
	id            TEXT PRIMARY KEY,
	user_id       TEXT NOT NULL,
	source        TEXT NOT NULL,
	way           TEXT NOT NULL CHECK (way IN ('archives', 'list')),
	state         TEXT NOT NULL CHECK (state IN ('receiving', 'waiting', 'running', 'stopped', 'done')),
	reason        TEXT NOT NULL DEFAULT '',
	parent_id     TEXT NOT NULL,
	folder_id     TEXT NOT NULL,
	made          INTEGER NOT NULL DEFAULT 0,
	door          TEXT NOT NULL DEFAULT '',
	products      TEXT NOT NULL DEFAULT '[]',
	files         INTEGER NOT NULL DEFAULT 0,
	bytes         INTEGER NOT NULL DEFAULT 0,
	files_done    INTEGER NOT NULL DEFAULT 0,
	bytes_done    INTEGER NOT NULL DEFAULT 0,
	imported      INTEGER NOT NULL DEFAULT 0,
	updated       INTEGER NOT NULL DEFAULT 0,
	unchanged     INTEGER NOT NULL DEFAULT 0,
	failed        INTEGER NOT NULL DEFAULT 0,
	shared        INTEGER NOT NULL DEFAULT 0,
	had_shares    INTEGER NOT NULL DEFAULT 0,
	shares_wanted TEXT NOT NULL DEFAULT '',
	shares_after  TEXT NOT NULL DEFAULT '',
	dismissed     INTEGER NOT NULL DEFAULT 0,
	created_time  TEXT NOT NULL,
	started_time  TEXT,
	updated_time  TEXT NOT NULL,
	finished_time TEXT
);
CREATE INDEX imports_user ON imports(user_id, created_time);
CREATE INDEX imports_going ON imports(created_time) WHERE state IN ('receiving', 'waiting', 'running');
-- An import's ZIPs: each waits as an upload until it is unpacked
-- (upload_id), from its next entry on, or is a file already in the drive
-- (blob, the bytes it had when the import began).
CREATE TABLE import_archives (
	import_id  TEXT NOT NULL REFERENCES imports(id) ON DELETE CASCADE,
	seq        INTEGER NOT NULL,
	name       TEXT NOT NULL,
	size       INTEGER NOT NULL,
	upload_id  TEXT,
	file_id    TEXT,
	blob       TEXT,
	remove     INTEGER NOT NULL DEFAULT 0,
	counted    INTEGER NOT NULL DEFAULT 0,
	next_entry INTEGER NOT NULL DEFAULT 0,
	done       INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (import_id, seq)
);
CREATE INDEX import_archives_upload ON import_archives(upload_id) WHERE upload_id IS NOT NULL;
-- What an import couldn't bring, with why: one line for a folder's or
-- another product's files together (count).
CREATE TABLE import_failures (
	seq       INTEGER PRIMARY KEY,
	import_id TEXT NOT NULL REFERENCES imports(id) ON DELETE CASCADE,
	path      TEXT NOT NULL,
	reason    TEXT NOT NULL,
	message   TEXT NOT NULL DEFAULT '',
	count     INTEGER NOT NULL DEFAULT 1,
	UNIQUE (import_id, path, reason)
);
-- What came from where, in each folder imports fill (place): the source's
-- own name for an item (origin, its path; a folder's ends in "/") and its ID
-- there, and the item it became, with what it was then — its content's mark
-- at the source (sign), its version, name and folder here. Importing again
-- finds an item by it wherever it was moved since, brings only what changed
-- there, and leaves what was changed or deleted here as it is.
CREATE TABLE import_items (
	place       TEXT NOT NULL,
	origin      TEXT NOT NULL,
	source_id   TEXT NOT NULL DEFAULT '',
	file_id     TEXT NOT NULL,
	sign        TEXT NOT NULL DEFAULT '',
	revision_id TEXT NOT NULL DEFAULT '',
	name        TEXT NOT NULL DEFAULT '',
	parent_id   TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (place, origin)
) WITHOUT ROWID;
CREATE INDEX import_items_source ON import_items(place, source_id) WHERE source_id <> '';
-- What the source says there is, apart from bytes: from the notes an export
-- puts beside its items, or a list (named is the note's path, or the item's
-- ID or path). target is the origin it is about; facts, as JSON, what is
-- said of it, and was what of that is written on the item already.
CREATE TABLE import_listed (
	place     TEXT NOT NULL,
	named     TEXT NOT NULL,
	target    TEXT NOT NULL,
	beside    TEXT NOT NULL,
	source_id TEXT NOT NULL,
	facts     TEXT NOT NULL,
	was       TEXT NOT NULL DEFAULT '',
	import_id TEXT NOT NULL DEFAULT '',
	folder    INTEGER NOT NULL DEFAULT 0,
	size      INTEGER NOT NULL DEFAULT -1,
	sign      TEXT NOT NULL DEFAULT '',
	modified  TEXT NOT NULL DEFAULT '',
	versions  TEXT NOT NULL DEFAULT '',
	moved     INTEGER NOT NULL DEFAULT 0,
	state     TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (place, named)
) WITHOUT ROWID;
CREATE INDEX import_listed_target ON import_listed(place, target);
CREATE INDEX import_listed_source ON import_listed(place, source_id) WHERE source_id <> '';
`
