package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1054: which of the addresses accounts hold unproven another's word gave
// them (given = 1; account_email_vouched.go): one of the company sent an
// invitation to it, and the account came by its link, copied. One the
// account's person typed as they signed up (signup, 921), or added since, is
// not.
//
// Of the addresses here already, given are the one an account was made with by
// an invitation to it, which the sign-in records keep, and one a workspace
// trusts for the invitation it sent, unless whoever started the workspace is
// from outside or the account itself.

const nativeGivenAccountEmailsChecksum = "2d6ca02f8368e1c7b98aa97159408466fd7ca9cabf4c786159f463e9e46e2754"

func ensureNativeGivenAccountEmailsSchema(app core.App) error {
	if _, err := app.DB().NewQuery("ALTER TABLE `leafen_unproven_account_emails` ADD COLUMN `given` INTEGER NOT NULL DEFAULT 0 CHECK (`given` IN (0, 1))").
		Execute(); err != nil {
		return err
	}
	return validateNativeGivenAccountEmailsSchema(app)
}

func validateNativeGivenAccountEmailsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_unproven_account_emails')
		WHERE [[name]] = 'given' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": whose word an account's address is by isn't kept")
	}
	return nil
}

// keepGivenAccountEmailsHere marks the addresses here an invitation of the
// company's gave.
func keepGivenAccountEmailsHere(app core.App) error {
	const held = "{{leafen_unproven_account_emails}}."
	word := []string{}
	if err := app.DB().NewQuery(`SELECT [[inviter_id]] FROM {{leafen_account_joins}} WHERE [[user_id]] IN (SELECT [[user_id]] FROM {{leafen_unproven_account_emails}})
		UNION SELECT [[workspace]].[[owner]] FROM {{leafen_workspace_trusted_account_emails}} [[trusted]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[trusted]].[[workspace_id]]`).Column(&word); err != nil {
		return err
	}
	services, err := serviceInvitedStandings(app)
	if err != nil {
		return err
	}
	guests, err := guestsOf(context.Background(), app, word, services)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(slices.Sorted(maps.Keys(guests)))
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_unproven_account_emails}} SET [[given]] = 1
		WHERE EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} [[came]]
				WHERE [[came]].[[owner_id]] = ` + held + `[[user_id]] AND lower(trim([[came]].[[target_email]])) = ` + held + `[[email]]
					AND [[came]].[[method]] IN ('invitation_join', 'password_signup') AND [[came]].[[outcome]] = 'success')
				AND EXISTS (SELECT 1 FROM {{leafen_account_joins}} [[made]] WHERE [[made]].[[user_id]] = ` + held + `[[user_id]]
					AND [[made]].[[kind]] IN ('workspace_email', 'page_email', 'service_email')
					AND [[made]].[[inviter_id]] NOT IN (SELECT [[value]] FROM json_each({:guests})))
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_trusted_account_emails}} [[trusted]]
				JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[trusted]].[[workspace_id]]
				WHERE [[trusted]].[[user_id]] = ` + held + `[[user_id]] AND [[trusted]].[[email]] = ` + held + `[[email]]
					AND [[workspace]].[[owner]] <> [[trusted]].[[user_id]] AND [[workspace]].[[workspace_owner]] <> [[trusted]].[[user_id]]
					AND [[workspace]].[[owner]] NOT IN (SELECT [[value]] FROM json_each({:guests})))`).Bind(dbx.Params{"guests": string(encoded)}).Execute()
	return err
}
