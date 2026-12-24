package v3

import (
	"context"
)

// A member taken out of a shared drive has nothing of it left to them: what
// they, or a group that was the member, were given on the drive's own files
// and folders ends with their membership. Left behind, a share made while they
// worked there would go on opening it to someone its managers took out, with
// nothing in the drive's list of members to say so. What reaches them another
// way — a group they are in, a link, their organization — is that share's own
// and stays. Made a member again, they have the role they are given then, and
// no share from before.

// sharedWithin are the shares of a shared drive's own items with whom one of
// its members' permissions is for: each a permission's row, its item and role.
func sharedWithin(ctx context.Context, q querier, drive *file, of permission) ([]permission, []string, error) {
	whose, key := "p.user_id = ?", of.userID
	switch {
	case of.kind == "group":
		whose, key = "p.group_id = ?", of.groupID
	case of.kind != "user":
		return nil, nil, nil
	case of.userID == "":
		// Invited at an address no account has come by yet.
		whose, key = "p.user_id IS NULL AND p."+waitingAddress, of.email
	}
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.role, p.file_id FROM permissions p JOIN files f ON f.id = p.file_id
		WHERE `+whose+` AND p.type = ? AND f.drive_id = ? ORDER BY p.created_time, p.id`, key, of.kind, drive.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var shares []permission
	var items []string
	for rows.Next() {
		one, item := of, ""
		one.details, one.inheritedFrom = nil, ""
		if err := rows.Scan(&one.rowID, &one.role, &item); err != nil {
			return nil, nil, err
		}
		shares, items = append(shares, one), append(items, item)
	}
	return shares, items, rows.Err()
}

// takeWithin ends them as a member is taken out, each told in its item's
// history, the log and the changes as a share ended there is. The items
// themselves are not changed by it: it is the drive's members that were.
func (api *API) takeWithin(ctx context.Context, q querier, person member, drive *file, of permission) error {
	shares, items, err := sharedWithin(ctx, q, drive, of)
	if err != nil {
		return err
	}
	for at, share := range shares {
		item, err := loadFile(ctx, q, person, items[at])
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE id = ?`, share.rowID); err != nil {
			return err
		}
		if err := api.recordPermission(ctx, q, person, item, nil, &share); err != nil {
			return err
		}
		if err := noteChangeTaking(ctx, q, item.ID, share); err != nil {
			return err
		}
		// Made a member again they see it with the drive, not among what is shared with them.
		if share.userID != "" {
			if err := keepState(ctx, q, item.ID, share.userID, "shared_with_me_time", nil); err != nil {
				return err
			}
		}
	}
	return nil
}
