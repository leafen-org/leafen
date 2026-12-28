package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// markAccountEmailUnproven keeps an account's address as not proven.
func markAccountEmailUnproven(app core.App, userID, email string) error {
	return holdAccountEmailUnproven(app, userID, email, false, false)
}

// markSignupEmailUnproven keeps the address an account signed up with, where
// the server asked no confirmation, as not proven: its password reset link
// still goes there (passwordResetReaches).
func markSignupEmailUnproven(app core.App, userID, email string) error {
	return holdAccountEmailUnproven(app, userID, email, true, false)
}

// markGivenEmailUnproven keeps the address a copied invitation link gave an
// account as not proven, but the company's word all the same
// (account_email_vouched.go).
func markGivenEmailUnproven(app core.App, userID, email string) error {
	return holdAccountEmailUnproven(app, userID, email, false, true)
}

// holdAccountEmailUnproven keeps it; one another's word gave the account
// before stays given.
func holdAccountEmailUnproven(app core.App, userID, email string, signup, given bool) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_unproven_account_emails}} ([[email]], [[user_id]], [[signup]], [[given]]) VALUES ({:email}, {:userId}, {:signup}, {:given})
		ON CONFLICT ([[email]]) DO UPDATE SET [[user_id]] = excluded.[[user_id]], [[signup]] = excluded.[[signup]],
			[[given]] = CASE WHEN [[user_id]] = excluded.[[user_id]] THEN max([[given]], excluded.[[given]]) ELSE excluded.[[given]] END
	`).Bind(dbx.Params{"email": normalizePageShareEmail(email), "userId": userID, "signup": signup, "given": given}).Execute()
	return err
}

// passwordResetReaches says whether a password reset link may go to the
// address: one the server proved its account's, or the one its account
// signed up with where the server asked no confirmation — that server's
// administrator took sign-up addresses as typed, so its people reset their
// password by mail as on any server. Another address an account
// holds unproven — added while no mail could confirm it, or given by an
// email invitation's link copied from the screen — may be someone else's,
// whose mailbox would then choose the account's password, and gets none.
func passwordResetReaches(app core.App, email string) (bool, error) {
	reaches := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[email]] = {:email} AND ((` + provenAccountEmailSQL("[[address]].") + `)
			OR ([[address]].[[verified]] = 1 AND EXISTS (SELECT 1 FROM {{leafen_unproven_account_emails}} [[unproven]]
				WHERE [[unproven]].[[email]] = [[address]].[[email]] AND [[unproven]].[[user_id]] = [[address]].[[user_id]]
				AND [[unproven]].[[signup]] = 1)))`).
		Bind(dbx.Params{"email": normalizePageShareEmail(email)}).Row(&reaches)
	return reaches > 0, err
}

// markAccountEmailProven takes an address off the unproven list once it is
// proven.
func markAccountEmailProven(app core.App, email string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_unproven_account_emails}} WHERE [[email]] = {:email}`).
		Bind(dbx.Params{"email": normalizePageShareEmail(email)}).Execute()
	return err
}

// errAddressHeldUnproven: the address someone has just proven is one an
// account holds unproven (claimUnprovenAddress).
var errAddressHeldUnproven = errors.New("the address is held unproven")

// claimUnprovenAddress settles the account found by an address someone has
// just proven through a sign-in provider, an organization's SSO or SCIM. One
// holding the address unproven — given it by a copied invitation link, or
// adding it where no mail could confirm it — may be another person's or the
// prover's own, and is never handed over: it answers errAddressHeldUnproven,
// and a sign-in asks its person (auth_provider_choice.go) to log in to that
// account once, which joins the proof to it, or to make a new account, which
// takes the address alone off it; SCIM, with no one to ask, waits for that
// sign-in and sends nothing for the address meanwhile, so the holder keeps
// their login (2026-12-06: a provider's sign-in took over an account another person
// had made with a copied link, with their private pages and workspaces, and
// signed them out). A sign-up waiting for its confirmation becomes the
// owner's (account_email_signup_claim.go). name is the name the proof gives
// the person, "" for none: the one an account it made would take
// (provenAccountName). byCompany says the proof is a company's login or
// directory, whose account a sign-up it takes becomes (company_made_accounts.go).
func claimUnprovenAddress(app core.App, user *core.Record, email, name string, byCompany bool) error {
	held := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_unproven_account_emails}}
		WHERE [[email]] = {:email} AND [[user_id]] = {:userId}`).
		Bind(dbx.Params{"email": normalizePageShareEmail(email), "userId": user.Id}).Row(&held); err != nil {
		return err
	}
	if held != 0 {
		return errAddressHeldUnproven
	}
	// A sign-up waiting for its confirmation holds it unproven too
	// (account_email_signup_claim.go).
	return claimUnconfirmedSignup(app, user, email, name, byCompany)
}

// An address the server's mail proved — an email invitation's link as it
// came in the mail (invitation_mail_mark.go), or the code that adds an
// address in settings (account_email_challenges.go) — goes to whoever proved
// it when another account holds it unproven: made by a copied link of an
// invitation (account_email_workspace_trust.go), or signed up or added where
// nothing confirmed it. That is the rule a sign-in provider's proof follows
// too (claimUnprovenAddress), but the one who opened the mail makes or holds
// an account of their own, unlike a provider's sign-in, whose person is
// found by the address alone: so the other account isn't handed over. It
// keeps itself, its sign-ins and its workspaces, and loses the address and
// what the address opened (2026-12-06: the address's owner, sent the
// server's mail, was told to log in to an account someone else had made with
// a copied link). An address proven to its holder stays theirs, as does one
// the invitation's own workspace trusts as theirs: both answer
// errRegistrationAccountExists, and their person logs in. A copied link
// proves nothing, so one held unproven stays where it is too: most often it
// is the same person's, who is told to log in, and whoever says that account
// isn't theirs comes in without the address (invited_address_said.go).

// freeAddressForInvitation settles whether the account takerID ("" for one
// about to be made) gets the address an email invitation names with it
// (true), another account's unproven hold giving way where the link came in
// the server's mail (mailed), or goes without it (false), as it said it would
// (without) — unsaid, it answers errInvitedAddressSaid.
func freeAddressForInvitation(app core.App, token, email, takerID string, mailed, without bool, asked serviceInvitationsAsked) (bool, error) {
	email = normalizePageShareEmail(email)
	holderID, proven, err := accountEmailHolder(app, email)
	if err != nil {
		return false, err
	}
	if holderID == "" || holderID == takerID {
		return true, nil
	}
	if proven {
		return false, errRegistrationAccountExists
	}
	// Only a waiting invitation of this address speaks for it.
	admission, err := resolveSignupAdmission(app, token, email, time.Now(), asked)
	if errors.Is(err, errSignupInvitationInvalid) || (err == nil && !admission.ProvesEmail) {
		return false, errRegistrationAccountExists
	} else if err != nil {
		return false, err
	}
	if mailed {
		return true, releaseUnprovenAddress(app, holderID, email)
	}
	if admission.Join.WorkspaceID != "" {
		trusted, err := pageShareEmailAccount(app, admission.Join.WorkspaceID, email)
		if err != nil {
			return false, err
		}
		if trusted != "" {
			return false, errRegistrationAccountExists
		}
	}
	if !without {
		return false, errInvitedAddressSaid
	}
	return false, nil
}

// freeProvenAddress makes way for an address the account takerID has just
// proven by the server's mail.
func freeProvenAddress(app core.App, email, takerID string) error {
	holderID, proven, err := accountEmailHolder(app, email)
	if err != nil || holderID == "" || holderID == takerID {
		return err
	}
	if proven {
		return errRegistrationAccountExists
	}
	return releaseUnprovenAddress(app, holderID, email)
}

// heldUnproven says whether the account holds the address without the server
// having proven it: added where no mail could confirm it, signed up where
// nothing asked, or given by a copied invitation link. The code that adds an
// address proves it in place (account_email_challenges.go): it's already the
// account's, so neither the limit on addresses nor a second code to the
// current address asks anything of it (2026-12-06: an address added while the
// server sent no mail answered 'already in use' to its own account once mail
// was set up, so it never opened what an address decides).
func heldUnproven(app core.App, userID, email string) (bool, error) {
	holderID, proven, err := accountEmailHolder(app, email)
	return err == nil && holderID == userID && !proven, err
}

// accountEmailHolder is the account holding an address ("" for none) and
// whether the server has proven it theirs.
func accountEmailHolder(app core.App, email string) (string, bool, error) {
	holder := struct {
		UserID string `db:"user_id"`
		Proven bool   `db:"proven"`
	}{}
	err := app.DB().NewQuery(`SELECT [[user_id]], (` + provenAccountEmailSQL("") + `) AS [[proven]]
		FROM {{leafen_account_emails}} WHERE [[email]] = {:email}`).
		Bind(dbx.Params{"email": normalizePageShareEmail(email)}).One(&holder)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return holder.UserID, holder.Proven, err
}

// releaseUnprovenAddress takes an address the account holds unproven off
// it: another of its addresses becomes its own if it has one, its sign-ins
// stay, and the address stops naming it — on the server and in the
// workspaces that trusted it.
func releaseUnprovenAddress(app core.App, userID, email string) error {
	holder, err := app.FindRecordById("users", userID)
	if err != nil {
		return err
	}
	if normalizePageShareEmail(holder.Email()) == email {
		next := ""
		if err := app.DB().NewQuery(`SELECT [[email]] FROM {{leafen_account_emails}} WHERE [[user_id]] = {:userId} AND [[email]] != {:email}
			ORDER BY (` + provenAccountEmailSQL("") + `) DESC, [[email]] LIMIT 1`).
			Bind(dbx.Params{"userId": userID, "email": email}).Row(&next); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// Written directly, as a primary address change is (account_email.go):
		// PocketBase's save would sign every device out. The addresses follow
		// by trigger (schema_baseline.json).
		if _, err := app.DB().NewQuery(`UPDATE {{users}} SET [[email]] = {:email}, [[verified]] = CASE WHEN {:email} = '' THEN [[verified]] ELSE 1 END,
			[[updated]] = {:updated} WHERE [[id]] = {:userId}`).
			Bind(dbx.Params{"email": next, "updated": time.Now().UTC().Format("2006-01-02 15:04:05.000Z"), "userId": userID}).Execute(); err != nil {
			return err
		}
	} else if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_account_emails}} WHERE [[user_id]] = {:userId} AND [[email]] = {:email}`).
		Bind(dbx.Params{"userId": userID, "email": email}).Execute(); err != nil {
		return err
	}
	if err := markAccountEmailProven(app, email); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{` + workspaceTrustedAccountEmailsTable + `}} WHERE [[user_id]] = {:userId} AND [[email]] = {:email}`).
		Bind(dbx.Params{"userId": userID, "email": email}).Execute(); err != nil {
		return err
	}
	if err := auditAccountEmailChange(app, holder, email, "remove"); err != nil {
		return err
	}
	if holder, err = app.FindRecordById("users", userID); err != nil {
		return err
	}
	return accountEmailsChanged(app, holder)
}
