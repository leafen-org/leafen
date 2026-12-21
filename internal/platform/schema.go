package platform

import "leafen.org/leafen/internal/delivery"

// platform.db's tables, made and changed one upgrade step each (store.go
// opens the file and takes the steps it lacks).

// steps make and change platform.db, one upgrade step each.
var steps = []string{`
	CREATE TABLE apps (
		slug TEXT PRIMARY KEY,
		app_id TEXT NOT NULL UNIQUE,
		version TEXT NOT NULL,
		manifest TEXT NOT NULL,
		digest TEXT NOT NULL,
		package_bytes INTEGER NOT NULL,
		installed_at TEXT NOT NULL,
		installed_by TEXT NOT NULL
	);
	CREATE TABLE app_files (
		slug TEXT NOT NULL REFERENCES apps(slug) ON DELETE CASCADE,
		path TEXT NOT NULL,
		content BLOB NOT NULL,
		PRIMARY KEY (slug, path)
	);
	CREATE TABLE app_people (
		slug TEXT NOT NULL REFERENCES apps(slug) ON DELETE CASCADE,
		user_id TEXT NOT NULL,
		last_used_at TEXT NOT NULL,
		PRIMARY KEY (slug, user_id)
	);`, `
	CREATE TABLE approvals (
		app TEXT NOT NULL,
		scope TEXT NOT NULL,
		approved_by TEXT NOT NULL,
		approved_at TEXT NOT NULL,
		PRIMARY KEY (app, scope)
	);
	CREATE TABLE outside_apps (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		scopes TEXT NOT NULL,
		created_by TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE TABLE tokens (
		hash TEXT PRIMARY KEY,
		app TEXT NOT NULL,
		created_at TEXT NOT NULL,
		last_used_at TEXT NOT NULL DEFAULT '',
		revoked_at TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE calls (
		id INTEGER PRIMARY KEY,
		app TEXT NOT NULL,
		user_id TEXT NOT NULL,
		method TEXT NOT NULL,
		path TEXT NOT NULL,
		status INTEGER NOT NULL,
		at TEXT NOT NULL
	);
	CREATE INDEX calls_by_app ON calls (app, id);`, `
	ALTER TABLE apps ADD COLUMN signed_by TEXT NOT NULL DEFAULT '';`, `
	ALTER TABLE apps ADD COLUMN audience TEXT NOT NULL DEFAULT '';`, `
	CREATE TABLE removed_apps (
		slug TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		name TEXT NOT NULL,
		signed_by TEXT NOT NULL,
		removed_by TEXT NOT NULL,
		removed_at TEXT NOT NULL
	);
	ALTER TABLE calls ADD COLUMN app_name TEXT NOT NULL DEFAULT '';
	ALTER TABLE calls ADD COLUMN user_name TEXT NOT NULL DEFAULT '';`, `
	CREATE TABLE secrets (
		name TEXT PRIMARY KEY,
		value BLOB NOT NULL
	);`, `
	ALTER TABLE removed_apps ADD COLUMN audience TEXT NOT NULL DEFAULT '';`, `
	DROP TABLE approvals;
	DROP TABLE outside_apps;
	DROP TABLE tokens;`, `
	CREATE TABLE asks (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		request TEXT NOT NULL,
		method TEXT NOT NULL,
		target TEXT NOT NULL,
		header TEXT NOT NULL,
		body BLOB,
		question TEXT NOT NULL,
		state TEXT NOT NULL,
		asked_at TEXT NOT NULL,
		answered_at TEXT NOT NULL DEFAULT '',
		UNIQUE (app_id, user_id, request)
	);`, `
	CREATE TABLE notices (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		title TEXT NOT NULL,
		text TEXT NOT NULL,
		open TEXT NOT NULL,
		at TEXT NOT NULL,
		seen_at TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX notices_by_person ON notices (user_id, app_id, at);
	CREATE INDEX notices_by_time ON notices (at);
	CREATE TABLE notices_off (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		PRIMARY KEY (app_id, user_id)
	);` + delivery.PushOutboxTable(pushOutbox), `
	CREATE TABLE schedule_clock (id INTEGER PRIMARY KEY CHECK (id = 1), at TEXT NOT NULL);
	CREATE TABLE schedule_runs (
		app_id TEXT NOT NULL,
		schedule TEXT NOT NULL,
		user_id TEXT NOT NULL,
		due_at TEXT NOT NULL,
		state TEXT NOT NULL,
		error TEXT NOT NULL DEFAULT '',
		ended_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (app_id, schedule, user_id, due_at)
	);
	CREATE INDEX schedule_runs_waiting ON schedule_runs (state, due_at);
	CREATE TABLE schedules_off (
		app_id TEXT NOT NULL,
		schedule TEXT NOT NULL,
		user_id TEXT NOT NULL,
		PRIMARY KEY (app_id, schedule, user_id)
	);`, `
	ALTER TABLE apps ADD COLUMN paused TEXT NOT NULL DEFAULT '';`, `
	CREATE INDEX schedule_runs_due ON schedule_runs (due_at);
	CREATE INDEX schedule_runs_ended ON schedule_runs (app_id, state, ended_at);
	ALTER TABLE schedule_runs ADD COLUMN tries INTEGER NOT NULL DEFAULT 0;`, `
	ALTER TABLE schedule_runs ADD COLUMN turn INTEGER NOT NULL DEFAULT 0;
	CREATE INDEX schedule_runs_turns ON schedule_runs (state, app_id, due_at, turn);`, `
	ALTER TABLE apps ADD COLUMN source TEXT NOT NULL DEFAULT '';`, `
	CREATE TABLE app_secrets (
		app_id TEXT NOT NULL,
		name TEXT NOT NULL,
		sealed TEXT NOT NULL,
		last4 TEXT NOT NULL DEFAULT '',
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL,
		PRIMARY KEY (app_id, name)
	);
	CREATE TABLE relay_calls (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		user_name TEXT NOT NULL DEFAULT '',
		method TEXT NOT NULL,
		host TEXT NOT NULL,
		path TEXT NOT NULL,
		status INTEGER NOT NULL,
		outcome TEXT NOT NULL,
		request_bytes INTEGER NOT NULL,
		response_bytes INTEGER NOT NULL,
		took_ms INTEGER NOT NULL,
		at TEXT NOT NULL
	);
	CREATE INDEX relay_calls_at ON relay_calls (at);
	CREATE INDEX relay_calls_app ON relay_calls (app_id, at);`, `
	CREATE TABLE app_settings (
		app_id TEXT NOT NULL,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL,
		PRIMARY KEY (app_id, key)
	);
	CREATE TABLE app_credential_policy (
		app_id TEXT PRIMARY KEY,
		enabled INTEGER NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);
	CREATE TABLE person_credentials (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		key TEXT NOT NULL,
		sealed TEXT NOT NULL,
		set_at TEXT NOT NULL,
		used_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (app_id, user_id, key)
	);
	CREATE INDEX person_credentials_user ON person_credentials (user_id);`, `
	CREATE TABLE oauth_states (
		state_hash TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		provider TEXT NOT NULL,
		user_id TEXT NOT NULL,
		verifier TEXT NOT NULL,
		redirect TEXT NOT NULL,
		expires_at TEXT NOT NULL
	);
	CREATE TABLE oauth_tokens (
		app_id TEXT NOT NULL,
		provider TEXT NOT NULL,
		holder TEXT NOT NULL,
		access TEXT NOT NULL,
		refresh TEXT NOT NULL,
		expires_at TEXT NOT NULL,
		scope TEXT NOT NULL,
		connected_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY (app_id, provider, holder)
	);
	CREATE INDEX oauth_tokens_holder ON oauth_tokens (holder);`, `
	CREATE TABLE hook_secrets (
		app_id TEXT NOT NULL,
		key TEXT NOT NULL,
		sealed TEXT NOT NULL,
		made_by TEXT NOT NULL,
		made_at TEXT NOT NULL,
		PRIMARY KEY (app_id, key)
	);
	CREATE TABLE hook_events (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		hook TEXT NOT NULL,
		delivery TEXT NOT NULL,
		content_type TEXT NOT NULL,
		body BLOB NOT NULL,
		state TEXT NOT NULL,
		tries INTEGER NOT NULL DEFAULT 0,
		error TEXT NOT NULL DEFAULT '',
		next_at TEXT NOT NULL DEFAULT '',
		received_at TEXT NOT NULL,
		ended_at TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX hook_events_waiting ON hook_events (state, next_at);
	CREATE INDEX hook_events_received ON hook_events (received_at);
	CREATE INDEX hook_events_delivery ON hook_events (app_id, hook, delivery) WHERE delivery <> '';`, `
	CREATE TABLE guest_policy (
		app_id TEXT PRIMARY KEY,
		enabled INTEGER NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);
	CREATE TABLE guest_links (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		room TEXT NOT NULL,
		token_hash TEXT NOT NULL UNIQUE,
		made_by TEXT NOT NULL,
		made_at TEXT NOT NULL,
		expires_at TEXT NOT NULL,
		revoked_at TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE guest_sessions (
		token_hash TEXT PRIMARY KEY,
		link_id TEXT NOT NULL,
		app_id TEXT NOT NULL,
		room TEXT NOT NULL,
		guest TEXT NOT NULL,
		expires_at TEXT NOT NULL
	);
	CREATE INDEX guest_sessions_link ON guest_sessions (link_id);`, `
	CREATE TABLE endpoint_open (
		app_id TEXT NOT NULL,
		endpoint TEXT NOT NULL,
		opened_by TEXT NOT NULL,
		opened_at TEXT NOT NULL,
		PRIMARY KEY (app_id, endpoint)
	);`, `
	ALTER TABLE asks ADD COLUMN organization TEXT NOT NULL DEFAULT '';`, `
	CREATE INDEX guest_sessions_ends ON guest_sessions (expires_at);
	CREATE INDEX guest_links_ends ON guest_links (expires_at);`, `
	CREATE INDEX hook_events_by_app ON hook_events (state, app_id, received_at);`, `
	CREATE TABLE event_failures (
		id INTEGER PRIMARY KEY,
		app_id TEXT NOT NULL,
		event TEXT NOT NULL,
		error TEXT NOT NULL,
		failed_at TEXT NOT NULL
	);
	CREATE INDEX event_failures_by_app ON event_failures (app_id, event, failed_at);
	CREATE INDEX event_failures_at ON event_failures (failed_at);`, `
	-- What a webhook's line counts, and a removed app's calls let go of, by
	-- the app and its webhook; an app's calls out a window at a time, newest
	-- first, by the app and their order.
	CREATE INDEX hook_events_by_hook ON hook_events (app_id, hook, state, received_at);
	DROP INDEX relay_calls_app;
	CREATE INDEX relay_calls_by_app ON relay_calls (app_id);`,
}
