package store

// stepPeople is the organization and the people in it: an organization (E)
// over one or more workspaces (T), as a small team has one of each, and the
// register of the users a message can come from.
//
// A person is named by their account: their user's ID is U and the account's
// ID in upper case, and the account row says nothing here beyond that. A bot's
// user, someone brought over from a Slack export and someone of another
// server in a shared channel have rows too, so the register — not an ID's
// shape — says who is who. Once an account is deleted its user keeps the
// name and photo it showed (the tombstone) and the time it went, and what the
// person left behind reads as theirs, deactivated.
//
// The primary owner of an organization and of a workspace is the member with
// that role, one at most. Times are Unix seconds.
const stepPeople = `
CREATE TABLE organizations (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	settings TEXT NOT NULL DEFAULT '{}'
) STRICT;

CREATE TABLE users (
	pk INTEGER PRIMARY KEY,
	id TEXT NOT NULL UNIQUE,
	kind TEXT NOT NULL CHECK (kind IN ('person', 'bot', 'imported', 'remote')),
	account_id TEXT UNIQUE,
	created_at INTEGER NOT NULL,
	tomb_name TEXT,
	tomb_photo_key TEXT,
	deactivated_at INTEGER,
	CHECK (kind != 'person' OR (account_id IS NOT NULL AND id = 'U' || upper(account_id))),
	CHECK (kind IN ('person', 'imported') OR account_id IS NULL)
) STRICT;
CREATE INDEX users_tomb_photo ON users(tomb_photo_key) WHERE tomb_photo_key IS NOT NULL;

CREATE TABLE org_members (
	org TEXT NOT NULL REFERENCES organizations(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	role TEXT NOT NULL CHECK (role IN ('primary_owner', 'owner', 'admin', 'member')),
	joined_at INTEGER NOT NULL,
	deactivated_at INTEGER,
	PRIMARY KEY (org, user)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX org_members_primary_owner ON org_members(org) WHERE role = 'primary_owner';
CREATE INDEX org_members_user ON org_members(user);

CREATE TABLE workspaces (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	name TEXT NOT NULL,
	domain TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	icon_key TEXT,
	discoverability TEXT NOT NULL DEFAULT 'invite_only'
		CHECK (discoverability IN ('open', 'request', 'invite_only', 'hidden')),
	created_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;
CREATE INDEX workspaces_org ON workspaces(org);

CREATE TABLE workspace_settings (
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	PRIMARY KEY (workspace, key)
) STRICT, WITHOUT ROWID;

CREATE TABLE workspace_members (
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	role TEXT NOT NULL CHECK (role IN
		('primary_owner', 'owner', 'admin', 'member', 'multi_channel_guest', 'single_channel_guest')),
	guest_expires_at INTEGER,
	joined_at INTEGER NOT NULL,
	left_at INTEGER,
	PRIMARY KEY (workspace, user)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX workspace_members_primary_owner ON workspace_members(workspace) WHERE role = 'primary_owner';
CREATE INDEX workspace_members_user ON workspace_members(user);

CREATE TABLE profiles (
	user INTEGER NOT NULL REFERENCES users(pk),
	org TEXT NOT NULL REFERENCES organizations(id),
	display_name TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	pronouns TEXT NOT NULL DEFAULT '',
	status_text TEXT NOT NULL DEFAULT '',
	status_emoji TEXT NOT NULL DEFAULT '',
	status_expires_at INTEGER,
	photo_changed INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (user, org)
) STRICT, WITHOUT ROWID;

CREATE TABLE profile_fields (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	label TEXT NOT NULL,
	hint TEXT NOT NULL DEFAULT '',
	type TEXT NOT NULL CHECK (type IN ('text', 'long_text', 'date', 'link', 'options_list', 'user', 'tags')),
	options TEXT NOT NULL DEFAULT '[]',
	position INTEGER NOT NULL,
	hidden INTEGER NOT NULL DEFAULT 0,
	directory_attribute TEXT,
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX profile_fields_org ON profile_fields(org, position);

CREATE TABLE profile_values (
	user INTEGER NOT NULL REFERENCES users(pk),
	field TEXT NOT NULL REFERENCES profile_fields(id) ON DELETE CASCADE,
	value TEXT NOT NULL,
	alt TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (user, field)
) STRICT, WITHOUT ROWID;
CREATE INDEX profile_values_field ON profile_values(field);

CREATE TABLE user_prefs (
	user INTEGER NOT NULL REFERENCES users(pk),
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	PRIMARY KEY (user, key)
) STRICT, WITHOUT ROWID;

CREATE TABLE dnd (
	user INTEGER PRIMARY KEY REFERENCES users(pk),
	snooze_until INTEGER,
	schedule TEXT NOT NULL DEFAULT '{}',
	updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE usergroups (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	handle TEXT NOT NULL,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	company_group TEXT,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	disabled_at INTEGER
) STRICT;
CREATE UNIQUE INDEX usergroups_handle ON usergroups(org, handle) WHERE disabled_at IS NULL;
CREATE INDEX usergroups_company_group ON usergroups(company_group) WHERE company_group IS NOT NULL;

CREATE TABLE usergroup_workspaces (
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	PRIMARY KEY (usergroup, workspace)
) STRICT, WITHOUT ROWID;

CREATE TABLE usergroup_users (
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	added_at INTEGER NOT NULL,
	PRIMARY KEY (usergroup, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX usergroup_users_user ON usergroup_users(user);

CREATE TABLE invites (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	email TEXT NOT NULL,
	role TEXT NOT NULL CHECK (role IN ('member', 'multi_channel_guest', 'single_channel_guest')),
	channels TEXT NOT NULL DEFAULT '[]',
	guest_expires_at INTEGER,
	invited_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	expires_at INTEGER,
	accepted_at INTEGER,
	accepted_by INTEGER REFERENCES users(pk),
	revoked_at INTEGER
) STRICT;
CREATE INDEX invites_workspace_email ON invites(workspace, email);

CREATE TABLE invite_requests (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	email TEXT NOT NULL,
	role TEXT NOT NULL CHECK (role IN ('member', 'multi_channel_guest', 'single_channel_guest')),
	channels TEXT NOT NULL DEFAULT '[]',
	reason TEXT NOT NULL DEFAULT '',
	requested_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	decision TEXT CHECK (decision IN ('approved', 'denied')),
	decided_by INTEGER REFERENCES users(pk),
	decided_at INTEGER
) STRICT;
CREATE INDEX invite_requests_workspace ON invite_requests(workspace, created_at);

CREATE TABLE allowed_domains (
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	domain TEXT NOT NULL,
	PRIMARY KEY (workspace, domain)
) STRICT, WITHOUT ROWID;
`
