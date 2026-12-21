package v3

import (
	"context"
	"database/sql"
	"errors"

	"leafen.org/leafen/internal/account"
)

// What others own in a folder goes to their My Drives as the folder goes in
// the trash or for good (rehomeOthers), so that nobody reads it through a
// folder in the trash and nothing of it goes with the folder. Where it was is
// kept (left_places), and it goes back there as the folder comes out, for
// those who share the folder to find it again. One its owner has done
// something about meanwhile — moved it, named it anew, changed who may open
// it, put it in the trash — is as they left it, and so is one whose owner no
// longer reaches the folder. What they only wrote in goes back.

// keepPlace keeps the folder an item was in, as it has left it for home.
func keepPlace(ctx context.Context, q querier, item *file, home string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO left_places (file_id, folder_id, home_id, after) VALUES (?, ?, ?, (SELECT COALESCE(MAX(id), 0) FROM activities))
		ON CONFLICT (file_id) DO UPDATE SET folder_id = excluded.folder_id, home_id = excluded.home_id, after = excluded.after`,
		item.ID, item.Parent.String, home)
	return err
}

// forgetPlace lets go of where an item was.
func forgetPlace(ctx context.Context, q querier, id string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM left_places WHERE file_id = ?`, id)
	return err
}

// putBackIn puts back what left these folders, which have come out of the trash.
func (api *API) putBackIn(ctx context.Context, q querier, folders []string) error {
	ids, err := idsOf(ctx, q, `SELECT l.file_id FROM json_each(?) j JOIN left_places l ON l.folder_id = j.value`, listed(folders))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := api.putBack(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// putBackRestored puts back what left the folders an administrator has
// brought back after they were deleted for good, each in a write of its own.
func (api *API) putBackRestored(ctx context.Context) error {
	db := api.store.DB()
	ids, err := idsOf(ctx, db, `SELECT l.file_id FROM left_places l JOIN files p ON p.id = l.folder_id WHERE p.trashed = 0`)
	if err != nil {
		return err
	}
	turns := newPace(ctx, db, &api.requests, 1, 1)
	for at, id := range ids {
		if at > 0 {
			if err := turns.next(ctx); err != nil {
				return err
			}
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err = api.putBack(ctx, tx, id); err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return err
		}
	}
	return nil
}

// putBack puts an item back in the folder it left for home, which is out of
// the trash, where it may go back (goesBack).
func (api *API) putBack(ctx context.Context, q querier, id string) error {
	var folder, home string
	var after int64
	err := q.QueryRowContext(ctx, `SELECT l.folder_id, l.home_id, l.after FROM left_places l JOIN files p ON p.id = l.folder_id
		WHERE l.file_id = ? AND p.trashed = 0`, id).Scan(&folder, &home, &after)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil {
		err = forgetPlace(ctx, q, id)
	}
	if err != nil {
		return err
	}
	if back, err := api.goesBack(ctx, q, id, folder, home, after); err != nil || !back {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE files SET parent_id = ?, unorganized = 0 WHERE id = ?`, folder, id); err != nil {
		return err
	}
	inside, err := subtree(ctx, q, id)
	if err != nil {
		return err
	}
	for _, back := range inside {
		if err := noteChange(ctx, q, back); err != nil {
			return err
		}
	}
	return nil
}

// goesBack says whether an item goes back in the folder it left: it is where
// it was put, its owner has done nothing about it since and reaches the
// folder, and the folder has room for it and isn't inside it by now.
func (api *API) goesBack(ctx context.Context, q querier, id, folder, home string, after int64) (bool, error) {
	item, err := loadFile(ctx, q, member{}, id)
	if err != nil {
		return false, err
	}
	parent, err := loadFile(ctx, q, member{}, folder)
	if err != nil || item.Drive.Valid || parent.Drive.Valid || !parent.isFolder() || item.Parent.String != home {
		return false, err
	}
	var touched bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM activities WHERE file_id = ? AND id > ? AND actor_id = ?
		AND action IN ('move', 'rename', 'permissionChange', 'delete'))`, id, after, item.Owner).Scan(&touched); err != nil || touched {
		return false, err
	}
	// Asked as they are, though their account may be suspended: the folder is still shared with them.
	owner := member{Identity: account.Identity{UserID: item.Owner.String}}
	if err := q.QueryRowContext(ctx, `SELECT organization_id, root_folder_id, display_name, email_address FROM members WHERE user_id = ?`, owner.UserID).
		Scan(&owner.organizationID, &owner.rootFolderID, &owner.Name, &owner.Email); err != nil {
		return false, err
	}
	above, err := api.rolesOf(q, owner).on(ctx, folder)
	if err != nil || above.role == "" {
		return false, err
	}
	if item.isFolder() {
		around, err := stillInside(ctx, q, id, []string{folder})
		if err != nil || around[folder] {
			return false, err
		}
		height, err := heightOf(ctx, q, id)
		if err != nil {
			return false, err
		}
		if err := fitsBelow(ctx, q, parent, height); err != nil {
			return false, unlessRefused(err)
		}
	}
	if err := api.oneMoreIn(ctx, q, parent); err != nil {
		return false, unlessRefused(err)
	}
	return true, nil
}

// unlessRefused is an error but a refusal, which leaves the item where it is.
func unlessRefused(err error) error {
	var refused *apiError
	if errors.As(err, &refused) {
		return nil
	}
	return err
}
