package platform

import (
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/outbound"
)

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
	CREATE INDEX relay_calls_by_app ON relay_calls (app_id);`, `
	-- The requests to let an app take guests, one waiting an app at a time,
	-- and who made each; and the server's switch that blocks the guest links
	-- of every app, its one row there while it does.
	CREATE TABLE guest_asks (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		asked_at TEXT NOT NULL,
		answer TEXT NOT NULL DEFAULT '',
		answered_by TEXT NOT NULL DEFAULT '',
		answered_at TEXT NOT NULL DEFAULT ''
	);
	CREATE UNIQUE INDEX guest_asks_waiting ON guest_asks (app_id) WHERE answer = '';
	CREATE TABLE guest_ask_people (
		ask_id TEXT NOT NULL REFERENCES guest_asks(id) ON DELETE CASCADE,
		user_id TEXT NOT NULL,
		asked_at TEXT NOT NULL,
		PRIMARY KEY (ask_id, user_id)
	);
	CREATE INDEX guest_ask_people_user ON guest_ask_people (user_id);
	CREATE TABLE guests_blocked (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);`, `
	-- What the administrator lets each app run of others' actions; the
	-- changes made that way by their request's name, with whom each ran as;
	-- who called an app, in the record of calls; and which other app a
	-- request to the administrators is about, '' for one to take guests.
	CREATE TABLE app_links (
		caller_id TEXT NOT NULL,
		callee_id TEXT NOT NULL,
		action TEXT NOT NULL,
		does TEXT NOT NULL,
		let INTEGER NOT NULL,
		bound INTEGER NOT NULL,
		callee_key TEXT NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL,
		PRIMARY KEY (caller_id, callee_id, action)
	);
	CREATE INDEX app_links_callee ON app_links (callee_id);
	CREATE TABLE app_requests (
		caller_id TEXT NOT NULL,
		callee_id TEXT NOT NULL,
		request TEXT NOT NULL,
		user_id TEXT NOT NULL,
		action TEXT NOT NULL,
		input TEXT NOT NULL,
		state TEXT NOT NULL,
		answer BLOB,
		at TEXT NOT NULL,
		PRIMARY KEY (caller_id, callee_id, request)
	);
	CREATE INDEX app_requests_at ON app_requests (at);
	CREATE INDEX app_requests_caller ON app_requests (caller_id);
	CREATE INDEX app_requests_user ON app_requests (user_id);
	ALTER TABLE calls ADD COLUMN by_app TEXT NOT NULL DEFAULT '';
	ALTER TABLE calls ADD COLUMN by_name TEXT NOT NULL DEFAULT '';
	ALTER TABLE guest_asks ADD COLUMN about TEXT NOT NULL DEFAULT '';
	DROP INDEX guest_asks_waiting;
	CREATE UNIQUE INDEX guest_asks_waiting ON guest_asks (app_id, about) WHERE answer = '';`,
	// What is remembered of each app's updates (self_update.go).
	`ALTER TABLE apps ADD COLUMN updates TEXT NOT NULL DEFAULT '';`,
	`
	-- Whether the administrator lets an app be open to anyone with its own
	-- address, beside its people's invite links (enabled); the guests'
	-- visits by whom they are and by their app, for those; and how each open
	-- room stands, for the people who come back to it after the server
	-- starts again, with the start (run) that wrote it.
	ALTER TABLE guest_policy ADD COLUMN by_address INTEGER NOT NULL DEFAULT 0;
	CREATE INDEX guest_sessions_guest ON guest_sessions (guest);
	CREATE INDEX guest_sessions_app ON guest_sessions (app_id, link_id);
	CREATE INDEX guest_links_maker ON guest_links (made_by);
	CREATE TABLE rooms_standing (
		name TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		room TEXT NOT NULL,
		opener_person TEXT NOT NULL,
		opener_guest TEXT NOT NULL,
		by_guest INTEGER NOT NULL,
		listed INTEGER NOT NULL,
		about TEXT NOT NULL,
		opened_at TEXT NOT NULL,
		run TEXT NOT NULL
	);`,
	// What is opened to each app, and what it does with that (schema_opened.go).
	stepAppDoors, stepGuestLinks, stepAppMail, stepAppManagers, stepRestored,
	// The steps each app's own data took (app_steps.go).
	stepAppSteps,
	// Whether each person lets each app know where they are (location.go).
	stepLocations,
	// Whose account was deleted while each app's data was kept (takeout_people.go).
	stepGonePeople,
	// Which registration each outside login goes by, and whose account it is (oauth_client.go).
	stepLoginClients,
	// Which databases each app hears change for each of its people (follows.go).
	stepFollows,
	// Where each person was told each app could send what it sees, as they let it (out_consent.go).
	stepOutTold,
	// How often an app read the same place, on one line of its record (relay_record.go).
	stepRelayTimes,
	// The short address of each public endpoint opened (endpoint_short.go).
	stepEndpointShort,
	// The paths recorded before a part that may be a secret was hidden in them (relay_record.go).
	outbound.HidePathsKept("relay_calls"),
	// The webhook addresses people give Leafen for each app to send to (hook_addresses.go).
	stepHookAddresses,
	// The versions whose steps an app's data is about to take (updates_begun.go).
	stepUpdatesBegun,
	// The apps whose own work another server may do too (work_held.go).
	stepWorkHeld,
	// How many calls each webhook refused, by the day (hook_refused.go).
	stepHookRefusals,
	// The websites whose pages may hold an app's screen, and the visits begun there (embed_sites.go).
	stepEmbedSites,
	// The signature of each signed package, which goes with it to another server (share_apps.go).
	stepSignatures,
}
