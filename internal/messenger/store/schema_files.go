package store

import "leafen.org/leafen/internal/searchengine"

// stepFiles is the files people share. A file's bytes, its preview and its
// thumbnail are in the server's large-file folder, and the row keeps their
// keys only; one shared to several conversations is one file with several
// shares, never a copy. A remote file is a record of a file another service
// keeps — its app, its ID there and its address — with no bytes here.
//
// An upload that has its address but no completion yet (file_uploads) waits
// for its bytes; a deleted file keeps its row, emptied, until the clean-up
// removes it.
const stepFiles = `
CREATE TABLE files (
	pk INTEGER PRIMARY KEY,
	id TEXT NOT NULL UNIQUE,
	user INTEGER REFERENCES users(pk),
	org TEXT NOT NULL REFERENCES organizations(id),
	name TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	mimetype TEXT NOT NULL DEFAULT '',
	filetype TEXT NOT NULL DEFAULT '',
	size INTEGER NOT NULL DEFAULT 0,
	stored_key TEXT,
	preview_key TEXT,
	thumb_key TEXT,
	search_terms TEXT NOT NULL DEFAULT '',
	public_token_hash TEXT UNIQUE,
	remote_app TEXT,
	external_id TEXT,
	external_url TEXT,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted_at INTEGER,
	CHECK (stored_key IS NULL OR external_url IS NULL)
) STRICT;
CREATE INDEX files_user ON files(user, created_at);
CREATE INDEX files_org ON files(org, created_at);
CREATE INDEX files_stored ON files(stored_key) WHERE stored_key IS NOT NULL;
CREATE INDEX files_preview ON files(preview_key) WHERE preview_key IS NOT NULL;
CREATE INDEX files_thumb ON files(thumb_key) WHERE thumb_key IS NOT NULL;
CREATE UNIQUE INDEX files_remote ON files(remote_app, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE file_shares (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	shared_by INTEGER REFERENCES users(pk),
	shared_at INTEGER NOT NULL,
	PRIMARY KEY (file, conversation, ts),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX file_shares_message ON file_shares(conversation, ts);

CREATE TABLE file_comments (
	id TEXT PRIMARY KEY,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	user INTEGER REFERENCES users(pk),
	comment TEXT NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX file_comments_file ON file_comments(file, created_at);

CREATE TABLE file_reactions (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	name TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	PRIMARY KEY (file, name, user)
) STRICT, WITHOUT ROWID;

CREATE TABLE file_uploads (
	id TEXT PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	filename TEXT NOT NULL,
	length INTEGER NOT NULL,
	stored_key TEXT,
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX file_uploads_created ON file_uploads(created_at);
`

// stepSearch is the full-text index of messages and files: SQLite's FTS5
// over each table's own text, kept in step by triggers, so an edit, a deletion
// and the retention clean-up change the index in the same transaction as the
// row, and no text is kept twice. Each reads words as the server's shared
// search engine does (its tokenizer, internal/searchengine) and indexes the
// words of its text and, beside them, its search terms: what the engine adds
// for them (Grams — pairs of Hangul and the other paired scripts, parts of
// words, Korean morphemes), which the screens never show. Which messages a
// person may find is decided when they search, by the conversations they may
// read; the has:, in:, from: and date filters read the message's own columns.
var stepSearch = `
CREATE VIRTUAL TABLE messages_fts USING fts5(
	text, search_terms,
	content = 'messages', content_rowid = 'id',
	tokenize = "` + searchengine.Tokenizer + `"
);
CREATE TRIGGER messages_fts_insert AFTER INSERT ON messages BEGIN
	INSERT INTO messages_fts(rowid, text, search_terms) VALUES (new.id, new.text, new.search_terms);
END;
CREATE TRIGGER messages_fts_delete AFTER DELETE ON messages BEGIN
	INSERT INTO messages_fts(messages_fts, rowid, text, search_terms)
		VALUES ('delete', old.id, old.text, old.search_terms);
END;
CREATE TRIGGER messages_fts_update AFTER UPDATE OF text, search_terms ON messages BEGIN
	INSERT INTO messages_fts(messages_fts, rowid, text, search_terms)
		VALUES ('delete', old.id, old.text, old.search_terms);
	INSERT INTO messages_fts(rowid, text, search_terms) VALUES (new.id, new.text, new.search_terms);
END;

CREATE VIRTUAL TABLE files_fts USING fts5(
	name, title, search_terms,
	content = 'files', content_rowid = 'pk',
	tokenize = "` + searchengine.Tokenizer + `"
);
CREATE TRIGGER files_fts_insert AFTER INSERT ON files BEGIN
	INSERT INTO files_fts(rowid, name, title, search_terms) VALUES (new.pk, new.name, new.title, new.search_terms);
END;
CREATE TRIGGER files_fts_delete AFTER DELETE ON files BEGIN
	INSERT INTO files_fts(files_fts, rowid, name, title, search_terms)
		VALUES ('delete', old.pk, old.name, old.title, old.search_terms);
END;
CREATE TRIGGER files_fts_update AFTER UPDATE OF name, title, search_terms ON files BEGIN
	INSERT INTO files_fts(files_fts, rowid, name, title, search_terms)
		VALUES ('delete', old.pk, old.name, old.title, old.search_terms);
	INSERT INTO files_fts(rowid, name, title, search_terms) VALUES (new.pk, new.name, new.title, new.search_terms);
END;
`
