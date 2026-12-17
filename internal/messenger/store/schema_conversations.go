package store

// stepConversations is where people talk: public and private channels (C),
// direct messages (D) and group direct messages (G) — one table, as the Web
// API's conversations are one kind of thing — and who is in each.
//
// A conversation's ID is its Slack-shaped ID; the larger tables point to it by
// its number (pk), which keeps their rows and indexes small. Its ts_high is the
// newest message time it ever gave out, deleted messages' too, so no message
// time is given twice; latest_ts is its newest message in the channel's view.
// A conversation hosted by another server (a shared channel) names that
// server; one of this server's names none.
//
// A channel is in the workspaces conversation_workspaces lists; one the whole
// organization shares (org_wide) is in every workspace of its organization,
// those made later too, without rows there.
//
// A member's last_read is the message time they have read up to, and a
// conversation's unread messages are those of its view after it. A direct
// message is found by its two people (dm_pairs, the lower user number
// first; a note to oneself pairs a person with themself), a group direct
// message by the set of its people (mpim_sets).
const stepConversations = `
CREATE TABLE conversations (
	pk INTEGER PRIMARY KEY,
	id TEXT NOT NULL UNIQUE,
	kind TEXT NOT NULL CHECK (kind IN ('public', 'private', 'im', 'mpim')),
	org TEXT NOT NULL REFERENCES organizations(id),
	name TEXT,
	topic TEXT NOT NULL DEFAULT '',
	topic_by INTEGER REFERENCES users(pk),
	topic_at INTEGER,
	purpose TEXT NOT NULL DEFAULT '',
	purpose_by INTEGER REFERENCES users(pk),
	purpose_at INTEGER,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	is_general INTEGER NOT NULL DEFAULT 0,
	org_wide INTEGER NOT NULL DEFAULT 0,
	archived_at INTEGER,
	prefs TEXT NOT NULL DEFAULT '{}',
	retention_messages_days INTEGER,
	retention_files_days INTEGER,
	host_server TEXT,
	ts_high INTEGER NOT NULL DEFAULT 0,
	latest_ts INTEGER,
	CHECK ((kind IN ('public', 'private')) = (name IS NOT NULL))
) STRICT;
CREATE INDEX conversations_org_name ON conversations(org, name) WHERE name IS NOT NULL;
CREATE INDEX conversations_org_kind ON conversations(org, kind);

CREATE TABLE conversation_workspaces (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	PRIMARY KEY (conversation, workspace)
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_workspaces_workspace ON conversation_workspaces(workspace);

CREATE TABLE conversation_members (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	user INTEGER NOT NULL REFERENCES users(pk),
	joined_at INTEGER NOT NULL,
	channel_manager INTEGER NOT NULL DEFAULT 0,
	last_read INTEGER NOT NULL DEFAULT 0,
	notify TEXT NOT NULL DEFAULT 'default' CHECK (notify IN ('default', 'all', 'mentions', 'nothing')),
	muted INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (conversation, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_members_user ON conversation_members(user, conversation);

CREATE TABLE conversation_access_groups (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	company_group TEXT NOT NULL,
	PRIMARY KEY (conversation, company_group)
) STRICT, WITHOUT ROWID;

CREATE TABLE conversation_objects (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	object_kind TEXT NOT NULL,
	object_id TEXT NOT NULL,
	linked_by INTEGER REFERENCES users(pk),
	linked_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, object_kind, object_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE dm_pairs (
	org TEXT NOT NULL REFERENCES organizations(id),
	low INTEGER NOT NULL REFERENCES users(pk),
	high INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER NOT NULL UNIQUE REFERENCES conversations(pk),
	PRIMARY KEY (org, low, high),
	CHECK (low <= high)
) STRICT, WITHOUT ROWID;

CREATE TABLE mpim_sets (
	org TEXT NOT NULL REFERENCES organizations(id),
	fingerprint TEXT NOT NULL,
	conversation INTEGER NOT NULL UNIQUE REFERENCES conversations(pk),
	PRIMARY KEY (org, fingerprint)
) STRICT, WITHOUT ROWID;

CREATE TABLE workspace_default_channels (
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	PRIMARY KEY (workspace, conversation)
) STRICT, WITHOUT ROWID;

CREATE TABLE usergroup_channels (
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	PRIMARY KEY (usergroup, conversation)
) STRICT, WITHOUT ROWID;

CREATE TABLE idp_group_links (
	id INTEGER PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	company_group TEXT NOT NULL,
	workspace TEXT REFERENCES workspaces(id),
	conversation INTEGER REFERENCES conversations(pk),
	mandatory INTEGER NOT NULL DEFAULT 0,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	CHECK ((workspace IS NULL) != (conversation IS NULL))
) STRICT;
CREATE UNIQUE INDEX idp_group_links_workspace ON idp_group_links(company_group, workspace) WHERE workspace IS NOT NULL;
CREATE UNIQUE INDEX idp_group_links_conversation ON idp_group_links(company_group, conversation) WHERE conversation IS NOT NULL;

CREATE TABLE sidebar_sections (
	id TEXT PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	org TEXT NOT NULL REFERENCES organizations(id),
	kind TEXT NOT NULL DEFAULT 'custom'
		CHECK (kind IN ('custom', 'channels', 'direct_messages', 'stars', 'recent_apps', 'external')),
	name TEXT NOT NULL DEFAULT '',
	emoji TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	collapsed INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX sidebar_sections_user ON sidebar_sections(user, org, position);

CREATE TABLE sidebar_items (
	section TEXT NOT NULL REFERENCES sidebar_sections(id) ON DELETE CASCADE,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	position INTEGER NOT NULL,
	PRIMARY KEY (section, conversation)
) STRICT, WITHOUT ROWID;

CREATE TABLE bookmarks (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	title TEXT NOT NULL,
	type TEXT NOT NULL DEFAULT 'link',
	link TEXT NOT NULL DEFAULT '',
	emoji TEXT NOT NULL DEFAULT '',
	entity TEXT,
	parent TEXT,
	position INTEGER NOT NULL,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_by INTEGER REFERENCES users(pk),
	updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX bookmarks_conversation ON bookmarks(conversation, position);

CREATE TABLE conversation_tabs (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	kind TEXT NOT NULL CHECK (kind IN ('messages', 'canvas', 'list', 'workflows', 'files', 'pins', 'bookmarks', 'custom')),
	target TEXT,
	label TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX conversation_tabs_conversation ON conversation_tabs(conversation, position);
`
