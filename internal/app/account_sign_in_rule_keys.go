package app

import (
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The organization login rule that asks its members for a password and
// 2-step verification holds a member's browser sign-in to those steps
// (account_two_step_enrolment.go); it holds what acts as the member without
// a browser too — their AI connections' keys on the MCP and the API, apps
// connected over OAuth, their personal access tokens, and a connection code
// traded for a key. While the account owes the rule its steps — a password
// its person knows, 2-step verification on — each is refused, saying so; once
// both are done each works again, as nothing was ended. An account with a way
// in the rule leaves alone — a passkey, or a sign-in provider it has signed in
// through, whose own second step stands in — isn't held here, as those
// sign-ins aren't. An integration's own token (an internal connection's) acts
// as its integration, not as a person, and the rule doesn't reach it. The
// organization that asks for single sign-on instead ends these when it starts
// to (the organization module's enforcement), as none went through its
// provider.

// errSignInRuleStepsOwed refuses what the rule holds.
var errSignInRuleStepsOwed = errors.New(errorCodeAccountFirstStepsRequired)

// signInRuleKeyRefusal says why a held member's credential is refused and
// what makes it work again.
const signInRuleKeyRefusal = "its person's organization asks its members to log in with a password and 2-step verification, " +
	"and their account doesn't have both yet. It works again, as it is, once they choose a password and turn on 2-step " +
	"verification in Leafen: they log in, and the login asks for both (or Settings › My account)."

// credentialHeldBySignInRule says whether the login rule holds what acts as
// the account without a browser.
func credentialHeldBySignInRule(app core.App, userID string) (bool, error) {
	steps, asked, err := organizationAccountRuleSteps(app, userID)
	if err != nil || !asked || !steps.held() {
		return false, err
	}
	leftAlone := 0
	err = app.DB().NewQuery(`SELECT
		EXISTS (SELECT 1 FROM {{leafen_passkeys}} WHERE [[user_id]] = {:user})
		OR EXISTS (SELECT 1 FROM {{_externalAuths}} WHERE [[recordRef]] = {:user})`).
		Bind(dbx.Params{"user": userID}).Row(&leftAlone)
	return leftAlone == 0, err
}

// keyHeldBySignInRule says whether the login rule holds the person whose
// connection's key — an MCP or agent key, an app's OAuth token — a refused
// call carried, for the refusal to say so.
func keyHeldBySignInRule(app core.App, token string) bool {
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, userKeyPrefix) && !strings.HasPrefix(token, mcpOAuthAccessPrefix) {
		return false
	}
	ownerID := ""
	// dropped read: the refusal's words only; unread, the answer says the key no longer works
	if err := app.DB().NewQuery(`SELECT [[owner_id]] FROM {{leafen_mcp_connections}}
		WHERE ([[token_hash]] = {:hash}
				OR ` + partialIndexKey(`[[previous_token_hash]]`, ` = {:hash}`) + ` AND [[previous_token_until]] > {:now})
			AND [[revoked_at]] = 0 AND ([[token_expires_at]] = 0 OR [[token_expires_at]] > {:now})
		LIMIT 1`).Bind(dbx.Params{"hash": mcpTokenHash(token), "now": time.Now().UnixMilli()}).Row(&ownerID); err != nil {
		return false
	}
	// dropped read: as above, words only
	held, err := credentialHeldBySignInRule(app, ownerID)
	return err == nil && held
}
