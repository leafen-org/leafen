package store

// importTimesInPacific sets right the times of what Google Drive's own folder
// downloads brought before their times were read as Google writes them: in
// US Pacific time, saying no zone (v3/import_times.go). Read as UTC, each came
// eight hours early, seven in summer, and importing again doesn't write it
// over, as nothing changed at the source.
//
// What it sets right is what an import of Google Drive's archives brought
// into a folder no Takeout went into, every ZIP of which has the name Google
// gives its downloads ("<folder>-<UTC time>Z-1-001.zip"): another ZIP may say
// its entries' zone, which those of Google's never do, and the ZIP itself is
// gone. A file is known as one read so by the mark it was kept with — its
// content's CRC-32 and size, then, with no time after them — and a folder by
// having been made before the first file that has one. Its time is one an
// MS-DOS field gives, in whole even seconds; a file a list brought is left as
// it is. A file changed or renamed here since keeps the time of that change:
// only the time it had at the source is set right, with the versions that came
// from there. The importing person's own time of change goes with the file's,
// where it was that; the mark takes the source's time as imports now keep it,
// so a document Google writes out anew is the same one when it comes again;
// the change log says each file whose time changed.
//
// Pacific time is the US rule: from the second Sunday of March to the first
// of November, 2:00 by the clock, since 2007; the first Sunday of April to
// the last of October before; the last of April before 1987. A time the clock
// skips or has twice is taken in summer time, as Go's time.Date does.
const importTimesInPacific = `
CREATE TEMP TABLE pacific_places (place TEXT PRIMARY KEY, since TEXT);
INSERT OR IGNORE INTO pacific_places (place)
	SELECT m.folder_id FROM imports m WHERE m.source = 'googleDrive' AND m.way = 'archives'
		AND NOT EXISTS (SELECT 1 FROM imports t WHERE t.folder_id = m.folder_id AND t.products <> '[]')
		AND NOT EXISTS (SELECT 1 FROM imports t JOIN import_archives a ON a.import_id = t.id
			WHERE t.folder_id = m.folder_id AND t.source = 'googleDrive' AND t.way = 'archives'
			AND a.name NOT GLOB '*-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]T[0-9][0-9][0-9][0-9][0-9][0-9]Z-*');
UPDATE pacific_places SET since = (SELECT MIN(COALESCE(r.received_time, g.received_time)) FROM import_items n
	LEFT JOIN revisions r ON r.id = n.revision_id LEFT JOIN purged_revisions g ON g.id = n.revision_id
	WHERE n.place = pacific_places.place AND n.sign GLOB 'crc32:*:*:*');

CREATE TEMP TABLE pacific_items (file_id TEXT PRIMARY KEY, revision_id TEXT NOT NULL, was TEXT NOT NULL,
	untouched INTEGER NOT NULL, purged INTEGER NOT NULL);
INSERT OR IGNORE INTO pacific_items (file_id, revision_id, was, untouched, purged)
	SELECT f.id, i.revision_id, f.origin_modified_time,
		f.modified_time = f.origin_modified_time AND COALESCE(f.head_revision_id, '') = i.revision_id, 0
	FROM import_items i JOIN pacific_places s ON s.place = i.place JOIN files f ON f.id = i.file_id
	WHERE f.origin_source = 'import:googleDrive'
		AND NOT EXISTS (SELECT 1 FROM import_listed l WHERE l.place = i.place AND l.target = i.origin)
		AND (i.sign GLOB 'crc32:*:*' AND i.sign NOT GLOB 'crc32:*:*:*'
			OR i.sign = '' AND i.origin GLOB '*/' AND (s.since IS NULL OR f.created_time < s.since))
		AND f.origin_modified_time GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][02468].000Z'
		AND f.origin_modified_time > '1981';
INSERT OR IGNORE INTO pacific_items (file_id, revision_id, was, untouched, purged)
	SELECT f.id, i.revision_id, f.origin_modified_time,
		f.modified_time = f.origin_modified_time AND COALESCE(f.head_revision_id, '') = i.revision_id, 1
	FROM import_items i JOIN pacific_places s ON s.place = i.place JOIN purged_files f ON f.id = i.file_id
	WHERE f.origin_source = 'import:googleDrive'
		AND NOT EXISTS (SELECT 1 FROM import_listed l WHERE l.place = i.place AND l.target = i.origin)
		AND (i.sign GLOB 'crc32:*:*' AND i.sign NOT GLOB 'crc32:*:*:*'
			OR i.sign = '' AND i.origin GLOB '*/' AND (s.since IS NULL OR f.created_time < s.since))
		AND f.origin_modified_time GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][02468].000Z'
		AND f.origin_modified_time > '1981';

-- The versions imports wrote: those up to the one the last of them did.
CREATE TEMP TABLE pacific_versions (id TEXT PRIMARY KEY, purged INTEGER NOT NULL);
INSERT OR IGNORE INTO pacific_versions (id, purged)
	SELECT r.id, 0 FROM pacific_items p JOIN revisions c ON c.id = p.revision_id JOIN revisions r ON r.file_id = p.file_id
	WHERE r.received_time <= c.received_time
		AND r.modified_time GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][02468].000Z'
		AND r.modified_time > '1981';
INSERT OR IGNORE INTO pacific_versions (id, purged)
	SELECT r.id, 1 FROM pacific_items p JOIN purged_revisions c ON c.id = p.revision_id JOIN purged_revisions r ON r.file_id = p.file_id
	WHERE p.purged AND r.received_time <= c.received_time
		AND r.modified_time GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][02468].000Z'
		AND r.modified_time > '1981';

-- Each time as it was read, a wall clock in Pacific time, and what it is.
CREATE TEMP TABLE pacific_times (was TEXT PRIMARY KEY, wall TEXT, summer_from TEXT, summer_to TEXT, fixed TEXT);
INSERT OR IGNORE INTO pacific_times (was) SELECT was FROM pacific_items;
INSERT OR IGNORE INTO pacific_times (was) SELECT modified_time FROM revisions WHERE id IN (SELECT id FROM pacific_versions WHERE NOT purged);
INSERT OR IGNORE INTO pacific_times (was) SELECT modified_time FROM purged_revisions WHERE id IN (SELECT id FROM pacific_versions WHERE purged);
UPDATE pacific_times SET wall = datetime(substr(was, 1, 19)),
	summer_from = datetime(substr(was, 1, 4) || CASE WHEN was >= '2007' THEN '-03-08' WHEN was >= '1987' THEN '-04-01' ELSE '-04-24' END,
		'weekday 0', '+2 hours'),
	summer_to = datetime(substr(was, 1, 4) || CASE WHEN was >= '2007' THEN '-11-01' ELSE '-10-25' END, 'weekday 0', '+2 hours');
UPDATE pacific_times SET fixed = strftime('%Y-%m-%dT%H:%M:%fZ', wall,
	CASE WHEN wall >= summer_from AND wall < summer_to THEN '+7 hours' ELSE '+8 hours' END);

UPDATE files SET modified_time = (SELECT t.fixed FROM pacific_items p JOIN pacific_times t ON t.was = p.was WHERE p.file_id = files.id),
	version = version + 1
	WHERE id IN (SELECT file_id FROM pacific_items WHERE untouched AND NOT purged);
UPDATE files SET origin_modified_time = (SELECT t.fixed FROM pacific_items p JOIN pacific_times t ON t.was = p.was WHERE p.file_id = files.id)
	WHERE id IN (SELECT file_id FROM pacific_items WHERE NOT purged);
UPDATE purged_files SET modified_time = (SELECT t.fixed FROM pacific_items p JOIN pacific_times t ON t.was = p.was WHERE p.file_id = purged_files.id)
	WHERE id IN (SELECT file_id FROM pacific_items WHERE untouched AND purged);
UPDATE purged_files SET origin_modified_time = (SELECT t.fixed FROM pacific_items p JOIN pacific_times t ON t.was = p.was
	WHERE p.file_id = purged_files.id) WHERE id IN (SELECT file_id FROM pacific_items WHERE purged);
UPDATE revisions SET modified_time = (SELECT fixed FROM pacific_times WHERE was = revisions.modified_time)
	WHERE id IN (SELECT id FROM pacific_versions WHERE NOT purged);
UPDATE purged_revisions SET modified_time = (SELECT fixed FROM pacific_times WHERE was = purged_revisions.modified_time)
	WHERE id IN (SELECT id FROM pacific_versions WHERE purged);
UPDATE file_user_state SET modified_by_me_time = (SELECT t.fixed FROM pacific_items p JOIN pacific_times t ON t.was = p.was
	WHERE p.file_id = file_user_state.file_id)
	WHERE file_id IN (SELECT file_id FROM pacific_items)
		AND modified_by_me_time = (SELECT was FROM pacific_items p WHERE p.file_id = file_user_state.file_id);
UPDATE import_items SET sign = sign || ':' || (SELECT t.fixed FROM pacific_items p JOIN pacific_times t ON t.was = p.was
	WHERE p.file_id = import_items.file_id)
	WHERE place IN (SELECT place FROM pacific_places) AND sign GLOB 'crc32:*:*' AND sign NOT GLOB 'crc32:*:*:*'
		AND file_id IN (SELECT file_id FROM pacific_items);
INSERT INTO changes (change_type, file_id, removed, time)
	SELECT 'file', file_id, 0, strftime('%Y-%m-%dT%H:%M:%fZ', 'now') FROM pacific_items WHERE untouched AND NOT purged;

DROP TABLE pacific_times;
DROP TABLE pacific_versions;
DROP TABLE pacific_items;
DROP TABLE pacific_places;
`
