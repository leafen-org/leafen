package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An address's domain says where its account is from: which company outside
// this one, or that it is this one's. A server that sends no mail proves
// nobody's address, so there it goes by whose word the address is: the
// administrator's who made the account with it, or that of the invitation one
// of the company sent to it. One the account's person typed as they signed up,
// or added since and made their own, is their word alone until it is proven,
// and lets them into nothing a domain does (2026-12-27: a guest whose files an
// allowlist of domains kept from them added an address on one of the domains,
// and opened them again).

// vouchedAccountEmailSQL is the condition that the address row prefixed by
// alias ("" or "[[name]].") says where its account is from: proven, or by
// another's word.
func vouchedAccountEmailSQL(alias string) string {
	return alias + `[[verified]] = 1 AND ` + alias + `[[email]] NOT IN (SELECT [[email]] FROM {{leafen_unproven_account_emails}} WHERE [[given]] = 0)`
}

// invitationVouches says whether an email invitation's address is given by
// the company's word: it knows whoever sent the invitation the code opens
// (companyKnows). An invitation of a guest's, or of someone's who signed up
// where anyone may, gives an address no more than its holder's own word does:
// they may open it themselves. The services say who is a guest, so it is asked before the
// transaction that takes the invitation (service_invitations_asked.go).
func invitationVouches(ctx context.Context, app core.App, token string) (bool, error) {
	token, inviter := strings.TrimSpace(token), ""
	query := ""
	switch {
	case strings.HasPrefix(token, serviceInvitationTokenPrefix):
		query = `SELECT COALESCE(MAX([[inviter_id]]), '') FROM {{` + serviceInvitationsTable + `}} WHERE [[token_hash]] = {:hash} AND [[email]] <> ''`
	case strings.HasPrefix(token, signupInvitationTokenPrefix):
		query = `SELECT COALESCE(MAX(CASE [[sent]].[[kind]]
				WHEN '` + signupInvitationWorkspace + `' THEN (SELECT [[inviter_id]] FROM {{leafen_workspace_invitations}} [[to_workspace]] WHERE [[to_workspace]].[[id]] = [[sent]].[[source_id]])
				WHEN '` + signupInvitationPage + `' THEN (SELECT [[created_by]] FROM {{leafen_page_permissions}} [[to_page]] WHERE [[to_page]].[[id]] = [[sent]].[[source_id]]) END), '')
			FROM {{leafen_signup_invitations}} [[sent]] WHERE [[sent]].[[token_hash]] = {:hash}`
	default:
		return false, nil
	}
	if err := app.DB().NewQuery(query).WithContext(ctx).Bind(dbx.Params{"hash": invitationCodeHash(token)}).Row(&inviter); err != nil || inviter == "" {
		return false, err
	}
	return companyKnows(ctx, app, inviter)
}
