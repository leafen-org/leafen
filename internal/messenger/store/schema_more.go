package store

// stepCanvases is the messenger's canvases and lists, which are files (F) of
// their own kind with the channel's membership as their access, kept apart
// from the documents' pages: a channel's canvas or a standalone one, its
// content as the shared editing engine's document and its versions, and a
// list's columns, items and views.
const stepCanvases = `
CREATE TABLE canvases (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	conversation INTEGER REFERENCES conversations(pk),
	owner INTEGER REFERENCES users(pk),
	title TEXT NOT NULL DEFAULT '',
	document TEXT NOT NULL DEFAULT '{}',
	version INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;
CREATE UNIQUE INDEX canvases_channel ON canvases(conversation) WHERE conversation IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX canvases_owner ON canvases(owner, updated_at);

CREATE TABLE canvas_access (
	canvas TEXT NOT NULL REFERENCES canvases(id) ON DELETE CASCADE,
	user INTEGER REFERENCES users(pk),
	conversation INTEGER REFERENCES conversations(pk),
	access TEXT NOT NULL CHECK (access IN ('read', 'write', 'owner')),
	CHECK ((user IS NULL) != (conversation IS NULL))
) STRICT;
CREATE UNIQUE INDEX canvas_access_user ON canvas_access(canvas, user) WHERE user IS NOT NULL;
CREATE UNIQUE INDEX canvas_access_conversation ON canvas_access(canvas, conversation) WHERE conversation IS NOT NULL;

CREATE TABLE canvas_versions (
	canvas TEXT NOT NULL REFERENCES canvases(id) ON DELETE CASCADE,
	version INTEGER NOT NULL,
	document TEXT NOT NULL,
	edited_by INTEGER REFERENCES users(pk),
	edited_at INTEGER NOT NULL,
	PRIMARY KEY (canvas, version)
) STRICT, WITHOUT ROWID;

CREATE TABLE lists (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	conversation INTEGER REFERENCES conversations(pk),
	owner INTEGER REFERENCES users(pk),
	title TEXT NOT NULL DEFAULT '',
	columns TEXT NOT NULL DEFAULT '[]',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;
CREATE INDEX lists_owner ON lists(owner, updated_at);

CREATE TABLE list_items (
	id TEXT PRIMARY KEY,
	list TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
	parent TEXT REFERENCES list_items(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	fields TEXT NOT NULL DEFAULT '{}',
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	archived_at INTEGER
) STRICT;
CREATE INDEX list_items_list ON list_items(list, position);
CREATE INDEX list_items_parent ON list_items(parent) WHERE parent IS NOT NULL;

CREATE TABLE list_views (
	id TEXT PRIMARY KEY,
	list TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('table', 'board', 'calendar')),
	settings TEXT NOT NULL DEFAULT '{}',
	position INTEGER NOT NULL
) STRICT;
CREATE INDEX list_views_list ON list_views(list, position);

CREATE TABLE list_access (
	list TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
	user INTEGER REFERENCES users(pk),
	conversation INTEGER REFERENCES conversations(pk),
	access TEXT NOT NULL CHECK (access IN ('read', 'write', 'owner')),
	CHECK ((user IS NULL) != (conversation IS NULL))
) STRICT;
CREATE UNIQUE INDEX list_access_user ON list_access(list, user) WHERE user IS NOT NULL;
CREATE UNIQUE INDEX list_access_conversation ON list_access(list, conversation) WHERE conversation IS NOT NULL;
`

// stepActivity is huddles and calls (R) with who took part, and what the
// messenger tells a person about — their activity (mentions, replies,
// reactions, apps) and the keywords they watch. How a notice reaches them is
// the server's shared delivery; what to tell is the messenger's.
const stepActivity = `
CREATE TABLE calls (
	id TEXT PRIMARY KEY,
	conversation INTEGER REFERENCES conversations(pk),
	kind TEXT NOT NULL CHECK (kind IN ('huddle', 'call')),
	created_by INTEGER REFERENCES users(pk),
	title TEXT NOT NULL DEFAULT '',
	app TEXT,
	external_id TEXT,
	join_url TEXT NOT NULL DEFAULT '',
	notes_canvas TEXT,
	started_at INTEGER NOT NULL,
	ended_at INTEGER
) STRICT;
CREATE INDEX calls_conversation ON calls(conversation, started_at);
CREATE UNIQUE INDEX calls_external ON calls(app, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE call_participants (
	id INTEGER PRIMARY KEY,
	call TEXT NOT NULL REFERENCES calls(id) ON DELETE CASCADE,
	user INTEGER REFERENCES users(pk),
	external_id TEXT,
	display_name TEXT NOT NULL DEFAULT '',
	joined_at INTEGER NOT NULL,
	left_at INTEGER,
	CHECK ((user IS NULL) != (external_id IS NULL))
) STRICT;
CREATE INDEX call_participants_call ON call_participants(call);

CREATE TABLE activity (
	id INTEGER PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	kind TEXT NOT NULL,
	conversation INTEGER REFERENCES conversations(pk),
	ts INTEGER,
	thread_ts INTEGER,
	actor INTEGER REFERENCES users(pk),
	detail TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL,
	read_at INTEGER
) STRICT;
CREATE INDEX activity_user ON activity(user, created_at);
CREATE INDEX activity_unread ON activity(user) WHERE read_at IS NULL;
CREATE INDEX activity_message ON activity(conversation, ts) WHERE ts IS NOT NULL;

CREATE TABLE keyword_alerts (
	user INTEGER NOT NULL REFERENCES users(pk),
	keyword TEXT NOT NULL,
	PRIMARY KEY (user, keyword)
) STRICT, WITHOUT ROWID;
`
