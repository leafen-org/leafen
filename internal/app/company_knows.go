package app

import (
	"context"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom the company knows. Where anyone may sign up, whoever does is one of the
// company's for what its people see and share (accountBelongsBySignUp): it
// opened the door. That it knows them says more, and is asked before the server
// does for someone what a stranger with an account must not have it do, as
// calling a machine inside its own network is (workspace_move_reach.go), and
// before their word says where an address is from (account_email_vouched.go).
// There a sign-up says nothing, nor does having joined a service, which lets in
// whoever signed up as well: they are known by an administrator having made
// their account, by the company's login or an address of its own, or by someone
// it knows having let them in, one by one, as anyone from outside is
// (service_account_letting_in.go).

// companyKnows is companyWord where having signed up is no word of the
// company's either.
func companyKnows(ctx context.Context, app core.App, userID string) (bool, error) {
	if company, err := companyWord(ctx, app, userID); err != nil || !company {
		return false, err
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return false, err
	}
	var unread error
	guests, err := guestsOf(ctx, app, []string{userID}, func(ctx context.Context, app core.App, ids []string) serviceStandings {
		said := askServiceStandings(ctx, app, ids)
		said.strangers, err = signedUpAlone(ctx, app, ids, settings.SignupPolicy == administratorSignupPolicyPublic)
		unread = errors.Join(unread, err)
		return said
	})
	if err = errors.Join(err, unread); err != nil {
		return false, err
	}
	return !guests[userID], nil
}

// signedUpAlone are those of the accounts who came where anyone may sign up, by
// whom an invitation let them in, "" for no one. An account nothing is kept of
// goes by who invited it, and one that shows no one was made before the server
// kept that: where anyone may sign up now, it can't be said to be the company
// that made it.
func signedUpAlone(ctx context.Context, app core.App, ids []string, open bool) (map[string]string, error) {
	alone := map[string]string{}
	if len(ids) == 0 {
		return alone, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []letIn{}
	if err := app.DB().NewQuery(`SELECT [[person]].[[id]] AS [[person]], COALESCE(NULLIF([[kept]].[[by_id]], ''), [[came]].[[inviter_id]], '') AS [[by]] FROM {{users}} [[person]]
		LEFT JOIN {{` + accountBelongingsTable + `}} [[kept]] ON [[kept]].[[user_id]] = [[person]].[[id]]
		LEFT JOIN {{leafen_account_joins}} [[came]] ON [[came]].[[user_id]] = [[person]].[[id]]
			AND [[came]].[[kind]] NOT IN ('` + accountJoinPageEmail + `', '` + accountJoinPageLink + `')
		WHERE [[person]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND ([[kept]].[[why]] = '` + accountBelongsBySignUp + `' 
				OR [[kept]].[[user_id]] IS NULL AND ({:open} OR COALESCE([[came]].[[inviter_id]], '') <> ''))`).
		WithContext(ctx).Bind(dbx.Params{"ids": string(encoded), "open": open}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		alone[row.Person] = row.By
	}
	return alone, nil
}
