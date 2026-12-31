package platform

// hiddenSteps make and change the platform's tables in an app's file
// (appdata_hidden.go). A step that went out never changes: a later one is
// added at the end. Times in them are in milliseconds since 1970.
var hiddenSteps = []string{`
	CREATE TABLE _leafen_kept (name TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID;`, `
	-- What the app does later (later.go), a line each under the app's own
	-- name for it.
	CREATE TABLE _leafen_later (
		id TEXT PRIMARY KEY,
		action TEXT NOT NULL,
		input TEXT NOT NULL,
		due INTEGER NOT NULL,
		-- when it is tried next: due at first, 0 for one to be done at once
		next INTEGER NOT NULL,
		-- a number of its own each time it is set, by which a run knows
		-- another took its place under the same id meanwhile
		round INTEGER NOT NULL,
		tries INTEGER NOT NULL DEFAULT 0,
		-- waiting, running, failed once its tries ran out, missed for one not
		-- done as it was due before the data came back from a backup, held for
		-- one that waits for the administrator's answer on another server
		state TEXT NOT NULL DEFAULT 'waiting',
		error TEXT NOT NULL DEFAULT '',
		-- whose run it is (who_runs.go): app, person or guest
		runs_as TEXT NOT NULL,
		-- for person: who, and an agent's grade where one set it going
		person TEXT NOT NULL DEFAULT '',
		grade TEXT NOT NULL DEFAULT '',
		-- and what they let the app do as it was set: one they took back
		-- since ends it
		allowed TEXT NOT NULL DEFAULT '',
		-- for guest: whose visit, the link they came by with where it opened,
		-- and the action they ran first, whose reaches hold
		guest TEXT NOT NULL DEFAULT '',
		link TEXT NOT NULL DEFAULT '',
		open TEXT NOT NULL DEFAULT '',
		first TEXT NOT NULL DEFAULT '',
		language TEXT NOT NULL DEFAULT '',
		-- the moment that runs it where no run asked for it (jobPart.On)
		moment TEXT NOT NULL DEFAULT '',
		-- 1 for a piece the run before it under the same id set: it stands
		-- behind what came due
		goes_on INTEGER NOT NULL DEFAULT 0,
		made INTEGER NOT NULL
	);
	CREATE INDEX _leafen_later_next ON _leafen_later (state, goes_on, next, round);`, `
	-- The links the app made for people with no account (app_link.go), the
	-- token only by its digest.
	CREATE TABLE _leafen_guest_links (
		id TEXT PRIMARY KEY,
		token_hash TEXT NOT NULL,
		open TEXT NOT NULL,
		-- the visit that had it made, '' for a run no guest set going
		made_by TEXT NOT NULL DEFAULT '',
		made INTEGER NOT NULL,
		ends INTEGER NOT NULL,
		dropped INTEGER NOT NULL DEFAULT 0
	);
	CREATE UNIQUE INDEX _leafen_guest_links_token ON _leafen_guest_links (token_hash);
	CREATE INDEX _leafen_guest_links_ends ON _leafen_guest_links (ends);
	CREATE INDEX _leafen_guest_links_maker ON _leafen_guest_links (made_by) WHERE made_by <> '';`, `
	-- The rooms kept (realtime.keep): the document as it was last packed, by
	-- the key its bytes are stored under (internal/storedfiles), the pieces
	-- that changed it since, and copies of it from before.
	CREATE TABLE _leafen_rooms (
		room TEXT PRIMARY KEY,
		-- new whenever the room is made, is put back to a copy, or its data
		-- came back from a backup: a screen that knew another one before brings
		-- nothing back
		life TEXT NOT NULL,
		-- the document as it was last packed: the key its bytes are stored under
		packed TEXT NOT NULL DEFAULT '',
		packed_bytes INTEGER NOT NULL DEFAULT 0,
		-- the number of the last piece the packed document has in it, and of
		-- the last there is: every one between them is there
		packed_to INTEGER NOT NULL DEFAULT 0,
		last INTEGER NOT NULL DEFAULT 0,
		made INTEGER NOT NULL,
		changed INTEGER NOT NULL,
		-- the day it last changed where the server is, as 2026-12-23
		day TEXT NOT NULL DEFAULT '',
		-- when someone was last there, which keep counts from
		seen INTEGER NOT NULL
	);
	CREATE INDEX _leafen_rooms_seen ON _leafen_rooms (seen);
	CREATE INDEX _leafen_rooms_packed ON _leafen_rooms (packed);
	CREATE TABLE _leafen_room_pieces (
		room TEXT NOT NULL,
		number INTEGER NOT NULL,
		piece BLOB NOT NULL,
		at INTEGER NOT NULL,
		PRIMARY KEY (room, number)
	);
	CREATE TABLE _leafen_room_copies (
		room TEXT NOT NULL,
		-- when what it has had last changed
		at INTEGER NOT NULL,
		-- the day it is the last of, '' for what stood as the room was put
		-- back to another copy
		day TEXT NOT NULL,
		stored TEXT NOT NULL,
		bytes INTEGER NOT NULL,
		PRIMARY KEY (room, at)
	);
	CREATE INDEX _leafen_room_copies_stored ON _leafen_room_copies (stored);
	-- What was packed before, whose bytes go a day after nothing has them any
	-- more: a backup under way still finds them.
	CREATE TABLE _leafen_room_packed_before (
		seq INTEGER PRIMARY KEY,
		stored TEXT NOT NULL,
		ends INTEGER NOT NULL
	);
	CREATE INDEX _leafen_room_packed_before_stored ON _leafen_room_packed_before (stored);`, `
	-- When what is done later was first tried, 0 before (later_runs.go).
	ALTER TABLE _leafen_later ADD COLUMN began INTEGER NOT NULL DEFAULT 0;`, `
	-- What the app's people wrote for a mail someone with no account sets
	-- going (mail_texts.go), under the app's own name for it.
	CREATE TABLE _leafen_mail_texts (
		id TEXT PRIMARY KEY,
		text TEXT NOT NULL,
		at INTEGER NOT NULL
	);`, `
	-- What the app says of its guests' places to whoever is sent a link to one
	-- (place_cards.go): of a place, or of every place that begins so, "/" at its end.
	CREATE TABLE _leafen_place_cards (
		place TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		text TEXT NOT NULL,
		-- 0 keeps it out of what search engines list, 1 says it may be there,
		-- null says neither
		search INTEGER,
		at INTEGER NOT NULL
	) WITHOUT ROWID;`,
}
