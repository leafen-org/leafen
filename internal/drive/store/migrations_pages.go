package store

// seenPages keeps the pages of office files whose readers may not download
// them (v3/seen_office.go): a PDF of the version named, made by an editor of
// the file, the server drawing its pages for who may only see it. key is
// empty (NULL) for a version that couldn't be made into one; revision_id is
// empty for a file someone asked to see before any was made.
const seenPages = `
CREATE TABLE seen_pages (
	file_id      TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	revision_id  TEXT NOT NULL,
	key          TEXT,
	given_by     TEXT NOT NULL DEFAULT '',
	created_time TEXT NOT NULL
);
CREATE INDEX seen_pages_key ON seen_pages(key);
`
