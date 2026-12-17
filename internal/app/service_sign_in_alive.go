package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// serviceSignInAlive is whether the sign-in a service's request came with
// still signs its person in (account.Checks.SessionAlive), by the same reads
// that admit each of the person's requests: a browser's or a device's sign-in
// by the one read every surface admits a sign-in through (openAuthSession —
// logged out alone or with all the person's others, expired, ended, the
// account no longer able to act); a connection's key as anything the
// connection made finds it again (findUserKeyByID — removed, expired, its
// person no longer able to act or held by their organization's login rule),
// while each organization it reaches takes it (serviceKeyPolicyRefusal);
// an app password while it is the person's and they may act. A request with
// none of them carried no sign-in.
func serviceSignInAlive(app core.App, identity account.Identity) (bool, error) {
	switch {
	case identity.UserID == "":
		return false, nil
	case identity.SessionID != "":
		err := openAuthSession(app, identity.SessionID, identity.UserID)
		if errors.Is(err, errAuthSessionInvalid) {
			return false, nil
		}
		return err == nil, err
	case identity.ConnectionID != "":
		key, found, err := findUserKeyByID(app, identity.ConnectionID)
		if err != nil || !found || key.OwnerID != identity.UserID {
			return false, err
		}
		refusal, err := serviceKeyPolicyRefusal(app, key)
		return err == nil && refusal == "", err
	case identity.PasswordID != "":
		owner := ""
		err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{` + serviceAppPasswordsTable + `}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": identity.PasswordID}).Row(&owner)
		if errors.Is(err, sql.ErrNoRows) || err == nil && owner != identity.UserID {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return accountMayAct(app, identity.UserID)
	}
	return false, nil
}
