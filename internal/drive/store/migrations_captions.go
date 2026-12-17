package store

// captionTracks keeps the caption tracks of films (v3/captions.go): each a
// file of timed words, SubRip or WebVTT, as it was given, in a language and
// with a title if one was given, shown to viewers while it is on, gone with
// its film.
const captionTracks = `
CREATE TABLE caption_tracks (
	id            TEXT PRIMARY KEY,
	file_id       TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	language      TEXT NOT NULL,
	name          TEXT NOT NULL DEFAULT '',
	file_name     TEXT NOT NULL DEFAULT '',
	format        TEXT NOT NULL,
	content       TEXT NOT NULL,
	enabled       INTEGER NOT NULL DEFAULT 1,
	author_id     TEXT NOT NULL,
	created_time  TEXT NOT NULL,
	modified_time TEXT NOT NULL
);
CREATE INDEX caption_tracks_file ON caption_tracks(file_id, created_time);
`
