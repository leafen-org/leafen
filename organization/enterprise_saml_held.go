package organization

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	leafen "leafen.org/leafen/internal/app"
)

// ssoHeldAccounts says whether a connection's login is on, and the accounts
// the connections hold to theirs: those authorizeSSOSignIn refuses any other
// sign-in, found together rather than one by one.
func ssoHeldAccounts(app core.App) (bool, []string, error) {
	logins := []struct {
		ConnectionID string `db:"connection_id"`
		Enforcement  string `db:"enforcement"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[connection_id]], [[enforcement]] FROM (` + connectionLoginsSQL + `)`).All(&logins); err != nil {
		return false, nil, err
	}
	held := []string{}
	for _, login := range logins {
		if login.Enforcement == leafen.SAMLEnforcementOptional {
			continue
		}
		found := []string{}
		if err := app.DB().NewQuery(ssoHeldAccountsSQL(login.Enforcement)).
			Bind(dbx.Params{"connectionId": login.ConnectionID}).Column(&found); err != nil {
			return false, nil, err
		}
		held = append(held, found...)
	}
	return len(logins) > 0, held, nil
}
