package store

// stepApps is the apps people install, the same model as Slack's: an app (A)
// with its manifest, installed into a workspace or a whole organization with
// a bot user and a bot (B) and the scopes it was granted, the tokens it holds
// (kept as hashes; a token is shown once), the events it is sent, its slash
// commands, shortcuts, incoming webhooks and views, and the workflows (Wf),
// their triggers (Ft) and the functions (Fn) they run, with the data stores
// apps keep. Running an app's own code is the shared app sandbox's; these
// rows are what the messenger keeps of it. The organization's custom emoji
// are here too.
const stepApps = `
CREATE TABLE apps (
	id TEXT PRIMARY KEY,
	org TEXT REFERENCES organizations(id),
	name TEXT NOT NULL,
	manifest TEXT NOT NULL DEFAULT '{}',
	client_id TEXT NOT NULL UNIQUE,
	client_secret_hash TEXT NOT NULL,
	signing_secret TEXT NOT NULL,
	distribution TEXT NOT NULL DEFAULT 'workspace' CHECK (distribution IN ('workspace', 'org', 'public')),
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;
CREATE INDEX apps_org ON apps(org);

CREATE TABLE app_collaborators (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	added_at INTEGER NOT NULL,
	PRIMARY KEY (app, user)
) STRICT, WITHOUT ROWID;

CREATE TABLE app_installations (
	id TEXT PRIMARY KEY,
	app TEXT NOT NULL REFERENCES apps(id),
	org TEXT NOT NULL REFERENCES organizations(id),
	workspace TEXT REFERENCES workspaces(id),
	bot_user INTEGER REFERENCES users(pk),
	bot TEXT,
	bot_scopes TEXT NOT NULL DEFAULT '',
	user_scopes TEXT NOT NULL DEFAULT '',
	installed_by INTEGER REFERENCES users(pk),
	installed_at INTEGER NOT NULL,
	uninstalled_at INTEGER
) STRICT;
CREATE UNIQUE INDEX app_installations_place ON app_installations(app, org, ifnull(workspace, ''))
	WHERE uninstalled_at IS NULL;

CREATE TABLE bots (
	id TEXT PRIMARY KEY,
	app TEXT REFERENCES apps(id),
	installation TEXT REFERENCES app_installations(id),
	user INTEGER REFERENCES users(pk),
	name TEXT NOT NULL,
	icons TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;

CREATE TABLE tokens (
	hash TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('bot', 'user', 'app', 'refresh', 'config', 'workflow')),
	app TEXT REFERENCES apps(id),
	installation TEXT REFERENCES app_installations(id),
	user INTEGER REFERENCES users(pk),
	scopes TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	expires_at INTEGER,
	rotated_from TEXT,
	last_used_at INTEGER,
	revoked_at INTEGER
) STRICT;
CREATE INDEX tokens_installation ON tokens(installation);
CREATE INDEX tokens_user ON tokens(user) WHERE user IS NOT NULL;

CREATE TABLE oauth_grants (
	code_hash TEXT PRIMARY KEY,
	app TEXT NOT NULL REFERENCES apps(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	workspace TEXT REFERENCES workspaces(id),
	scopes TEXT NOT NULL DEFAULT '',
	user_scopes TEXT NOT NULL DEFAULT '',
	redirect_uri TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	used_at INTEGER
) STRICT;

CREATE TABLE app_external_auths (
	id TEXT PRIMARY KEY,
	app TEXT NOT NULL REFERENCES apps(id),
	provider TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	external_account TEXT NOT NULL DEFAULT '',
	secret TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER
) STRICT;
CREATE INDEX app_external_auths_user ON app_external_auths(app, user);

CREATE TABLE app_user_connections (
	app TEXT NOT NULL REFERENCES apps(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	status TEXT NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (app, user)
) STRICT, WITHOUT ROWID;

CREATE TABLE app_activity (
	id INTEGER PRIMARY KEY,
	app TEXT NOT NULL REFERENCES apps(id),
	installation TEXT,
	level TEXT NOT NULL DEFAULT 'info',
	kind TEXT NOT NULL,
	payload TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX app_activity_app ON app_activity(app, created_at);

CREATE TABLE event_subscriptions (
	installation TEXT NOT NULL REFERENCES app_installations(id) ON DELETE CASCADE,
	event_type TEXT NOT NULL,
	by_user INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (installation, event_type, by_user)
) STRICT, WITHOUT ROWID;

CREATE TABLE event_deliveries (
	id INTEGER PRIMARY KEY,
	installation TEXT NOT NULL REFERENCES app_installations(id),
	event_id TEXT NOT NULL UNIQUE,
	payload TEXT NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	next_at INTEGER NOT NULL,
	status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
	last_error TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX event_deliveries_due ON event_deliveries(next_at) WHERE status = 'pending';

CREATE TABLE slash_commands (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	command TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	usage_hint TEXT NOT NULL DEFAULT '',
	escapes INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (app, command)
) STRICT, WITHOUT ROWID;
CREATE INDEX slash_commands_command ON slash_commands(command);

CREATE TABLE shortcuts (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	callback_id TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('global', 'message')),
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (app, callback_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE incoming_webhooks (
	id TEXT PRIMARY KEY,
	installation TEXT NOT NULL REFERENCES app_installations(id),
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	token_hash TEXT NOT NULL UNIQUE,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	revoked_at INTEGER
) STRICT;

CREATE TABLE app_home_views (
	installation TEXT NOT NULL REFERENCES app_installations(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	view TEXT NOT NULL,
	hash TEXT NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (installation, user)
) STRICT, WITHOUT ROWID;

CREATE TABLE views (
	id TEXT PRIMARY KEY,
	installation TEXT REFERENCES app_installations(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	root_view TEXT,
	previous_view TEXT,
	kind TEXT NOT NULL CHECK (kind IN ('modal', 'home', 'dialog')),
	view TEXT NOT NULL,
	hash TEXT NOT NULL,
	external_id TEXT,
	created_at INTEGER NOT NULL,
	closed_at INTEGER
) STRICT;
CREATE INDEX views_user ON views(user, created_at);
CREATE UNIQUE INDEX views_external ON views(installation, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE workflows (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	workspace TEXT REFERENCES workspaces(id),
	app TEXT REFERENCES apps(id),
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	steps TEXT NOT NULL DEFAULT '[]',
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	published_at INTEGER,
	deleted_at INTEGER
) STRICT;
CREATE INDEX workflows_org ON workflows(org, updated_at);

CREATE TABLE workflow_collaborators (
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	PRIMARY KEY (workflow, user)
) STRICT, WITHOUT ROWID;

CREATE TABLE workflow_triggers (
	id TEXT PRIMARY KEY,
	workflow TEXT NOT NULL REFERENCES workflows(id),
	kind TEXT NOT NULL CHECK (kind IN ('shortcut', 'scheduled', 'webhook', 'event')),
	config TEXT NOT NULL DEFAULT '{}',
	permissions TEXT NOT NULL DEFAULT '{}',
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	deleted_at INTEGER
) STRICT;
CREATE INDEX workflow_triggers_workflow ON workflow_triggers(workflow);

CREATE TABLE workflow_featured (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	trigger TEXT NOT NULL REFERENCES workflow_triggers(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	PRIMARY KEY (conversation, trigger)
) STRICT, WITHOUT ROWID;

CREATE TABLE functions (
	id TEXT PRIMARY KEY,
	app TEXT NOT NULL REFERENCES apps(id),
	callback_id TEXT NOT NULL,
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	input_parameters TEXT NOT NULL DEFAULT '{}',
	output_parameters TEXT NOT NULL DEFAULT '{}',
	permissions TEXT NOT NULL DEFAULT '{}',
	UNIQUE (app, callback_id)
) STRICT;

CREATE TABLE workflow_runs (
	id TEXT PRIMARY KEY,
	workflow TEXT NOT NULL REFERENCES workflows(id),
	trigger TEXT REFERENCES workflow_triggers(id),
	started_by INTEGER REFERENCES users(pk),
	status TEXT NOT NULL CHECK (status IN ('running', 'completed', 'failed', 'canceled')),
	inputs TEXT NOT NULL DEFAULT '{}',
	outputs TEXT NOT NULL DEFAULT '{}',
	error TEXT NOT NULL DEFAULT '',
	started_at INTEGER NOT NULL,
	ended_at INTEGER
) STRICT;
CREATE INDEX workflow_runs_workflow ON workflow_runs(workflow, started_at);

CREATE TABLE app_datastores (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	primary_key TEXT NOT NULL,
	attributes TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (app, name)
) STRICT, WITHOUT ROWID;

CREATE TABLE datastore_items (
	app TEXT NOT NULL,
	datastore TEXT NOT NULL,
	item_id TEXT NOT NULL,
	item TEXT NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (app, datastore, item_id),
	FOREIGN KEY (app, datastore) REFERENCES app_datastores(app, name) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

CREATE TABLE emoji (
	org TEXT NOT NULL REFERENCES organizations(id),
	name TEXT NOT NULL,
	image_key TEXT,
	alias_for TEXT,
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	PRIMARY KEY (org, name),
	CHECK ((image_key IS NULL) != (alias_for IS NULL))
) STRICT, WITHOUT ROWID;
CREATE INDEX emoji_image ON emoji(image_key) WHERE image_key IS NOT NULL;
`
