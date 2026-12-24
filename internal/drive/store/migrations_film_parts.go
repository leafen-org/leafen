package store

// filmParts keeps what was read of a film's own (v3/captions_own.go): of which
// of its versions its caption tracks and chapters were taken in, the chapters,
// and whether one waits to be read, those asked for first (tries); and which
// of its caption tracks came from the film itself, which another version's
// take the place of. The films there are wait from the start.
const filmParts = `
ALTER TABLE caption_tracks ADD COLUMN own INTEGER NOT NULL DEFAULT 0;
CREATE TABLE film_parts (
	file_id     TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	revision_id TEXT NOT NULL DEFAULT '',
	chapters    TEXT NOT NULL DEFAULT '[]',
	waits       INTEGER NOT NULL DEFAULT 1,
	tries       INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE INDEX film_parts_waiting ON film_parts(tries, file_id) WHERE waits = 1;
INSERT INTO film_parts (file_id) SELECT id FROM files WHERE head_revision_id IS NOT NULL
	AND mime_type IN ('video/mp4', 'video/quicktime', 'video/x-m4v', 'video/webm', 'video/x-matroska');
`
