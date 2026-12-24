package app

import (
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// serviceSignInPosture is how the server lets in the people named
// (account.Checks.SignInPosture), read by the server's administrator alone,
// under the rule of who reads sign-ins at all (signInsAsker).
func serviceSignInPosture(app core.App, by account.Identity, userIDs []string, now time.Time) (account.SignInPosture, error) {
	posture := account.SignInPosture{}
	if _, err := signInsAsker(app, by); err != nil {
		return posture, err
	}
	administrator, err := isAdministrator(app, by.UserID)
	if err != nil {
		return posture, err
	}
	if !administrator {
		return posture, account.ErrNotServerAdministrator
	}
	if check := organizationPolicy.SSOHeld; check != nil {
		on, held, err := check(app)
		if err != nil {
			return posture, err
		}
		// Those no connection ever asks its login of.
		exempt := []string{}
		if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_administrators}}
			UNION SELECT [[user_id]] FROM {{` + ssoConnectionAdministratorsTable + `}}`).Column(&exempt); err != nil {
			return posture, err
		}
		bound := map[string]bool{}
		for _, id := range slices.Concat(held, exempt) {
			bound[id] = true
		}
		posture.SSO = on
		posture.SSOAvoidable = slices.ContainsFunc(userIDs, func(id string) bool { return !bound[id] })
	}
	directory := struct {
		Tokens int   `db:"tokens"`
		Last   int64 `db:"last"`
	}{}
	err = app.DB().NewQuery(`SELECT COUNT(*) AS [[tokens]], COALESCE(MAX([[token]].[[last_used_at]]), 0) AS [[last]]
		FROM {{leafen_scim_tokens}} [[token]] JOIN {{leafen_scim_settings}} [[setting]] ON [[setting]].[[connection_id]] = [[token]].[[connection_id]]
		WHERE [[setting]].[[enabled]] = 1 AND [[token]].[[status]] = 'active' AND ([[token]].[[expires_at]] = 0 OR [[token]].[[expires_at]] > {:now})`).
		Bind(dbx.Params{"now": now.UnixMilli()}).One(&directory)
	if err != nil {
		return posture, err
	}
	posture.SCIM = directory.Tokens > 0
	if directory.Last > 0 {
		posture.SCIMLast = time.UnixMilli(directory.Last)
	}
	return posture, nil
}
