package store

// publishedFiles keeps what is published to the web (v3/publish.go): a file's
// address, by a token that stays the file's when publishing stops and starts
// again; the version published, an empty string for whichever is the file's
// now; whether people outside the organization may read it; whether it is
// published now; and who published it and when.
const publishedFiles = `
CREATE TABLE published_files (
	file_id        TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	token          TEXT NOT NULL UNIQUE,
	revision_id    TEXT NOT NULL DEFAULT '',
	outside        INTEGER NOT NULL DEFAULT 0,
	live           INTEGER NOT NULL DEFAULT 0,
	published_by   TEXT NOT NULL,
	published_time TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX published_files_revision ON published_files(revision_id) WHERE revision_id <> '';
`
