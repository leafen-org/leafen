package store

// stepMessages is the messages and what hangs on them.
//
// A message's address is its conversation and its time (ts): the time is kept
// as whole microseconds since 1970, which the Web API writes as Slack does,
// seconds and six digits after the point ("1797064696.615409"); it is unique
// in its conversation and rises with each message (postTime). A thread's
// parent has thread_ts equal to its own ts, a reply an earlier one; a reply
// also sent to the channel shows in the channel's view too. The parent keeps
// its thread's count, its repliers in the order they first replied and its
// newest reply, written with each reply.
//
// A deleted message keeps its row, emptied, until retention and legal holds
// let the clean-up remove it; the clean-up gives the same result however often
// it runs. What hangs on a message — its edits, reactions, pin, saves, link
// previews — goes with its row.
//
// A message's lane is 0 in its conversation's view — not in a thread, a
// thread's parent, or a reply sent to the channel too — and 1 for a reply
// seen only in its thread. The indexes are what the screens read by: a
// conversation's view newest first (messages_channel, which also counts what
// is unread without reading the rows), a thread (messages_thread), and
// everything one person wrote (messages_sender — search's from:, exports,
// legal holds).
// marks says what a message has, for search's has: filters: 1 a link, 2 a
// file, 4 a reaction, 8 a pin, and 16 someone called on (mentions.go).
const stepMessages = `
CREATE TABLE messages (
	id INTEGER PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	ts INTEGER NOT NULL,
	thread_ts INTEGER,
	user INTEGER REFERENCES users(pk),
	bot TEXT,
	app TEXT,
	subtype TEXT NOT NULL DEFAULT '',
	text TEXT NOT NULL DEFAULT '',
	search_terms TEXT NOT NULL DEFAULT '',
	blocks TEXT,
	attachments TEXT,
	metadata TEXT,
	client_msg_id TEXT,
	reply_count INTEGER NOT NULL DEFAULT 0,
	reply_users TEXT,
	latest_reply INTEGER,
	reply_broadcast INTEGER NOT NULL DEFAULT 0,
	lane INTEGER NOT NULL GENERATED ALWAYS AS
		(CASE WHEN thread_ts IS NULL OR thread_ts = ts OR reply_broadcast = 1 THEN 0 ELSE 1 END) VIRTUAL,
	marks INTEGER NOT NULL DEFAULT 0,
	locked INTEGER NOT NULL DEFAULT 0,
	edited_ts INTEGER,
	edited_by INTEGER REFERENCES users(pk),
	deleted_at INTEGER,
	origin_ts INTEGER,
	CHECK (ts > 0 AND ts < 10000000000000000),
	CHECK (thread_ts IS NULL OR thread_ts <= ts)
) STRICT;
CREATE UNIQUE INDEX messages_address ON messages(conversation, ts);
CREATE INDEX messages_channel ON messages(conversation, lane, ts, deleted_at);
CREATE INDEX messages_thread ON messages(conversation, thread_ts, ts) WHERE thread_ts IS NOT NULL;
CREATE INDEX messages_sender ON messages(user, ts) WHERE user IS NOT NULL;
CREATE INDEX messages_deleted ON messages(deleted_at) WHERE deleted_at IS NOT NULL;

CREATE TABLE message_edits (
	id INTEGER PRIMARY KEY,
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	text TEXT NOT NULL,
	blocks TEXT,
	edited_ts INTEGER NOT NULL,
	edited_by INTEGER REFERENCES users(pk),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT;
CREATE INDEX message_edits_message ON message_edits(conversation, ts);

CREATE TABLE reactions (
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	name TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, ts, name, user),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX reactions_user ON reactions(user, created_at);

CREATE TABLE pins (
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	pinned_by INTEGER REFERENCES users(pk),
	pinned_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, ts),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

CREATE TABLE saved_items (
	id INTEGER PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER,
	ts INTEGER,
	file TEXT,
	state TEXT NOT NULL DEFAULT 'in_progress' CHECK (state IN ('in_progress', 'completed', 'archived')),
	due_at INTEGER,
	saved_at INTEGER NOT NULL,
	completed_at INTEGER,
	CHECK ((conversation IS NULL) = (ts IS NULL)),
	CHECK ((ts IS NULL) != (file IS NULL)),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT;
CREATE UNIQUE INDEX saved_items_message ON saved_items(user, conversation, ts) WHERE ts IS NOT NULL;
CREATE UNIQUE INDEX saved_items_file ON saved_items(user, file) WHERE file IS NOT NULL;
CREATE INDEX saved_items_user ON saved_items(user, state, saved_at);
CREATE INDEX saved_items_target ON saved_items(conversation, ts) WHERE ts IS NOT NULL;

CREATE TABLE thread_subscriptions (
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	thread_ts INTEGER NOT NULL,
	subscribed INTEGER NOT NULL DEFAULT 1,
	last_read INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (user, conversation, thread_ts)
) STRICT, WITHOUT ROWID;
CREATE INDEX thread_subscriptions_thread ON thread_subscriptions(conversation, thread_ts);

CREATE TABLE scheduled_messages (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	user INTEGER NOT NULL REFERENCES users(pk),
	post_at INTEGER NOT NULL,
	text TEXT NOT NULL DEFAULT '',
	blocks TEXT,
	attachments TEXT,
	metadata TEXT,
	thread_ts INTEGER,
	reply_broadcast INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	sent_ts INTEGER,
	deleted_at INTEGER
) STRICT;
CREATE INDEX scheduled_messages_due ON scheduled_messages(post_at) WHERE sent_ts IS NULL AND deleted_at IS NULL;
CREATE INDEX scheduled_messages_user ON scheduled_messages(user, post_at);

CREATE TABLE drafts (
	id TEXT PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER REFERENCES conversations(pk),
	thread_ts INTEGER,
	destinations TEXT NOT NULL DEFAULT '[]',
	text TEXT NOT NULL DEFAULT '',
	blocks TEXT,
	files TEXT NOT NULL DEFAULT '[]',
	updated_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;
CREATE UNIQUE INDEX drafts_place ON drafts(user, conversation, ifnull(thread_ts, 0))
	WHERE conversation IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX drafts_user ON drafts(user, updated_at);

CREATE TABLE reminders (
	id TEXT PRIMARY KEY,
	creator INTEGER NOT NULL REFERENCES users(pk),
	user INTEGER NOT NULL REFERENCES users(pk),
	text TEXT NOT NULL,
	time_at INTEGER NOT NULL,
	recurrence TEXT,
	conversation INTEGER REFERENCES conversations(pk),
	ts INTEGER,
	created_at INTEGER NOT NULL,
	completed_at INTEGER,
	deleted_at INTEGER
) STRICT;
CREATE INDEX reminders_due ON reminders(time_at) WHERE completed_at IS NULL AND deleted_at IS NULL;
CREATE INDEX reminders_user ON reminders(user, time_at);

CREATE TABLE todos (
	id TEXT PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	title TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed')),
	due_at INTEGER,
	conversation INTEGER REFERENCES conversations(pk),
	ts INTEGER,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	completed_at INTEGER
) STRICT;
CREATE INDEX todos_user ON todos(user, status, due_at);

CREATE TABLE link_unfurls (
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	url TEXT NOT NULL,
	access TEXT NOT NULL CHECK (access IN ('public', 'viewer', 'app')),
	app TEXT,
	result TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, ts, url),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
`
