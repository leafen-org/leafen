package v3

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// What was taken before and the app has no more: someone deleted it there
// since. Left in the drive as it came — where it was put, under its name, its
// bytes unchanged — it goes to the drive's trash, a folder whole when all in
// it goes so; what someone changed in the drive, and a folder that holds
// anything else, stays. Nothing is deleted for good, and an item the app has
// again — brought back there, or moved while its list was read — comes out of
// the trash at the next taking (back).

// letGo does that for the place.
func (taking *carrying) letGo(ctx context.Context, turns *pace) error {
	going := &leaving{taking: taking, rows: map[string]*carriedRow{}, kept: map[string]bool{}}
	// As this taking left them: some moved, some came out of the trash.
	now, err := taking.rows(ctx)
	if err != nil {
		return err
	}
	var order []string
	for item, held := range now {
		if _, there := taking.items[item]; !there && held.gone == carriedThere {
			going.rows[held.fileID] = held
			order = append(order, item)
		}
	}
	slices.Sort(order)
	var failed []error
	for _, item := range order {
		if err := taking.write(ctx, func(q querier) error { return going.settle(ctx, q, item) }); err != nil {
			failed = append(failed, fmt.Errorf("an item the app has no more (%s): %w", item, err))
		}
		if err := turns.next(ctx); err != nil {
			return errors.Join(append(failed, err)...)
		}
	}
	return errors.Join(failed...)
}

// leaving are the items of a place the app has no more, by the file each is
// in the drive.
type leaving struct {
	taking *carrying
	rows   map[string]*carriedRow
	// kept are those found to stay: something of the drive's own is in them,
	// or they are changed there.
	kept map[string]bool
}

// settle puts one of them in the trash, or leaves it, and writes which.
func (going *leaving) settle(ctx context.Context, q querier, item string) error {
	taking := going.taking
	_, held, err := scanCarried(q.QueryRowContext(ctx, carriedSelect+` WHERE place = ? AND item = ?`, taking.place.PageID, item))
	if err != nil || held.gone != carriedThere {
		// Gone already with the folder it was in.
		return err
	}
	actor := taking.actor("")
	whole, err := going.whole(ctx, q, actor, held.fileID)
	if err != nil {
		return err
	}
	if !whole {
		held.gone = carriedLeft
		return taking.keep(ctx, q, item, held)
	}
	// The topmost folder that goes whole takes what is in it along.
	top, role, err := taking.inDrive(ctx, q, actor, held.fileID)
	if err != nil {
		return err
	}
	for top.Parent.Valid {
		if above, err := going.whole(ctx, q, actor, top.Parent.String); err != nil {
			return err
		} else if !above {
			break
		}
		if top, role, err = taking.inDrive(ctx, q, actor, top.Parent.String); err != nil {
			return err
		}
	}
	// What goes in the trash now comes out of it should the app have it again;
	// what a person had put there before stays in it.
	inside, err := subtree(ctx, q, top.ID)
	if err != nil {
		return err
	}
	if inside, err = idsOf(ctx, q, `SELECT id FROM files WHERE id IN (SELECT value FROM json_each(?)) AND trashed = 0`, listed(inside)); err != nil {
		return err
	}
	if err := taking.api.trash(ctx, q, actor, top, role); err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `UPDATE carried SET gone = ? WHERE place = ? AND gone = ? AND file_id IN (SELECT value FROM json_each(?))`,
		carriedTrashed, taking.place.PageID, carriedThere, listed(inside))
	return err
}

// whole says whether an item of the drive goes: it came from the app, which
// has it no more, nobody changed it in the drive since nor has it open in an
// editor, and, for a folder, so it is with all in it.
func (going *leaving) whole(ctx context.Context, q querier, actor member, id string) (bool, error) {
	held := going.rows[id]
	if held == nil || going.kept[id] {
		return false, nil
	}
	here, role, err := going.taking.inDrive(ctx, q, actor, id)
	if err != nil {
		return false, err
	}
	goes := here != nil && here.Name == held.name && here.Parent.String == held.parentID &&
		(held.folder || here.HeadRevision.String == held.revision)
	if goes {
		if goes, err = going.taking.api.rolesOf(q, actor).manages(ctx, here, role); err != nil {
			return false, err
		}
	}
	if goes && !held.folder {
		open, err := going.taking.api.currentLock(ctx, q, id, "")
		if err != nil {
			return false, err
		}
		goes = open == ""
	}
	if goes && held.folder {
		inside, err := idsOf(ctx, q, `SELECT id FROM files WHERE parent_id = ? AND trashed = 0`, id)
		if err != nil {
			return false, err
		}
		for _, child := range inside {
			if goes, err = going.whole(ctx, q, actor, child); err != nil || !goes {
				break
			}
		}
		if err != nil {
			return false, err
		}
	}
	if !goes {
		going.kept[id] = true
	}
	return goes, nil
}
