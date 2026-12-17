package store

// labels keeps the organization's labels (v3/labels.go) and what files carry
// of them.
const labels = `
-- A label an administrator makes for the organization's files. What it says
-- — its name, its fields and their options — is kept a revision at a time as
-- JSON (label_revisions): the draft an administrator is at, and the one
-- published, which people apply. state is the published label's; a label
-- never published is a draft alone (published_revision NULL).
CREATE TABLE labels (
	id                 TEXT PRIMARY KEY,
	organization_id    TEXT NOT NULL REFERENCES organizations(id),
	state              TEXT NOT NULL CHECK (state IN ('UNPUBLISHED_DRAFT', 'PUBLISHED', 'DISABLED')),
	draft_revision     TEXT NOT NULL,
	published_revision TEXT,
	-- Whether it can be used in Drive: where not, files that carry it don't show it.
	in_drive           INTEGER NOT NULL DEFAULT 1,
	-- Its place among the labels, the first 1: of several badges on a file, the first label's shows.
	rank               INTEGER NOT NULL,
	copy_mode          TEXT NOT NULL DEFAULT 'COPY_APPLIABLE' CHECK (copy_mode IN ('DO_NOT_COPY', 'ALWAYS_COPY', 'COPY_APPLIABLE')),
	hide_in_search     INTEGER NOT NULL DEFAULT 0,
	show_in_apply      INTEGER NOT NULL DEFAULT 0,
	creator_id         TEXT NOT NULL,
	created_time       TEXT NOT NULL,
	publisher_id       TEXT,
	publish_time       TEXT,
	disabler_id        TEXT,
	disable_time       TEXT
);
CREATE TABLE label_revisions (
	id           TEXT PRIMARY KEY,
	label_id     TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	body         TEXT NOT NULL,
	creator_id   TEXT NOT NULL,
	created_time TEXT NOT NULL
);
CREATE INDEX label_revisions_label ON label_revisions(label_id, created_time);

-- Who may see a label on files (READER) and put it on them (APPLIER): the
-- whole organization (audience), or people and groups by name.
CREATE TABLE label_permissions (
	id           TEXT PRIMARY KEY,
	label_id     TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	type         TEXT NOT NULL CHECK (type IN ('audience', 'user', 'group')),
	principal    TEXT NOT NULL,
	email        TEXT NOT NULL DEFAULT '',
	role         TEXT NOT NULL CHECK (role IN ('READER', 'APPLIER', 'EDITOR', 'ORGANIZER')),
	created_time TEXT NOT NULL,
	UNIQUE (label_id, type, principal)
);

-- The labels on files, and their fields' values: a text, a whole number, a
-- date (YYYY-MM-DD), an option's ID or a person's, one row each, value kept
-- as it is compared (a number as a number).
CREATE TABLE file_labels (
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	label_id     TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	applied_by   TEXT,
	applied_time TEXT NOT NULL,
	PRIMARY KEY (file_id, label_id)
);
CREATE INDEX file_labels_label ON file_labels(label_id, file_id);
CREATE TABLE file_label_values (
	file_id  TEXT NOT NULL,
	label_id TEXT NOT NULL,
	field_id TEXT NOT NULL,
	seq      INTEGER NOT NULL,
	value,
	PRIMARY KEY (file_id, label_id, field_id, seq),
	FOREIGN KEY (file_id, label_id) REFERENCES file_labels(file_id, label_id) ON DELETE CASCADE
);
CREATE INDEX file_label_values_found ON file_label_values(label_id, field_id, value);
`
