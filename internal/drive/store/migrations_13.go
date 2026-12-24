package store

// The drive's migrations from the 13th on (migrations.go).
var migrationsFrom13 = []migration{
	{version: 13, sql: `
-- Whether the person's screens offer making Hangul files: NULL until it is
-- decided — on once their screens are in Korean, and kept so — or they set it.
ALTER TABLE user_settings ADD COLUMN hangul_files INTEGER;
`},
	{version: 14, sql: `
-- When the editor holding a file's lock took it, kept while they renew it:
-- others see who is editing and since when.
ALTER TABLE editor_locks ADD COLUMN locked_time TEXT NOT NULL DEFAULT '';
`},
	{version: 15, sql: `
-- Comments on a file, as Google's comments resource: kept beside the file,
-- not in it, so anyone who may comment does, even while an editor holds the
-- file; each with its replies, which may resolve or reopen it.
CREATE TABLE comments (
	id            TEXT PRIMARY KEY,
	file_id       TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	author_id     TEXT NOT NULL,
	content       TEXT NOT NULL,
	anchor        TEXT,
	quoted_mime   TEXT,
	quoted_value  TEXT,
	resolved      INTEGER NOT NULL DEFAULT 0,
	deleted       INTEGER NOT NULL DEFAULT 0,
	created_time  TEXT NOT NULL,
	modified_time TEXT NOT NULL
);
CREATE INDEX comments_file ON comments(file_id, created_time);
CREATE TABLE comment_replies (
	id            TEXT PRIMARY KEY,
	comment_id    TEXT NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
	author_id     TEXT NOT NULL,
	content       TEXT NOT NULL,
	action        TEXT NOT NULL DEFAULT '',
	deleted       INTEGER NOT NULL DEFAULT 0,
	created_time  TEXT NOT NULL,
	modified_time TEXT NOT NULL
);
CREATE INDEX comment_replies_comment ON comment_replies(comment_id, created_time);
`},
	{version: 16, sql: `
-- A resumable upload's pieces as they arrive, each kept in the drive's
-- area of the stored files (so each is written only while the data disk
-- stays above the floor the server keeps free), in order by where it starts.
CREATE TABLE upload_parts (
	upload_id TEXT NOT NULL REFERENCES uploads(id) ON DELETE CASCADE,
	offset    INTEGER NOT NULL,
	key       TEXT NOT NULL,
	size      INTEGER NOT NULL,
	PRIMARY KEY (upload_id, offset)
);
CREATE INDEX upload_parts_key ON upload_parts(key);
`},
	{version: 17, sql: `
-- When the server took each version in, which its keeping counts from — not
-- the modifiedTime a client may set to a file's time on a computer. Versions
-- from before count from their modifiedTime. Purged items' versions keep the
-- same columns, as they are moved back and forth whole.
ALTER TABLE revisions ADD COLUMN received_time TEXT NOT NULL DEFAULT '';
UPDATE revisions SET received_time = modified_time;
ALTER TABLE purged_revisions ADD COLUMN received_time TEXT NOT NULL DEFAULT '';
UPDATE purged_revisions SET received_time = modified_time;
`},
	{version: 18, sql: `
-- The files whose current version's text is still to read for search,
-- kept as each gets a new current version (the triggers), so finding them
-- reads only these, never every file.
CREATE TABLE text_pending (
	file_id TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE
);
INSERT INTO text_pending (file_id) SELECT f.id FROM files f LEFT JOIN file_texts t ON t.file_id = f.id
	WHERE f.head_revision_id IS NOT NULL AND (t.revision_id IS NULL OR t.revision_id <> f.head_revision_id);
CREATE TRIGGER text_pending_on_insert AFTER INSERT ON files WHEN NEW.head_revision_id IS NOT NULL
BEGIN
	INSERT OR IGNORE INTO text_pending (file_id) VALUES (NEW.id);
END;
CREATE TRIGGER text_pending_on_head AFTER UPDATE OF head_revision_id ON files
	WHEN NEW.head_revision_id IS NOT NULL AND NEW.head_revision_id IS NOT OLD.head_revision_id
BEGIN
	INSERT OR IGNORE INTO text_pending (file_id) VALUES (NEW.id);
END;
`},
	{version: 19, sql: `
-- A file whose text couldn't be read is read again later, each time later
-- (retry_after), and after so many failures is kept as one that couldn't be
-- read (file_texts.failed) — never as one read with no words.
ALTER TABLE text_pending ADD COLUMN failures INTEGER NOT NULL DEFAULT 0;
ALTER TABLE text_pending ADD COLUMN retry_after TEXT NOT NULL DEFAULT '';
ALTER TABLE file_texts ADD COLUMN failed INTEGER NOT NULL DEFAULT 0;
`},
	{version: 20, sql: `
-- Text files were read for search as having no words; their current
-- versions are read again, now that a text file's words are its content.
INSERT OR IGNORE INTO text_pending (file_id) SELECT f.id FROM files f
	WHERE f.head_revision_id IS NOT NULL AND (f.mime_type LIKE 'text/%' OR f.mime_type IN ('application/json', 'application/xml')
		OR f.mime_type LIKE '%+json' OR f.mime_type LIKE '%+xml');
`},
	{version: 21, sql: `
-- An import finds what an earlier one brought by its path in the folder it
-- goes to, and permanent deletion lets go of the shortcuts to an item, each
-- by an index rather than reading the folder's or the whole drive's items.
CREATE INDEX files_origin_path ON files(parent_id, origin_source, origin_path) WHERE origin_source IS NOT NULL;
CREATE INDEX files_shortcut_target ON files(shortcut_target_id) WHERE shortcut_target_id IS NOT NULL;
`},
	{version: 22, sql: `
-- What each person keeps in My Drive and each shared drive keeps, in bytes
-- and items, kept as files change (the triggers): a person's under their id
-- with no drive, a shared drive's under its id with no person. A storage
-- limit, about.get and the console read one row, never every file. A shared
-- drive's top folder isn't one of its items.
CREATE TABLE usage (
	owner_id TEXT NOT NULL,
	drive_id TEXT NOT NULL,
	bytes    INTEGER NOT NULL DEFAULT 0,
	items    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (owner_id, drive_id)
) WITHOUT ROWID;
INSERT INTO usage (owner_id, drive_id, bytes, items)
	SELECT CASE WHEN drive_id IS NULL THEN COALESCE(owner_id, '') ELSE '' END, COALESCE(drive_id, ''), COALESCE(SUM(size), 0),
		SUM(CASE WHEN id = drive_id THEN 0 ELSE 1 END)
	FROM files GROUP BY 1, 2;
CREATE TRIGGER usage_on_insert AFTER INSERT ON files
BEGIN
	INSERT INTO usage (owner_id, drive_id, bytes, items)
		VALUES (CASE WHEN NEW.drive_id IS NULL THEN COALESCE(NEW.owner_id, '') ELSE '' END, COALESCE(NEW.drive_id, ''), COALESCE(NEW.size, 0),
			CASE WHEN NEW.id = NEW.drive_id THEN 0 ELSE 1 END)
		ON CONFLICT (owner_id, drive_id) DO UPDATE SET bytes = bytes + excluded.bytes, items = items + excluded.items;
END;
CREATE TRIGGER usage_on_delete AFTER DELETE ON files
BEGIN
	UPDATE usage SET bytes = bytes - COALESCE(OLD.size, 0), items = items - (CASE WHEN OLD.id = OLD.drive_id THEN 0 ELSE 1 END)
		WHERE owner_id = (CASE WHEN OLD.drive_id IS NULL THEN COALESCE(OLD.owner_id, '') ELSE '' END) AND drive_id = COALESCE(OLD.drive_id, '');
END;
CREATE TRIGGER usage_on_update AFTER UPDATE OF size, owner_id, drive_id ON files
	WHEN NEW.size IS NOT OLD.size OR NEW.owner_id IS NOT OLD.owner_id OR NEW.drive_id IS NOT OLD.drive_id
BEGIN
	UPDATE usage SET bytes = bytes - COALESCE(OLD.size, 0), items = items - (CASE WHEN OLD.id = OLD.drive_id THEN 0 ELSE 1 END)
		WHERE owner_id = (CASE WHEN OLD.drive_id IS NULL THEN COALESCE(OLD.owner_id, '') ELSE '' END) AND drive_id = COALESCE(OLD.drive_id, '');
	INSERT INTO usage (owner_id, drive_id, bytes, items)
		VALUES (CASE WHEN NEW.drive_id IS NULL THEN COALESCE(NEW.owner_id, '') ELSE '' END, COALESCE(NEW.drive_id, ''), COALESCE(NEW.size, 0),
			CASE WHEN NEW.id = NEW.drive_id THEN 0 ELSE 1 END)
		ON CONFLICT (owner_id, drive_id) DO UPDATE SET bytes = bytes + excluded.bytes, items = items + excluded.items;
END;
`},
	{version: 23, sql: `
-- Who may download, copy and print an item, as Google's downloadRestrictions
-- keeps it: beside copy_requires_writer_permission (not its readers), its
-- writers too — not its owner, nor a shared drive's managers. Purged items
-- keep it, written by the files' column names.
ALTER TABLE files ADD COLUMN download_restricted_for_writers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE purged_files ADD COLUMN download_restricted_for_writers INTEGER NOT NULL DEFAULT 0;
`},
	{version: 24, first: handOver, rebuilds: []string{"members", "drives"}, sql: `
-- The organization is the family's (directory.db): its units, the settings
-- on them, the allowlisted domains and which unit each person is in are the
-- directory's, taken from here just before (organization.go). The drive
-- keeps the organization's ID, which its records are under, and a shared
-- drive's unit by its ID alone.
CREATE TABLE members_kept (
	user_id         TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	root_folder_id  TEXT NOT NULL,
	joined_time     TEXT NOT NULL,
	display_name    TEXT NOT NULL DEFAULT '',
	email_address   TEXT NOT NULL DEFAULT '',
	-- When the server deleted the account, its name kept for what it left
	-- in the drive; NULL for one that is there.
	left_time       TEXT
);
INSERT INTO members_kept (user_id, organization_id, root_folder_id, joined_time, display_name, email_address)
	SELECT user_id, organization_id, root_folder_id, joined_time, display_name, email_address FROM members;
DROP TABLE members;
ALTER TABLE members_kept RENAME TO members;

CREATE TABLE drives_kept (
	id                                            TEXT PRIMARY KEY,
	organization_id                               TEXT NOT NULL REFERENCES organizations(id),
	org_unit_id                                   TEXT,
	name                                          TEXT NOT NULL,
	color_rgb                                     TEXT,
	theme_id                                      TEXT,
	created_time                                  TEXT NOT NULL,
	deleted_time                                  TEXT,
	admin_managed_restrictions                    INTEGER NOT NULL DEFAULT 0,
	copy_requires_writer_permission               INTEGER NOT NULL DEFAULT 0,
	domain_users_only                             INTEGER NOT NULL DEFAULT 0,
	drive_members_only                            INTEGER NOT NULL DEFAULT 0,
	sharing_folders_requires_organizer_permission INTEGER NOT NULL DEFAULT 0,
	download_restriction                          TEXT,
	request_id                                    TEXT,
	created_by                                    TEXT
);
INSERT INTO drives_kept (id, organization_id, org_unit_id, name, color_rgb, theme_id, created_time, deleted_time,
		admin_managed_restrictions, copy_requires_writer_permission, domain_users_only, drive_members_only,
		sharing_folders_requires_organizer_permission, download_restriction, request_id, created_by)
	SELECT id, organization_id, org_unit_id, name, color_rgb, theme_id, created_time, deleted_time,
		admin_managed_restrictions, copy_requires_writer_permission, domain_users_only, drive_members_only,
		sharing_folders_requires_organizer_permission, download_restriction, request_id, created_by FROM drives;
DROP TABLE drives;
ALTER TABLE drives_kept RENAME TO drives;
CREATE UNIQUE INDEX drives_request ON drives(created_by, request_id) WHERE request_id IS NOT NULL;
CREATE INDEX drives_unit ON drives(org_unit_id);

DROP TABLE org_unit_settings;
DROP TABLE allowed_domains;
DROP TABLE org_units;
ALTER TABLE organizations DROP COLUMN name;
ALTER TABLE organizations DROP COLUMN created_time;
`},
	{version: 25, sql: `
-- How an editor made a version — saved by the person ('saved'), by itself
-- ('autosaved'), or one restored ('restored'); '' for one uploaded — and
-- since when it holds the editor's work: an automatic save takes the place
-- of the one before it for half an hour, so a version is a stretch of work,
-- not each few seconds of it. And the name a person gave a version ('' for
-- none), which keeps it. Purged versions keep all three.
ALTER TABLE revisions ADD COLUMN save_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE revisions ADD COLUMN begun_time TEXT NOT NULL DEFAULT '';
ALTER TABLE revisions ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_revisions ADD COLUMN save_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_revisions ADD COLUMN begun_time TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_revisions ADD COLUMN name TEXT NOT NULL DEFAULT '';
UPDATE revisions SET save_kind = 'saved' WHERE editor_saved = 1;
`},
	{version: 26, sql: activityPlaces},
	{version: 27, sql: listSets},
	{version: 28, sql: searchAgain},
	{version: 29, sql: textNext},
	{version: 30, sql: upkeepDue},
	{version: 31, sql: removedFromViews},
	{version: 37, sql: filePictures},
	{version: 38, sql: commentTasks},
	{version: 39, sql: afterItems},
	{version: 40, sql: imports},
	{version: 42, rebuilds: []string{"notifications"}, sql: templateGallery},
	{version: 43, sql: outsideEditors},
	{version: 46, sql: purgedWhole},
	{version: 47, sql: foundByAll},
	{version: 48, sql: versionsReplacing},
	{version: 49, rebuilds: []string{"notifications"}, sql: sharingSets},
	{version: 50, sql: carried},
	{version: 51, sql: labels},
	{version: 52, sql: signatureRequests},
	{version: 53, sql: logEvents},
	{version: 54, sql: protection},
	{version: 55, sql: vault},
	{version: 56, sql: trust},
	{version: 57, sql: viewHistory},
	{version: 58, sql: seenPages},
	{version: 59, sql: keptRightly},
	{version: 60, sql: recentSearches},
	{version: 61, sql: namesSorted},
	{version: 62, sql: digests},
	{version: 63, sql: channels},
	{version: 64, sql: mediaFacts},
	{version: 65, sql: editorsOfLocks},
	{version: 66, sql: keptKeys},
	{version: 67, sql: defaultTemplates},
	{version: 68, sql: channelSignIns},
	{version: 69, sql: dataMigrations},
	{version: 70, sql: defaultApps},
	{version: 71, sql: pageSheets},
	{version: 72, sql: pagesAll},
	{version: 73, sql: captionTracks},
	{version: 74, sql: replacedFiles},
	{version: 75, sql: approvalsWaiting},
	{version: 76, sql: usageWhole},
	{version: 77, sql: purgedGiven},
	{version: 78, sql: editLevels},
	{version: 79, sql: descriptionLines},
	{version: 80, sql: unsuggested},
	{version: 81, sql: editorSignIns},
	{version: 82, sql: approvalSteps},
	{version: 83, sql: changesLeft},
	{version: 84, sql: changesTaken},
	{version: 85, sql: releasedBlobs},
	{version: 86, sql: audienceQuestions},
	{version: 87, sql: documentStyles},
	{version: 89, sql: unorganized},
	{version: 90, sql: officeView},
	{version: 91, sql: othersOutOfTrash},
	{version: 92, sql: reportWords},
	{version: 93, sql: importSettings},
	{version: 94, sql: importTimesInPacific},
	{version: 95, sql: publishedFiles},
	{version: 96, sql: audienceTallies},
	{version: 97, sql: chartsNamed},
	{version: 98, sql: alertsDeleted},
	{version: 99, sql: filesLeftAsMade},
	{version: 100, sql: tokensSealed},
	{version: 101, sql: fileSuggestions},
	{version: 102, sql: leftPlaces},
	{version: 103, sql: publishedCopies},
	{version: 104, sql: copiesUncropped},
	{version: 105, sql: officeUsage},
	{version: 106, sql: suggestionsUnseen},
	{version: 107, sql: renamedFiles},
	{version: 108, sql: changedByWhom},
	{version: 109, sql: sharesByWhom},
	{version: 110, sql: editorPages},
	{version: 111, sql: hangulWords},
	{version: 112, sql: labelUses},
	{version: 113, sql: editorLockPages},
	{version: 114, sql: folderColors},
	{version: 115, sql: filmParts},
	{version: 116, sql: zipWords},
	{version: 117, sql: revisionLocale},
	{version: 118, sql: sharesWithWhom},
	{version: 119, sql: appPlaces},
}
