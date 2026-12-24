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
)
