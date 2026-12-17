package store

// trust is the trust rules, which say who shares files with whom, in place
// of the organization's settings for sharing outside it while they are on:
// each with whose files it is for, whom it is about and whether that is let.
// The two standard ones (standard: INSIDE, ACCOUNTS) are only turned on and
// off.
const trust = `
CREATE TABLE trust_rules (
	id           TEXT PRIMARY KEY,
	standard     TEXT NOT NULL DEFAULT '',
	name         TEXT NOT NULL,
	description  TEXT NOT NULL DEFAULT '',
	state        TEXT NOT NULL CHECK (state IN ('ACTIVE', 'INACTIVE')),
	scope        TEXT NOT NULL,
	sharing      INTEGER NOT NULL DEFAULT 0,
	receiving    INTEGER NOT NULL DEFAULT 0,
	conditions   TEXT NOT NULL,
	action       TEXT NOT NULL CHECK (action IN ('ALLOW', 'WARN', 'BLOCK')),
	created_time TEXT NOT NULL,
	updated_time TEXT NOT NULL
);
CREATE TABLE trust_state (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	on_since TEXT NOT NULL DEFAULT ''
);
INSERT INTO trust_state (id) VALUES (1);
`
