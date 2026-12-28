package platform

import "leafen.org/leafen/internal/delivery"

// The steps of platform.db (schema.go) that keep what the administrator
// opened to each app, the mail apps send, and who manages each app. What an
// app sets going and lets in by itself — what it does later, the links it
// made, its rooms' documents — is in the app's own file instead, beside the
// data it goes with (appdata_hidden.go).

const (
	// mailOutbox is the table the apps' mail waits in to be sent.
	mailOutbox = "platform_mail_outbox"

	stepAppDoors = `
	-- What the administrator opened to each app, apart from what its manifest
	-- asks: the parts of the manifest that open something, as JSON, no wider
	-- than they were let. An app here before this has a line made as the server
	-- opens the file, of what the version installed asks, which its install
	-- let. closed are the parts by name that the administrator said not to
	-- open, which aren't asked again.
	CREATE TABLE app_doors (
		app_id TEXT PRIMARY KEY,
		opened TEXT NOT NULL,
		closed TEXT NOT NULL DEFAULT '[]',
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);
	-- What the administrator sets for every app at once, a value under each
	-- name (platform_settings.go).
	CREATE TABLE platform_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);`

	stepGuestLinks = `
	-- The link of the app's own a guest came by (leafen_guest_link), '' for
	-- one by a room's invite link or the app's address.
	ALTER TABLE guest_sessions ADD COLUMN app_link TEXT NOT NULL DEFAULT '';
	CREATE INDEX guest_sessions_app_link ON guest_sessions (app_id, app_link) WHERE app_link <> '';`
)

// stepAppMail keeps the apps' mail: the line it waits in (delivery's, whose
// notification_id is a mail's id), each mail until its day is long over — a
// day's are counted of these —, and who wants no more of an app's.
var stepAppMail = delivery.MailOutboxTable(mailOutbox) + `
	CREATE TABLE app_mails (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		-- whom it goes to: a person who uses the app, or an address, with a
		-- digest of the address made with a key to count and stop it by
		user_id TEXT NOT NULL DEFAULT '',
		address TEXT NOT NULL DEFAULT '',
		address_key TEXT NOT NULL DEFAULT '',
		-- 1 for one that people with no account set going
		guest INTEGER NOT NULL DEFAULT 0,
		-- the run's own name for it where that run may come again, so one mail
		-- goes however often it does; '' for any other
		once TEXT NOT NULL DEFAULT '',
		mail TEXT NOT NULL,
		at TEXT NOT NULL
	);
	CREATE INDEX app_mails_at ON app_mails (at, app_id);
	CREATE INDEX app_mails_address ON app_mails (address_key, at);
	CREATE UNIQUE INDEX app_mails_once ON app_mails (app_id, once) WHERE once <> '';
	CREATE TABLE mail_stops (
		app_id TEXT NOT NULL,
		address_key TEXT NOT NULL,
		at TEXT NOT NULL,
		PRIMARY KEY (app_id, address_key)
	);`

const (
	stepAppManagers = `
	-- Who manages an app the server's administrators passed on: an app with
	-- no line here is theirs. handed is 0 once it is theirs again, and stays
	-- with the app's data as the app is removed. What was done of it is kept
	-- for both to read.
	CREATE TABLE app_management (
		app_id TEXT PRIMARY KEY,
		handed INTEGER NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);
	CREATE TABLE app_managers (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL,
		PRIMARY KEY (app_id, user_id)
	);
	CREATE INDEX app_managers_user ON app_managers (user_id);
	CREATE TABLE app_management_log (
		id INTEGER PRIMARY KEY,
		app_id TEXT NOT NULL,
		did TEXT NOT NULL,
		about TEXT NOT NULL DEFAULT '',
		user_id TEXT NOT NULL,
		at TEXT NOT NULL
	);
	CREATE INDEX app_management_log_app ON app_management_log (app_id, id);`

	stepRestored = `
	-- The last time each of the server's data files came back from a backup:
	-- service is as datafiles names it, 'platform-app-<slug>' for an app's
	-- own, and '' for the server whole. mark is new each time; what waits,
	-- and what is kept, in an app's file goes by the mark it saw last
	-- (keptRestored, appdata_hidden.go). A standby taking over, or a server
	-- moved, makes none.
	CREATE TABLE restored_marks (
		service TEXT PRIMARY KEY,
		mark TEXT NOT NULL,
		backup_at TEXT NOT NULL,
		at TEXT NOT NULL
	);`

	stepLocations = `
	-- What each person said of an app that asked where they are: let is
	-- whether it may know. No line is someone who wasn't asked yet, and
	-- nobody has one as this is made: an app that knew by the browser's
	-- answer to Leafen has to ask.
	CREATE TABLE app_locations (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		let INTEGER NOT NULL,
		at TEXT NOT NULL,
		PRIMARY KEY (app_id, user_id)
	);
	CREATE INDEX app_locations_user ON app_locations (user_id);`

	stepGonePeople = `
	-- The accounts deleted while an app's data was kept, by their IDs alone:
	-- the app's own tables may still name one, and whoever takes that data out
	-- is told whose it was no more than that. They go with the app's data.
	CREATE TABLE app_gone_people (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		PRIMARY KEY (app_id, user_id)
	) WITHOUT ROWID;`

	stepLoginClients = `
	-- An outside login goes by the registration the administrator gave, or by
	-- one the app carries: client is that one, as JSON (outbound.Client), and
	-- '' the administrator's, of a login from before this. A login under way
	-- has the road its answer comes by, '' for the server's own address; the
	-- hash of what the window that began it holds (ticket); and of what the
	-- Leafen app opens it by, once (begin). account is whose it is at the
	-- service, as JSON, where the service said. oauth_held keeps the tokens of
	-- another account than the one connected until its person says which.
	ALTER TABLE oauth_states ADD COLUMN road TEXT NOT NULL DEFAULT '';
	ALTER TABLE oauth_states ADD COLUMN ticket TEXT NOT NULL DEFAULT '';
	ALTER TABLE oauth_states ADD COLUMN begin TEXT NOT NULL DEFAULT '';
	ALTER TABLE oauth_states ADD COLUMN client TEXT NOT NULL DEFAULT '';
	ALTER TABLE oauth_tokens ADD COLUMN client TEXT NOT NULL DEFAULT '';
	ALTER TABLE oauth_tokens ADD COLUMN account TEXT NOT NULL DEFAULT '';
	CREATE TABLE oauth_held (
		app_id TEXT NOT NULL,
		provider TEXT NOT NULL,
		holder TEXT NOT NULL,
		user_id TEXT NOT NULL,
		tokens TEXT NOT NULL,
		client TEXT NOT NULL,
		account TEXT NOT NULL,
		expires_at TEXT NOT NULL,
		PRIMARY KEY (app_id, provider, holder)
	);`

	stepFollows = `
	-- The databases of the pages an app hears change for its people, as each
	-- one's run named them (leafen_follow): event is the entry of the app's
	-- events it runs, and source the database's data source. What the person
	-- lets the app do isn't kept here: it is asked as each is told.
	CREATE TABLE app_follows (
		app_id TEXT NOT NULL,
		event TEXT NOT NULL,
		user_id TEXT NOT NULL,
		source TEXT NOT NULL,
		at TEXT NOT NULL,
		PRIMARY KEY (app_id, event, user_id, source)
	);
	CREATE INDEX app_follows_user ON app_follows (user_id);`

	stepRelayTimes = `
	-- How often a line of an app's calls outside was gone, and when last: at is
	-- the first. A line of before is one call.
	ALTER TABLE relay_calls ADD COLUMN times INTEGER NOT NULL DEFAULT 1;
	ALTER TABLE relay_calls ADD COLUMN last_at TEXT NOT NULL DEFAULT '';`

	stepEndpointShort = `
	-- The short address the administrator gave an app's public endpoint as
	-- they opened it, /<short> at the server's own (endpoint_short.go); ''
	-- for one opened without. It goes as the endpoint is shut, with its line.
	ALTER TABLE endpoint_open ADD COLUMN short TEXT NOT NULL DEFAULT '';
	CREATE UNIQUE INDEX endpoint_open_short ON endpoint_open (short) WHERE short <> '';`

	// stepHookAddresses keeps the webhooks people gave Leafen for an app to
	// send to, each by the list of the app's it is in (key), by whom and by the
	// name they gave it. The address is its own secret, so it is kept encrypted
	// and its host beside it is all that is ever said. greeted_at is when Leafen
	// said there whose it is; failures counts those since something was last
	// taken; stopped is why nothing goes there any more, and rests_until till
	// when nothing does. hook_policy says whether only the server's
	// administrators give any.
	stepHookAddresses = `
	CREATE TABLE hook_addresses (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		key TEXT NOT NULL,
		user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		host TEXT NOT NULL,
		sealed TEXT NOT NULL,
		added_at TEXT NOT NULL,
		greeted_at TEXT NOT NULL DEFAULT '',
		used_at TEXT NOT NULL DEFAULT '',
		failures INTEGER NOT NULL DEFAULT 0,
		stopped TEXT NOT NULL DEFAULT '',
		rests_until TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX hook_addresses_app ON hook_addresses (app_id, key);
	CREATE INDEX hook_addresses_user ON hook_addresses (user_id);
	CREATE TABLE hook_policy (
		app_id TEXT PRIMARY KEY,
		administrators INTEGER NOT NULL DEFAULT 0,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL
	);`
)

// stepOutTold keeps where each person was told an app could send what it sees
// as they let it do things as them (outTo as JSON; out_consent.go). An app
// here before this was let by people of whom nothing of the kind was kept: they
// are taken as told what stands as the server first starts with this, one line
// for them all under no one's id, filled in then (empty until it is).
const stepOutTold = `
	CREATE TABLE app_out_told (
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		told TEXT NOT NULL,
		at TEXT NOT NULL,
		PRIMARY KEY (app_id, user_id)
	);
	CREATE INDEX app_out_told_user ON app_out_told (user_id);
	INSERT INTO app_out_told (app_id, user_id, told, at) SELECT app_id, '', '', '' FROM apps;`
