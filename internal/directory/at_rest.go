package directory

import (
	"context"
	"database/sql"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// UnitsAtRest are the unit a person is in and those above it (UnitOf,
// Units.UpFrom) while the services of the family are off and the directory's
// file is closed: read from it as it lies. None for a server that never had a
// directory.
func UnitsAtRest(ctx context.Context, rest account.Rest) ([]string, error) {
	var current *held
	if err := rest.File(Name, func(db *sql.DB) error {
		contents, err := store.ReadPlace(ctx, db, rest.UserID, guests)
		current = hold(contents, nil)
		return err
	}); err != nil || current == nil {
		return nil, err
	}
	// Whether they come from outside is the server's word (outside).
	outside := false
	if _, placed := current.people[rest.UserID]; !placed && current.guests != "" {
		found, err := rest.Accounts(ctx, account.AccountsWanted{IDs: []string{rest.UserID}, Most: 1})
		if err != nil {
			return nil, err
		}
		outside = len(found) > 0 && found[0].Guest
	}
	return current.units.UpFrom(current.unitOf(rest.UserID, outside)), nil
}
