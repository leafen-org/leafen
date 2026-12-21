package store

// leftPlaces keeps where what others own was in a folder that went in the
// trash, or for good: it went to its owner's My Drive then, and goes back as
// the folder comes out (v3/trash_back.go). home_id is where it was put, and
// after the last of the activities then: what its owner does later says
// whether it goes back.
//
// For the folders in the trash now, where things were is read from their
// history: in its owner's My Drive by someone else's doing (unorganized) with
// no move said, the last place an item's history gives it is the folder it
// was in. One its owner has renamed, shared or put in the trash there isn't
// kept, nor one whose history doesn't say. Nothing moves here, and what left
// a folder that is out already stays where it is, its owner's to put back:
// an upgrade opens no file to more people.
const leftPlaces = `
CREATE TABLE left_places (
	file_id   TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	folder_id TEXT NOT NULL,
	home_id   TEXT NOT NULL,
	after     INTEGER NOT NULL
) WITHOUT ROWID;
CREATE INDEX left_places_folder ON left_places(folder_id);
WITH sent(id, home, folder) AS (
	SELECT f.id, f.parent_id, (SELECT CASE a.action WHEN 'move' THEN substr(json_extract(a.detail, '$.addedParents[0].driveItem.name'), 7) ELSE a.parent_id END
		FROM activities a WHERE a.file_id = f.id AND a.action IN ('create', 'move') ORDER BY a.time DESC, a.id DESC LIMIT 1)
	FROM files f JOIN members m ON m.user_id = f.owner_id AND m.root_folder_id = f.parent_id
	WHERE f.unorganized = 1 AND f.drive_id IS NULL AND NOT EXISTS (SELECT 1 FROM activities a WHERE a.file_id = f.id
		AND a.action IN ('rename', 'permissionChange', 'delete') AND a.parent_id = f.parent_id))
INSERT INTO left_places (file_id, folder_id, home_id, after)
	SELECT sent.id, sent.folder, sent.home, (SELECT COALESCE(MAX(id), 0) FROM activities) FROM sent JOIN files p ON p.id = sent.folder
	WHERE sent.folder <> sent.home AND p.trashed = 1 AND p.drive_id IS NULL AND p.mime_type = 'application/vnd.google-apps.folder';
`
