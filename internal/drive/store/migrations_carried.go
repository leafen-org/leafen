package store

// carried keeps, for each item taken from the app whose place the drive
// takes, what it was then on both sides, so a later taking tells what
// changed in the app since from what changed in the drive.
const carried = `
-- place is the app's place, by its top page, and item the app's item, by its
-- page or block: where, under what name and with what bytes, in what stored
-- file, the app had it as it was last looked at (app_; a file moved to
-- another folder there is another block with the same stored file); and the
-- item it became in the drive
-- (file_id), with the folder, name and version it was given there. A file
-- changed on both sides keeps the drive's, and the app's is beside it
-- (copy_id, at the version the app's was). gone is 0 for one the app still
-- had, 1 for one it had no more and the drive put in its trash, 2 for one it
-- had no more that stayed as the drive has it.
CREATE TABLE carried (
	place            TEXT NOT NULL,
	item             TEXT NOT NULL,
	file_id          TEXT NOT NULL,
	folder           INTEGER NOT NULL,
	app_parent       TEXT NOT NULL,
	app_name         TEXT NOT NULL,
	app_sha256       TEXT NOT NULL,
	app_file         TEXT NOT NULL,
	parent_id        TEXT NOT NULL,
	name             TEXT NOT NULL,
	revision_id      TEXT NOT NULL,
	copy_id          TEXT NOT NULL DEFAULT '',
	copy_revision_id TEXT NOT NULL DEFAULT '',
	gone             INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (place, item)
) WITHOUT ROWID;
CREATE INDEX carried_file ON carried(file_id);
`
