package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A sign-in provider or an organization's SSO that proves an address an
// account holds unproven (claimUnprovenAddress) hands no account over: its
// person chooses on one screen, the choice kept here, by the hash of the code
// their browser holds, until they make it or it runs out
// (authProviderChoiceTTLSeconds). "Log in to that account" is a sign-in to it
// as any other — its code from a signed-in device, its password or its
// passkey, and its 2-step code where it has one — after which the browser
// comes back with that sign-in: the provider joins the account and the
// address becomes proven, its other devices staying signed in, and nothing
// of it goes. "Make a new account" takes the address alone off the other
// account, which keeps itself, its sign-ins and its workspaces
// (releaseUnprovenAddress), and the provider makes a new one as on a first
// sign-in. A way the server can't give isn't offered: a new account its
// sign-up doesn't admit, or an account the organization's SSO doesn't sign in.

var errAuthProviderChoiceOtherAccount = errors.New(errorCodeAuthProviderChoiceOtherAccount)

type authProviderChoice struct {
	CodeHash   string `db:"code_hash"`
	HolderID   string `db:"user_id"`
	Email      string `db:"email"`
	Name       string `db:"name"`
	Provider   string `db:"provider"`
	Issuer     string `db:"issuer"`
	Subject    string `db:"subject"`
	Account    bool   `db:"account"`
	NewAccount bool   `db:"new_account"`
	// Claims is what the provider said of the person (keptLoginClaims).
	Claims    string `db:"claims"`
	ExpiresAt int64  `db:"expires_at"`
}

// AuthProviderChoice is a waiting choice, for an organization's SSO to offer
// and settle.
type AuthProviderChoice = authProviderChoice

func offerAuthProviderChoice(app core.App, choice authProviderChoice, now int64) error {
	_, err := app.DB().Insert(authProviderChoicesTable, dbx.Params{
		"code_hash": choice.CodeHash, "user_id": choice.HolderID, "email": normalizePageShareEmail(choice.Email),
		"name": choice.Name, "provider": choice.Provider, "issuer": choice.Issuer, "subject": choice.Subject,
		"account": choice.Account, "new_account": choice.NewAccount, "claims": choice.Claims, "expires_at": choice.ExpiresAt, "created_at": now,
	}).Execute()
	return err
}

// waitingAuthProviderChoice is the choice the code's sign-in waits on, if any.
func waitingAuthProviderChoice(app core.App, codeHash string) (authProviderChoice, bool, error) {
	choice := authProviderChoice{}
	err := app.DB().NewQuery(`SELECT [[code_hash]], [[user_id]], [[email]], [[name]], [[provider]], [[issuer]],
		[[subject]], [[account]], [[new_account]], [[claims]], [[expires_at]]
		FROM {{leafen_auth_provider_choices}} WHERE [[code_hash]] = {:codeHash}`).
		Bind(dbx.Params{"codeHash": codeHash}).One(&choice)
	if errors.Is(err, sql.ErrNoRows) {
		return choice, false, nil
	}
	return choice, err == nil, err
}

func (choice authProviderChoice) answer() authProviderChoiceResponse {
	return authProviderChoiceResponse{ChoiceRequired: true, Email: choice.Email, Account: choice.Account, NewAccount: choice.NewAccount}
}

// takeHeldAccount settles the choice as "log in to that account": signedIn
// is the account the browser has just signed in to, which must be the one
// holding the address. The address becomes proven there, as a code in
// settings proves it (account_email_challenges.go).
func takeHeldAccount(app core.App, choice authProviderChoice, signedIn *core.Record) error {
	if !choice.Account {
		return errAuthProviderExchangeInvalid
	}
	if signedIn == nil || signedIn.Id != choice.HolderID {
		return errAuthProviderChoiceOtherAccount
	}
	// The address left it meanwhile (proven by someone's mail, or removed).
	if holderID, _, err := accountEmailHolder(app, choice.Email); err != nil || holderID != choice.HolderID {
		return refusedUnlessStorage(errAuthProviderExchangeInvalid, err)
	}
	if err := addVerifiedAccountEmail(app, signedIn, choice.Email); err != nil {
		return err
	}
	if err := markAccountEmailProven(app, choice.Email); err != nil {
		return err
	}
	if err := endAuthProviderChoice(app, choice.CodeHash); err != nil {
		return err
	}
	return accountEmailsChanged(app, signedIn)
}

// freeAddressForNewAccount settles the choice as "make a new account": the
// address alone leaves the account that held it, for the one about to be
// made.
func freeAddressForNewAccount(app core.App, choice authProviderChoice) error {
	if !choice.NewAccount {
		return errAuthProviderExchangeInvalid
	}
	if err := endAuthProviderChoice(app, choice.CodeHash); err != nil {
		return err
	}
	holderID, proven, err := accountEmailHolder(app, choice.Email)
	switch {
	case err != nil:
		return err
	case holderID == "":
		return nil
	case holderID != choice.HolderID || proven:
		return errAuthProviderExchangeInvalid
	}
	return releaseUnprovenAddress(app, holderID, choice.Email)
}

func endAuthProviderChoice(app core.App, codeHash string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_auth_provider_choices}} WHERE [[code_hash]] = {:codeHash}`).
		Bind(dbx.Params{"codeHash": codeHash}).Execute()
	return err
}

func pruneAuthProviderChoices(app core.App, now int64) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_auth_provider_choices}} WHERE [[code_hash]] IN (
			SELECT [[code_hash]] FROM {{leafen_auth_provider_choices}}
			WHERE [[expires_at]] <= {:now} ORDER BY [[expires_at]] LIMIT 64
		)
	`).Bind(dbx.Params{"now": now}).Execute()
	return err
}
