package store

// mediaFacts keeps what Google's files resource says of a file besides what
// the drive reckoned already: its SHA-1, what a picture or a film says of
// itself, and who shared it.
const mediaFacts = `
ALTER TABLE contents ADD COLUMN sha1 TEXT NOT NULL DEFAULT '';
-- NULL for a version written before the drive reckoned it.
ALTER TABLE revisions ADD COLUMN sha1_checksum TEXT;
ALTER TABLE purged_revisions ADD COLUMN sha1_checksum TEXT;
-- Who shared the item with the person last.
ALTER TABLE file_user_state ADD COLUMN sharing_user_id TEXT;
-- What a picture's or a film's content says of itself, as JSON
-- (mediafacts.Facts): NULL until it is read, which tries counts.
CREATE TABLE media_facts (
	blob         TEXT PRIMARY KEY,
	mime_type    TEXT NOT NULL,
	facts        TEXT,
	tries        INTEGER NOT NULL DEFAULT 0,
	created_time TEXT NOT NULL
) WITHOUT ROWID;
-- Words a client gave to find a file by (contentHints.indexableText).
CREATE TABLE file_hints (
	file_id TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	text    TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX media_facts_unread ON media_facts(tries, blob) WHERE facts IS NULL;
INSERT OR IGNORE INTO media_facts (blob, mime_type, created_time)
	SELECT r.blob, r.mime_type, r.modified_time FROM files f JOIN revisions r ON r.id = f.head_revision_id
	WHERE f.mime_type LIKE 'image/%' OR f.mime_type LIKE 'video/%';
`
