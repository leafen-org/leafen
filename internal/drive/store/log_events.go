package store

// logEvents is the log of what was done with the drive's items, as Google's
// Drive log events: who opened, took, made, changed, shared or deleted what,
// when and through what. What names an item and a person is kept as it was
// then — the file's title, its owner's and the actor's address — so a line
// still reads after either is gone. It is kept six months (forgetLog). log says
// which log a line is of: what people did with files, or what the data
// protection rules found.
const logEvents = `
CREATE TABLE log_events (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	log        TEXT NOT NULL DEFAULT 'drive' CHECK (log IN ('drive', 'rules')),
	time       TEXT NOT NULL,
	event      TEXT NOT NULL,
	actor_id   TEXT NOT NULL DEFAULT '',
	actor      TEXT NOT NULL DEFAULT '',
	-- USER for the person themselves, KEY for a key of theirs an agent or a
	-- program works by, DEVICE for an app password (WebDAV), or an app's ID.
	caller     TEXT NOT NULL DEFAULT 'USER',
	app        TEXT NOT NULL DEFAULT '',
	file_id    TEXT NOT NULL DEFAULT '',
	title      TEXT NOT NULL DEFAULT '',
	mime_type  TEXT NOT NULL DEFAULT '',
	drive_id   TEXT NOT NULL DEFAULT '',
	owner      TEXT NOT NULL DEFAULT '',
	visibility TEXT NOT NULL DEFAULT '',
	detail     TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX log_events_time ON log_events(time);
CREATE INDEX log_events_log ON log_events(log, time);
CREATE INDEX log_events_file ON log_events(file_id, time);
CREATE INDEX log_events_actor ON log_events(actor_id, time);
CREATE INDEX log_events_event ON log_events(log, event, time);
`
