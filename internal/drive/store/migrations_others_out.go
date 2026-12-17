package store

// othersOutOfTrash brings out of the trash what others own that went in with
// someone's folder. Only its owner puts an item in the trash: a folder going
// there takes nothing of others' along, which goes to its owner's My Drive,
// unorganized, as Google's does (v3/trash.go). What went in before stays
// hidden from its owner otherwise — in no list, search or trash of theirs —
// until the folder comes out or goes for good. Each such item, the first of
// others' on its way down from the folder, goes home with what went in with
// it; what its owner had put in the trash themselves stays where it is, in
// their trash. The change log says each moved, as the move does.
const othersOutOfTrash = `
CREATE TEMP TABLE others_out (id TEXT PRIMARY KEY, left_parent TEXT NOT NULL, home TEXT NOT NULL);
WITH RECURSIVE down(id, owner, depth) AS (
	SELECT id, owner_id, 0 FROM files WHERE trashed = 1 AND explicitly_trashed = 1 AND drive_id IS NULL
	UNION ALL SELECT f.id, down.owner, down.depth + 1 FROM files f JOIN down ON f.parent_id = down.id
		WHERE f.trashed = 1 AND f.explicitly_trashed = 0 AND (f.owner_id IS NULL OR f.owner_id IS down.owner) AND down.depth < 102)
INSERT OR IGNORE INTO others_out (id, left_parent, home)
	SELECT f.id, f.parent_id, m.root_folder_id FROM down JOIN files f ON f.parent_id = down.id JOIN members m ON m.user_id = f.owner_id
	WHERE f.trashed = 1 AND f.explicitly_trashed = 0 AND f.drive_id IS NULL AND f.owner_id IS NOT down.owner;
WITH RECURSIVE inside(id, depth) AS (SELECT id, 0 FROM others_out
	UNION ALL SELECT f.id, inside.depth + 1 FROM files f JOIN inside ON f.parent_id = inside.id
		WHERE f.explicitly_trashed = 0 AND inside.depth < 102)
UPDATE files SET trashed = 0, trashed_time = NULL, trashing_user_id = NULL WHERE id IN (SELECT id FROM inside);
UPDATE files SET parent_id = (SELECT home FROM others_out o WHERE o.id = files.id), unorganized = 1 WHERE id IN (SELECT id FROM others_out);
CREATE TEMP TABLE others_moved (id TEXT PRIMARY KEY, left_parent TEXT NOT NULL);
WITH RECURSIVE inside(id, left_parent, depth) AS (SELECT id, left_parent, 0 FROM others_out
	UNION ALL SELECT f.id, inside.left_parent, inside.depth + 1 FROM files f JOIN inside ON f.parent_id = inside.id WHERE inside.depth < 102)
INSERT OR IGNORE INTO others_moved (id, left_parent) SELECT id, left_parent FROM inside;
UPDATE files SET version = version + 1 WHERE id IN (SELECT id FROM others_moved);
INSERT INTO changes (change_type, file_id, removed, time, left_parent)
	SELECT 'file', id, 0, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), left_parent FROM others_moved;
DROP TABLE others_moved;
DROP TABLE others_out;
`
