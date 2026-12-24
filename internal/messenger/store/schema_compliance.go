package store

// stepCompliance is what an organization's administrators keep and enforce,
// in the shapes the administration has them and apart from the server's own
// audit log: retention policies (a conversation's own is on the conversation),
// legal holds over people and conversations for a span of time, eDiscovery
// exports, data loss prevention rules and their alerts, information barriers
// between user groups, channel and app policies, the organization's audit
// events and its administrators' roles.
//
// A legal hold that names a person keeps their account from being deleted
// while it is in force, and every hold keeps what it covers from the
// retention clean-up.
const stepCompliance = `
CREATE TABLE retention_policies (
	id INTEGER PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	workspace TEXT REFERENCES workspaces(id),
	conversation_kind TEXT CHECK (conversation_kind IN ('public', 'private', 'im', 'mpim')),
	messages_days INTEGER,
	files_days INTEGER,
	keep_edits INTEGER NOT NULL DEFAULT 1,
	updated_by INTEGER REFERENCES users(pk),
	updated_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX retention_policies_place ON retention_policies(org, ifnull(workspace, ''), ifnull(conversation_kind, ''));

CREATE TABLE legal_holds (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	starts_at INTEGER,
	ends_at INTEGER,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	released_by INTEGER REFERENCES users(pk),
	released_at INTEGER
) STRICT;
CREATE INDEX legal_holds_active ON legal_holds(org) WHERE released_at IS NULL;

CREATE TABLE legal_hold_custodians (
	hold TEXT NOT NULL REFERENCES legal_holds(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	PRIMARY KEY (hold, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX legal_hold_custodians_user ON legal_hold_custodians(user);

CREATE TABLE legal_hold_conversations (
	hold TEXT NOT NULL REFERENCES legal_holds(id) ON DELETE CASCADE,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	PRIMARY KEY (hold, conversation)
) STRICT, WITHOUT ROWID;
CREATE INDEX legal_hold_conversations_conversation ON legal_hold_conversations(conversation);

CREATE TABLE ediscovery_exports (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	requested_by INTEGER REFERENCES users(pk),
	query TEXT NOT NULL DEFAULT '{}',
	status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'ready', 'failed', 'expired')),
	stored_key TEXT,
	created_at INTEGER NOT NULL,
	finished_at INTEGER
) STRICT;
CREATE INDEX ediscovery_exports_stored ON ediscovery_exports(stored_key) WHERE stored_key IS NOT NULL;

CREATE TABLE dlp_rules (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	name TEXT NOT NULL,
	conditions TEXT NOT NULL DEFAULT '{}',
	action TEXT NOT NULL CHECK (action IN ('alert', 'tombstone', 'delete')),
	enabled INTEGER NOT NULL DEFAULT 1,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE dlp_alerts (
	id INTEGER PRIMARY KEY,
	rule TEXT NOT NULL REFERENCES dlp_rules(id),
	conversation INTEGER REFERENCES conversations(pk),
	ts INTEGER,
	file INTEGER REFERENCES files(pk),
	user INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	action_taken TEXT NOT NULL DEFAULT '',
	resolved_by INTEGER REFERENCES users(pk),
	resolved_at INTEGER
) STRICT;
CREATE INDEX dlp_alerts_rule ON dlp_alerts(rule, created_at);

CREATE TABLE information_barriers (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	primary_usergroup TEXT NOT NULL REFERENCES usergroups(id),
	restricted_subjects TEXT NOT NULL DEFAULT '["im","mpim","call"]',
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE information_barrier_groups (
	barrier TEXT NOT NULL REFERENCES information_barriers(id) ON DELETE CASCADE,
	usergroup TEXT NOT NULL REFERENCES usergroups(id),
	PRIMARY KEY (barrier, usergroup)
) STRICT, WITHOUT ROWID;

CREATE TABLE channel_policies (
	org TEXT NOT NULL REFERENCES organizations(id),
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	updated_by INTEGER REFERENCES users(pk),
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (org, key)
) STRICT, WITHOUT ROWID;

CREATE TABLE app_policies (
	id INTEGER PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	workspace TEXT REFERENCES workspaces(id),
	app TEXT NOT NULL,
	scopes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK (status IN ('requested', 'approved', 'restricted', 'canceled')),
	requested_by INTEGER REFERENCES users(pk),
	request_reason TEXT NOT NULL DEFAULT '',
	decided_by INTEGER REFERENCES users(pk),
	decided_at INTEGER,
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX app_policies_app ON app_policies(org, app);

CREATE TABLE audit_events (
	id INTEGER PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	event_id TEXT NOT NULL UNIQUE,
	action TEXT NOT NULL,
	actor TEXT NOT NULL DEFAULT '{}',
	entity TEXT NOT NULL DEFAULT '{}',
	context TEXT NOT NULL DEFAULT '{}',
	details TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX audit_events_org ON audit_events(org, created_at);
CREATE INDEX audit_events_action ON audit_events(org, action, created_at);

CREATE TABLE admin_roles (
	org TEXT NOT NULL REFERENCES organizations(id),
	role TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	scope TEXT NOT NULL DEFAULT '',
	assigned_by INTEGER REFERENCES users(pk),
	assigned_at INTEGER NOT NULL,
	PRIMARY KEY (org, role, user, scope)
) STRICT, WITHOUT ROWID;
CREATE INDEX admin_roles_user ON admin_roles(user);
`

// stepConnect is the ways in from another workspace and to other servers:
// imports, with the map from each imported ID to what it became here (bringing
// the same workspace in again merges into it), bridges that keep a conversation
// here and a channel there in step with each message's two times paired, and
// the servers a shared channel reaches, their people, invitations and the teams
// on the other side. How servers talk to each other is decided when shared
// channels are built; these rows are where it is kept.
const stepConnect = `
CREATE TABLE import_jobs (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	kind TEXT NOT NULL CHECK (kind IN ('export', 'token', 'bridge')),
	source_team TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'failed', 'canceled')),
	progress TEXT NOT NULL DEFAULT '{}',
	stored_key TEXT,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	finished_at INTEGER
) STRICT;
CREATE INDEX import_jobs_stored ON import_jobs(stored_key) WHERE stored_key IS NOT NULL;

CREATE TABLE import_id_map (
	source_team TEXT NOT NULL,
	source_id TEXT NOT NULL,
	target_kind TEXT NOT NULL,
	target_id TEXT NOT NULL,
	first_job TEXT REFERENCES import_jobs(id),
	PRIMARY KEY (source_team, source_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX import_id_map_target ON import_id_map(target_kind, target_id);

CREATE TABLE bridges (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	slack_team TEXT NOT NULL,
	slack_channel TEXT NOT NULL,
	token_ref TEXT NOT NULL,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	stopped_at INTEGER
) STRICT;
CREATE UNIQUE INDEX bridges_channel ON bridges(slack_team, slack_channel) WHERE stopped_at IS NULL;

CREATE TABLE bridge_messages (
	bridge TEXT NOT NULL REFERENCES bridges(id) ON DELETE CASCADE,
	local_ts INTEGER NOT NULL,
	remote_ts TEXT NOT NULL,
	PRIMARY KEY (bridge, local_ts)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX bridge_messages_remote ON bridge_messages(bridge, remote_ts);

CREATE TABLE remote_servers (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	address TEXT NOT NULL UNIQUE,
	public_key TEXT NOT NULL DEFAULT '',
	trust TEXT NOT NULL DEFAULT 'pending' CHECK (trust IN ('pending', 'trusted', 'blocked')),
	created_at INTEGER NOT NULL,
	blocked_at INTEGER
) STRICT;

CREATE TABLE remote_users (
	user INTEGER PRIMARY KEY REFERENCES users(pk),
	server TEXT NOT NULL REFERENCES remote_servers(id),
	remote_id TEXT NOT NULL,
	name TEXT NOT NULL DEFAULT '',
	photo_url TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL,
	UNIQUE (server, remote_id)
) STRICT;

CREATE TABLE external_teams (
	id TEXT PRIMARY KEY,
	server TEXT REFERENCES remote_servers(id),
	name TEXT NOT NULL,
	icon_url TEXT NOT NULL DEFAULT '',
	connected_at INTEGER NOT NULL,
	disconnected_at INTEGER
) STRICT;

CREATE TABLE connect_invites (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	server TEXT REFERENCES remote_servers(id),
	email TEXT,
	external_team TEXT REFERENCES external_teams(id),
	invited_by INTEGER REFERENCES users(pk),
	status TEXT NOT NULL CHECK (status IN ('pending', 'accepted', 'approved', 'declined', 'revoked')),
	created_at INTEGER NOT NULL,
	decided_at INTEGER
) STRICT;
CREATE INDEX connect_invites_conversation ON connect_invites(conversation);
`
