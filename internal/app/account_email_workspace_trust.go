package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An email invitation's link lets in whoever holds it, with the invitation's
// address as their account's. It proves the address on the whole server only
// when it came in the server's own mail (invitation_mail_mark.go): only the
// address's owner got that. A link copied from the screen or an answer
// proves nothing about the address — the inviter may have guessed it wrong,
// or handed the link to someone else — so the address stays unproven on the
// server (account_email_proof.go) and is trusted only inside the workspace
// whose invitation it was, which chose to let its holder in. There it names
// the account as a proven address does: a page shared with it opens to the
// account, an invitation of it finds the account, a person value naming it
// becomes the account. Anywhere else it opens nothing, so another
// workspace's waiting invitation or share by that address never reaches
// whoever the link was handed to (2026-12-06: a member shared a page of
// their own with an address another workspace had invited, and the copied
// link, opened by someone else with a name, made them a member of the other
// workspace). A trust counts while the account holds the address.

// trustAccountEmailIn trusts an address of the account inside a workspace.
func trustAccountEmailIn(app core.App, workspaceID, userID, email string, now time.Time) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{` + workspaceTrustedAccountEmailsTable + `}}
		([[workspace_id]], [[email]], [[user_id]], [[created_at]]) VALUES ({:workspaceId}, {:email}, {:userId}, {:now})
		ON CONFLICT ([[workspace_id]], [[email]]) DO UPDATE SET [[user_id]] = excluded.[[user_id]], [[created_at]] = excluded.[[created_at]]`).
		Bind(dbx.Params{"workspaceId": workspaceID, "email": normalizePageShareEmail(email), "userId": userID, "now": now.UnixMilli()}).Execute()
	return err
}

// keepInvitedAddress settles the address an email invitation's link gave the
// account, which holds it: proven on the whole server when the link came in
// the server's mail, else unproven there and trusted inside the invitation's
// workspace — nowhere for a service's own invitation, which has none
// (workspaceID ""). One the server had proven before the link (wasProven)
// stays so. One of the company's people sending the invitation (vouched,
// invitationVouches) says where the account is from.
func keepInvitedAddress(app core.App, userID, email, workspaceID string, mailed, wasProven, vouched bool, now time.Time) error {
	email = normalizePageShareEmail(email)
	if mailed {
		_, err := app.DB().NewQuery(`DELETE FROM {{leafen_unproven_account_emails}} WHERE [[email]] = {:email} AND [[user_id]] = {:userId}`).
			Bind(dbx.Params{"email": email, "userId": userID}).Execute()
		return err
	}
	if wasProven {
		return nil
	}
	mark := markAccountEmailUnproven
	if vouched {
		mark = markGivenEmailUnproven
	}
	if err := mark(app, userID, email); err != nil || workspaceID == "" {
		return err
	}
	return trustAccountEmailIn(app, workspaceID, userID, email, now)
}

// accountEmailProven says whether the server has proven the account's address.
func accountEmailProven(app core.App, userID, email string) (bool, error) {
	proven := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[email]] = {:email} AND [[address]].[[user_id]] = {:userId} AND ` + provenAccountEmailSQL("[[address]].")).
		Bind(dbx.Params{"email": normalizePageShareEmail(email), "userId": userID}).Row(&proven)
	return proven > 0, err
}

// trustedAccountEmailSQL lists the addresses of the account bound as
// userParameter that a workspace trusts, while it holds them.
func trustedAccountEmailSQL(userParameter string) string {
	return `SELECT +[[trusted_address]].[[email]] FROM {{leafen_workspace_trusted_account_emails}} [[trusted_address]]
		JOIN {{leafen_account_emails}} [[trusted_held]] ON [[trusted_held]].[[email]] = [[trusted_address]].[[email]]
			AND [[trusted_held]].[[user_id]] = [[trusted_address]].[[user_id]] AND [[trusted_held]].[[verified]] = 1
		WHERE [[trusted_address]].[[user_id]] = {:` + userParameter + `}`
}

// accountEmailInWorkspaceSQL is the condition that the address expression
// is one the workspace expression trusts of the account bound as
// userParameter: proven, or trusted there. Both expressions name their
// table, as a bare column would be read as the trust's own. The account's
// addresses are listed first, without the workspace, so an index on the
// address is still read as before; the workspace narrows those alone.
func accountEmailInWorkspaceSQL(addressExpression, workspaceExpression, userParameter string) string {
	return `(` + addressExpression + ` IN (` + verifiedAccountEmailSQL(userParameter) + ` UNION ALL ` + trustedAccountEmailSQL(userParameter) + `)
		AND (` + addressExpression + ` IN (` + verifiedAccountEmailSQL(userParameter) + `)
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_trusted_account_emails}} [[address_trust]]
				WHERE [[address_trust]].[[user_id]] = {:` + userParameter + `} AND [[address_trust]].[[email]] = ` + addressExpression + `
					AND [[address_trust]].[[workspace_id]] = ` + workspaceExpression + `)))`
}

// accountShareEmailSQL is accountEmailInWorkspaceSQL for a share with an
// address, the row of leafen_page_permissions named by alias: in the share's
// own workspace.
func accountShareEmailSQL(alias, userParameter string) string {
	return accountEmailInWorkspaceSQL(`lower(trim(`+alias+`.[[principal_id]]))`, alias+`.[[workspace_id]]`, userParameter)
}

// provenAccountEmailInSQL is the condition that the address row prefixed by
// alias ("[[name]]." — never "", as a bare column would be read as the
// trust's own) was proven, or is trusted inside the workspace expression.
func provenAccountEmailInSQL(alias, workspaceExpression string) string {
	return `(` + provenAccountEmailSQL(alias) + ` OR (` + alias + `[[verified]] = 1
		AND EXISTS (SELECT 1 FROM {{leafen_workspace_trusted_account_emails}} [[address_trust]]
			WHERE [[address_trust]].[[email]] = ` + alias + `[[email]] AND [[address_trust]].[[user_id]] = ` + alias + `[[user_id]]
				AND [[address_trust]].[[workspace_id]] = ` + workspaceExpression + `)))`
}

// accountEmailsIn are the account's addresses the workspace trusts: those
// proven, then those trusted there alone.
func accountEmailsIn(app core.App, userID, workspaceID string) ([]string, error) {
	addresses, err := verifiedAccountEmails(app, userID)
	if err != nil || workspaceID == "" {
		return addresses, err
	}
	trusted := []string{}
	err = app.DB().NewQuery(trustedAccountEmailSQL("userId") + `
			AND [[trusted_address]].[[workspace_id]] = {:workspaceId}
			AND [[trusted_address]].[[email]] NOT IN (` + verifiedAccountEmailSQL("userId") + `)
		ORDER BY [[trusted_address]].[[email]] LIMIT 7`).
		Bind(dbx.Params{"userId": userID, "workspaceId": workspaceID}).Column(&trusted)
	return append(addresses, trusted...), err
}

// accountTrustedSomewhere says whether some workspace trusts an address of the
// account the server hasn't proven.
func accountTrustedSomewhere(app core.App, userID string) (bool, error) {
	trusted := 0
	err := app.DB().NewQuery(`SELECT EXISTS (` + trustedAccountEmailSQL("userId") + `)`).
		Bind(dbx.Params{"userId": userID}).Row(&trusted)
	return trusted == 1, err
}

// accountTrustedEmailsDigest stands for every address of the account a
// workspace trusts, with its workspace — "" while none — which a change of
// any one of them, however many there are, shows in. It reads them a row at
// a time from their index, holding none of them.
func accountTrustedEmailsDigest(app core.App, userID string) (string, error) {
	rows, err := app.DB().NewQuery(`SELECT [[trusted_address]].[[workspace_id]] || ' ' || [[trusted_address]].[[email]]
		FROM {{leafen_workspace_trusted_account_emails}} [[trusted_address]]
		WHERE [[trusted_address]].[[user_id]] = {:userId} ORDER BY 1`).
		Bind(dbx.Params{"userId": userID}).Rows()
	if err != nil {
		return "", err
	}
	digest, count := sha256.New(), 0
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			_ = rows.Close()
			return "", err
		}
		digest.Write([]byte(key))
		digest.Write([]byte{0})
		count++
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || count == 0 {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
