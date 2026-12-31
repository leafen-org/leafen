package app

import "strings"

// What a token's switch ("모두 맡기기") asks about, as its person reads it in
// the switch's own question (mcp_token_hand_over.go) and on its screen (the
// token page's description, which says the same list) — a question about one
// action says what that action does, by its kind (mcp_action_ask_effects.go): each
// route the switch asks about is one of these kinds, by its kind of action
// (mcpActionFamily) or as named in mcpAskedKindOf. The server names, as it
// starts, a route the switch asks about that is none of them, and a kind no
// route is (checkAskedActionNames): the list named neither a workspace's
// search rebuilt, a group deleted nor the server exported, which it asked
// about (2026-11-29).
var mcpAskedKinds = []struct {
	kind  string
	words mcpWords
}{
	{"delete", mcpWords{"영구 삭제", "deleting for good"}},
	{"sharing", mcpWords{"공유·공개·권한 바꾸기", "changing sharing, publishing or permissions"}},
	{"members", mcpWords{"멤버·게스트·그룹 바꾸기", "changing members, guests or groups"}},
	{"account", mcpWords{"계정의 관리자 지정·비활성화·로그아웃·비밀번호 재설정·2단계 인증 끄기·삭제",
		"making an account an administrator or disabling, logging out, resetting the password of, turning off the 2-step verification of or deleting it"}},
	{"ownSignIn", mcpWords{"내 비밀번호 삭제·앱 비밀번호 철회", "removing your password or revoking an app password"}},
	{"disconnect", mcpWords{"에이전트·앱·외부 서비스 연결 해제", "disconnecting an agent, an app or an external service"}},
	{"appSecrets", mcpWords{"앱의 비밀값·계정 정보·초대 링크·훅 연결 없애기",
		"removing an app’s secrets, the credentials people gave it, its invite links or its hooks’ organizations"}},
	{"tokens", mcpWords{"토큰 철회, 토큰·훅 비밀 다시 만들기", "revoking a token, making a token or a hook’s secret again"}},
	{"webhook", mcpWords{"웹훅 삭제", "deleting a webhook"}},
	{"search", mcpWords{"검색 색인 다시 만들기", "rebuilding a workspace’s search index"}},
	{"backups", mcpWords{"백업 복원·보호 수단 없애기", "restoring backups or taking a way they’re protected away"}},
	{"standby", mcpWords{"예비 서버 되기·전환", "becoming a standby server or taking over"}},
	{"export", mcpWords{"서버 전체 내보내기", "exporting the whole server"}},
	{"move", mcpWords{"워크스페이스·서버 옮기기", "moving a workspace or the server"}},
	{"organization", mcpWords{"조직 관리", "managing the organization"}},
}

// mcpAskedKindsOfApps are the kinds only the app platform's routes are: a
// build without it (leafen_noapps) has no such route, so its switch neither
// says them nor counts them missing.
var mcpAskedKindsOfApps = map[string]bool{"appSecrets": true}

// mcpSafeguardExample is the administrator's safeguard the switch's question
// names as still asked: approving every app action, or in a build without
// the app platform, which has no such safeguard, choosing who can sign up
// (administrator_settings_safeguards.go) — as the token's page says.
var mcpSafeguardExample = func() mcpWords {
	if appPlatformAvailable {
		return mcpWords{"앱 감독", "approving every app action"}
	}
	return mcpWords{"가입할 수 있는 사람 정하기", "choosing who can sign up"}
}()

// mcpAskedKindHere says whether this build has routes of the kind.
func mcpAskedKindHere(kind string) bool {
	return appPlatformAvailable || !mcpAskedKindsOfApps[kind]
}

// mcpAskedKindOf are the routes the switch asks about whose kind isn't their
// kind of action's: the server's administration (all one kind of action),
// and what is none.
var mcpAskedKindOf = map[string]string{
	"PUT /admin/accounts/{accountId}/administrator":                                             "account",
	"POST /admin/accounts/belongings":                                                           "account",
	"PUT /admin/accounts/{accountId}/owner":                                                     "account",
	"PATCH /admin/accounts/{accountId}/state":                                                   "account",
	"POST /admin/accounts/{accountId}/sessions/revoke":                                          "account",
	"POST /admin/accounts/{accountId}/sessions/{sessionId}/revoke":                              "account",
	"PUT /admin/accounts/{accountId}/password":                                                  "account",
	"DELETE /admin/accounts/{accountId}/two-step":                                               "account",
	"POST /admin/accounts/{accountId}/cleanup":                                                  "account",
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/cancel":                                   "account",
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/commit":                                   "account",
	"DELETE /account/password":                                                                  "ownSignIn",
	"DELETE /account/app-passwords/{passwordId}":                                                "ownSignIn",
	"DELETE /mcp/connections/{id}":                                                              "disconnect",
	"DELETE /mcp/connections/current":                                                           "disconnect",
	"DELETE /mcp-services/{serviceId}":                                                          "disconnect",
	"DELETE /apps/{appId}":                                                                      "disconnect",
	"DELETE /workspaces/{workspaceId}/apps/{appId}":                                             "disconnect",
	"POST /workspaces/{workspaceId}/connections/{grantId}/disconnect":                           "disconnect",
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}":                      "disconnect",
	"DELETE /admin/apps/installs/{installId}/credentials":                                       "appSecrets",
	"DELETE /admin/apps/installs/{installId}/secrets/{name}":                                    "appSecrets",
	"POST /admin/apps/installs/{installId}/guests/links/{linkId}/revoke":                        "appSecrets",
	"DELETE /admin/apps/installs/{installId}/hooks/{hook}/orgs/{organizationId}":                "appSecrets",
	"POST /workspaces/{workspaceId}/personal-access-tokens/{tokenId}/revoke":                    "tokens",
	"POST /mcp/connections/{id}/token":                                                          "tokens",
	"POST /workspaces/{workspaceId}/internal-connections/{connectionId}/token":                  "tokens",
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/signing-keys/{keyId}": "tokens",
	"POST /admin/apps/installs/{installId}/hooks/{hook}/secret":                                 "tokens",
	"DELETE /workspaces/{workspaceId}/webhooks/{webhookId}":                                     "webhook",
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}": "webhook",
	"POST /workspaces/{workspaceId}/search/rebuild":                                             "search",
	"POST /admin/backups/replica/restore":                                                       "backups",
	"POST /admin/backups/schedule/restore":                                                      "backups",
	"DELETE /admin/backups/schedule/restore":                                                    "backups",
	"POST /admin/backups/schedule/restore/undo":                                                 "backups",
	"DELETE /admin/backups/schedule/restore/kept/{folder}":                                      "backups",
	"POST /admin/held-undos/{jobId}/let-go":                                                     "move",
	"POST /admin/backups/schedule/restore/service":                                              "backups",
	"DELETE /admin/backups/protection/{way}":                                                    "backups",
	"POST /admin/backups/protection/code/keep":                                                  "backups",
	"PUT /admin/backups/protection/password":                                                    "backups",
	"PUT /admin/backups/schedule":                                                               "backups",
	"PUT /admin/backups/standby/join":                                                           "standby",
	"POST /admin/backups/standby/takeover":                                                      "standby",
	"POST /admin/backups/replication/apart":                                                     "standby",
	"POST /admin/product-exports":                                                               "export",
	"POST /admin/server-move/in":                                                                "move",
	"POST /admin/server-move/out":                                                               "move",
	"POST /workspaces/{workspaceId}/move-out":                                                   "move",
	"POST /workspaces/{workspaceId}/move-out/where":                                             "move",
	"POST /take-links":                                                "sharing",
	"POST /take-links/{linkId}/renew":                                 "sharing",
	"POST /bring-ins/{bringInId}/undo":                                "delete",
	"POST /pages/{pageId}/leave":                                      "sharing",
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/take-over": "sharing",
	"DELETE /workspaces/{workspaceId}/groups/{groupId}":               "members",
	// The server's sign-in: what is done to managed people is done to their
	// accounts, and an SSO connection, a domain or a company group gone is
	// the sign-in's administration.
	"POST /admin/sso/managed-users/logout":                               "account",
	"POST /admin/sso/managed-users/password-reset":                       "account",
	"POST /admin/sso/managed-users/{userId}/deletion":                    "account",
	"DELETE /admin/sso/managed-users/{userId}/deletion":                  "account",
	"DELETE /admin/sso/managed-users/{userId}/emails":                    "account",
	"DELETE /admin/sso/managed-users/{userId}/external-workspaces":       "account",
	"POST /admin/sso/managed-users/{userId}/logout":                      "account",
	"POST /admin/sso/managed-users/{userId}/password-reset":              "account",
	"PUT /admin/sso/managed-users/{userId}/suspension":                   "account",
	"DELETE /admin/sso/managed-users/{userId}/suspension":                "account",
	"DELETE /admin/sso/connections/{connectionId}/scim/tokens/{tokenId}": "tokens",
	"DELETE /admin/sso/connections/{connectionId}":                       "organization",
	"DELETE /admin/sso/domains/{domain}":                                 "organization",
	"DELETE /admin/sso/company-groups/{groupId}":                         "organization",
}

// mcpAskedKind is the kind of a route the switch asks about, or "".
func mcpAskedKind(operation string) string {
	if kind, named := mcpAskedKindOf[operation]; named {
		return kind
	}
	switch family := mcpActionFamily(operation); family {
	case "delete", "sharing", "members", "organization":
		return family
	}
	return ""
}

// mcpAskedActions says the kinds in the language, as one list.
func mcpAskedActions(language int) string {
	said := make([]string, 0, len(mcpAskedKinds))
	for _, kind := range mcpAskedKinds {
		if mcpAskedKindHere(kind.kind) {
			said = append(said, kind.words[language])
		}
	}
	if language == 1 {
		return strings.Join(said[:len(said)-1], ", ") + ", and " + said[len(said)-1]
	}
	return strings.Join(said, ", ")
}
