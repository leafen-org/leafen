package app

// The words an agent's action waiting for its person reads in
// (mcp_action_approval_words.go), Korean then English: each confirmed
// route's action, the actions a route's body picks among, the fields a body
// sets and the values those fields take. A route or field none of these
// name reads as its kind of action, or as the field's name as sent. An
// action is named as the screen that does it names its button or switch
// (a switch in quotes), with what it acts on where the button alone, in its
// row, doesn't say it: the person finds on the screen what an agent asks to
// do. One no screen does is named in Leafen's own words.

type mcpWords [2]string

func (words mcpWords) in(language string) string {
	if language == accountLanguageKo {
		return words[0]
	}
	return words[1]
}

var mcpActionNames = map[string]mcpWords{
	// The server's administration.
	"PUT /admin/accounts/{accountId}/administrator":                            {"관리자 지정·해제", "Make or remove admin"},
	"PUT /admin/accounts/{accountId}/owner":                                    {"서버 소유자 넘기기", "Hand on the server’s ownership"},
	"POST /admin/accounts/{accountId}/cleanup":                                 {"계정 삭제", "Delete an account"},
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/commit":                  {"이전 후 계정 삭제", "Transfer and delete account"},
	"POST /admin/accounts/{accountId}/sessions/revoke":                         {"모든 기기에서 로그아웃", "Log out of all devices"},
	"POST /admin/accounts/{accountId}/sessions/{sessionId}/revoke":             {"기기에서 로그아웃", "Log out of a device"},
	"PATCH /admin/accounts/{accountId}/state":                                  {"계정 비활성화·복원", "Disable or restore an account"},
	"PUT /admin/accounts/{accountId}/password":                                 {"계정 비밀번호 재설정", "Reset an account’s password"},
	"DELETE /admin/accounts/{accountId}/two-step":                              {"계정의 2단계 인증 끄기", "Turn off an account’s 2-step verification"},
	"POST /admin/backups/schedule/restore":                                     {"백업에서 복원", "Restore from a backup"},
	"DELETE /admin/backups/schedule/restore":                                   {"복원하지 않기", "Don’t restore"},
	"POST /admin/backups/schedule/restore/undo":                                {"복원 취소", "Undo the restore"},
	"POST /admin/held-undos/{jobId}/let-go":                                    {"멈춘 이동을 갈라진 채 놓기", "Let a stuck move go split"},
	"POST /admin/backups/schedule/restore/service":                             {"서비스 데이터 복원", "Restore a service’s data"},
	"POST /admin/backups/replica/restore":                                      {"연속 복제본으로 복원", "Restore the continuous replica"},
	"PUT /admin/backups/standby/join":                                          {"예비 서버가 되기", "Become a standby server"},
	"POST /admin/backups/standby/takeover":                                     {"지금 전환", "Take over now"},
	"POST /admin/product-exports":                                              {"서버 전체 내보내기", "Export the whole server"},
	"POST /admin/server-move/out":                                              {"이 서버 옮기기", "Move this server"},
	"POST /admin/server-move/in":                                               {"다른 서버를 여기로 옮기기", "Move a server here"},
	"DELETE /admin/apps/installs/{installId}/credentials":                      {"사람별 계정 정보 모두 폐기", "Delete all people’s credentials"},
	"DELETE /admin/apps/installs/{installId}/secrets/{name}":                   {"앱 비밀 지우기", "Clear an app’s secret"},
	"DELETE /admin/backups/protection/{way}":                                   {"백업 보호 수단 없애기", "Remove a way backups are protected"},
	"POST /workspaces/{workspaceId}/content/files/{fileId}/delete":             {"파일 삭제", "Delete a file"},
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/delete-permanently": {"페이지 영구 삭제", "Delete a page permanently"},
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/take-over":          {"떠난 사람의 개인 페이지를 소유자에게 넘기기", "Give a private page of someone who left to the workspace owner"},
	"PUT /admin/apps/oversight":                                                {"‘앱의 모든 동작을 사람이 승인’ 바꾸기", "Change “Approve every app action”"},
	"PUT /admin/apps/settings":                                                 {"앱 정책 바꾸기", "Change the app policies"},
	"PUT /admin/apps/strict":                                                   {"‘앱 연결은 이 서버를 거쳐서만’ 바꾸기", "Change “Apps connect only through this server”"},
	"PUT /organizations/{organizationId}/apps/settings":                        {"조직의 앱 설정 바꾸기", "Change an organization’s app settings"},
	"PATCH /admin/apps/installs/{installId}/status":                            {"앱 실행 상태 바꾸기", "Change whether an app runs"},
	"PUT /admin/apps/installs/{installId}/grants":                              {"앱을 사용할 수 있는 사람 바꾸기", "Change who can use an app"},
	"PUT /organizations/{organizationId}/apps/{installId}/grant":               {"조직에서 앱을 쓸 수 있는 사람 바꾸기", "Change who can use an app in an organization"},
	"PUT /admin/apps/installs/{installId}/guests":                              {"앱의 ‘게스트 링크 만들기 허용’ 바꾸기", "Change “Let people make guest links” for an app"},
	"PUT /admin/apps/installs/{installId}/endpoint-public":                     {"앱 엔드포인트의 ‘로그인 없이 열기’ 바꾸기", "Change “Open without logging in” for an app’s endpoint"},
	"PUT /admin/apps/installs/{installId}/credentials":                         {"‘사람들이 이 앱에 자기 계정 정보를 줄 수 있게 하기’ 바꾸기", "Change “Let people give this app their credentials”"},
	"PATCH /admin/settings":                                                    {"서버 설정 바꾸기", "Change the server’s settings"},

	// An app's guest link revoked, an organization taken off its hook, a
	// hook's secret made again.
	"POST /admin/apps/installs/{installId}/guests/links/{linkId}/revoke":         {"앱 게스트 링크 철회", "Revoke an app’s guest link"},
	"DELETE /admin/apps/installs/{installId}/hooks/{hook}/orgs/{organizationId}": {"앱 웹훅의 조직별 주소 삭제", "Remove an organization’s address from an app’s webhook"},
	"POST /admin/apps/installs/{installId}/hooks/{hook}/secret":                  {"앱 웹훅 비밀 만들기·바꾸기", "Create or replace an app webhook’s secret"},

	// Keys, connections and groups people hold.
	"POST /workspaces/{workspaceId}/personal-access-tokens/{tokenId}/revoke":    {"개인 액세스 토큰 철회", "Revoke a personal access token"},
	"POST /organizations/{organizationId}/notion-admin-tokens/{tokenId}/revoke": {"조직 Admin API 토큰 철회", "Revoke an organization’s Admin API token"},
	"DELETE /workspaces/{workspaceId}/groups/{groupId}":                         {"그룹 삭제", "Delete a group"},
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}":      {"내부 연결 삭제", "Delete an internal connection"},
	"DELETE /mcp/connections/{id}":                                              {"에이전트 연결 해제", "Disconnect an agent connection"},
	"POST /mcp/connections/{id}/token":                                          {"MCP 토큰 새로고침", "Refresh an MCP token"},
	"DELETE /mcp-services/{serviceId}":                                          {"외부 서비스 연결 해제", "Disconnect an external service"},
	"POST /workspaces/{workspaceId}/connections/{grantId}/disconnect":           {"워크스페이스의 연결 해제", "Disconnect a workspace’s connection"},
	"DELETE /admin/sso/connections/{connectionId}/scim/tokens/{tokenId}":        {"SSO 연결의 SCIM 토큰 철회", "Revoke an SSO connection’s SCIM token"},
	"POST /workspaces/{workspaceId}/internal-connections/{connectionId}/token":  {"내부 연결 토큰 새로고침", "Refresh an internal connection’s token"},
	"DELETE /apps/{appId}":                                  {"연결 삭제", "Delete a connection"},
	"DELETE /workspaces/{workspaceId}/apps/{appId}":         {"워크스페이스에서 앱 삭제", "Remove an app from a workspace"},
	"DELETE /workspaces/{workspaceId}/webhooks/{webhookId}": {"웹훅 삭제", "Delete a webhook"},
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}": {"내부 연결의 웹훅 구독 삭제",
		"Delete an internal connection’s webhook subscription"},
	"DELETE /workspaces/{workspaceId}/internal-connections/{connectionId}/signing-keys/{keyId}": {"내부 연결의 서명 키 폐기",
		"Revoke an internal connection’s signing key"},

	// The agent's own token.
	"PUT " + mcpHandsAllOverPath: {"이 MCP 토큰의 ‘모두 맡기기(묻지 않음)’ 켜기", "Turn on “Hand it all over (don’t ask)” for this MCP token"},
	// What stops a question to the person (connection_settings_asks.go), in
	// the words of the switch each turns on: a connection's settings, an
	// outside service's tool and all its tools, and agents' login approval.
	"PATCH /mcp/connections/{id}/settings": {"에이전트 연결의 ‘모두 맡기기(묻지 않음)’ 켜기",
		"Turn on “Hand it all over (don’t ask)” for an agent connection"},
	"PATCH /mcp-services/tools/{serviceId}/{tool}": {"외부 서비스 도구를 ‘자동으로 실행’으로 바꾸기",
		"Set an external service’s tool to “Run automatically”"},
	"PATCH /mcp-services/{serviceId}": {"외부 서비스의 ‘항상 허용’ 켜기", "Turn on “Always allow” for an external service"},
	"PUT " + agentSignInSettingPath:   {"‘에이전트로 로그인 승인’ 켜기", "Turn on “Login approval by agents”"},
	// The person's own sign-in.
	"DELETE /account/mfa/totp":         {"2단계 인증 끄기", "Turn off 2-step verification"},
	"POST /account/mfa/recovery-codes": {"복구 코드 재생성", "Regenerate recovery codes"},
	"DELETE /account/emails":           {"이메일 주소 제거", "Remove an email address"},
	"POST /account/deletion":           {"내 계정 삭제", "Delete my account"},
	"POST /account/password":           {"비밀번호 추가", "Add a password"},
	"PUT /account/password":            {"비밀번호 변경", "Change the password"},
	"DELETE /account/password":         {"비밀번호 삭제", "Remove the password"},

	"DELETE /account/app-passwords/{passwordId}": {"앱 비밀번호 철회", "Revoke an app password"},
	// Pages, databases and their sharing.
	"PUT /data-sources/{dataSourceId}/properties/{propertyId}/access":          {"속성 사용 권한 바꾸기", "Change a property’s access"},
	"POST /database-rows/{rowId}/page/delete-permanently":                      {"페이지 영구 삭제", "Delete a page forever"},
	"POST /database-rows/{rowId}/page/permissions":                             {"페이지 공유 권한 바꾸기", "Change who the page is shared with"},
	"POST /pages/{pageId}/database-properties/{propertyId}/delete-permanently": {"속성 영구 삭제", "Permanently delete a property"},
	"POST /pages/{pageId}/permanent-delete":                                    {"페이지 영구 삭제", "Delete a page forever"},
	"POST /pages/{pageId}/public-mutations":                                    {"페이지 공유·게시 바꾸기", "Change the page’s sharing or publishing"},
	// Asked only where a move opens the page to more people (agent_page_opening.go).
	"PATCH /pages/{id}/metadata":                            {"페이지 옮기기", "Move a page"},
	"POST /database-rows/{rowId}/page/move":                 {"데이터베이스 항목 옮기기", "Move a database item"},
	"POST /pages/{sourcePageId}/blocks/{blockId}/move":      {"블록 옮기기", "Move blocks"},
	"POST /pages/{pageId}/data-sources/{dataSourceId}/move": {"데이터베이스 옮기기", "Move a database"},
	"POST /workspaces/{workspaceId}/page-guest-links":       {"게스트 초대 링크 만들기", "Make a guest invite link"},
	"POST /apps/{installId}/my-guest-links":                 {"앱 게스트 링크 만들기", "Make an app guest link"},
	"POST /pages/{pageId}/share-inheritance":                {"상위 페이지에서 이어받은 공유 설정 바꾸기", "Change the share settings the page inherits from its parent"},
	"POST /pages/{pageId}/leave":                            {"페이지에서 나가기", "Leave the page"},
	// What opens something to more people with no question to an agent's
	// person, and one to an installed app's (opensToMore).
	"POST /pages/{pageId}/guest-requests":                                {"게스트 초대 요청하기", "Ask for a guest to be invited"},
	"POST /pages/{pageId}/teamspace-conversion":                          {"페이지를 팀스페이스로 바꾸기", "Turn the page into a teamspace"},
	"POST /pages/{pageId}/workspace-move":                                {"다른 워크스페이스로 옮기기", "Move to another workspace"},
	"POST /workspaces/{workspaceId}/membership-requests":                 {"멤버 추가 요청하기", "Ask for a member to be added"},
	"PUT /workspaces/{workspaceId}/teamspaces/{teamspaceId}/invite-link": {"팀스페이스 초대 링크 바꾸기", "Change the teamspace’s invite link"},
	"POST /workspaces/{workspaceId}/teamspace-mutations":                 {"팀스페이스 바꾸기", "Change a teamspace"},
	"POST /pages/{pageId}/app-connections":                               {"페이지의 연결 바꾸기", "Change the page’s connections"},
	"POST /pages/{pageId}/agent-grant-scope":                             {"에이전트 사용 권한을 부여할 수 있는 사람 바꾸기", "Change who can grant agents access"},
	"POST /pages/{pageId}/page-rules":                                    {"페이지 수준 사용 권한 바꾸기", "Change the page-level access"},
	"POST /access-requests/{requestId}/approve":                          {"액세스 요청 승인하기", "Approve an access request"},
	// Workspaces and their people. PUT …/members/{userId} adds an account by
	// its ID, as the add dialog and POST …/members with a userId do: its
	// role can only be member, one already a member stays as is.
	"DELETE /workspaces/{workspaceId}":                                  {"워크스페이스 삭제", "Delete the workspace"},
	"POST /workspaces/{workspaceId}/file-cleanup":                       {"워크스페이스 파일 정리", "Clean up the workspace’s files"},
	"POST /workspaces/{workspaceId}/guests/remove":                      {"워크스페이스에서 게스트 제거", "Remove guests from the workspace"},
	"DELETE /workspaces/{workspaceId}/invitations/{invitationId}":       {"초대 취소하기", "Cancel an invitation"},
	"POST /workspaces/{workspaceId}/members":                            {"멤버 추가하기", "Add a member"},
	"DELETE /workspaces/{workspaceId}/members/{userId}":                 {"워크스페이스에서 멤버 제거", "Remove a member from the workspace"},
	"PUT /workspaces/{workspaceId}/members/{userId}":                    {"멤버 추가하기", "Add a member"},
	"PUT /workspaces/{workspaceId}/members/{userId}/owner":              {"멤버의 역할 바꾸기", "Change a member’s role"},
	"PUT /workspaces/{workspaceId}/members/{userId}/restriction":        {"멤버의 역할 바꾸기", "Change a member’s role"},
	"POST /workspaces/{workspaceId}/owner-transfer":                     {"워크스페이스 소유권 넘기기", "Hand the workspace to a new owner"},
	"POST /workspaces/{workspaceId}/trash/empty":                        {"휴지통 비우기", "Empty the trash"},
	"POST /workspaces/{workspaceId}/deleted-pages/{pageId}/purge":       {"영구 삭제한 페이지 바로 지우기", "Delete a deleted page right away"},
	"POST /workspaces/{workspaceId}/deleted-databases/{blockId}/delete": {"휴지통의 데이터베이스 영구 삭제", "Delete a database in the trash forever"},
	"POST /workspaces/{workspaceId}/move-out":                           {"워크스페이스를 다른 서버로 옮기기", "Move the workspace to another server"},
	// No screen does it: Leafen's own words.
	"POST /workspaces/{workspaceId}/search/rebuild": {"워크스페이스 검색 색인 다시 만들기", "Rebuild the workspace’s search index"},
	// An organization's administration.
	"PUT /organizations/{organizationId}/sign-in-policy":         {"‘비밀번호와 2단계 인증 요구’ 바꾸기", "Change “Require a password and 2-step verification”"},
	"PUT /organizations/{organizationId}/guest-mfa":              {"게스트 2단계 인증 요구 바꾸기", "Change “Require 2-step verification for guests”"},
	"PUT /organizations/{organizationId}/account-history-policy": {"‘계정 이력 범위 제한’ 바꾸기", "Change “Limit account history”"},
	"PUT /organizations/{organizationId}/user-key-policy":        {"조직의 키 정책 바꾸기", "Change the organization’s key policy"},
	"PUT /organizations/{organizationId}/mcp-governance/workspaces/{workspaceId}": {"‘승인된 MCP 클라이언트만’ 바꾸기",
		"Change “Approved MCP clients only”"},
	"POST /organizations/{organizationId}/mcp-governance/workspaces/{workspaceId}/clients": {"MCP 클라이언트 승인", "Approve an MCP client"},
	"DELETE /organizations/{organizationId}/mcp-governance/workspaces/{workspaceId}/clients/{clientId}": {"MCP 클라이언트 승인 제거",
		"Remove an MCP client’s approval"},
	"PUT /organizations/{organizationId}/sharing-security-policy":            {"조직 공유 보안 설정 바꾸기", "Change the organization’s sharing security settings"},
	"PUT /organizations/{organizationId}/audit-retention":                    {"감사 로그 보존 바꾸기", "Change audit record retention"},
	"POST /organizations/{organizationId}/discovery-exports":                 {"eDiscovery 증거 자료 만들기", "Create an eDiscovery evidence export"},
	"PUT /organizations/{organizationId}/dlp":                                {"데이터 유출 방지 설정 바꾸기", "Change data loss prevention"},
	"POST /organizations/{organizationId}/legal-holds/{legalHoldId}/release": {"법적 보존 해제", "Release a legal hold"},
	"PATCH /admin/sso/connections/{connectionId}/managed-user-policies":      {"관리 대상 사용자 정책 바꾸기", "Change the managed users’ policies"},
	"POST /admin/sso/managed-users/logout":                                   {"관리 대상 사용자 모두 로그아웃", "Log out all managed users"},
	"POST /admin/sso/managed-users/password-reset":                           {"모든 관리 대상 사용자의 비밀번호 재설정", "Reset passwords for all managed users"},
	"PATCH /admin/sso/managed-users/{userId}":                                {"관리 대상 사용자의 이름·이메일 바꾸기", "Change a managed user’s name and email"},
	"POST /admin/sso/managed-users/{userId}/deletion":                        {"관리 대상 사용자 삭제", "Delete a managed user"},
	"DELETE /admin/sso/managed-users/{userId}/deletion":                      {"관리 대상 사용자 복원", "Restore a managed user"},
	"POST /admin/sso/managed-users/{userId}/emails":                          {"관리 대상 사용자 이메일 추가하기", "Add a managed user’s email"},
	"PUT /admin/sso/managed-users/{userId}/emails":                           {"관리 대상 사용자의 기본 이메일 설정", "Make a managed user’s email primary"},
	"DELETE /admin/sso/managed-users/{userId}/emails":                        {"관리 대상 사용자 이메일 제거", "Remove a managed user’s email"},
	"DELETE /admin/sso/managed-users/{userId}/external-workspaces":           {"관리 대상 사용자를 외부 워크스페이스에서 제거", "Remove a managed user from external workspaces"},
	"POST /admin/sso/managed-users/{userId}/logout":                          {"관리 대상 사용자 로그아웃", "Log a managed user out"},
	"POST /admin/sso/managed-users/{userId}/password-reset":                  {"관리 대상 사용자 비밀번호 재설정", "Reset a managed user’s password"},
	"PUT /admin/sso/managed-users/{userId}/suspension":                       {"관리 대상 사용자 일시 정지", "Suspend a managed user"},
	"DELETE /admin/sso/managed-users/{userId}/suspension":                    {"관리 대상 사용자 일시 정지 해제", "Unsuspend a managed user"},
	"PUT /admin/sso/connections/{connectionId}/saml":                         {"SAML SSO 구성 편집", "Edit SAML SSO configuration"},
	"PUT /admin/sso/connections/{connectionId}/oidc":                         {"OIDC 로그인 구성 편집", "Edit OIDC login configuration"},
	"PUT /admin/sso/connections/{connectionId}/scim":                         {"‘SCIM 프로비저닝 사용’ 바꾸기", "Change “Use SCIM provisioning”"},
	"PUT /admin/sso/connections/{connectionId}/groups-claim":                 {"‘로그인이 말하는 그룹으로 채우기’ 바꾸기", "Change “Fill groups from logins”"},
	"PUT /admin/sso/connections/{connectionId}/administrators":               {"연결 관리자 정하기", "Choose connection administrators"},
	"DELETE /admin/sso/connections/{connectionId}":                           {"연결 삭제", "Delete connection"},
	"DELETE /admin/sso/domains/{domain}":                                     {"인증된 도메인 제거", "Remove a verified domain"},
	"DELETE /admin/sso/company-groups/{groupId}":                             {"회사 그룹 삭제", "Delete a company group"},
	"POST /organizations/{organizationId}/settings-mutations":                {"조직 설정 바꾸기", "Change the organization’s settings"},
	"PUT /organizations/{organizationId}/storage-policy":                     {"조직 저장공간 제한 바꾸기", "Change the organization’s storage limit"},
}

// mcpActionSelfNames are what a route does where the person it acts on, its
// path's {userId}, is the person asking: a member removing themself leaves
// the workspace, as the workspace settings' "워크스페이스 나가기" does, the
// one way out of it (2026-11-23: leafen_operations found nothing for
// "워크스페이스 나가기" or "leave workspace", the route named only for
// removing someone else).
var mcpActionSelfNames = map[string]mcpWords{
	"DELETE /workspaces/{workspaceId}/members/{userId}": {"워크스페이스 나가기", "Leave the workspace"},
}

// mcpActionBodyNames are the actions a route's body picks with its
// "action" field, by route.
var mcpActionBodyNames = map[string]map[string]mcpWords{
	"POST /pages/{pageId}/public-mutations": {
		"set_web_sharing": {"웹에 게시·게시 취소", "Publish to the web or unpublish"}, "rotate_share_token": {"공유 링크 새로 만들기", "Make a new share link"},
		"publish_site": {"사이트 게시하기", "Publish a site"}, "unpublish_site": {"사이트 게시 취소", "Unpublish a site"},
		"grant_permission": {"페이지 공유하기", "Share the page"}, "update_permission": {"공유 권한 바꾸기", "Change someone’s access"},
		"remove_permission": {"공유에서 제거", "Remove someone’s access"},
	},
	"POST /workspaces/{workspaceId}/teamspace-mutations": {
		"create": {"팀스페이스 만들기", "Make a teamspace"}, "delete": {"팀스페이스 삭제", "Delete a teamspace"},
		"archive": {"팀스페이스 보관", "Archive a teamspace"}, "restore": {"팀스페이스 복원", "Restore a teamspace"},
		"add_member": {"팀스페이스에 사람 추가", "Add someone to a teamspace"}, "update_member": {"팀스페이스 멤버의 권한 바꾸기", "Change a teamspace member’s access"},
		"remove_member": {"팀스페이스에서 제거", "Remove someone from a teamspace"}, "join": {"팀스페이스 참가", "Join a teamspace"},
		"leave": {"팀스페이스에서 나가기", "Leave a teamspace"}, "request": {"팀스페이스 참가 요청", "Ask to join a teamspace"},
		"respond": {"팀스페이스 참가 요청에 답하기", "Answer a request to join a teamspace"}, "update_settings": {"팀스페이스 설정 바꾸기", "Change a teamspace’s settings"},
		"set_default": {"기본 팀스페이스 바꾸기", "Change the default teamspace"}, "set_defaults": {"기본 팀스페이스 바꾸기", "Change the default teamspaces"},
	},
	"POST /organizations/{organizationId}/settings-mutations": {
		"group_delete":  {"조직 그룹 삭제", "Delete a group"},
		"member_remove": {"조직에서 멤버 제거", "Remove a member from the organization"}, "owner_transfer": {"조직 소유자로 변경", "Make someone the organization’s owner"},
		"feed_retention": {"업데이트 피드 데이터 보관 바꾸기", "Change the updates feed’s data retention"}, "analytics_retention": {"페이지 분석 데이터 보관 바꾸기", "Change page analytics’ data retention"},
	},
}

// mcpActionKindNames name what a route's path names, by its path value.
var mcpActionKindNames = map[string]mcpWords{
	"workspace": {"워크스페이스", "Workspace"}, "page": {"페이지", "Page"}, "database": {"데이터베이스", "Database"},
	"property": {"속성", "Property"}, "person": {"사람", "Person"}, "organization": {"조직", "Organization"},
	"group": {"그룹", "Group"}, "invitation": {"초대", "Invitation"}, "file": {"파일", "File"}, "legalHold": {"법적 보존", "Legal hold"},
	"app": {"앱", "App"},
}

var mcpActionFieldNames = map[string]mcpWords{
	"action": {"작업", "Action"}, "role": {"권한", "Access"}, "defaultLevel": {"기본 사용 권한", "Default access"},
	"exceptions": {"예외", "Exceptions"}, "level": {"사용 권한", "Access"}, "principalType": {"대상 종류", "Kind"},
	"principalId": {"대상", "Who"}, "userId": {"사람", "Person"}, "userIds": {"사람", "People"}, "email": {"이메일", "Email"},
	"emails": {"이메일", "Emails"}, "enabled": {"켜기", "On"}, "expiresAt": {"끝나는 때", "Ends"}, "scope": {"범위", "Scope"},
	"dataSourceId": {"데이터베이스", "Database"}, "propertyId": {"속성", "Property"}, "pageId": {"페이지", "Page"},
	"pageIds": {"페이지", "Pages"}, "navigationPageIds": {"탐색 페이지", "Navigation pages"}, "workspaceIds": {"워크스페이스", "Workspaces"},
	"parentId": {"옮길 곳", "Move under"}, "targetPageId": {"옮길 곳", "Move under"}, "targetDataSourceId": {"옮길 데이터베이스", "Move into"},
	"destinationPageId": {"옮길 곳", "Move to"},
	"teamspaceName":     {"이름", "Name"}, "teamspaceAccess": {"들어올 수 있는 사람", "Who can join"},
	"groupId": {"그룹", "Group"}, "slug": {"주소", "Address"}, "title": {"제목", "Title"}, "administrator": {"서버 관리자", "Administrator"},
	"state": {"상태", "State"}, "restricted": {"제한", "Restricted"}, "inviteMessage": {"초대 메시지", "Invitation message"},
	"tenancyKey": {"조직", "Organization"}, "snapshot": {"백업", "Backup"},
	// A member's role, an account's state and the account history's switch,
	// as their screens name them (a route's own field by its alias, below).
	"workspaceOwner": {"워크스페이스 소유자", "Workspace owner"}, "restrictedMember": {"제한된 멤버", "Restricted member"},
	"accountStatus": {"상태", "Status"}, "scopedView": {"계정 이력 범위 제한", "Limit account history"},
	"overseen":     {"앱의 모든 동작을 사람이 승인", "Approve every app action"},
	"handsAllOver": {"모두 맡기기(묻지 않음)", "Hand it all over (don’t ask)"},
	// An administrator's safeguards, in their screens' words (a route's own
	// field by its alias, below).
	"strict": {"앱 연결은 이 서버를 거쳐서만", "Apps connect only through this server"}, "strictNetwork": {"앱 연결은 이 서버를 거쳐서만", "Apps connect only through this server"},
	"homeScreenAppsOff": {"홈 화면 앱 끄기", "Home screen apps off"},
	"unsignedAppsOff":   {"서명 없는 앱 파일 끄기", "Unsigned app files off"}, "maxPackageBytes": {"앱 파일 최대 크기", "Largest app file"},
	"appStatus": {"실행 상태", "Whether it runs"}, "appGrants": {"사용할 수 있는 사람", "Who can use it"},
	"appEveryone": {"조직 멤버 모두", "Everyone in the organization"}, "appGroups": {"그룹", "Groups"},
	"appEndpoint": {"엔드포인트", "Endpoint"}, "endpointOpen": {"로그인 없이 열기", "Open without logging in"},
	"workspaceId": {"워크스페이스", "Workspace"}, "guestTwoStep": {"게스트 2단계 인증 요구", "Require 2-step verification for guests"},
	"passwordTwoStep": {"비밀번호와 2단계 인증 요구", "Require a password and 2-step verification"},
	"groupsClaimName": {"클레임 이름", "Claim name"}, "groupsClaimPrefix": {"받을 그룹의 첫 글자들", "Only groups starting with"},
	"groupsClaimValid": {"한 번 로그인으로 그룹에 남는 기간(일)", "How long one login keeps someone on a group (days)"},
	"keysAllowed":      {"멤버가 키를 만들 수 있음", "Members can create keys"}, "maxScope": {"최대 범위", "Widest scope"},
	"maxDays": {"키 만료(일)", "Keys expire after (days)"}, "retentionDays": {"보관 기간(일)", "Kept for (days)"},
	"publicWebSharing":     {"공개 폼·페이지 링크·사이트 허용", "Allow public forms, page links and sites"},
	"externalEmailSharing": {"외부 이메일과 공유 허용", "Allow sharing with external emails"}, "guestAccess": {"게스트 허용", "Allow guests"},
	"exports": {"페이지 내보내기 허용", "Allow page exports"}, "crossWorkspaceCopies": {"다른 워크스페이스로 페이지 복제 허용", "Allow duplicating pages to other workspaces"},
	// The person's own sign-in, and what proves it is them.
	"password": {"비밀번호", "Password"}, "code": {"인증 코드", "Authentication code"},
	"deletionEmail": {"확인으로 입력한 이메일", "Email typed to confirm"},
	// The server's settings (PATCH /admin/settings), by their paths in its body.
	"signupPolicy": {"가입할 수 있는 사람", "Who can sign up"}, "signupContact": {"가입 문의처", "Who to contact about signing up"},
	"memberAddPolicy": {"워크스페이스 멤버 추가", "Adding workspace members"}, "serverName": {"서버 이름", "Server name"},
	"smtp.enabled": {"SMTP 사용", "Use SMTP"}, "smtp.host": {"SMTP 호스트", "SMTP host"}, "smtp.port": {"SMTP 포트", "SMTP port"},
	"smtp.username": {"SMTP 사용자 이름", "SMTP username"}, "smtp.password": {"SMTP 비밀번호", "SMTP password"},
	"smtp.clearPassword": {"저장된 SMTP 비밀번호 지우기", "Clear saved SMTP password"}, "smtp.tlsMode": {"SMTP 암호화", "SMTP encryption"},
	"smtp.senderName": {"보내는 이름", "Sender name"}, "smtp.senderAddress": {"보내는 주소", "Sender address"},
	"smtp.requireEmailVerification": {"가입 이메일 인증 필요", "Require email verification for signup"},
	"providers.google.enabled":      {"Google 로그인 사용", "Use Google sign-in"}, "providers.google.clientId": {"Google 클라이언트 ID", "Google client ID"},
	"providers.google.clientSecret": {"Google 클라이언트 비밀", "Google client secret"},
	"providers.google.clearSecret":  {"저장된 Google 비밀 지우기", "Clear saved Google secret"},
	// An SSO connection's OIDC login; what it shares with SAML keeps SAML's names.
	"clientId": {"클라이언트 ID", "Client ID"}, "clientSecret": {"클라이언트 비밀", "Client secret"},
	"scopes": {"범위", "Scopes"}, "people": {"로그인할 수 있는 사람", "Who can log in"},
	"map.enabled": {"외부 지도 타일 사용", "Use external map tiles"}, "map.tileUrl": {"지도 타일 주소", "Map tile address"},
	"map.attribution": {"지도 출처 표시 문구", "Map attribution text"}, "map.attributionUrl": {"지도 출처 링크", "Map attribution link"},
	"placeSearch.enabled": {"장소 검색 사용", "Enable place search"}, "placeSearch.provider": {"장소 검색 공급자 형식", "Place search provider format"},
	"placeSearch.endpoint": {"장소 검색 주소", "Place search endpoint"}, "placeSearch.apiKey": {"장소 검색 API 키", "Place search API key"},
	"placeSearch.apiKeyId":    {"장소 검색 API 키 ID", "Place search API key ID"},
	"placeSearch.clearConfig": {"저장된 장소 검색 공급자 설정 지우기", "Remove saved place search provider settings"},
	"updates.enabled":         {"매일 새 버전 확인", "Check for new versions daily"},
	"sponsorCredit.enabled":   {"후원 표시", "Sponsor credit"},
	"switcherLists.enabled":   {"다른 리펜 서버에서 목록 보기", "Lists for other Leafen servers"}, "readLog.enabled": {"열람을 기록", "Record reads"},
}

// mcpActionFieldAliases name a route's own field apart from the same name
// elsewhere, for its words above and below.
var mcpActionFieldAliases = map[string]map[string]string{
	"POST /pages/{pageId}/workspace-move":                        {"destinationWorkspaceId": "workspaceId", "destinationParentId": "parentId"},
	"POST /workspaces/{workspaceId}/teamspace-mutations":         {"name": "teamspaceName", "access": "teamspaceAccess", "memberRole": "role"},
	"PATCH /admin/apps/installs/{installId}/status":              {"status": "appStatus"},
	"PUT /admin/apps/installs/{installId}/grants":                {"grants": "appGrants"},
	"PUT /organizations/{organizationId}/apps/{installId}/grant": {"everyone": "appEveryone", "groupIds": "appGroups"},
	"PUT /admin/apps/installs/{installId}/endpoint-public":       {"key": "appEndpoint", "open": "endpointOpen"},
	"PUT /organizations/{organizationId}/guest-mfa":              {"required": "guestTwoStep"},
	"POST /account/deletion":                                     {"email": "deletionEmail"},
	"PATCH /admin/accounts/{accountId}/state":                    {"status": "accountStatus"},
	"PUT /workspaces/{workspaceId}/members/{userId}/owner":       {"owner": "workspaceOwner"},
	"PUT /workspaces/{workspaceId}/members/{userId}/restriction": {"restricted": "restrictedMember"},
	"PUT /admin/sso/connections/{connectionId}/groups-claim":     {"claim": "groupsClaimName", "prefix": "groupsClaimPrefix", "validDays": "groupsClaimValid"},
}

// mcpActionValueNames word a field's values, by field.
var mcpActionValueNames = func() map[string]map[string]mcpWords {
	levels := map[string]mcpWords{
		propertyAccessInherit: {"데이터베이스에서 상속", "Inherit from database"}, propertyAccessEdit: {"속성과 속성값 편집 허용", "Can edit property and values"},
		propertyAccessEditValues: {"값만 편집 허용", "Can edit values only"}, propertyAccessView: {"속성과 속성값 보기 허용", "Can view property and values"},
		propertyAccessViewProperty: {"속성만 보기 허용", "Can view property only"}, propertyAccessNone: {"사용 권한 없음", "No access"},
	}
	return map[string]map[string]mcpWords{
		"defaultLevel": levels, "level": levels,
		"role": {
			publicMutationRoleFullAccess: {"전체 허용", "Full access"}, publicMutationRoleEdit: {"편집 허용", "Can edit"},
			publicMutationRoleComment: {"댓글 허용", "Can comment"}, publicMutationRoleView: {"읽기 허용", "Can view"},
			publicMutationRoleContentEdit: {"내용 편집 허용", "Can edit content"},
			workspaceRoleOwner:            {"워크스페이스 소유자", "Workspace owner"}, workspaceRoleMember: {"멤버", "Member"}, workspaceRoleGuest: {"게스트", "Guest"},
		},
		"appStatus":     {"active": {"켜짐", "On"}, "stopped": {"멈춤", "Stopped"}, "emergency": {"긴급 정지", "Emergency stop"}},
		"accountStatus": {"active": {"활성", "Active"}, "disabled": {"비활성", "Disabled"}},
		"signupPolicy": {administratorSignupPolicyClosed: {"초대받은 사람만", "Invited people only"},
			administratorSignupPolicyPublic: {"누구나", "Anyone"}},
		"memberAddPolicy": {administratorMemberAddPolicyEnabled: {"켜짐", "On"}, administratorMemberAddPolicyDisabled: {"꺼짐", "Off"}},
		"smtp.tlsMode": {administratorSMTPTLSNone: {"없음", "None"}, administratorSMTPTLSStartTLS: {"STARTTLS", "STARTTLS"},
			administratorSMTPTLSTLS: {"TLS", "TLS"}},
		"principalType": {
			publicMutationPrincipalUser: {"사람", "Person"}, publicMutationPrincipalEmail: {"이메일", "Email"},
			publicMutationPrincipalGroup: {"그룹", "Group"}, publicMutationPrincipalIntegration: {"연결", "Connection"},
			publicMutationPrincipalWorkspace: {"워크스페이스 전체", "Everyone in the workspace"},
		},
	}
}()

var (
	mcpWordsYes      = mcpWords{"예", "Yes"}
	mcpWordsNo       = mcpWords{"아니요", "No"}
	mcpWordsNothing  = mcpWords{"없음", "None"}
	mcpWordsMore     = mcpWords{"외 %d개", "and %d more"}
	mcpWordsCount    = mcpWords{"%d개", "%d"}
	mcpWordsUntitled = mcpWords{"제목 없음", "Untitled"}
	mcpWordsHidden   = mcpWords{"(가려 둠)", "(hidden)"}
	mcpWordsOn       = mcpWords{"켜짐", "On"}
	mcpWordsOff      = mcpWords{"꺼짐", "Off"}
)

// What loosening the person's own sign-in or deleting their account does
// (user_key_account_routes.go), as their account settings say it, and why
// it is asked every time.
var mcpActionOwnAccountEffects = func() map[string]mcpWords {
	asked := mcpWords{"본인 계정의 로그인 보안을 푸는 일이라 에이전트가 할 때는 ‘모두 맡기기’를 켠 토큰이어도 언제나 사람에게 묻습니다.",
		"This loosens your own login security, so an agent doing it always asks you, even with “Hand it all over” on."}
	effects := map[string]mcpWords{
		"DELETE /account/mfa/totp": {"비밀번호로 로그인한 뒤 인증 앱 코드가 더는 필요하지 않습니다.",
			"Logging in with the password no longer needs an authenticator app code."},
		"POST /account/mfa/recovery-codes": {"지금 저장해 둔 복구 코드는 더는 쓸 수 없고, 새 코드는 에이전트가 받습니다.",
			"The recovery codes saved now stop working, and the agent gets the new ones."},
		"DELETE /account/emails": {"그 주소로는 더 이상 이 계정에 로그인할 수 없습니다.", "You won’t be able to log in with that address anymore."},
	}
	for operation, effect := range effects {
		effects[operation] = mcpWords{effect[0] + " " + asked[0], effect[1] + " " + asked[1]}
	}
	// The account settings' warning (workspaceSettingsDialog
	// accountDeletionWarning), in the same words, with the workspaces it
	// lists above.
	effects["POST /account/deletion"] = mcpWords{
		"되돌릴 수 없습니다. 계정이 삭제되고, 다른 사람과 함께 쓰던 워크스페이스에서 모두 빠집니다. " +
			"내가 소유한 위 워크스페이스도 함께 삭제되어, 그 안의 다른 사람도 모두 액세스를 잃습니다. " +
			"본인 계정을 지우는 일이라 에이전트가 할 때는 ‘모두 맡기기’를 켠 토큰이어도 언제나 사람에게 묻습니다.",
		"This can’t be reversed. Your account is deleted, and you leave every workspace you share with others. " +
			"The workspaces above that you own are deleted too, and everyone else in them loses access. " +
			"This deletes your own account, so an agent doing it always asks you, even with “Hand it all over” on.",
	}
	return effects
}()

// The person's own sign-in as it is now, for what loosening it changes.
var (
	mcpWordsTwoStep          = mcpWords{"2단계 인증", "2-step verification"}
	mcpWordsRecoveryCodes    = mcpWords{"쓸 수 있는 복구 코드", "Usable recovery codes"}
	mcpWordsNewRecoveryCodes = mcpWords{"새로 만든 코드만(에이전트가 받습니다)", "Only the new ones (the agent gets them)"}
	mcpWordsSignInEmails     = mcpWords{"로그인할 수 있는 이메일", "Emails that log in"}
	// What deleting the account deletes and leaves, as its settings list them.
	mcpWordsDeletedWorkspaces = mcpWords{"영구 삭제되는 내 워크스페이스", "Workspaces you own, deleted for good"}
	mcpWordsLeftWorkspaces    = mcpWords{"계정이 제거되는 공유 워크스페이스", "Shared workspaces you’re removed from"}
	mcpWordsMembers           = mcpWords{"%s(멤버 %d명)", "%s (%d members)"}
)

// mcpWordsOutsideOrganizations names the workspaces outside any organization,
// as the apps' settings do.
var mcpWordsOutsideOrganizations = mcpWords{"조직 밖 워크스페이스", "Workspaces outside an organization"}
