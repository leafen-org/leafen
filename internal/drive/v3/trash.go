package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The trash: an item put in it takes what it holds along, comes back with it to
// where it was (to its owner's My Drive, or its shared drive's top, when that
// place is in the trash too), and goes for good when the trash is emptied or
// thirty days after it went in. What others own in it is in their My Drives
// meanwhile (trash_back.go).

const trashKept = 30 * 24 * time.Hour

// subtree is an item and all it holds, deepest last.
func subtree(ctx context.Context, q querier, id string) ([]string, error) {
	// As deep as an item can be below another; a loop, which no move makes, ends there.
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE inside(id, depth) AS (SELECT ?, 0
		UNION ALL SELECT f.id, inside.depth + 1 FROM files f JOIN inside ON f.parent_id = inside.id WHERE inside.depth < ?)
		SELECT id FROM inside ORDER BY depth`, id, maxDepth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var next string
		if err := rows.Scan(&next); err != nil {
			return nil, err
		}
		ids = append(ids, next)
	}
	return ids, rows.Err()
}

// trashedWith is an item in the trash and what it holds that went in with
// it, deepest last: what had gone in on its own before, and all in that, stays
// when the item comes out.
func trashedWith(ctx context.Context, q querier, id string) ([]string, error) {
	return idsOf(ctx, q, `WITH RECURSIVE inside(id, depth) AS (SELECT ?, 0
		UNION ALL SELECT f.id, inside.depth + 1 FROM files f JOIN inside ON f.parent_id = inside.id
			WHERE f.explicitly_trashed = 0 AND inside.depth < ?)
		SELECT id FROM inside ORDER BY depth`, id, maxDepth)
}

func (api *API) trash(ctx context.Context, q querier, person member, item *file, role string) error {
	if item.isDriveTop() || item.ID == person.rootFolderID || !item.Parent.Valid {
		return forbidden("cannotModifyRootItem", "A drive's top folder can't go in the trash.")
	}
	if may, err := api.rolesOf(q, person).manages(ctx, item, role); err != nil {
		return err
	} else if !may {
		if item.Drive.Valid {
			return forbidden("insufficientFilePermissions", "Only the shared drive's managers and content managers can move this item to the trash.")
		}
		return forbidden("insufficientFilePermissions", "Only the owner can move this item to the trash.")
	}
	// Only its owner puts an item in the trash: what others own in it goes to
	// their My Drive as it goes in — a file made in someone else's folder isn't
	// deleted with it, and its owner finds it there.
	if !item.Trashed {
		if err := api.rehomeOthers(ctx, q, person, item); err != nil {
			return err
		}
	}
	ids, err := subtree(ctx, q, item.ID)
	if err != nil {
		return err
	}
	now := Now()
	for _, id := range ids {
		if _, err := q.ExecContext(ctx, `UPDATE files SET trashed = 1, explicitly_trashed = ?, trashed_time = ?, trashing_user_id = ?
			WHERE id = ? AND trashed = 0`, boolInt(id == item.ID), now, person.UserID, id); err != nil {
			return err
		}
		if err := noteChange(ctx, q, id); err != nil {
			return err
		}
	}
	return api.record(ctx, q, person, item, "delete", map[string]any{"type": "TRASH"})
}

func (api *API) untrash(ctx context.Context, q querier, person member, item *file, role string) error {
	if restores, err := api.rolesOf(q, person).mayRestore(ctx, item, role); err != nil {
		return err
	} else if !restores {
		if item.Drive.Valid {
			return forbidden("insufficientFilePermissions", "Only the shared drive's managers, content managers and contributors can restore this item.")
		}
		return forbidden("insufficientFilePermissions", "Only the owner can restore this item.")
	}
	ids, err := trashedWith(ctx, q, item.ID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := q.ExecContext(ctx, `UPDATE files SET trashed = 0, explicitly_trashed = 0, trashed_time = NULL, trashing_user_id = NULL
			WHERE id = ?`, id); err != nil {
			return err
		}
		if err := noteChange(ctx, q, id); err != nil {
			return err
		}
	}
	var parentTrashed bool
	err = q.QueryRowContext(ctx, `SELECT trashed FROM files WHERE id = ?`, item.Parent.String).Scan(&parentTrashed)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if parentTrashed {
		home, err := api.homeOf(ctx, q, item)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE files SET parent_id = ? WHERE id = ?`, home, item.ID); err != nil {
			return err
		}
	}
	// What others own in it, which went to their My Drives as it went in, goes back.
	if err := api.putBackIn(ctx, q, ids); err != nil {
		return err
	}
	return api.record(ctx, q, person, item, "restore", map[string]any{"type": "UNTRASH"})
}

// homeOf is where an item goes when its place is gone: its shared drive's
// top, or its owner's My Drive.
func (api *API) homeOf(ctx context.Context, q querier, item *file) (string, error) {
	if item.Drive.Valid {
		return item.Drive.String, nil
	}
	var root string
	err := q.QueryRowContext(ctx, `SELECT root_folder_id FROM members WHERE user_id = ?`, item.Owner.String).Scan(&root)
	return root, err
}

// remove deletes an item for good with everything in it, in the write it's
// given: what isn't the item's to take goes back first (rehomeOthers),
// then the rest, deepest first (purgeOne), kept 25 days for the
// administrator to bring back.
func (api *API) remove(ctx context.Context, q querier, person member, item *file) error {
	if err := api.rehomeOthers(ctx, q, person, item); err != nil {
		return err
	}
	ids, err := subtree(ctx, q, item.ID)
	if err != nil {
		return err
	}
	columns, err := purgedColumns(ctx, q)
	if err != nil {
		return err
	}
	if err := keepRows(ctx, q, ids); err != nil {
		return err
	}
	now := Now()
	for index := len(ids) - 1; index >= 0; index-- {
		if err := purgeOne(ctx, q, columns, ids[index], item.ID, index, now); err != nil {
			return err
		}
	}
	return api.record(ctx, q, person, item, "delete", map[string]any{"type": "PERMANENT_DELETE"})
}

// removeTreeTurn and removeTreeMost are how many of one item's contents go
// for good in one write when it is deleted in turns (removeTree): the
// fewest, while others wait for the drive, and the most, alone (pace).
const (
	removeTreeTurn = 100
	removeTreeMost = 3200
)

// errTakenBack is an item that was going for good when someone restored it
// from the trash: what is left of it stays.
var errTakenBack = errors.New("restored from the trash")

// removeTree deletes an item for good with everything in it, as remove
// does, in short writes: what isn't the item's to take goes back in one
// (rehomeOthers), then the rest removeTreeTurn at a time, deepest first and
// the item itself last — so a folder of thousands never holds the drive's one connection
// through all of it, and what went stays gone if it stops (the rest is
// still in the trash, for the next turn).
//
// Others use the drive between the turns, so each turn looks again, in its
// own write, at what it is about to delete: going says whether the item is
// still to go — one restored from the trash isn't, and stays with what
// is left of it (errTakenBack) —, and only what is still inside it goes: an
// item someone moved out meanwhile is theirs to keep. What someone put in
// is read in another pass, given back or gone with the rest as the rest is.
func (api *API) removeTree(ctx context.Context, person member, item *file, going func(context.Context, querier) (bool, error)) error {
	db := api.store.DB()
	turns := newPace(ctx, db, &api.requests, removeTreeTurn, removeTreeMost)
	columns, err := purgedColumns(ctx, db)
	if err != nil {
		return err
	}
	now := Now()
	turn := func(run func(querier) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		still, err := going(ctx, tx)
		if err != nil {
			return err
		}
		if !still {
			return errTakenBack
		}
		if err := run(tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	for pass := 0; ; pass++ {
		// What is to go is read where what isn't left it: what comes in after
		// waits, in a folder that holds it, for the next pass to give it back.
		var ids []string
		if err := turn(func(q querier) (err error) {
			if err = api.rehomeOthers(ctx, q, person, item); err == nil {
				ids, err = subtree(ctx, q, item.ID)
			}
			return err
		}); err != nil {
			return err
		}
		for end := len(ids); end > 0; {
			if end < len(ids) || pass > 0 {
				if err := turns.next(ctx); err != nil {
					return err
				}
			}
			start := max(0, end-turns.size())
			if err := turn(func(q querier) error {
				inside, err := stillInside(ctx, q, item.ID, ids[start:end])
				if err != nil {
					return err
				}
				if err := keepRows(ctx, q, slices.Collect(maps.Keys(inside))); err != nil {
					return err
				}
				for index := end - 1; index >= start; index-- {
					id := ids[index]
					if !inside[id] {
						continue
					}
					// A folder someone put something in since waits for the next pass.
					var holds bool
					if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE parent_id = ?)`, id).Scan(&holds); err != nil {
						return err
					}
					if holds {
						continue
					}
					if err := purgeOne(ctx, q, columns, id, item.ID, index, now); err != nil {
						return err
					}
					if id == item.ID {
						return api.record(ctx, q, person, item, "delete", map[string]any{"type": "PERMANENT_DELETE"})
					}
				}
				return stayed(ctx, q, ids[start:end])
			}); err != nil {
				return err
			}
			end = start
		}
		var left bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?)`, item.ID).Scan(&left); err != nil || !left {
			return err
		}
	}
}

// stillInside says which of ids are still the item root or somewhere inside it.
func stillInside(ctx context.Context, q querier, root string, ids []string) (map[string]bool, error) {
	asked, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found, err := idsOf(ctx, q, `WITH RECURSIVE up(id, at) AS (SELECT f.id, f.id FROM json_each(?) j JOIN files f ON f.id = j.value
		UNION SELECT up.id, f.parent_id FROM up JOIN files f ON f.id = up.at WHERE up.at <> ? AND f.parent_id IS NOT NULL)
		SELECT id FROM up WHERE at = ?`, string(asked), root, root)
	if err != nil {
		return nil, err
	}
	inside := make(map[string]bool, len(found))
	for _, id := range found {
		inside[id] = true
	}
	return inside, nil
}

// purgedColumns are the files' columns, which purged_files keeps by name: a
// column added to both later sits elsewhere in purged_files' order.
func purgedColumns(ctx context.Context, q querier) (string, error) {
	columns, err := columnsOf(ctx, q, "files")
	return strings.Join(columns, ", "), err
}

// purgeOne deletes one item for good, kept 25 days for the administrator to
// bring back under root, the item it went with, at its place there; columns
// are the files' (purgedColumns), and keepRows has kept the rest of it. A
// shortcut to it keeps pointing to it: it says the item is deleted, and opens
// it again should the item be brought back.
func purgeOne(ctx context.Context, q querier, columns, id, root string, index int, now string) error {
	if _, err := q.ExecContext(ctx, `INSERT INTO purged_files (`+columns+`, purged_time, purge_root, purge_depth)
		SELECT `+columns+`, ?, ?, ? FROM files WHERE id = ?`, now, root, index, id); err != nil {
		return err
	}
	for _, statement := range []string{`INSERT INTO purged_permissions SELECT * FROM permissions WHERE file_id = ?`,
		`INSERT INTO purged_revisions SELECT * FROM revisions WHERE file_id = ?`,
		`INSERT INTO purged_comments SELECT * FROM comments WHERE file_id = ?`,
		`INSERT OR REPLACE INTO purged_texts (file_id, text) SELECT file_id, text FROM file_texts WHERE file_id = ? AND text <> ''`,
		`INSERT INTO purged_comment_replies SELECT * FROM comment_replies WHERE comment_id IN (SELECT id FROM comments WHERE file_id = ?)`,
		`DELETE FROM files WHERE id = ?`} {
		if _, err := q.ExecContext(ctx, statement, id); err != nil {
			return err
		}
	}
	_, err := q.ExecContext(ctx, `INSERT INTO changes (change_type, file_id, removed, time) VALUES ('file', ?, 1, ?)`, id, now)
	return err
}

// deleteFile answers files.delete: the owner, or a shared drive's manager,
// deletes an item for good, without the trash. With If-Match, an item's
// version, it goes only while that is its version: a copy taken back by the
// one who made it isn't, once someone has worked in it.
func (api *API) deleteFile(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, err := api.deletable(ctx, person, id)
	var version int64
	if wanted := request.Header.Get("If-Match"); err == nil && wanted != "" {
		if version, err = strconv.ParseInt(strings.Trim(wanted, `"`), 10, 64); err != nil {
			err = invalid("If-Match is the item's version.")
		}
	}
	if err == nil {
		// A folder of thousands goes in short writes, as the trash's do. One
		// deleted from the trash goes while it is there; any other, while it is.
		condition := `1`
		if item.Trashed {
			condition = `trashed = 1`
		}
		going := stillGoing(`SELECT id FROM files WHERE `+condition, item.ID)
		if version != 0 {
			going = stillGoing(`SELECT id FROM files WHERE version = ?`, item.ID, version)
		}
		err = api.removeTree(ctx, person, item, going)
		switch {
		case errors.Is(err, errTakenBack) && version != 0:
			err = &apiError{status: http.StatusPreconditionFailed, reason: "conditionNotMet", message: "The item has changed since that version."}
		case errors.Is(err, errTakenBack):
			err = &apiError{status: http.StatusConflict, reason: "conflict", message: "The item was restored from the trash while it was being deleted."}
		}
	}
	if !api.answerRefused(response, id, err) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// deletable is the item id names, when the person may delete it for good:
// its owner, or its shared drive's manager.
func (api *API) deletable(ctx context.Context, person member, id string) (*file, error) {
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	switch {
	case err != nil:
		return nil, err
	case item.isDriveTop() || item.ID == person.rootFolderID || !item.Parent.Valid:
		return nil, forbidden("cannotModifyRootItem", "A drive's top folder can't be deleted.")
	case !(role == "owner" || item.Drive.Valid && role == "organizer"):
		return nil, forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	return item, nil
}

// emptyTrash answers files.emptyTrash: what the person put in the trash of
// their own, or, with driveId, a shared drive's trash, its managers'.
func (api *API) emptyTrash(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	query, args := `SELECT id FROM files WHERE trashed = 1 AND explicitly_trashed = 1 AND owner_id = ? AND drive_id IS NULL`, []any{person.UserID}
	if driveID := request.URL.Query().Get("driveId"); driveID != "" {
		if err := api.emptiable(ctx, person, driveID); err != nil {
			writeFailure(response, err)
			return
		}
		query, args = `SELECT id FROM files WHERE trashed = 1 AND explicitly_trashed = 1 AND drive_id = ?`, []any{driveID}
	}
	if err := api.removeInTurns(ctx, person, query, args...); err != nil {
		writeFailure(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// emptiable refuses someone who may not empty a shared drive's trash:
// anyone but its managers.
func (api *API) emptiable(ctx context.Context, person member, driveID string) error {
	// What an app put in the trash of its place goes for good by who manages
	// the app: the one thing of its files that is theirs to do here.
	if person.apps != nil {
		top := &file{ID: driveID, Drive: sql.NullString{String: driveID, Valid: true}}
		app, manages, err := api.managedPlace(ctx, api.store.DB(), person, top)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if app != "" && manages {
			return nil
		}
	}
	role, err := api.memberRole(ctx, api.store.DB(), person, driveID)
	if err == nil && role != "organizer" {
		err = forbidden("insufficientFilePermissions", "Only a manager of the shared drive can empty its trash.")
	}
	return err
}

// stillGoing asks whether query, which chose the item id to go, still would.
func stillGoing(query, id string, args ...any) func(context.Context, querier) (bool, error) {
	return func(ctx context.Context, q querier) (still bool, err error) {
		err = q.QueryRowContext(ctx, `SELECT EXISTS (`+query+` AND id = ?)`, append(append([]any{}, args...), id)...).Scan(&still)
		return still, err
	}
}

// removeTurn is how many trashed items one read of the trash takes up.
const removeTurn = 50

// removeInTurns deletes for good the items query finds, removeTurn of them
// read at a time until it finds none, each with what's in it in short
// writes of its own (removeTree): emptying a large trash or the hourly
// clean-up never holds the drive's one connection through all of it, and
// what's done stays done if it stops.
func (api *API) removeInTurns(ctx context.Context, person member, query string, args ...any) error {
	db := api.store.DB()
	turns := newPace(ctx, db, &api.requests, 1, 1)
	for {
		ids, err := idsOf(ctx, db, query+` LIMIT ?`, append(append([]any{}, args...), removeTurn)...)
		if err != nil {
			return err
		}
		for index, id := range ids {
			if index > 0 {
				if err := turns.next(ctx); err != nil {
					return err
				}
			}
			item, err := loadFile(ctx, db, person, id)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			// Taken back since it was read, whole or in part gone: what is there stays.
			if err := api.removeTree(ctx, person, item, stillGoing(query, id, args...)); err != nil && !errors.Is(err, errTakenBack) {
				return err
			}
		}
		if len(ids) < removeTurn {
			return nil
		}
	}
}
