package v3

// The admin console's ownership transfer (admin.go), as Google's Data
// Transfer API does it.

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/store"
)

// insertTransfer moves all of a person's files in My Drive to another
// person, as Google's admin console does: the files the old owner kept at
// the top of their My Drive go into a folder named for them in the new
// owner's, the rest stay where they are; the old owner keeps editing them.
func (api *API) insertTransfer(response http.ResponseWriter, request *http.Request, person member) {
	var wanted struct {
		OldOwnerUserID string `json:"oldOwnerUserId"`
		NewOwnerUserID string `json:"newOwnerUserId"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	receiver, err := api.receiver(ctx, wanted.OldOwnerUserID, wanted.NewOwnerUserID)
	if err == nil {
		// One who never opened the drive has a My Drive from here on, to take the files.
		_, err = api.join(ctx, receiver)
	}
	moved := 0
	if err == nil {
		moved, err = api.transferInTurns(ctx, person.organizationID, wanted.OldOwnerUserID, wanted.NewOwnerUserID)
	}
	var refused *apiError
	if errors.As(err, &refused) {
		writeFailure(response, err)
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(ctx, "TRANSFER_DOCUMENT_OWNERSHIP", "USER_EMAIL", api.addressOf(ctx, wanted.OldOwnerUserID), "NEW_VALUE", receiver.Email)
	writeJSON(response, http.StatusOK, map[string]any{"kind": "admin#datatransfer#DataTransfer", "id": NewID(),
		"oldOwnerUserId": wanted.OldOwnerUserID, "newOwnerUserId": wanted.NewOwnerUserID, "requestTime": Now(),
		"overallTransferStatusCode": "completed", "applicationDataTransfers": []any{map[string]any{
			"applicationId": "drive", "applicationTransferStatus": "completed",
			"applicationTransferParams": []any{map[string]any{"key": "PRIVACY_LEVEL", "value": []string{"PRIVATE", "SHARED"}}}}},
		"leafenFilesTransferred": moved})
}

// receiver is who a transfer's files go to, refusing one that couldn't be
// made: from and to the same person or no one, from someone who has no
// files, or to no account that may act.
func (api *API) receiver(ctx context.Context, oldOwner, newOwner string) (account.Identity, error) {
	none := account.Identity{}
	if oldOwner == "" || newOwner == "" || oldOwner == newOwner {
		return none, invalid("A transfer needs two different people: oldOwnerUserId and newOwnerUserId.")
	}
	var opened bool
	if err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE user_id = ?)`, oldOwner).Scan(&opened); err != nil {
		return none, err
	}
	if !opened {
		return none, invalid("The person whose files go (oldOwnerUserId) has none: they never opened Leafen Drive.")
	}
	if api.checks.Accounts == nil {
		return none, errors.New("drive: the server gives no accounts")
	}
	people, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{newOwner}, Most: 1})
	if err != nil {
		return none, err
	}
	if len(people) == 0 || people[0].Suspended {
		return none, invalid("The person the files go to (newOwnerUserId) has no account that may use Leafen Drive.")
	}
	return account.Identity{UserID: people[0].UserID, Name: people[0].Name, Email: people[0].Email}, nil
}

// transferTurn and transferMost are how many items one write of a transfer
// touches: the fewest while others wait for the drive and the most alone
// (pace), so giving a large drive away never holds the drive's one
// connection from them, and what moved stays moved if it stops — the same
// transfer again moves only what's left.
const (
	transferTurn = 200
	transferMost = 3200
)

// transferInTurns gives all of one member's My Drive items to another, in
// short writes, and says how many went. First, while every item's folder
// still says whose it was, the old owner keeps editing each item they had in
// a folder not theirs (a grant of its own); then the items change hands, a
// turn at a time, those at the top of the old owner's My Drive going into a
// folder named for them in the new owner's, the rest staying where they are.
func (api *API) transferInTurns(ctx context.Context, organizationID, oldOwner, newOwner string) (int, error) {
	db, counted := api.store.DB(), &api.requests
	var oldRoot, oldEmail, newRoot string
	err := db.QueryRowContext(ctx, `SELECT root_folder_id, email_address FROM members WHERE user_id = ? AND organization_id = ?`,
		oldOwner, organizationID).Scan(&oldRoot, &oldEmail)
	if err == nil {
		err = db.QueryRowContext(ctx, `SELECT root_folder_id FROM members WHERE user_id = ? AND organization_id = ? AND left_time IS NULL`,
			newOwner, organizationID).Scan(&newRoot)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, invalid("Both people must be members of the organization who have opened Leafen Drive.")
	}
	if err != nil {
		return 0, err
	}
	now := Now()
	turns := newPace(ctx, db, counted, transferTurn, transferMost)
	// The grants, a turn at a time by id.
	for after := ""; ; {
		if after != "" {
			if err := turns.next(ctx); err != nil {
				return 0, err
			}
		}
		size := turns.size()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		var last string
		var granted int
		err = func() error {
			rows, err := tx.QueryContext(ctx, `SELECT f.id FROM files f WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.id <> ? AND f.id > ?
				AND f.parent_id IS NOT NULL AND f.parent_id <> ?
				AND NOT EXISTS (SELECT 1 FROM files p WHERE p.id = f.parent_id AND p.owner_id = ?)
				ORDER BY f.id LIMIT ?`, oldOwner, oldRoot, after, oldRoot, oldOwner, size)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time)
					SELECT ?, ?, 'user', 'writer', ?, ? WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE file_id = ? AND type = 'user' AND user_id = ?)`,
					NewID(), id, oldOwner, now, id, oldOwner); err != nil {
					return err
				}
				last = id
			}
			granted = len(ids)
			return nil
		}()
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return 0, err
		}
		if granted < size {
			break
		}
		after = last
	}
	// The items change hands.
	folder, moved := "", 0
	for {
		if moved > 0 {
			if err := turns.next(ctx); err != nil {
				return moved, err
			}
		}
		size := turns.size()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return moved, err
		}
		turn, err := func() (int, error) {
			rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(parent_id, '') FROM files WHERE owner_id = ? AND drive_id IS NULL AND id <> ?
				LIMIT ?`, oldOwner, oldRoot, size)
			if err != nil {
				return 0, err
			}
			type owned struct{ id, parent string }
			var items []owned
			for rows.Next() {
				var item owned
				if err := rows.Scan(&item.id, &item.parent); err != nil {
					rows.Close()
					return 0, err
				}
				items = append(items, item)
			}
			rows.Close()
			if len(items) > 0 && folder == "" {
				if folder, err = transferFolder(ctx, tx, organizationID, oldOwner, oldEmail, newOwner, newRoot, now); err != nil {
					return 0, err
				}
			}
			var ids []string
			for _, item := range items {
				parent := item.parent
				if parent == oldRoot {
					parent = folder
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM permissions WHERE file_id = ? AND type = 'user' AND user_id = ?`, item.id, newOwner); err != nil {
					return 0, err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE files SET owner_id = ?, parent_id = ?, unorganized = 0 WHERE id = ?`, newOwner, parent, item.id); err != nil {
					return 0, err
				}
				if err := noteChange(ctx, tx, item.id); err != nil {
					return 0, err
				}
				ids = append(ids, item.id)
			}
			if err := api.classify(ctx, tx, "", newOwner, "SELECT value FROM json_each(?)", listed(ids)); err != nil {
				return 0, err
			}
			return len(items), nil
		}()
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return moved, err
		}
		moved += turn
		if turn < size {
			return moved, nil
		}
	}
}

// transferFolder makes the folder in the new owner's My Drive that the old
// owner's top items go into, named for them, which the old owner keeps
// editing.
func transferFolder(ctx context.Context, q querier, organizationID, oldOwner, oldEmail, newOwner, newRoot, now string) (string, error) {
	folder := NewID()
	name := oldEmail
	if name == "" {
		name = oldOwner
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO files (id, organization_id, parent_id, owner_id, last_modifying_user_id, name, name_key, mime_type, created_time, modified_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, folder, organizationID, newRoot, newOwner, newOwner, name, store.NameKey(name), FolderType, now, now); err != nil {
		return "", err
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time) VALUES (?, ?, 'user', 'writer', ?, ?)`,
		NewID(), folder, oldOwner, now); err != nil {
		return "", err
	}
	return folder, noteChange(ctx, q, folder)
}
