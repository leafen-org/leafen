package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether an account's person knows its password (a password is a backup
// sign-in, chosen in settings). An
// account made with a name only, or by a sign-in provider, or whose
// password the server made for it, has one no one knows: it sets one there
// without a current password, and doing so ends no device's sign-in. Any
// password a person or an administrator gives makes it known. One its
// company's login or directory made is kept apart (company_made_accounts.go).
//
// Whatever changes a password says here which it is, so a link mailed to
// reset the one before ends here too (endPasswordResetLinks).

// markAccountPasswordUnknown records that no one knows the account's password.
func markAccountPasswordUnknown(app core.App, ownerID string) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{leafen_account_unknown_passwords}} ([[owner_id]], [[since]])
		VALUES ({:owner}, {:now}) ON CONFLICT ([[owner_id]]) DO NOTHING`).
		Bind(dbx.Params{"owner": ownerID, "now": time.Now().UnixMilli()}).Execute()
	if err != nil {
		return err
	}
	return endPasswordResetLinks(app, ownerID)
}

// markAccountPasswordKnown records that the account's password was given.
func markAccountPasswordKnown(app core.App, ownerID string) error {
	for _, statement := range []string{
		`DELETE FROM {{leafen_account_unknown_passwords}} WHERE [[owner_id]] = {:owner}`,
		`UPDATE {{leafen_company_made_accounts}} SET [[password_unknown]] = 0 WHERE [[owner_id]] = {:owner}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(dbx.Params{"owner": ownerID}).Execute(); err != nil {
			return err
		}
	}
	return endPasswordResetLinks(app, ownerID)
}

// accountPasswordUnknownSQL is an SQL expression, true of an account, named
// by the expression given, whose password no one knows.
func accountPasswordUnknownSQL(ownerExpression string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_account_unknown_passwords}} [[unknown]] WHERE [[unknown]].[[owner_id]] = ` + ownerExpression + `)
		OR EXISTS (SELECT 1 FROM {{leafen_company_made_accounts}} [[company_made]]
			WHERE [[company_made]].[[owner_id]] = ` + ownerExpression + ` AND [[company_made]].[[password_unknown]] = 1))`
}

// accountPasswordKnown says whether the account's person set its password.
func accountPasswordKnown(app core.App, ownerID string) (bool, error) {
	unknown := false
	err := app.DB().NewQuery(`SELECT ` + accountPasswordUnknownSQL("{:owner}")).
		Bind(dbx.Params{"owner": ownerID}).Row(&unknown)
	return !unknown, err
}

// setPasswordKeepingSignIns gives the account a password and leaves every
// device signed in: a save would renew the account's token key, which ends
// all its sign-ins, so the hash is written by itself. A first password or a
// forgotten one changes no device's standing; changing a known one does
// (account_password.go). The password comes hashed before the transaction
// (password_outside_transaction.go).
func setPasswordKeepingSignIns(app core.App, user *core.Record, password preparedPassword) error {
	field, ok := user.Collection().Fields.GetByName(core.FieldNamePassword).(*core.PasswordField)
	if !ok {
		return errors.New("the account has no password field")
	}
	password.set(user)
	hash, err := field.DriverValue(user)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{users}} SET [[password]] = {:hash} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"hash": hash, "id": user.Id}).Execute()
	return err
}
