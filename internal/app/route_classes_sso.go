package app

// The server's sign-in (sso_connections.go): what only its administrator
// does — making and taking away a connection, choosing its administrators,
// the server's domains and the notices of what a move decided — and what a
// connection's administrators do as well for their connections: its login
// and SCIM settings, its company groups, and its managed people and the
// rules they are held to.
var routeClassesSSOAdministrator = routeClassesOf(routeAdministrator,
	"POST /admin/sso/connections",
	"PATCH DELETE /admin/sso/connections/{connectionId}",
	"PUT /admin/sso/connections/{connectionId}/administrators",
	"POST /admin/sso/domains",
	"PATCH DELETE /admin/sso/domains/{domain}",
	"POST /admin/sso/domains/{domain}/verify",
	"POST /admin/sso/notices/{noticeId}/dismiss",
)

var routeClassesSSOConnection = routeClassesOf(routeSSOConnection,
	"GET /admin/sso",
	"PUT /admin/sso/connections/{connectionId}/saml",
	"POST /admin/sso/connections/{connectionId}/saml/return",
	"PUT /admin/sso/connections/{connectionId}/oidc",
	"POST /admin/sso/connections/{connectionId}/oidc/return",
	"POST /admin/sso/connections/{connectionId}/oidc/trials",
	"GET /admin/sso/connections/{connectionId}/oidc/trials/{trialId}",
	"PUT /admin/sso/connections/{connectionId}/scim",
	"POST /admin/sso/connections/{connectionId}/scim/tokens",
	"DELETE /admin/sso/connections/{connectionId}/scim/tokens/{tokenId}",
	"PUT /admin/sso/connections/{connectionId}/groups-claim",
	"GET PATCH /admin/sso/connections/{connectionId}/managed-user-policies",
	"GET /admin/sso/company-groups",
	"POST /admin/sso/connections/{connectionId}/company-groups",
	"PATCH DELETE /admin/sso/company-groups/{groupId}",
	"PUT /admin/sso/company-groups/{groupId}/members",
	"GET /admin/sso/company-groups/{groupId}/candidates",
	"GET /admin/sso/company-groups/{groupId}/changes",
	"GET /admin/sso/managed-users",
	"POST /admin/sso/managed-users/logout",
	"POST /admin/sso/managed-users/password-reset",
	"GET /admin/sso/managed-users/workspaces",
	"PATCH /admin/sso/managed-users/{userId}",
	"GET POST DELETE /admin/sso/managed-users/{userId}/deletion",
	"GET POST PUT DELETE /admin/sso/managed-users/{userId}/emails",
	"DELETE /admin/sso/managed-users/{userId}/external-workspaces",
	"POST /admin/sso/managed-users/{userId}/logout",
	"POST /admin/sso/managed-users/{userId}/password-reset",
	"PUT DELETE /admin/sso/managed-users/{userId}/suspension",
)
