package app

import (
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// serviceSignInWays is how each of the people named signs in
// (account.Checks.SignInWays). The sign-in an account made last of those it
// is signed in by now tells a provider's from its own; a device joined by a
// code tells nothing, as it is how any account goes on to another device. One
// signed in by no other is a provider's where it is linked to one and nobody
// chose it a password, and its devices' alone where it isn't. Before, a
// service knew only whether a second factor was there, and said an account
// signed in through its company, whose provider had asked one, to have
// Leafen's own 2-step verification, and one with no password to use it.
func serviceSignInWays(ctx context.Context, app core.App, userIDs []string) (map[string]account.SignInWay, error) {
	ways := make(map[string]account.SignInWay, len(userIDs))
	if len(userIDs) == 0 {
		return ways, nil
	}
	people, err := json.Marshal(userIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID string `db:"id"`
		// Method is how it made that sign-in, "" for none.
		Method string `db:"method"`
		// Bare is a live sign-in that went through no second factor.
		Bare bool `db:"bare"`
		// Unchosen is an account whose password nobody knows, Linked one a provider signs in.
		Unchosen bool `db:"unchosen"`
		Linked   bool `db:"linked"`
	}{}
	const live = `[[session]].[[owner_id]] = [[person]].[[value]] AND [[session]].[[revoked_at]] = 0 AND [[session]].[[expires_at]] > {:now}`
	if err := app.DB().NewQuery(`
		SELECT [[person]].[[value]] AS [[id]],
			COALESCE((SELECT [[session]].[[sign_in_method]] FROM {{leafen_auth_sessions}} [[session]]
				WHERE ` + live + ` AND [[session]].[[sign_in_method]] NOT IN ('', {:device}, {:link})
				ORDER BY [[session]].[[created_at]] DESC, [[session]].[[id]] DESC LIMIT 1), '') AS [[method]],
			EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[session]]
				WHERE ` + live + ` AND ` + authSessionWithoutSecondFactorSQL + `) AS [[bare]],
			EXISTS (SELECT 1 FROM {{leafen_account_unknown_passwords}} [[unknown]]
				WHERE [[unknown]].[[owner_id]] = [[person]].[[value]]) AS [[unchosen]],
			EXISTS (SELECT 1 FROM {{leafen_auth_provider_identities}} [[identity]] WHERE [[identity]].[[user_id]] = [[person]].[[value]])
				OR EXISTS (SELECT 1 FROM {{leafen_sso_people}} [[managed]] WHERE [[managed]].[[user_id]] = [[person]].[[value]]) AS [[linked]]
		FROM json_each({:people}) [[person]]
	`).WithContext(ctx).Bind(dbx.Params{
		"people": string(people), "now": time.Now().UTC().UnixMilli(),
		"device": authSessionMethodDevice, "link": authSessionMethodAccountLink,
	}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		switch {
		case row.Method == samlAuthenticationMethodSAML, row.Method == samlAuthenticationMethodOAuth,
			row.Method == "" && row.Unchosen && row.Linked:
			ways[row.ID] = account.SignInSSO
			continue
		case !row.Bare:
			proven, err := accountSessionsCarrySecondFactor(app, row.ID)
			if err != nil {
				return nil, err
			}
			if proven {
				ways[row.ID] = account.SignInTwoFactor
				continue
			}
		}
		ways[row.ID] = account.SignInPassword
		if row.Method == "" && row.Unchosen {
			ways[row.ID] = account.SignInDevice
		}
	}
	return ways, nil
}
