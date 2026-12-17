package store

// outsideEditors is the migration that brings the outside editors an
// administrator adds: a WOPI editor's server, the kinds of files it is given
// and, where it can't reach this server by the address people do, the one it
// can. A token given to one remembers the address its files are named by.
const outsideEditors = `
CREATE TABLE outside_editors (
	id             TEXT PRIMARY KEY,
	name           TEXT NOT NULL,
	address        TEXT NOT NULL,
	server_address TEXT NOT NULL DEFAULT '',
	kinds          TEXT NOT NULL,
	created_time   TEXT NOT NULL
);
ALTER TABLE editor_tokens ADD COLUMN origin TEXT NOT NULL DEFAULT '';
`

// editorsOfLocks is the migration that remembers the outside editor a token
// was given to, and the one a file's lock is of: people edit a file together
// in an outside editor, and are told which. A token's origin is from here on
// its person's, not the address the editor's server goes by.
const editorsOfLocks = `
ALTER TABLE editor_tokens ADD COLUMN outside TEXT NOT NULL DEFAULT '';
ALTER TABLE editor_locks ADD COLUMN outside TEXT NOT NULL DEFAULT '';
DELETE FROM editor_tokens WHERE origin <> '';
`
