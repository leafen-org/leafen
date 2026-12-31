package app

import (
	"regexp"
	"strings"
	"time"

	"leafen.org/leafen/internal/meant"
)

// What a yes to an agent's action lets happen, said in its question beside
// why the connection asks (mcp_action_approvals.go): what the action does
// and whether it can be changed back, in the person's words — by the action
// itself where its screen's confirm says more, else by its kind of action
// (mcp_asked_kinds.go). The switch's whole list of what it asks about stays
// in the switch's own question and on the token's page
// (mcp_token_hand_over.go): carried in every question, it buried the one
// action asked about under twenty terms a first-day person answered "yes"
// to without reading.

var (
	// Why the connection asks, in one line.
	mcpActionAskWhy = mcpWords{"이 MCP 토큰은 ‘모두 맡기기(묻지 않음)’가 꺼져 있어 이런 작업은 하기 전에 묻습니다.",
		"This MCP token asks before actions like this, as its “Hand it all over (don’t ask)” is off."}
	// The same for an agent connection, which isn't an MCP token: told it was one, its person looked for a token they never made.
	mcpActionAskWhyAgent = mcpWords{"이 에이전트 연결은 ‘모두 맡기기(묻지 않음)’가 꺼져 있어 이런 작업은 하기 전에 묻습니다.",
		"This agent connection asks before actions like this, as its “Hand it all over (don’t ask)” is off."}
	// What one that can be undone says of it, after what it does.
	mcpActionAskChangedBack = meant.PagesEffectChangedBack
)

// mcpAskedKindDoes is what a yes lets happen, by the kind of action, and
// whether one of the kind that isn't final can be changed back later (a
// final one's question says it can't be undone).
var mcpAskedKindDoes = map[string]struct {
	words      mcpWords
	changeable bool
}{
	// Said by mcpAskedKindLines, as an installed app may ask for them too.
	"delete": {}, "sharing": {changeable: true}, "members": {changeable: true},
	"account":   {mcpWords{"그 계정이 로그인하고 할 수 있는 일이 달라집니다.", "It changes how that account logs in and what it can do."}, true},
	"ownSignIn": {mcpWords{"그 비밀번호로는 더 로그인할 수 없습니다.", "That password no longer logs in."}, false},
	"disconnect": {mcpWords{"연결이 곧바로 끊겨 그 연결로 하던 일이 멈추고, 다시 쓰려면 새로 연결해야 합니다.",
		"The connection ends at once and what it did stops; using it again takes connecting it again."}, false},
	"appSecrets": {mcpWords{"지운 것은 되살릴 수 없어, 앱에 다시 필요하면 다시 넣어야 합니다.",
		"What is removed can’t be brought back; the app needs it given again to use it."}, false},
	"tokens": {mcpWords{"지금 토큰이나 비밀은 곧바로 더 쓸 수 없어, 그것을 쓰던 곳은 새 것으로 바꿔야 합니다.",
		"The current token or secret stops working at once; whatever used it needs the new one."}, false},
	"webhook": {mcpWords{"웹훅이 지워져 더는 알림을 보내지 않고, 다시 쓰려면 새로 만들어야 합니다.",
		"The webhook is deleted and sends nothing more; using one again takes making a new one."}, false},
	"search": {mcpWords{"워크스페이스의 검색 색인을 처음부터 다시 만듭니다. 페이지 내용은 바뀌지 않습니다.",
		"The workspace’s search index is built again from the start; no page changes."}, false},
	"backups": {mcpWords{"백업을 여는 방법이 달라집니다.", "It changes how backups open."}, false},
	"export": {mcpWords{"서버의 모든 내용을 파일 하나로 내보냅니다. 서버의 내용은 그대로이지만, 그 파일을 가진 사람은 모든 내용을 볼 수 있습니다.",
		"Everything on the server goes into one file. Nothing on the server changes, but whoever holds the file can read all of it."}, false},
	"move":         {mcpWords{"워크스페이스의 내용이 다른 서버로 옮겨 갑니다.", "The workspace’s content moves to another server."}, false},
	"organization": {mcpWords{"조직의 설정이나 사람이 달라집니다.", "It changes the organization’s settings or people."}, true},
}

// mcpActionDoes is what a yes to an action lets happen where its kind's
// words say too little or too much: as its screen's confirm says it.
var mcpActionDoes = map[string]mcpWords{
	"POST /admin/backups/schedule/restore": {
		"이 서버의 모든 내용이 그 백업 때로 돌아갑니다. 그 뒤에 바꾼 것은 지금 내용의 보관본에만 남고, 7일 동안 또는 다음 백업까지 되돌릴 수 있습니다. 다시 로그인해야 할 수 있습니다.",
		"Everything on this server goes back to how it was at that backup. Changes made since then stay only in the kept copy of the current data, which can be restored for 7 days or until the next backup. People may need to log in again."},
	"POST /admin/held-undos/{jobId}/let-go": {
		"되돌리기를 멈추고 페이지를 놓습니다. 데이터는 두 곳에 갈라진 채 남고, 그 페이지를 여는 사람에게도 그렇게 알립니다.",
		"Going back stops and the pages are let go. Their data stays split between two places, and whoever opens them is told so."},
	"POST /admin/backups/schedule/restore/undo": {
		"서버가 복원 직전 내용으로 돌아갑니다. 복원 뒤에 바꾼 것은 없어집니다. 다시 로그인해야 할 수 있습니다.",
		"The server goes back to what it held just before the restore. What changed after the restore is lost. People may need to log in again."},
	"DELETE /admin/backups/schedule/restore/kept/{folder}": {
		"전환이나 복원 때 따로 둔 이전 데이터를 서버에서 영구 삭제합니다. 그 전환이나 복원을 취소할 수 없게 되고, 다른 곳에 사본이 없으면 되찾을 수 없습니다.",
		"The earlier data a takeover or a restore set aside is permanently deleted from the server. That takeover or restore can no longer be undone, and without a copy elsewhere the data can’t be recovered."},
	"POST /admin/backups/schedule/restore/service": {
		"그 서비스의 데이터만 그 백업 때로 돌아갑니다. 페이지·계정·설정 등 서버의 다른 내용은 그대로이고, 그 서비스의 지금 데이터는 서버의 백업 폴더에 남습니다.",
		"Only that service’s data goes back to how it was at that backup. Pages, accounts, settings and the rest of the server stay as they are, and the service’s current data is kept in the server’s backups folder."},
	"DELETE /admin/backups/schedule/restore": {"기다리던 복원이 이뤄지지 않고, 서버는 지금 내용 그대로 이어집니다.",
		"The restore waiting to happen doesn’t, and the server goes on with what it holds now."},
	"POST /admin/backups/replica/restore": {
		"이 서버의 데이터를 복제본의 마지막 변경 시점으로 바꿉니다. 복제본을 쓰던 서버는 이를 알아차리면 더는 변경을 받지 않고, 이 서버가 복제본을 이어받습니다.",
		"This server’s data is replaced by the replica, as of its last change. The server that wrote the replica stops accepting changes once it notices, and this server continues from the replica."},
	"DELETE /admin/backups/protection/{way}": {"그것으로는 더 이상 백업이 열리지 않고, 남은 다른 하나로만 열립니다.",
		"Backups no longer open with it, only with the other way left."},
	"POST /admin/backups/protection/code/keep": {"지금 복구 코드로는 이 위치의 백업이 더 이상 열리지 않고, 새 코드로 열립니다. 새 코드를 보관했는지 먼저 확인하세요.",
		"The current recovery code no longer opens the backups at this location; the new one does. Check that the new one is kept first."},
	"PUT /admin/backups/protection/password": {"지금 백업 비밀번호로는 이 위치의 백업이 더 이상 열리지 않고, 새 비밀번호로 열립니다. 새 비밀번호를 알고 있는지 먼저 확인하세요.",
		"The current backup password no longer opens the backups at this location; the new one does. Check that you know the new one first."},
	"PUT /admin/backups/schedule": {"지금 백업 비밀번호로는 백업이 더 이상 열리지 않습니다. 새 비밀번호를 정하는 것이면 새 비밀번호를 알고 있는지 먼저 확인하세요.",
		"The current backup password no longer opens the backups. If it sets a new one, check that you know the new one first."},
	"PUT /admin/backups/standby/join": {
		"예비 서버가 되면 이 서버는 자기 변경을 받지 않습니다. 전환할 때 이 서버의 데이터는 계정·관리자까지 주 서버의 것으로 바뀝니다.",
		"Once it joins, this server takes no changes of its own. When it takes over, its data, accounts and administrators included, is replaced by the primary’s."},
	"POST /admin/backups/standby/takeover": {
		"이 서버가 복제본을 이어받아 주 서버로 다시 시작합니다. 이 서버의 데이터는 계정·관리자까지 주 서버의 것으로 바뀝니다. 주 서버가 아직 실행 중이라면 변경을 더 받지 않습니다.",
		"This server takes over from the replica and restarts as the primary, its own data, accounts and administrators included, replaced by the primary’s. If the old primary is still running, it stops accepting changes."},
	"POST /admin/backups/replication/apart": {
		"이 서버에서 다시 바꿀 수 있게 되고, 데이터를 이어받은 서버와는 서로 다른 서버가 됩니다. 그 뒤로 한쪽에서 바꾼 내용은 다른 쪽에 없으며 나중에 합칠 수 없습니다. 메일과 알림, 자동화도 여기서 다시 돌아가므로 같은 것이 두 서버에서 두 번 갈 수 있습니다. 연속 복제는 꺼집니다.",
		"This server accepts changes again and parts from the server that has its data now. From then on, what changes on one isn’t on the other, and the two can’t be joined later. Mail, notifications and automations run here again too, so people may get the same thing from both servers. Replication goes off here."},
	"POST /admin/server-move/out": {
		"진행 중인 가져오기나 복제가 있으면 끝난 뒤에 시작합니다. 시작하면 아무도 여기서 바꿀 수 없고, 원격 주소는 새 서버로 갑니다. 이 서버는 읽기만 되는 채로 새 서버를 가리키며 남습니다.",
		"If imports or copies are going on, it begins once they’re done. From then on no one can change anything here, and the remote address goes to the new server. This server stays, read-only, pointing to the new one."},
	"POST /admin/server-move/in": {"다른 서버의 사람·페이지·편집 기록·파일·설정을 모두 이 서버로 옮겨 받습니다.",
		"Another server’s people, pages, edit history, files and settings all move in here."},
	"POST /admin/accounts/{accountId}/cleanup": {"바로 모든 기기에서 로그아웃되고 계정이 삭제됩니다.",
		"They’re logged out everywhere at once and the account is deleted."},
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/commit": {"소유한 것이 새 소유자에게 넘어가고, 바로 모든 기기에서 로그아웃되며 계정이 삭제됩니다.",
		"What it owns goes to the new owners; they’re logged out everywhere at once and the account is deleted."},
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/cancel": {"계정이 삭제되지 않고, 삭제를 시작하기 전으로 돌아갑니다.",
		"The account isn’t deleted and goes back to how it was before its deletion began."},
	"POST /admin/accounts/{accountId}/sessions/revoke": {"모든 기기에서 바로 로그아웃됩니다.", "They’re logged out on every device at once."},
	"POST /admin/accounts/{accountId}/sessions/{sessionId}/revoke": {"그 기기는 바로 로그인 화면으로 돌아갑니다.",
		"That device returns to the login screen at once."},
	"POST /admin/accounts/belongings": {
		"조직 사람이 되면 드라이브·메신저·앱에서 조직에 공개된 것을 모두 쓰고, 조직 사람들과 서로 이름으로 찾을 수 있습니다. 조직 밖 사람은 자기에게 공유된 것만 엽니다.",
		"People in the organization can use everything open to it in the drive, the messenger and the apps, and they and the others find each other by name. People outside open only what is shared with them."},
	"PUT /admin/accounts/{accountId}/password": {
		"모든 브라우저·앱에서 로그아웃되고 AI 연결도 끊기며 지금 비밀번호는 더 쓸 수 없습니다. 새 비밀번호를 정할 링크를 받아 전하면 됩니다.",
		"They’re logged out of every browser and app, their AI connections end, and their password stops working. You get a link for them to choose a new one."},
	"POST /admin/apps/installs/{installId}/guests/links/{linkId}/revoke": {"이 링크로 들어온 게스트는 바로 나가고, 링크는 더 이상 열리지 않습니다.",
		"Guests who joined with it leave at once, and the link stops working."},
	"DELETE /admin/apps/installs/{installId}/credentials": {"사람들이 앱에 준 계정 정보가 지워져, 다시 사용하려면 각자 다시 입력해야 합니다.",
		"The credentials people gave the app are deleted; to use it again, they each enter them again."},
	"POST /admin/apps/installs/{installId}/hooks/{hook}/secret": {"보내는 곳에 새 비밀을 넣을 때까지 지금 비밀로 오는 호출은 거부됩니다.",
		"Calls signed with the current secret are rejected until the sender has the new one."},
	"POST /take-links": {"링크를 아는 사람은 누구나 로그인하지 않고 사본을 가져갈 수 있습니다. 링크는 언제든 끌 수 있지만, 이미 가져간 사본은 되찾을 수 없습니다.",
		"Anyone who has the link can take a copy without logging in. The link can be turned off at any time, but copies already taken stay with whoever took them."},
	"POST /take-links/{linkId}/renew": {"링크 주소는 그대로이고, 이제부터 가져가는 사람은 여기 적힌 대로 받습니다. 이미 가져간 사본은 바뀌지 않습니다.",
		"The link stays the same, and whoever takes by it from now on gets what is said here. Copies already taken don’t change."},
	"DELETE /workspaces/{workspaceId}/groups/{groupId}": {"그룹이 없어지고, 그 그룹으로 받던 권한도 함께 사라집니다.",
		"The group goes, and the access its people had through it with it."},
	"POST /bring-ins/{bringInId}/undo": {"이때 가져온 것이 모두 삭제됩니다. 페이지와 파일은 휴지통으로 가고, 그 뒤에 여기서 바꾼 내용도 함께 갑니다.",
		"Everything it imported is deleted. Pages and files go to the trash, with what was changed in them here since."},
}

// An account turned off, as the account screen's confirm says it.
var mcpActionDoesAccountOff = mcpWords{
	"모든 기기에서 로그아웃되고 AI 연결도 끊기며, 복원할 때까지 로그인할 수 없습니다. 복원해도 AI 연결은 다시 해야 합니다.",
	"They’re logged out everywhere, their AI connections end, and they can’t log in until restored. Restored, they connect their AI again."}

// mcpActionAskEffect is what a yes to the action lets happen, then why the
// connection asks — an agent connection's or an MCP token's — in the
// language: kind is the action's kind of action, final whether it can't be
// undone.
func mcpActionAskEffect(operation, kind string, body []byte, final, agent bool, language string) string {
	why := mcpActionAskWhy
	if agent {
		why = mcpActionAskWhyAgent
	}
	return strings.TrimSpace(mcpActionDoesSaid(operation, kind, body, final, language) + " " + why.in(language))
}

// mcpActionDoesSaid is what a yes to the action lets happen, "" for one with
// no words of its own or its kind's.
func mcpActionDoesSaid(operation, kind string, body []byte, final bool, language string) string {
	return strings.Join(sentences(mcpActionDoesLines(operation, kind, body, final, language), language), " ")
}

func mcpActionDoesLines(operation, kind string, body []byte, final bool, language string) []meant.Line {
	if operation == "POST /pages/{pageId}/leave" {
		return []meant.Line{meant.PagesEffectLeave}
	}
	if words, found := mcpActionDoes[operation]; found {
		return []meant.Line{words.line(language)}
	}
	if operation == "PATCH /admin/accounts/{accountId}/state" && strings.Contains(string(body), `"disabled"`) {
		return []meant.Line{mcpActionDoesAccountOff.line(language)}
	}
	does, found := mcpAskedKindDoes[kind]
	if !found {
		return nil
	}
	line, known := mcpAskedKindLines[kind]
	if !known {
		line = does.words.line(language)
	}
	if does.changeable && !final {
		return []meant.Line{line, mcpActionAskChangedBack}
	}
	return []meant.Line{line}
}

// scheduledBackupSnapshotName is a backup's name, as the time it was made
// (scheduled_backup_snapshot.go) and a number after it where two were made
// in the same second.
var scheduledBackupSnapshotName = regexp.MustCompile(`^(\d{8}T\d{6}Z)(?:-\d+)?$`)

// scheduledBackupSnapshotAt is when a backup by its name was made.
func scheduledBackupSnapshotAt(name string) (time.Time, bool) {
	parts := scheduledBackupSnapshotName.FindStringSubmatch(name)
	if parts == nil {
		return time.Time{}, false
	}
	at, err := time.Parse("20060102T150405Z", parts[1])
	return at, err == nil
}
