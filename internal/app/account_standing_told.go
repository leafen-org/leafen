package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether someone can sign in here now is their account's, not a
// membership's: a company's directory or an SSO connection's administrator
// suspends the account, and the server's administrator turns it off, while
// every membership stays as it is. A list of members read the memberships
// alone, so someone who had left the company looked like anyone else in it
// (2026-12-31). The lists an administrator reads people from say it of each,
// and an open one follows as it changes.

// accountsStopped are those of the accounts that can't sign in here now
// (accountMayActSQL).
func accountsStopped(app core.App, userIDs []string) (map[string]bool, error) {
	stopped := map[string]bool{}
	if len(userIDs) == 0 {
		return stopped, nil
	}
	named, err := json.Marshal(userIDs)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if err := app.DB().NewQuery(`SELECT [[named]].[[value]] FROM json_each({:named}) [[named]]
		WHERE NOT ` + accountMayActSQL("[[named]].[[value]]")).Bind(dbx.Params{"named": string(named)}).Column(&ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		stopped[id] = true
	}
	return stopped, nil
}

// accountStandingChanged tells, as the change commits, that the account was
// stopped or let in again by the actor: the People of each workspace it is
// in, and the settings of each organization, whose open member lists read
// themselves again.
func accountStandingChanged(app core.App, userID, actorID string, now int64) error {
	if err := PeopleMembershipChangedEverywhere(app, userID, actorID); err != nil {
		return err
	}
	return companyPeopleChanged(app, []string{userID}, nil, now)
}
