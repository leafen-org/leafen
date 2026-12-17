package v3

import (
	"context"
	"database/sql"
	"errors"
)

// linkOpens says whether a person can open the item an ID names, as its card
// says it (cardOf's CanOpen): their role on a file or folder, their
// membership of a shared drive. Nothing more of it is read — what a card
// shows, its owners and what the person may do with it, is no part of who
// can't open it (LinkReach).
func (api *API) linkOpens(ctx context.Context, person member, id string) (bool, error) {
	db := api.store.DB()
	_, _, err := api.find(ctx, db, person, id, "reader")
	if err == nil || !errors.Is(err, errNotFound) {
		return err == nil, err
	}
	var name string
	err = db.QueryRowContext(ctx, `SELECT name FROM drives WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	role, err := api.memberRole(ctx, db, person, id)
	return role != "", err
}
