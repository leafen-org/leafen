package store

// channels are the addresses clients of the API asked to be told at as a
// file, or anything they may see, changes (v3/channels.go).
const channels = `
-- A channel is one person's: id is the client's own name for it, resource
-- the file it watches or 'changes', query what of the changes it asked for,
-- token what each message carries back. until is when it ends, in
-- milliseconds. seen is the last change it looked at, held how the file was
-- then (JSON), number the last message's. waiting is the message not yet
-- taken at the address, due when it is sent next and tries how often it was.
CREATE TABLE channels (
	user_id      TEXT NOT NULL,
	id           TEXT NOT NULL,
	resource_id  TEXT NOT NULL,
	resource     TEXT NOT NULL,
	resource_uri TEXT NOT NULL,
	query        TEXT NOT NULL DEFAULT '',
	address      TEXT NOT NULL,
	token        TEXT NOT NULL DEFAULT '',
	until        INTEGER NOT NULL,
	seen         INTEGER NOT NULL,
	held         TEXT NOT NULL DEFAULT '',
	number       INTEGER NOT NULL DEFAULT 0,
	waiting      TEXT NOT NULL DEFAULT '',
	due          INTEGER NOT NULL DEFAULT 0,
	tries        INTEGER NOT NULL DEFAULT 0,
	created_time TEXT NOT NULL,
	PRIMARY KEY (user_id, id)
) WITHOUT ROWID;
CREATE INDEX channels_until ON channels(until);
`

// channelSignIns keeps with a channel the sign-in or the connection it was
// made by, as JSON (v3/channels.go): it ends with them. One made before can't
// say, and goes.
const channelSignIns = `
DELETE FROM channels;
ALTER TABLE channels ADD COLUMN sign_in TEXT NOT NULL DEFAULT '';
`
