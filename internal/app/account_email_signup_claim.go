package app

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A sign-up still waiting for the confirmation its mail asks for holds its
// address unproven too: whoever signed up chose the password but never
// showed the address was theirs. A sign-in provider, an organization's SSO
// or SCIM proving the address (claimUnprovenAddress) gives the account to
// the address's owner with only that proof's way in: the sign-up's password
// is replaced by one no one knows, and whatever else could reach the account
// goes — its browser sessions, passkeys, tokens and connections
// (account_access_end.go), the 2-step verification it turned on with its
// recovery codes, every other address it added to log in with, and the
// confirmation, password reset and address links still waiting — so none of
// them opens the account later or stands between the owner and it
// (2026-12-06: someone who signed up with another person's address on a
// server that asks for confirmation logged in to that person's account with
// their own password once the person had come in through the sign-in
// provider). The name and photo the sign-up chose go too: the account takes
// the name an account the proof made would have, and no photo, so the
// owner's workspaces don't show them under a name someone else picked.
//
// The server lets such a sign-up in only while an administrator stops
// asking for confirmation; it may turn 2-step verification on then, and left
// on, the owner's provider sign-in would ask for the code of an app only the
// sign-up holds, and an address of its own it added while the server sent no
// mail would get a reset link to the owner's account. The person sets a
// password, adds addresses and turns 2-step verification on, if ever, in
// settings, as one whose account a provider made does; the same person who
// signed up and then came in through the provider loses only the password
// they could not use yet, the name they typed at sign-up for the provider's,
// or what they set up while confirmation was off.

// unconfirmedSignup says whether the account is a sign-up waiting to confirm
// the address as its own.
func unconfirmedSignup(user *core.Record, email string) bool {
	return !user.Verified() && normalizePageShareEmail(user.Email()) == normalizePageShareEmail(email)
}

// provenAccountName is the name an account made by a proof of its address
// takes: the name the proof gave, else the address's part before the @.
func provenAccountName(name, email string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	local, _, _ := strings.Cut(email, "@")
	return local
}

// claimUnconfirmedSignup gives an unconfirmed sign-up of the address to the
// owner who proved it, under the name the proof gives (claimUnprovenAddress);
// any other account is left as it is.
func claimUnconfirmedSignup(app core.App, user *core.Record, email, name string) error {
	if !unconfirmedSignup(user, email) {
		return nil
	}
	password, err := newAuthProviderToken("lcp_", 32)
	if err != nil {
		return err
	}
	user.SetPassword(password)
	user.SetVerified(true)
	if err := app.Save(user); err != nil {
		return err
	}
	if _, err := mutateAccountProfileAuthority(app, user, provenAccountName(name, normalizePageShareEmail(email)), ""); err != nil {
		return err
	}
	if err := markAccountEmailProven(app, email); err != nil {
		return err
	}
	if err := markAccountPasswordUnknown(app, user.Id); err != nil {
		return err
	}
	params := dbx.Params{"userId": user.Id}
	for _, statement := range []string{
		`DELETE FROM {{leafen_passkeys}} WHERE [[user_id]] = {:userId}`,
		`DELETE FROM {{leafen_auth_mfa_challenges}} WHERE [[owner_id]] = {:userId}`,
		`DELETE FROM {{leafen_auth_mfa_recovery_codes}} WHERE [[owner_id]] = {:userId}`,
		`DELETE FROM {{leafen_auth_mfa_factors}} WHERE [[owner_id]] = {:userId}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	now := time.Now().UTC().UnixMilli()
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_auth_messages}}
		SET [[status]] = {:consumed}, [[consumed_at]] = {:now}, [[updated_at]] = {:now}
		WHERE [[user_id]] = {:userId} AND [[status]] != {:consumed}
	`).Bind(dbx.Params{"consumed": authMessageConsumed, "now": now, "userId": user.Id}).Execute(); err != nil {
		return err
	}
	if _, err := endAccountAccess(app, user.Id); err != nil {
		return err
	}
	if err := dropSignupAddresses(app, user, email); err != nil {
		return err
	}
	// Invitations to the address let its owner in, as on a first sign-in, and
	// what the other addresses opened closes (account_email_identity.go).
	return accountEmailsChanged(app, user)
}

// dropSignupAddresses takes every address but the proven one off the
// account, with the address change still waiting for its code, as the
// account's person removing them would.
func dropSignupAddresses(app core.App, user *core.Record, email string) error {
	email = normalizePageShareEmail(email)
	params := dbx.Params{"userId": user.Id, "email": email}
	others := []string{}
	if err := app.DB().NewQuery(`SELECT [[email]] FROM {{leafen_account_emails}}
		WHERE [[user_id]] = {:userId} AND [[email]] != {:email} ORDER BY [[email]]`).
		Bind(params).Column(&others); err != nil {
		return err
	}
	for _, other := range others {
		if err := auditAccountEmailChange(app, user, other, "remove"); err != nil {
			return err
		}
	}
	for _, statement := range []string{
		`DELETE FROM {{leafen_account_emails}} WHERE [[user_id]] = {:userId} AND [[email]] != {:email}`,
		`DELETE FROM {{leafen_unproven_account_emails}} WHERE [[user_id]] = {:userId}`,
		`DELETE FROM {{` + workspaceTrustedAccountEmailsTable + `}} WHERE [[user_id]] = {:userId} AND [[email]] != {:email}`,
		`DELETE FROM {{leafen_account_email_challenges}} WHERE [[user_id]] = {:userId}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}
