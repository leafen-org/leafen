package store

// What the 26th migration on (migrations_13.go) lay down: what lists, the
// history, the search and the upkeep read instead of everything.

// activityPlaces keeps an action in the history of each drive it belongs to:
// the top folder of the My Drive, or the shared drive, the item was in when
// it was done, and for a move across drives both. A drive's history, and a
// large folder's, is read through it newest first only as far as a page
// goes, never through every action on the server. What was done before is
// placed where its item is now, or for one that is gone in its folder's
// drive, or else in the drive of who did it.
const activityPlaces = `
CREATE TABLE activity_places (
	place_id    TEXT NOT NULL,
	time        TEXT NOT NULL,
	activity_id INTEGER NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
	PRIMARY KEY (place_id, time, activity_id)
) WITHOUT ROWID;
CREATE INDEX activity_places_activity ON activity_places(activity_id);
INSERT INTO activity_places (place_id, time, activity_id)
	SELECT place, time, id FROM (
		SELECT a.id, a.time, COALESCE(
			(SELECT COALESCE(f.drive_id, (SELECT m.root_folder_id FROM members m WHERE m.user_id = f.owner_id)) FROM files f WHERE f.id = a.file_id),
			a.drive_id,
			(SELECT COALESCE(p.drive_id, (SELECT m.root_folder_id FROM members m WHERE m.user_id = p.owner_id)) FROM files p WHERE p.id = a.parent_id),
			(SELECT m.root_folder_id FROM members m WHERE m.user_id = a.actor_id)) AS place
		FROM activities a)
	WHERE place IS NOT NULL;
`

// listSets keeps apart what a person's lists start from, so each list reads
// what it shows rather than every item on the server:
//
//   - guests: the items one person keeps in another's folder (a file put in
//     a folder shared with them, or one whose ownership came to them), kept
//     as items are made, moved and change hands (the triggers) — in a My
//     Drive alone, a shared drive's items having no owner;
//   - file_user_state.others: what a person keeps of an item that isn't
//     theirs, or wasn't when they first did, such as one they opened by a
//     link;
//   - the indexes a list's order and filter read in order.
const listSets = `
CREATE TABLE guests (
	file_id  TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	owner_id TEXT NOT NULL,
	host_id  TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX guests_owner ON guests(owner_id);
CREATE INDEX guests_host ON guests(host_id);
INSERT INTO guests (file_id, owner_id, host_id)
	SELECT c.id, c.owner_id, p.owner_id FROM files c JOIN files p ON p.id = c.parent_id
	WHERE c.drive_id IS NULL AND p.drive_id IS NULL AND c.owner_id <> p.owner_id;
CREATE TRIGGER guests_on_insert AFTER INSERT ON files WHEN NEW.drive_id IS NULL AND NEW.owner_id IS NOT NULL AND NEW.parent_id IS NOT NULL
BEGIN
	INSERT INTO guests (file_id, owner_id, host_id) SELECT NEW.id, NEW.owner_id, p.owner_id FROM files p
		WHERE p.id = NEW.parent_id AND p.drive_id IS NULL AND p.owner_id <> NEW.owner_id;
END;
CREATE TRIGGER guests_on_move AFTER UPDATE OF parent_id, owner_id, drive_id ON files
	WHEN NEW.parent_id IS NOT OLD.parent_id OR NEW.owner_id IS NOT OLD.owner_id OR NEW.drive_id IS NOT OLD.drive_id
BEGIN
	DELETE FROM guests WHERE file_id = NEW.id;
	INSERT INTO guests (file_id, owner_id, host_id) SELECT NEW.id, NEW.owner_id, p.owner_id FROM files p
		WHERE p.id = NEW.parent_id AND NEW.drive_id IS NULL AND p.drive_id IS NULL AND p.owner_id <> NEW.owner_id;
END;
-- A folder that changes hands changes whose folder each item in it is kept in.
CREATE TRIGGER guests_on_folder_owner AFTER UPDATE OF owner_id, drive_id ON files
	WHEN NEW.mime_type = 'application/vnd.google-apps.folder' AND (NEW.owner_id IS NOT OLD.owner_id OR NEW.drive_id IS NOT OLD.drive_id)
BEGIN
	DELETE FROM guests WHERE file_id IN (SELECT c.id FROM files c WHERE c.parent_id = NEW.id);
	INSERT INTO guests (file_id, owner_id, host_id) SELECT c.id, c.owner_id, NEW.owner_id FROM files c
		WHERE c.parent_id = NEW.id AND NEW.drive_id IS NULL AND c.drive_id IS NULL AND c.owner_id <> NEW.owner_id;
END;

ALTER TABLE file_user_state ADD COLUMN others INTEGER NOT NULL DEFAULT 0;
UPDATE file_user_state SET others = 1 WHERE user_id IS NOT (SELECT f.owner_id FROM files f WHERE f.id = file_user_state.file_id);
CREATE TRIGGER others_on_state AFTER INSERT ON file_user_state
	WHEN NEW.user_id IS NOT (SELECT f.owner_id FROM files f WHERE f.id = NEW.file_id)
BEGIN
	UPDATE file_user_state SET others = 1 WHERE file_id = NEW.file_id AND user_id = NEW.user_id;
END;
CREATE TRIGGER others_on_owner AFTER UPDATE OF owner_id ON files WHEN NEW.owner_id IS NOT OLD.owner_id AND OLD.owner_id IS NOT NULL
BEGIN
	UPDATE file_user_state SET others = 1 WHERE file_id = NEW.id AND user_id = OLD.owner_id;
END;
CREATE INDEX file_user_state_others ON file_user_state(user_id) WHERE others = 1;
CREATE INDEX file_user_state_starred ON file_user_state(user_id) WHERE starred = 1;
CREATE INDEX file_user_state_viewed ON file_user_state(user_id, viewed_by_me_time, file_id) WHERE viewed_by_me_time IS NOT NULL;
CREATE INDEX file_user_state_modified ON file_user_state(user_id, modified_by_me_time, file_id) WHERE modified_by_me_time IS NOT NULL;
CREATE INDEX file_user_state_shared ON file_user_state(user_id, shared_with_me_time, file_id) WHERE shared_with_me_time IS NOT NULL;

CREATE INDEX files_folders ON files(parent_id) WHERE mime_type = 'application/vnd.google-apps.folder';
CREATE INDEX files_in_by_name ON files(parent_id, trashed, (mime_type = 'application/vnd.google-apps.folder'), name COLLATE NOCASE);
CREATE INDEX files_in_by_time ON files(parent_id, trashed, (mime_type = 'application/vnd.google-apps.folder'), modified_time);
CREATE INDEX files_owner_kind ON files(owner_id, mime_type, modified_time);
CREATE INDEX files_drive_kind ON files(drive_id, mime_type, modified_time);
CREATE INDEX files_owner_trash ON files(owner_id, trashed_time) WHERE explicitly_trashed = 1;
CREATE INDEX files_drive_trash ON files(drive_id, trashed_time) WHERE explicitly_trashed = 1;
`

// searchAgain has every item written to the search index again, where each
// may be seen from being kept with it now (v3/search.go), and each at the
// place in the index its own time gives it, which the newest are listed and
// a stretch of time is read by: an entry written before stands where it was
// written. The last changed go first, so they are found first while the rest
// are still written. The change log brings the index what changes after.
const searchAgain = `
CREATE TABLE search_again (
	seq     INTEGER PRIMARY KEY,
	file_id TEXT NOT NULL UNIQUE
);
INSERT INTO search_again (file_id) SELECT id FROM files WHERE parent_id IS NOT NULL ORDER BY modified_time DESC;
`

// textNext keeps the files whose words are still to read in the order they
// are picked (v3/search_texts.go), so picking a few reads a few; and a new
// version starts afresh, where it waited as long as the one before it did.
const textNext = `
CREATE INDEX text_pending_next ON text_pending(failures, retry_after);
DROP TRIGGER text_pending_on_head;
CREATE TRIGGER text_pending_on_head AFTER UPDATE OF head_revision_id ON files
	WHEN NEW.head_revision_id IS NOT NULL AND NEW.head_revision_id IS NOT OLD.head_revision_id
BEGIN
	INSERT INTO text_pending (file_id) VALUES (NEW.id) ON CONFLICT (file_id) DO UPDATE SET failures = 0, retry_after = '' WHERE failures > 0;
END;
`

// upkeepDue keeps what the hourly upkeep lets go of by when it comes due
// (v3/upkeep.go): the files some version of which may, as each gets another
// version or one of its is no longer kept; what was deleted, by
// when; and how far the walk over the stored contents has gone.
const upkeepDue = `
CREATE TABLE revisions_due (
	file_id  TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	due_time TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX revisions_due_time ON revisions_due(due_time);
INSERT INTO revisions_due (file_id, due_time) SELECT file_id, '' FROM revisions GROUP BY file_id HAVING COUNT(*) > 1;
CREATE TRIGGER revisions_due_on_insert AFTER INSERT ON revisions
	WHEN EXISTS (SELECT 1 FROM revisions o WHERE o.file_id = NEW.file_id AND o.id <> NEW.id)
BEGIN
	INSERT INTO revisions_due (file_id, due_time) VALUES (NEW.file_id, '') ON CONFLICT (file_id) DO UPDATE SET due_time = '';
END;
CREATE TRIGGER revisions_due_on_release AFTER UPDATE OF keep_forever, name ON revisions
	WHEN NEW.keep_forever = 0 AND NEW.name = '' AND (OLD.keep_forever <> 0 OR OLD.name <> '')
BEGIN
	INSERT INTO revisions_due (file_id, due_time) VALUES (NEW.file_id, '') ON CONFLICT (file_id) DO UPDATE SET due_time = '';
END;
CREATE INDEX purged_files_time ON purged_files(purged_time);
CREATE TABLE upkeep_walks (
	name TEXT PRIMARY KEY,
	at   TEXT NOT NULL
) WITHOUT ROWID;
`

// removedFromViews marks an item someone else shared that the person took
// out of their views: it stays shared with them, and comes back when they
// open it or it is shared with them again.
const removedFromViews = `
ALTER TABLE file_user_state ADD COLUMN removed INTEGER NOT NULL DEFAULT 0;
`

// purgedWhole keeps with a file deleted for good all that goes back with it
// (v3/purged.go), beside its permissions, versions and comments: the rows
// of other tables that are the file's, each as a JSON object. The tables
// whose rows go with a file are found by the file, so deleting one reads
// only its own.
const purgedWhole = `
CREATE TABLE purged_rows (
	seq     INTEGER PRIMARY KEY,
	file_id TEXT NOT NULL,
	source  TEXT NOT NULL,
	kept    TEXT NOT NULL
);
CREATE INDEX purged_rows_file ON purged_rows(file_id, source);
CREATE INDEX notifications_file ON notifications(file_id);
CREATE INDEX workspace_items_file ON workspace_items(file_id);
CREATE INDEX editor_tokens_file ON editor_tokens(file_id);
CREATE INDEX approval_log_approval ON approval_log(approval_id);
`

// foundByAll finds what everyone in the organization may find by a search,
// not only open by its link (v3/discovered.go), and has the search index
// say so of each.
const foundByAll = `
CREATE INDEX permissions_found ON permissions(domain, file_id) WHERE type = 'domain' AND allow_file_discovery = 1;
INSERT OR IGNORE INTO search_again (file_id) SELECT file_id FROM permissions
	WHERE type = 'domain' AND allow_file_discovery = 1 AND file_id IS NOT NULL;
`

// versionsReplacing marks the versions that took another's place, not a
// file's first: the changes a person may take back across their drive
// (v3/rewind.go), found by when they came without reading every upload.
const versionsReplacing = `
ALTER TABLE revisions ADD COLUMN replaces INTEGER NOT NULL DEFAULT 0;
ALTER TABLE purged_revisions ADD COLUMN replaces INTEGER NOT NULL DEFAULT 0;
UPDATE revisions SET replaces = 1 WHERE EXISTS (SELECT 1 FROM revisions o WHERE o.file_id = revisions.file_id
	AND (o.received_time < revisions.received_time OR o.received_time = revisions.received_time AND o.rowid < revisions.rowid));
CREATE TRIGGER revisions_replacing_on_insert AFTER INSERT ON revisions
	WHEN NEW.replaces = 0 AND EXISTS (SELECT 1 FROM revisions o WHERE o.file_id = NEW.file_id AND o.id <> NEW.id)
BEGIN
	UPDATE revisions SET replaces = 1 WHERE id = NEW.id;
END;
CREATE INDEX revisions_replacing ON revisions(received_time) WHERE replaces = 1;
`

// recentSearches keeps what each person searched for lately
// (v3/searches.go), gone with their account; and the tasks given to each are
// found by whose they are, and what is open past the people it is given to by
// how it is.
const recentSearches = `
CREATE TABLE recent_searches (
	user_id TEXT NOT NULL,
	text    TEXT NOT NULL,
	time    TEXT NOT NULL,
	PRIMARY KEY (user_id, text)
) WITHOUT ROWID;
CREATE INDEX recent_searches_time ON recent_searches(user_id, time);
CREATE INDEX comments_assigned ON comments(assignee_id) WHERE assignee_id IS NOT NULL;
CREATE INDEX permissions_open ON permissions(type) WHERE type <> 'user';
CREATE INDEX permissions_waiting ON permissions(type) WHERE user_id IS NULL;
`

// namesSorted keeps each name as it sorts (names.go), and a folder's items
// by that: for a reader whose language puts its own letters first, and for
// one whose puts Latin ones.
const namesSorted = `
ALTER TABLE files ADD COLUMN name_key TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_files ADD COLUMN name_key TEXT NOT NULL DEFAULT '';
UPDATE files SET name_key = leafen_name_key(name);
UPDATE purged_files SET name_key = leafen_name_key(name);
DROP INDEX files_in_by_name;
CREATE INDEX files_in_by_name ON files(parent_id, trashed,
	(mime_type = 'application/vnd.google-apps.folder' OR shortcut_target_type IS 'application/vnd.google-apps.folder'), name_key);
CREATE INDEX files_in_by_latin_name ON files(parent_id, trashed,
	(mime_type = 'application/vnd.google-apps.folder' OR shortcut_target_type IS 'application/vnd.google-apps.folder'), replace(name_key, 'K', 'Z'));
`

// digests keeps the day each person last used the drive and the day the
// mail of what waits for them last went (v3/digest.go), and whether they
// want it.
const digests = `
ALTER TABLE members ADD COLUMN seen_day TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN digest_day TEXT NOT NULL DEFAULT '';
ALTER TABLE user_settings ADD COLUMN notify_digest INTEGER NOT NULL DEFAULT 1;
`

// replacedFiles keeps on each file when a version last took another's place
// in it, so the changes a person may take back across their drive are found
// from their own files that changed, not among everyone's versions
// (v3/rewind.go). A file that changes hands takes its time with it.
const replacedFiles = `
ALTER TABLE files ADD COLUMN replaced_time TEXT;
ALTER TABLE purged_files ADD COLUMN replaced_time TEXT;
UPDATE files SET replaced_time = r.last FROM (SELECT file_id, MAX(received_time) AS last FROM revisions WHERE replaces = 1 GROUP BY file_id) r WHERE files.id = r.file_id;
CREATE TRIGGER files_replaced_on_insert AFTER INSERT ON revisions WHEN NEW.replaces = 1
BEGIN
	UPDATE files SET replaced_time = NEW.received_time WHERE id = NEW.file_id AND (replaced_time IS NULL OR replaced_time < NEW.received_time);
END;
CREATE TRIGGER files_replaced_on_update AFTER UPDATE OF replaces ON revisions WHEN NEW.replaces = 1
BEGIN
	UPDATE files SET replaced_time = NEW.received_time WHERE id = NEW.file_id AND (replaced_time IS NULL OR replaced_time < NEW.received_time);
END;
CREATE INDEX files_owner_replaced ON files(owner_id, replaced_time) WHERE replaced_time IS NOT NULL;
DROP INDEX revisions_replacing;
CREATE INDEX revisions_replacing ON revisions(file_id, received_time) WHERE replaces = 1;
`

// approvalsWaiting finds the approvals a person has to give and those they
// asked for that are open by whose they are (v3/query_places.go).
const approvalsWaiting = `
CREATE INDEX approval_reviewers_waiting ON approval_reviewers(reviewer_id) WHERE response = 'NO_RESPONSE';
CREATE INDEX approvals_initiator ON approvals(initiator_id) WHERE status = 'IN_PROGRESS';
`

// usageWhole counts beside a file's size the earlier versions that stay for
// good, kept forever or named, as the original's quotaBytesUsed does; the
// others go by themselves and count for nothing. And how much of what
// someone, or a shared drive, uses is in the trash is kept beside what they
// use in all: the drive's every page asks it of its person (about.get's
// usageInDriveTrash).
const usageWhole = `
ALTER TABLE files ADD COLUMN kept_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE purged_files ADD COLUMN kept_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE usage ADD COLUMN trashed_bytes INTEGER NOT NULL DEFAULT 0;
DROP TRIGGER usage_on_insert;
DROP TRIGGER usage_on_delete;
DROP TRIGGER usage_on_update;
CREATE INDEX revisions_kept ON revisions(file_id, size) WHERE (keep_forever = 1 OR name <> '');
UPDATE files SET kept_bytes = k.bytes FROM (SELECT r.file_id AS file, SUM(r.size) AS bytes FROM revisions r JOIN files f ON f.id = r.file_id
	WHERE (r.keep_forever = 1 OR r.name <> '') AND r.id IS NOT f.head_revision_id GROUP BY r.file_id) k WHERE files.id = k.file;
DELETE FROM usage;
INSERT INTO usage (owner_id, drive_id, bytes, items, trashed_bytes)
	SELECT CASE WHEN drive_id IS NULL THEN COALESCE(owner_id, '') ELSE '' END, COALESCE(drive_id, ''), SUM(COALESCE(size, 0) + kept_bytes),
		SUM(CASE WHEN id = drive_id THEN 0 ELSE 1 END), SUM(CASE WHEN trashed = 1 THEN COALESCE(size, 0) + kept_bytes ELSE 0 END)
	FROM files GROUP BY 1, 2;
CREATE TRIGGER usage_on_insert AFTER INSERT ON files
BEGIN
	INSERT INTO usage (owner_id, drive_id, bytes, items, trashed_bytes)
		VALUES (CASE WHEN NEW.drive_id IS NULL THEN COALESCE(NEW.owner_id, '') ELSE '' END, COALESCE(NEW.drive_id, ''), COALESCE(NEW.size, 0) + NEW.kept_bytes,
			CASE WHEN NEW.id = NEW.drive_id THEN 0 ELSE 1 END, CASE WHEN NEW.trashed = 1 THEN COALESCE(NEW.size, 0) + NEW.kept_bytes ELSE 0 END)
		ON CONFLICT (owner_id, drive_id) DO UPDATE SET bytes = bytes + excluded.bytes, items = items + excluded.items,
			trashed_bytes = trashed_bytes + excluded.trashed_bytes;
END;
CREATE TRIGGER usage_on_delete AFTER DELETE ON files
BEGIN
	UPDATE usage SET bytes = bytes - (COALESCE(OLD.size, 0) + OLD.kept_bytes), items = items - (CASE WHEN OLD.id = OLD.drive_id THEN 0 ELSE 1 END),
			trashed_bytes = trashed_bytes - (CASE WHEN OLD.trashed = 1 THEN COALESCE(OLD.size, 0) + OLD.kept_bytes ELSE 0 END)
		WHERE owner_id = (CASE WHEN OLD.drive_id IS NULL THEN COALESCE(OLD.owner_id, '') ELSE '' END) AND drive_id = COALESCE(OLD.drive_id, '');
END;
CREATE TRIGGER usage_on_update AFTER UPDATE OF size, kept_bytes, trashed, owner_id, drive_id ON files
	WHEN NEW.size IS NOT OLD.size OR NEW.kept_bytes IS NOT OLD.kept_bytes OR NEW.trashed IS NOT OLD.trashed
		OR NEW.owner_id IS NOT OLD.owner_id OR NEW.drive_id IS NOT OLD.drive_id
BEGIN
	UPDATE usage SET bytes = bytes - (COALESCE(OLD.size, 0) + OLD.kept_bytes), items = items - (CASE WHEN OLD.id = OLD.drive_id THEN 0 ELSE 1 END),
			trashed_bytes = trashed_bytes - (CASE WHEN OLD.trashed = 1 THEN COALESCE(OLD.size, 0) + OLD.kept_bytes ELSE 0 END)
		WHERE owner_id = (CASE WHEN OLD.drive_id IS NULL THEN COALESCE(OLD.owner_id, '') ELSE '' END) AND drive_id = COALESCE(OLD.drive_id, '');
	INSERT INTO usage (owner_id, drive_id, bytes, items, trashed_bytes)
		VALUES (CASE WHEN NEW.drive_id IS NULL THEN COALESCE(NEW.owner_id, '') ELSE '' END, COALESCE(NEW.drive_id, ''), COALESCE(NEW.size, 0) + NEW.kept_bytes,
			CASE WHEN NEW.id = NEW.drive_id THEN 0 ELSE 1 END, CASE WHEN NEW.trashed = 1 THEN COALESCE(NEW.size, 0) + NEW.kept_bytes ELSE 0 END)
		ON CONFLICT (owner_id, drive_id) DO UPDATE SET bytes = bytes + excluded.bytes, items = items + excluded.items,
			trashed_bytes = trashed_bytes + excluded.trashed_bytes;
END;
CREATE TRIGGER kept_on_insert AFTER INSERT ON revisions WHEN (NEW.keep_forever = 1 OR NEW.name <> '')
BEGIN
	UPDATE files SET kept_bytes = COALESCE((SELECT SUM(r.size) FROM revisions r INDEXED BY revisions_kept
		WHERE r.file_id = files.id AND (r.keep_forever = 1 OR r.name <> '') AND r.id IS NOT files.head_revision_id), 0) WHERE id = NEW.file_id;
END;
CREATE TRIGGER kept_on_delete AFTER DELETE ON revisions WHEN (OLD.keep_forever = 1 OR OLD.name <> '')
BEGIN
	UPDATE files SET kept_bytes = COALESCE((SELECT SUM(r.size) FROM revisions r INDEXED BY revisions_kept
		WHERE r.file_id = files.id AND (r.keep_forever = 1 OR r.name <> '') AND r.id IS NOT files.head_revision_id), 0) WHERE id = OLD.file_id;
END;
CREATE TRIGGER kept_on_update AFTER UPDATE OF keep_forever, name, size ON revisions
	WHEN (NEW.keep_forever = 1 OR NEW.name <> '') <> (OLD.keep_forever = 1 OR OLD.name <> '') OR (NEW.keep_forever = 1 OR NEW.name <> '') AND NEW.size <> OLD.size
BEGIN
	UPDATE files SET kept_bytes = COALESCE((SELECT SUM(r.size) FROM revisions r INDEXED BY revisions_kept
		WHERE r.file_id = files.id AND (r.keep_forever = 1 OR r.name <> '') AND r.id IS NOT files.head_revision_id), 0) WHERE id = NEW.file_id;
END;
CREATE TRIGGER kept_on_head AFTER UPDATE OF head_revision_id ON files
	WHEN NEW.head_revision_id IS NOT OLD.head_revision_id
		AND (OLD.kept_bytes > 0 OR EXISTS (SELECT 1 FROM revisions r INDEXED BY revisions_kept WHERE r.file_id = NEW.id AND (r.keep_forever = 1 OR r.name <> '')))
BEGIN
	UPDATE files SET kept_bytes = COALESCE((SELECT SUM(r.size) FROM revisions r INDEXED BY revisions_kept
		WHERE r.file_id = files.id AND (r.keep_forever = 1 OR r.name <> '') AND r.id IS NOT files.head_revision_id), 0) WHERE id = NEW.id;
END;
`

// purgedGiven finds what was deleted for good and had been given to someone
// by whom (v3/vault_search.go).
const purgedGiven = `
CREATE INDEX purged_permissions_user ON purged_permissions(user_id) WHERE user_id IS NOT NULL;
`
