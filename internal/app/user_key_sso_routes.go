package app

import "slices"

// The server's sign-in (route_classes_sso.go), each by its own path: work on
// no one workspace, so only a key for all of its person's workspaces does it,
// with the whole scope, and never an app's token. An SSO connection's single
// sign-on, provisioning and managed people's rules are safeguards, asked
// every time; what can't be taken back — a connection or a group gone, a
// token revoked, a person suspended, deleted, signed out or moved off
// workspaces — asked once its handler checked it; the rest goes ahead on the
// token's switch (user_key_acting_ask.go).
var userKeySSORules = slices.Concat(
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeAdmin, userKeyPlacePerson, "").crossing()
	},
		"POST /admin/sso/connections", "PATCH /admin/sso/connections/{connectionId}",
		"POST /admin/sso/domains", "PATCH /admin/sso/domains/{domain}", "POST /admin/sso/domains/{domain}/verify",
		"POST /admin/sso/notices/{noticeId}/dismiss",
		"POST /admin/sso/connections/{connectionId}/saml/return",
		"POST /admin/sso/connections/{connectionId}/oidc/return",
		"POST /admin/sso/connections/{connectionId}/oidc/trials",
		"GET /admin/sso/connections/{connectionId}/oidc/trials/{trialId}",
		"POST /admin/sso/connections/{connectionId}/scim/tokens",
		"POST /admin/sso/connections/{connectionId}/company-groups",
		"PATCH /admin/sso/company-groups/{groupId}", "PUT /admin/sso/company-groups/{groupId}/members",
		"PATCH /admin/sso/managed-users/{userId}", "POST /admin/sso/managed-users/{userId}/emails",
		"PUT /admin/sso/managed-users/{userId}/emails",
	),
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeAdmin, userKeyPlacePerson, "").crossing().
			askedEveryTime().askedWhereItActs()
	},
		"PUT /admin/sso/connections/{connectionId}/saml", "PUT /admin/sso/connections/{connectionId}/oidc",
		"PUT /admin/sso/connections/{connectionId}/scim",
		"PUT /admin/sso/connections/{connectionId}/groups-claim",
		"PATCH /admin/sso/connections/{connectionId}/managed-user-policies",
		"PUT /admin/sso/connections/{connectionId}/administrators",
	),
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeAdmin, userKeyPlacePerson, "").crossing().askedWhereItActs()
	},
		"DELETE /admin/sso/connections/{connectionId}", "DELETE /admin/sso/domains/{domain}",
		"DELETE /admin/sso/connections/{connectionId}/scim/tokens/{tokenId}",
		"DELETE /admin/sso/company-groups/{groupId}",
		"POST /admin/sso/managed-users/logout", "POST /admin/sso/managed-users/password-reset",
		"POST DELETE /admin/sso/managed-users/{userId}/deletion", "DELETE /admin/sso/managed-users/{userId}/emails",
		"DELETE /admin/sso/managed-users/{userId}/external-workspaces",
		"POST /admin/sso/managed-users/{userId}/logout", "POST /admin/sso/managed-users/{userId}/password-reset",
		"PUT DELETE /admin/sso/managed-users/{userId}/suspension",
	),
)
