package store

// protection is the organization's data protection rules: what they look
// for, where they hold and what they do, the administrators' own detectors,
// what was found in each file by which rule, and the alerts the rules raised.
//
// A file waits in protection_pending while there are rules and it changed —
// it came, its name, kind or labels changed, its words were read (its line in
// text_pending let go) —, times counting the changes, so that one made while
// the file is looked at has it looked at again. A rule changed has every file
// looked at again, from protection_state's cursor on; round counts those
// changes. Where a rule holds changes with the organization too: places is
// the directory's version the findings' holds go by. A rule taken away stays as DELETED until what it found is let go
// of, a few files at a time.
const protection = `
CREATE TABLE protection_rules (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	description  TEXT NOT NULL DEFAULT '',
	state        TEXT NOT NULL CHECK (state IN ('ACTIVE', 'INACTIVE', 'DELETED')),
	scope        TEXT NOT NULL,
	condition    TEXT NOT NULL DEFAULT '',
	action       TEXT NOT NULL,
	-- The action as one bit of a file's rules (v3: driveRules), 0 for one that
	-- keeps no one from anything.
	does         INTEGER NOT NULL DEFAULT 0,
	severity     TEXT NOT NULL DEFAULT 'LOW' CHECK (severity IN ('LOW', 'MEDIUM', 'HIGH')),
	alerts       TEXT NOT NULL DEFAULT '{}',
	created_time TEXT NOT NULL,
	updated_time TEXT NOT NULL
);
CREATE TABLE protection_detectors (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	description  TEXT NOT NULL DEFAULT '',
	expression   TEXT,
	words        TEXT,
	created_time TEXT NOT NULL,
	updated_time TEXT NOT NULL
);
CREATE TABLE protection_findings (
	file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	rule_id TEXT NOT NULL REFERENCES protection_rules(id) ON DELETE CASCADE,
	found   TEXT NOT NULL DEFAULT '[]',
	-- Whether the rule holds for the file, by its owner's unit and groups or
	-- its shared drive's unit as they were at protection_state's places, and
	-- whether the log told of it: once it held.
	holds   INTEGER NOT NULL DEFAULT 0,
	told    INTEGER NOT NULL DEFAULT 0,
	time    TEXT NOT NULL,
	PRIMARY KEY (file_id, rule_id)
) WITHOUT ROWID;
CREATE INDEX protection_findings_rule ON protection_findings(rule_id, time);
-- The options of labels the rules set on files, free where people may change them.
CREATE TABLE protection_labels (
	file_id   TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	label_id  TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	field_id  TEXT NOT NULL,
	choice_id TEXT NOT NULL,
	rule_id   TEXT NOT NULL REFERENCES protection_rules(id) ON DELETE CASCADE,
	free      INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (file_id, label_id, field_id)
) WITHOUT ROWID;
CREATE INDEX protection_labels_rule ON protection_labels(rule_id);
CREATE INDEX protection_labels_label ON protection_labels(label_id);
CREATE TABLE protection_pending (
	file_id TEXT PRIMARY KEY,
	times   INTEGER NOT NULL DEFAULT 1
) WITHOUT ROWID;
CREATE TABLE protection_state (
	id     INTEGER PRIMARY KEY CHECK (id = 1),
	round  INTEGER NOT NULL DEFAULT 0,
	cursor TEXT,
	places TEXT NOT NULL DEFAULT ''
);
INSERT INTO protection_state (id) VALUES (1);
CREATE TABLE protection_alerts (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	time       TEXT NOT NULL,
	rule_id    TEXT NOT NULL,
	rule       TEXT NOT NULL,
	severity   TEXT NOT NULL,
	event      TEXT NOT NULL,
	file_id    TEXT NOT NULL,
	title      TEXT NOT NULL,
	owner      TEXT NOT NULL DEFAULT '',
	actor      TEXT NOT NULL DEFAULT '',
	status     TEXT NOT NULL DEFAULT 'NOT_STARTED' CHECK (status IN ('NOT_STARTED', 'IN_PROGRESS', 'CLOSED'))
);
CREATE INDEX protection_alerts_time ON protection_alerts(time);
CREATE INDEX protection_alerts_rule ON protection_alerts(rule_id, time);
CREATE TRIGGER protection_on_insert AFTER INSERT ON files WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (NEW.id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
CREATE TRIGGER protection_on_change AFTER UPDATE OF name, mime_type, owner_id, drive_id ON files WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (NEW.id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
CREATE TRIGGER protection_on_label AFTER INSERT ON file_label_values WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (NEW.file_id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
CREATE TRIGGER protection_on_label_alone AFTER INSERT ON file_labels WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (NEW.file_id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
CREATE TRIGGER protection_on_label_gone AFTER DELETE ON file_label_values WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (OLD.file_id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
CREATE TRIGGER protection_on_label_off AFTER DELETE ON file_labels WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (OLD.file_id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
CREATE TRIGGER protection_on_text AFTER DELETE ON text_pending WHEN EXISTS (SELECT 1 FROM protection_rules)
BEGIN
	INSERT INTO protection_pending (file_id) VALUES (OLD.file_id) ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
END;
`
