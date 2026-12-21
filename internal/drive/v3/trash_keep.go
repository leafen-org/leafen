package v3

import (
	"context"
	"database/sql"
	"errors"
)

// rehomeOthers gives back, before an item goes in the trash or for good with
// what it holds, what isn't the item's to take along, each to where it goes
// when it loses its folder (homeOf), with what's in it: what others own
// inside it, and, of an item going from the trash, what was put in it after
// it went there. That stayed out of the trash, as Google's does — it shows in
// the folder, in search and in Recent —, so someone may still be keeping
// things in it: Google deletes it with the folder; here it goes to its
// owner's My Drive, or its shared drive's top, and its activity says it was
// moved. What its owner had put in the trash themselves goes home still in
// it. A shared drive's items, and an item with no owner or the item's own
// owner, go with the item otherwise. One read finds them, however many the
// item holds.
func (api *API) rehomeOthers(ctx context.Context, q querier, person member, item *file) error {
	// binned: the item and every folder down to it are in the trash; above:
	// the folder it is in is.
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE inside(id, depth, binned, above) AS (SELECT ?, 0, ?, 0
		UNION ALL SELECT f.id, inside.depth + 1, inside.binned AND f.trashed, inside.binned FROM files f JOIN inside ON f.parent_id = inside.id
			WHERE inside.depth < ?)
		SELECT f.id, inside.binned = 0 AND inside.above = 1 FROM inside JOIN files f ON f.id = inside.id
		WHERE inside.depth > 0 AND (f.drive_id IS NULL AND f.owner_id IS NOT NULL AND f.owner_id IS NOT ? OR inside.binned = 0 AND inside.above = 1)
		ORDER BY inside.depth`, item.ID, boolInt(item.Trashed), maxDepth, item.Owner)
	if err != nil {
		return err
	}
	var others []string
	putIn := map[string]bool{}
	for rows.Next() {
		var id string
		var after bool
		if err := rows.Scan(&id, &after); err != nil {
			rows.Close()
			return err
		}
		others = append(others, id)
		putIn[id] = after
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, id := range others {
		if keep[id] {
			continue
		}
		child, err := loadFile(ctx, q, person, id)
		if err != nil {
			return err
		}
		home, err := api.homeOf(ctx, q, child)
		// One put in whose owner has no drive left goes with the item, as it would have.
		if putIn[id] && errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		// Left in the owner's My Drive by someone else's doing, it is unorganized (move.go).
		unorganized := !child.Drive.Valid && child.Owner.String != person.UserID
		if _, err := q.ExecContext(ctx, `UPDATE files SET parent_id = ?, unorganized = ? WHERE id = ?`, home, boolInt(unorganized), child.ID); err != nil {
			return err
		}
		inside, err := subtree(ctx, q, child.ID)
		if err != nil {
			return err
		}
		// What went in the trash with the folder comes out of it; what its owner put there stays.
		if !child.ExplicitlyTrashed {
			with, err := trashedWith(ctx, q, child.ID)
			if err != nil {
				return err
			}
			for _, out := range with {
				if _, err := q.ExecContext(ctx, `UPDATE files SET trashed = 0, trashed_time = NULL, trashing_user_id = NULL WHERE id = ?`, out); err != nil {
					return err
				}
			}
		}
		// Who saw them in the folder going for good, and doesn't see them now, hears them removed.
		for _, kept := range inside {
			keep[kept] = true
			if err := noteChangeLeaving(ctx, q, kept, child.Parent.String); err != nil {
				return err
			}
		}
		if putIn[id] {
			if err := api.recordRehomed(ctx, q, person, child, home); err != nil {
				return err
			}
		}
		// It goes back there as the folder comes out (trash_back.go).
		if !child.Drive.Valid {
			if err := keepPlace(ctx, q, child, home); err != nil {
				return err
			}
		}
	}
	return nil
}

// recordRehomed records an item put in a folder in the trash moved out of
// it, to home, as the folder goes for good: a move, as moving it there says.
func (api *API) recordRehomed(ctx context.Context, q querier, person member, child *file, home string) error {
	var from, to string
	if err := q.QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, child.Parent.String).Scan(&from); err != nil {
		return err
	}
	if err := q.QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, home).Scan(&to); err != nil {
		return err
	}
	left, err := topOf(ctx, q, child.Parent.String)
	if err != nil {
		return err
	}
	moved := *child
	moved.Parent = sql.NullString{String: home, Valid: true}
	return api.record(ctx, q, person, &moved, "move", map[string]any{
		"addedParents": []any{driveItemRef(home, to)}, "removedParents": []any{driveItemRef(child.Parent.String, from)}}, left)
}
