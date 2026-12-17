package v3

import (
	"context"
	"log"

	"leafen.org/leafen/internal/directory"
)

// What an administrator does with the drive's files — giving someone's to
// another, bringing back what was deleted, a shared drive's unit, deleting
// and restoring one — stands in the administrators' log with what they
// change in the organization (directory.Record), named as it was then.

// tellLog tells the log of one act. The act is done in the drive's own file
// by now: a log that can't be written is said in the server's.
func (api *API) tellLog(ctx context.Context, name string, parameters ...string) {
	if err := api.directory.Record(ctx, directory.Did(directory.DriveSettings, name, parameters...)); err != nil {
		log.Printf("drive: the administrators' log didn't take %s: %v", name, err)
	}
}

// driveName is what a shared drive is called, deleted or not.
func (api *API) driveName(ctx context.Context, id string) string {
	name := ""
	_ = api.store.DB().QueryRowContext(ctx, `SELECT name FROM drives WHERE id = ?`, id).Scan(&name)
	return name
}

// addressOf is a member's address as the drive keeps it, or their name.
func (api *API) addressOf(ctx context.Context, userID string) string {
	address := ""
	_ = api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(NULLIF(email_address, ''), display_name) FROM members WHERE user_id = ?`, userID).Scan(&address)
	return address
}

// unitPath is a unit's path, the top one's for one that isn't there.
func (api *API) unitPath(ctx context.Context, id string) string {
	units, err := api.directory.Units(ctx)
	if err != nil {
		return ""
	}
	if unit, found := units.Get(id); found {
		return unit.Path
	}
	return units.Top().Path
}
