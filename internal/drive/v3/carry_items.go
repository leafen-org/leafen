package v3

import (
	"context"
	"database/sql"
	"errors"

	"leafen.org/leafen/internal/handover"
)

// What a taking does with each item the app has (carry.go). What it was on
// both sides as it was last taken tells what each side changed since; name,
// folder and bytes are each the side's that changed them, and the drive's
// where both did — its bytes with the app's beside them, as a copy that says
// so.

// carrying is one taking of one place.
type carrying struct {
	api    *API
	source handover.Source
	place  handover.Place
	// top is the folder in the drive the place's items go in, and actor who
	// makes and changes each, by its maker in the app.
	top   string
	actor func(string) member
	// items are all the app has in the place now, by their IDs, and before
	// what came of it when it was last taken.
	items  map[string]handover.Item
	before map[string]*carriedRow
	// moved are those the app has no more, by their stored file: the app
	// makes a file moved to another folder there another block of the same
	// stored file.
	moved map[string]string
}

// carriedRow is an item as it was last taken.
type carriedRow struct {
	fileID, appParent, appName, appSHA, appFile string
	parentID, name, revision                    string
	copyID, copyRevision                        string
	folder                                      bool
	gone                                        int
}

const (
	carriedThere   = 0 // the app still had it
	carriedTrashed = 1 // the app had it no more, and the drive put it in its trash
	carriedLeft    = 2 // the app had it no more, and it stayed as the drive has it
)

// asTaken says the app has an item as it did when it was last taken.
func (held *carriedRow) asTaken(item handover.Item) bool {
	return held.gone == carriedThere && held.appName == item.Name && held.appParent == item.Parent &&
		(item.Folder || item.SHA256 == held.appSHA && item.FileID == held.appFile)
}

// read reads what came of the place when it was last taken.
func (taking *carrying) read(ctx context.Context) error {
	var err error
	if taking.before, err = taking.rows(ctx); err != nil {
		return err
	}
	taking.moved = map[string]string{}
	for item, held := range taking.before {
		if _, there := taking.items[item]; !there && !held.folder && held.gone == carriedThere {
			taking.moved[held.appFile] = item
		}
	}
	return nil
}

func (taking *carrying) rows(ctx context.Context) (map[string]*carriedRow, error) {
	rows, err := taking.api.store.DB().QueryContext(ctx, carriedSelect+` WHERE place = ?`, taking.place.PageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]*carriedRow{}
	for rows.Next() {
		item, held, err := scanCarried(rows)
		if err != nil {
			return nil, err
		}
		all[item] = held
	}
	return all, rows.Err()
}

const carriedSelect = `SELECT item, file_id, folder, app_parent, app_name, app_sha256, app_file, parent_id, name, revision_id, copy_id, copy_revision_id, gone FROM carried`

func scanCarried(row scanner) (string, *carriedRow, error) {
	var item string
	held := &carriedRow{}
	err := row.Scan(&item, &held.fileID, &held.folder, &held.appParent, &held.appName, &held.appSHA, &held.appFile, &held.parentID, &held.name, &held.revision,
		&held.copyID, &held.copyRevision, &held.gone)
	return item, held, err
}

// held is an item as it was last taken, nil for one that never came. One
// that came before the drive kept what it was is known by its origin_: as
// it is where nobody changed it since, else as one whose bytes may have
// changed on both sides.
func (taking *carrying) held(ctx context.Context, q querier, item handover.Item) (*carriedRow, error) {
	_, held, err := scanCarried(q.QueryRowContext(ctx, carriedSelect+` WHERE place = ? AND item = ?`, taking.place.PageID, item.ID))
	if err == nil {
		return held, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if from := taking.movedFrom(item); from != "" {
		if _, held, err = scanCarried(q.QueryRowContext(ctx, carriedSelect+` WHERE place = ? AND item = ?`, taking.place.PageID, from)); err != nil {
			return nil, err
		}
		if _, err = q.ExecContext(ctx, `DELETE FROM carried WHERE place = ? AND item = ?`, taking.place.PageID, from); err == nil {
			_, err = q.ExecContext(ctx, `UPDATE files SET origin_id = ? WHERE id = ? AND origin_id = ?`, item.ID, held.fileID, from)
		}
		return held, err
	}
	held = &carriedRow{folder: item.Folder, appParent: item.Parent, appName: item.Name}
	var untouched, came bool
	err = q.QueryRowContext(ctx, `SELECT f.id, COALESCE(f.parent_id, ''), f.name, COALESCE(f.head_revision_id, ''), COALESCE(f.sha256_checksum, ''),
			COALESCE(f.modified_time = f.origin_modified_time, 0), EXISTS (SELECT 1 FROM revisions r WHERE r.file_id = f.id AND r.sha256_checksum = ?)
			FROM files f WHERE f.origin_source = ? AND f.origin_id = ?
		UNION ALL SELECT id, '', name, '', '', 0, 1 FROM purged_files WHERE origin_source = ? AND origin_id = ? LIMIT 1`,
		item.SHA256, carriedFromWebDAVApp, item.ID, carriedFromWebDAVApp, item.ID).
		Scan(&held.fileID, &held.parentID, &held.name, &held.revision, &held.appSHA, &untouched, &came)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if !untouched {
		held.revision = ""
	}
	if came {
		// The app's bytes are among its versions: it wasn't written there since.
		held.appSHA = item.SHA256
	}
	return held, err
}

// movedFrom is the block a file not taken before was when it was, "" for one
// that is new.
func (taking *carrying) movedFrom(item handover.Item) string {
	if item.Folder || item.FileID == "" || taking.before[item.ID] != nil {
		return ""
	}
	return taking.moved[item.FileID]
}

// keep writes what an item is on both sides now.
func (taking *carrying) keep(ctx context.Context, q querier, item string, held *carriedRow) error {
	_, err := q.ExecContext(ctx, `INSERT OR REPLACE INTO carried (place, item, file_id, folder, app_parent, app_name, app_sha256, app_file, parent_id, name,
		revision_id, copy_id, copy_revision_id, gone) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, taking.place.PageID, item, held.fileID,
		boolInt(held.folder), held.appParent, held.appName, held.appSHA, held.appFile, held.parentID, held.name, held.revision, held.copyID, held.copyRevision, held.gone)
	return err
}

// take brings an item as the app has it now. Its bytes are read only when
// what is to be done needs them, and then outside the write, which decides
// again: the drive is in use meanwhile.
func (taking *carrying) take(ctx context.Context, item handover.Item) error {
	// The bytes put in are held until they are written, no longer.
	putting, written := context.WithCancel(ctx)
	defer written()
	var body *content
	for {
		needs, used := false, false
		err := taking.write(ctx, func(q querier) error {
			var err error
			needs, used, err = taking.merge(ctx, q, item, body)
			return err
		})
		if body != nil && (err != nil || !used) {
			taking.api.dropPieces(ctx, body.pieces)
		}
		if err == nil && !needs {
			// Found once: another block of the same stored file is another file.
			if from := taking.movedFrom(item); from != "" {
				delete(taking.moved, item.FileID)
			}
		}
		if err != nil || !needs {
			return err
		}
		if body, err = taking.api.carriedBytes(putting, taking.source, item); err != nil {
			return err
		}
	}
}

// errNeedsBytes undoes a write that can't go on without an item's bytes.
var errNeedsBytes = errors.New("drive: needs the item's bytes")

func (taking *carrying) write(ctx context.Context, change func(querier) error) error {
	tx, err := taking.api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); errors.Is(err, errNeedsBytes) {
		return nil
	} else if err != nil {
		return err
	}
	return tx.Commit()
}

// inDrive is an item in the drive as whom the taking acts for may change it;
// nil for one in the trash, deleted for good or no longer theirs to see.
func (taking *carrying) inDrive(ctx context.Context, q querier, actor member, id string) (*file, string, error) {
	item, role, err := taking.api.find(ctx, q, actor, id, "reader")
	if errors.Is(err, errNotFound) || err == nil && item.Trashed {
		return nil, "", nil
	}
	return item, role, err
}

// merge does what an item as the app has it now asks, in one write. It says
// whether it needs the item's bytes, and did nothing without them, and
// whether it used those given.
func (taking *carrying) merge(ctx context.Context, q querier, item handover.Item, body *content) (needs, used bool, err error) {
	held, err := taking.held(ctx, q, item)
	if err != nil {
		return false, false, err
	}
	actor := taking.actor(item.Maker)
	if held != nil && held.gone != carriedThere {
		if err := taking.back(ctx, q, actor, held); err != nil {
			return false, false, err
		}
	}
	written := held != nil && !item.Folder && item.SHA256 != "" && item.SHA256 != held.appSHA
	var here *file
	var role string
	if held != nil {
		if here, role, err = taking.inDrive(ctx, q, actor, held.fileID); err != nil {
			return false, false, err
		}
	}
	if here == nil {
		if held != nil && !written && held.fileID != "" {
			// Deleted in the drive, and not written in the app since: it stays so.
			// A folder is made again only for what comes into it (folder).
			held.appName, held.appParent, held.appFile = item.Name, item.Parent, item.FileID
			return false, false, taking.keep(ctx, q, item.ID, held)
		}
		if !item.Folder && body == nil {
			return true, false, errNeedsBytes
		}
		parent, err := taking.folder(ctx, q, item.Parent)
		if err != nil {
			return false, false, err
		}
		fresh, err := taking.make(ctx, q, actor, parent, item, body)
		if err != nil {
			return false, false, err
		}
		return false, body != nil, taking.keep(ctx, q, item.ID, fresh)
	}
	// What the drive changed of it stays: its name, its folder — one given
	// away or moved to another drive, too — and its bytes.
	manages, err := taking.api.rolesOf(q, actor).manages(ctx, here, role)
	if err != nil {
		return false, false, err
	}
	renamed, moved := here.Name != held.name, here.Parent.String != held.parentID || !manages
	locked, _ := here.locked()
	edited := !item.Folder && here.HeadRevision.String != held.revision
	changed := carriedTime(item.Changed, Now())
	wanted := metadata{fileChangeWire: fileChangeWire{ModifiedTime: &changed}}
	if item.Name != held.appName && !renamed && !locked && atLeast(role, "writer") {
		wanted.Name = &item.Name
	}
	add, remove := "", ""
	if item.Parent != held.appParent && !moved {
		to, err := taking.folder(ctx, q, item.Parent)
		if err != nil {
			return false, false, err
		}
		// Where the drive put the folder it goes into inside it, the drive's way stays.
		looped, err := holdsFolder(ctx, q, here.ID, to)
		if err != nil {
			return false, false, err
		}
		if to != here.Parent.String && !looped {
			add, remove = to, here.Parent.String
		}
	}
	var content *content
	conflict := false
	if written && item.SHA256 != here.SHA256.String {
		if body == nil {
			return true, false, errNeedsBytes
		}
		// What an editor holds would be written over as it saves.
		open, err := taking.api.currentLock(ctx, q, here.ID, "")
		if err != nil {
			return false, false, err
		}
		if conflict = edited || locked || open != "" || !atLeast(role, "writer"); !conflict {
			content = body
		}
	}
	if wanted.Name != nil || add != "" || content != nil {
		if wanted.Name == nil && content == nil {
			// A move alone changes no time of the item's own.
			wanted.ModifiedTime = nil
		}
		if err := taking.api.applyUpdate(ctx, q, actor, here, role, wanted, add, remove, content); err != nil {
			return false, false, err
		}
		if _, err := q.ExecContext(ctx, `UPDATE files SET origin_path = ?, origin_modified_time = CASE WHEN ? THEN modified_time ELSE origin_modified_time END
			WHERE id = ?`, item.Path, boolInt(content != nil || wanted.Name != nil), here.ID); err != nil {
			return false, false, err
		}
	}
	if conflict {
		if err := taking.beside(ctx, q, actor, here, item, held, body); err != nil {
			return false, false, err
		}
	}
	held.appName, held.appParent = item.Name, item.Parent
	if !item.Folder && item.SHA256 != "" {
		held.appSHA = item.SHA256
	}
	held.appFile = item.FileID
	if wanted.Name != nil {
		held.name = item.Name
	}
	if add != "" {
		held.parentID = add
	}
	if content != nil || !item.Folder && item.SHA256 == here.SHA256.String {
		// Both sides hold the same bytes.
		if held.revision, err = headOf(ctx, q, here.ID); err != nil {
			return false, false, err
		}
	}
	return false, content != nil || conflict, taking.keep(ctx, q, item.ID, held)
}

// holdsFolder says whether a folder is another, or somewhere in it.
func holdsFolder(ctx context.Context, q querier, id, folder string) (bool, error) {
	var holds bool
	err := q.QueryRowContext(ctx, `WITH RECURSIVE up(id, depth) AS (SELECT ?, 0 UNION ALL
		SELECT f.parent_id, up.depth + 1 FROM files f JOIN up ON f.id = up.id WHERE f.parent_id IS NOT NULL AND up.depth < ?)
		SELECT EXISTS (SELECT 1 FROM up WHERE id = ?)`, folder, maxDepth, id).Scan(&holds)
	return holds, err
}

func headOf(ctx context.Context, q querier, id string) (string, error) {
	var head sql.NullString
	err := q.QueryRowContext(ctx, `SELECT head_revision_id FROM files WHERE id = ?`, id).Scan(&head)
	return head.String, err
}

// back is an item the app has again: one the drive put in its trash as the
// app had it no more comes out of it, where nobody emptied the trash since.
func (taking *carrying) back(ctx context.Context, q querier, actor member, held *carriedRow) error {
	trashed := held.gone == carriedTrashed
	held.gone = carriedThere
	if !trashed {
		return nil
	}
	item, role, err := taking.api.find(ctx, q, actor, held.fileID, "reader")
	if errors.Is(err, errNotFound) {
		// Gone with the trash: it comes anew, as no one deleted it by itself.
		held.fileID = ""
		return nil
	}
	if err != nil || !item.Trashed {
		return err
	}
	out, err := trashedWith(ctx, q, item.ID)
	if err != nil {
		return err
	}
	if err := taking.api.untrash(ctx, q, actor, item, role); err != nil {
		return err
	}
	// What comes out of the trash with a folder goes back in where the app
	// hasn't it again (letGo).
	if _, err := q.ExecContext(ctx, `UPDATE carried SET gone = ? WHERE place = ? AND gone = ? AND file_id IN (SELECT value FROM json_each(?))`,
		carriedThere, taking.place.PageID, carriedTrashed, listed(out)); err != nil {
		return err
	}
	// Its folder may still be in the trash: then it is at the top, where the
	// taking put it, and goes on from there.
	return q.QueryRowContext(ctx, `SELECT COALESCE(parent_id, '') FROM files WHERE id = ?`, item.ID).Scan(&held.parentID)
}
