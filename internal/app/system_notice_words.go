package app

import (
	"strings"

	"leafen.org/leafen/internal/koreanparticles"
)

// The words of a notice Leafen itself sends (kind "system"), the same an
// inbox row says on screen (updatesPanelModel.ts inboxSentenceKey and its
// sentences): a notice's email reads them, and so does an agent's
// leafen_inbox, which had given only a notice's title — a new address with no
// word of what changed.

// systemNoticeSubject is what a system notice's words name: who did it, its
// title set apart in quotes, the title in plain words (an address, an amount
// left), and its title as stored (a workspace's name, which has its own
// word when it is empty).
type systemNoticeSubject struct {
	Actor  string
	Quoted string
	Plain  string
	Name   string
}

// appCallsLostActivityPrefix starts the notice of webhook calls a stopped
// app never ran; its line is how many.
const appCallsLostActivityPrefix = "app-calls-lost:"

// appGuestsAskedActivityPrefix starts the notice of a member's request to
// let an app take guests by link, which its row answers.
const appGuestsAskedActivityPrefix = "app-guests-asked:"

// appLinkAskedActivityPrefix starts the notice of a person's request to let
// an app use another app, which its row answers; the other app's name is
// its preview.
const appLinkAskedActivityPrefix = "app-link-asked:"

// appUseAskedActivityPrefix starts the notice of a person's request to use an
// app that isn't given to them, which its row answers.
const appUseAskedActivityPrefix = "app-use-asked:"

// appDoorAskedActivityPrefix starts the activity key of a request for a part of an app that is off.
const appDoorAskedActivityPrefix = "app-door-asked:"

// appUpdatedActivityPrefix starts the notice of apps whose new versions came
// by themselves, its title their names and its preview the versions, and
// appUpdateFailedActivityPrefix the notice of those that didn't install.
const (
	appUpdatedActivityPrefix      = "app-updated:"
	appUpdateFailedActivityPrefix = "app-update-failed:"
)

// systemNoticeHeadline words a notice Leafen itself sends, by what it is
// about; one it has no words for reads as its title.
func systemNoticeHeadline(language, activityKey string, subject systemNoticeSubject) string {
	ko := language == accountLanguageKo
	actor, title, plain := subject.Actor, subject.Quoted, subject.Plain
	has := func(prefix string) bool { return strings.HasPrefix(activityKey, prefix) }
	switch {
	case has(teamspaceJoinRequestActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + " 팀스페이스 참가를 요청했습니다"
	case has(teamspaceJoinRequestActivityPrefix):
		return actor + " asked to join the " + title + " teamspace"
	case has(teamspaceJoinApprovedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + " 팀스페이스 참가를 승인했습니다"
	case has(teamspaceJoinApprovedActivityPrefix):
		return actor + " approved your request to join the " + title + " teamspace"
	case has(workspaceMemberAddedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " 회원님을 " + quotedEmailWorkspaceName(language, subject.Name) + "에 추가했습니다"
	case has(workspaceMemberAddedActivityPrefix):
		return actor + " added you to " + quotedEmailWorkspaceName(language, subject.Name)
	case has(organizationRoleGivenActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " 회원님에게 " + title + "의 " + organizationRoleGivenWords(ko, activityKey) + " 역할을 맡겼습니다"
	case has(organizationRoleGivenActivityPrefix):
		return actor + " gave you the " + organizationRoleGivenWords(ko, activityKey) + " role in " + title
	case has(memberRequestApprovedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + plain + "님을 워크스페이스 멤버로 추가해 달라는 요청을 승인했습니다"
	case has(memberRequestApprovedActivityPrefix):
		return actor + " approved your request to add " + plain + " as a workspace member"
	case has(memberRequestDeclinedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + plain + "님을 워크스페이스 멤버로 추가해 달라는 요청을 거부했습니다"
	case has(memberRequestDeclinedActivityPrefix):
		return actor + " declined your request to add " + plain + " as a workspace member"
	case has(guestRequestApprovedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + plain + "님을 페이지에 초대해 달라는 요청을 승인했습니다"
	case has(guestRequestApprovedActivityPrefix):
		return actor + " approved your request to invite " + plain + " to a page"
	case has(guestRequestDeclinedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + plain + "님을 페이지에 초대해 달라는 요청을 거부했습니다"
	case has(guestRequestDeclinedActivityPrefix):
		return actor + " declined your request to invite " + plain + " to a page"
	case has(messengerGroupedActivityPrefix) && ko:
		return "회원님이 메신저의 " + quotedEmailWorkspaceName(language, subject.Name) + "에 추가되었습니다"
	case has(messengerAddedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " 회원님을 메신저의 " + quotedEmailWorkspaceName(language, subject.Name) + "에 추가했습니다"
	case has(messengerGroupedActivityPrefix):
		return "You were added to " + quotedEmailWorkspaceName(language, subject.Name) + " in Messenger"
	case has(messengerAddedActivityPrefix):
		return actor + " added you to " + quotedEmailWorkspaceName(language, subject.Name) + " in Messenger"
	case has(pagePermissionNoticePrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + "의 권한을 바꿨습니다"
	case has(pagePermissionNoticePrefix):
		return actor + " updated permission for " + title
	case has("page-share-access:") && ko:
		return koreanNoticeSubject(actor) + " " + title + " 페이지를 조회했습니다"
	case has("page-share-access:"):
		return actor + " opened " + title
	case has("wiki-verification-expired:") && ko:
		return title + "에 대한 위키 인증이 만료되었습니다"
	case has("wiki-verification-expired:"):
		return "Wiki verification expired for " + title
	case has("app-revoked:") && ko:
		return title + koreanparticles.After(title, "을(를) 목록이 철회해 중지되었습니다")
	case has("app-revoked:"):
		return title + " was revoked by its catalog and stopped"
	case has(sharedRevokedActivityPrefix) && ko:
		return "가져온 " + title + "의 검토를 리펜이 철회했습니다"
	case has(sharedRevokedActivityPrefix):
		return "Leafen revoked its review of " + title + ", which was imported here"
	case has("app-stopped:") && ko:
		return title + koreanparticles.After(title, "이(가) 예산을 계속 초과해 중지되었습니다")
	case has("app-stopped:"):
		return title + " kept going over its budget and stopped"
	case has(appCallsLostActivityPrefix) && ko:
		return title + koreanparticles.After(title, "이(가) 일주일 동안 멈춰 있어, 받아 둔 웹훅 호출을 실행하지 못하고 지웠습니다")
	case has(appCallsLostActivityPrefix):
		return title + " was stopped for a week, so the webhook calls it had taken never ran and were cleared"
	case has("app-later-missed:") && ko:
		return title + koreanparticles.After(title, "이(가) 예정했던 일 가운데 복원하기 전에 때가 지난 것은 실행하지 않았습니다")
	case has("app-later-missed:"):
		return title + " was restored from a backup, so what it had planned for a time already past wasn’t run"
	case has("app-data-ready:") && ko:
		return title + "의 데이터를 다운로드할 수 있습니다"
	case has("app-data-ready:"):
		return "The data of " + title + " is ready to download"
	case has("app-data-failed:") && ko:
		return title + "의 데이터를 내보내지 못했습니다"
	case has("app-data-failed:"):
		return "The data of " + title + " couldn’t be exported"
	case has("app-later-held:") && ko:
		return title + koreanparticles.After(title, "이(가) 예정한 일을 이 서버가 맡을지 정해 주세요")
	case has("app-later-held:"):
		return "Choose whether this server runs what " + title + " had planned"
	// The day's mail of one app, or, naming none, of them all.
	case has("app-clock-back:") && ko:
		return "서버 시계가 뒤로 맞춰졌습니다. 앱이 정한 시각에 하는 일은 이제 새 시각을 따르며, 시계가 앞서 있던 동안 이미 한 일을 한 번 더 할 수 있습니다."
	case has("app-clock-back:"):
		return "The server’s clock was set back. What apps do at set times now follows the new time, and things they already did while the clock was ahead may happen once more."
	case has("app-times-held:") && ko:
		return "서버의 디스크 공간이 모자라, 앱이 정한 시각에 하는 일이 미뤄졌습니다. 공간이 생기면 이어서 합니다."
	case has("app-times-held:"):
		return "The server ran out of disk space, so what apps do at set times had to wait. It goes on once there is space."
	case has("app-mail-low:") && subject.Name != "" && ko:
		return title + koreanparticles.After(title, "이(가) 하루에 보낼 수 있는 메일의 80% 이상을 보냈습니다")
	case has("app-mail-low:") && subject.Name != "":
		return title + " has sent 80% or more of its mails for the day"
	case has("app-mail-low:") && ko:
		return "앱들이 하루에 보낼 수 있는 메일의 80% 이상을 보냈습니다"
	case has("app-mail-low:"):
		return "Apps have sent 80% or more of the day’s mails"
	case has(appGuestsAskedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + " 앱의 초대 링크를 허용해 달라고 요청했습니다"
	case has(appGuestsAskedActivityPrefix):
		return actor + " asked to allow invite links in " + title
	case has("app-guests-allowed:") && ko:
		return "이제 " + title + " 앱에서 초대 링크를 만들 수 있습니다"
	case has("app-guests-allowed:"):
		return "You can now make invite links in " + title
	case has("app-guests-declined:") && ko:
		return title + " 앱의 초대 링크 요청이 거부되었습니다"
	case has("app-guests-declined:"):
		return "Your request to allow invite links in " + title + " was declined"
	case has(appLinkAskedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + " 앱이 다른 앱을 쓰게 해 달라고 요청했습니다"
	case has(appLinkAskedActivityPrefix):
		return actor + " asked to let " + title + " use another app"
	case has("app-link-allowed:") && ko:
		return "이제 " + title + " 앱이 다른 앱을 쓸 수 있습니다"
	case has("app-link-allowed:"):
		return title + " can now use another app"
	case has("app-link-declined:") && ko:
		return title + " 앱이 다른 앱을 쓰게 해 달라는 요청이 거부되었습니다"
	case has("app-link-declined:"):
		return "Your request to let " + title + " use another app was declined"
	case has(appUseAskedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + " 앱을 쓰게 해 달라고 요청했습니다"
	case has(appUseAskedActivityPrefix):
		return actor + " asked to use " + title
	case has("app-use-allowed:") && ko:
		return "이제 " + title + " 앱을 쓸 수 있습니다"
	case has("app-use-allowed:"):
		return "You can now use " + title
	case has("app-use-declined:") && ko:
		return title + " 주소의 앱을 쓰게 해 달라는 요청이 거부되었습니다"
	case has("app-use-declined:"):
		return "Your request for the app at " + title + " was declined"
	case has(appDoorAskedActivityPrefix) && ko:
		return koreanNoticeSubject(actor) + " " + title + " 앱에 꺼져 있는 기능을 켜 달라고 요청했습니다"
	case has(appDoorAskedActivityPrefix):
		return actor + " asked to turn on a feature of " + title
	case has("app-door-allowed:") && ko:
		return "이제 " + title + " 앱에서 요청한 기능을 쓸 수 있습니다"
	case has("app-door-allowed:"):
		return "The feature you asked for in " + title + " is on now"
	case has("app-door-declined:") && ko:
		return title + " 앱의 기능을 켜 달라는 요청이 거부되었습니다"
	case has("app-door-declined:"):
		return "Your request to turn on a feature of " + title + " was declined"
	case has("app-link-lost:") && ko:
		return title + " 앱이 쓰던 기능이 다른 앱의 새 버전에서 없어지거나 바뀌었습니다"
	case has("app-link-lost:"):
		return "Something " + title + " used in another app is gone or changed in that app’s new version"
	case has("app-manage-given:") && ko:
		return "이제 " + title + " 앱을 관리합니다"
	case has("app-manage-given:"):
		return "You now manage " + title
	case has("app-manage-ended:") && ko:
		return "이제 " + title + " 앱을 관리하지 않습니다"
	case has("app-manage-ended:"):
		return "You no longer manage " + title
	case has("app-manage-taken:") && ko:
		return koreanNoticeSubject(actor) + " " + title + " 앱의 관리를 다시 맡았습니다"
	case has("app-manage-taken:"):
		return actor + " manages " + title + " again, as a server administrator"
	case has("app-manage-people:") && ko:
		return title + " 앱을 관리하는 사람이 바뀌었습니다"
	case has("app-manage-people:"):
		return "Who manages " + title + " changed"
	case has("app-manage-version:") && ko:
		return title + " 앱에 다른 버전이 설치되었습니다"
	case has("app-manage-version:"):
		return "Another version of " + title + " was installed"
	case has("app-manage-links:") && ko:
		return title + " 앱과 다른 앱의 연결이 바뀌었습니다"
	case has("app-manage-links:"):
		return "The connection of " + title + " with another app changed"
	case has("app-manage-audience:") && ko:
		return title + " 앱을 쓸 사람이 바뀌었습니다"
	case has("app-manage-audience:"):
		return "Who can use " + title + " changed"
	case has("app-manage-removed:") && ko:
		return title + " 앱이 제거되었습니다. 데이터는 남아 있습니다"
	case has("app-manage-removed:"):
		return title + " was removed. Its data is kept"
	case has("app-manage-emptied:") && ko:
		return title + " 앱의 데이터가 삭제되었습니다"
	case has("app-manage-emptied:"):
		return "The data of " + title + " was deleted"
	case has("app-manage-restored:") && ko:
		return title + " 앱의 데이터가 백업에서 복원되었습니다"
	case has("app-manage-restored:"):
		return "The data of " + title + " was restored from a backup"
	case has("app-manage-room:") && ko:
		return title + " 앱의 방 하나가 저장해 둔 사본으로 되돌아갔습니다"
	case has("app-manage-room:"):
		return "A room in " + title + " was restored to a saved copy"
	case has("app-manage-backup:") && ko:
		return title + " 앱을 관리하는 사람이 백업에 있던 대로 돌아갔습니다"
	case has("app-manage-backup:"):
		return "Who manages " + title + " went back to who did in a backup"
	case has("app-manage-address:") && ko:
		return title + " 앱이 연결하는 주소가 바뀌었습니다"
	case has("app-manage-address:"):
		return "An address " + title + " connects to changed"
	case has("app-manage-nobody:") && ko:
		return title + " 앱을 관리할 사람이 없습니다"
	case has("app-manage-nobody:"):
		return "No one manages " + title + " now"
	case has("app-manage-returned:") && ko:
		return koreanNoticeSubject(actor) + " " + title + " 앱의 관리를 서버 관리자에게 돌려주었습니다"
	case has("app-manage-returned:"):
		return actor + " returned managing " + title + " to the server’s administrators"
	case has(appUpdatedActivityPrefix) && ko:
		return "앱을 새 버전으로 업데이트했습니다: " + plain
	case has(appUpdatedActivityPrefix):
		return "Updated to a new version: " + plain
	case has(appUpdateFailedActivityPrefix) && ko:
		return "앱을 업데이트하지 못해 이전 버전을 그대로 씁니다: " + plain
	case has(appUpdateFailedActivityPrefix):
		return "Couldn’t update, so the version before stays: " + plain
	case has(appRequestNoticeKind) && ko:
		return title + " 앱 설치 요청"
	case has(appRequestNoticeKind):
		return "Request for " + title
	case has("app-request-approved:") && ko:
		return "이제 " + title + " 앱을 사용할 수 있습니다"
	case has("app-request-approved:"):
		return "You can now use " + title
	case has("app-request-declined:") && ko:
		return title + " 앱 요청이 거부되었습니다"
	case has("app-request-declined:"):
		return "Your request for " + title + " was declined"
	case has("app-notice:") && ko:
		return title + " 플러그인의 알림"
	case has("app-notice:"):
		return "Notice from " + title
	case has(deadlineActivityPrefix) && ko:
		return "놓치면 안 되는 기한: " + plain
	case has(deadlineActivityPrefix):
		return "A deadline you can’t miss: " + plain
	// An automation left unnamed (its stored name empty) is its maker's,
	// whom the notice names as its actor.
	case has(automationNotificationActivityPrefix) && ko:
		return "자동화 알림: " + automationSenderName(language, strings.TrimSpace(subject.Name), actor)
	case has(automationNotificationActivityPrefix):
		return "Automation: " + automationSenderName(language, strings.TrimSpace(subject.Name), actor)
	case has(databaseAutomationPausedActivityPrefix) && ko:
		return "자동화가 멈췄습니다: " + automationSenderName(language, strings.TrimSpace(subject.Name), actor)
	case has(databaseAutomationPausedActivityPrefix):
		return "Automation stopped: " + automationSenderName(language, strings.TrimSpace(subject.Name), actor)
	case has(quickAddressChangedActivityPrefix) && ko:
		return "리펜의 임시 공개 주소가 " + plain + koreanparticles.After(plain, "(으)로 바뀌었습니다 — 옛 주소로 열거나 보낸 것은 이제 닿지 않습니다")
	case has(quickAddressChangedActivityPrefix):
		return "Leafen’s temporary public address changed to " + plain + ": what was opened or sent at the old one no longer reaches it"
	case has(addressCutActivityPrefix) && ko:
		return "리펜 주소가 " + plain + koreanparticles.After(plain, "(으)로 바뀌었고 옛 주소로는 더 이상 닿지 않습니다")
	case has(addressCutActivityPrefix):
		return "Leafen’s address changed to " + plain + ", and the old one no longer reaches it"
	case has(startAddressUnreachedActivityPrefix) && ko:
		return "링크가 아직 " + plain + koreanparticles.After(plain, "(으)로 나가는데, 이 주소로는 더 이상 이 서버에 닿지 않습니다")
	case has(startAddressUnreachedActivityPrefix):
		return "Links still go out at " + plain + ", which no longer reaches this server"
	case has("agent-reconnect:") && ko:
		return "리펜의 공개 주소가 " + plain + koreanparticles.After(plain, "(으)로 바뀌었습니다 — 에이전트를 다시 연결하세요")
	case has("agent-reconnect:"):
		return "Leafen’s public address changed to " + plain + ": reconnect your agents"
	case has("address-changed:") && ko:
		return "리펜 주소가 " + plain + koreanparticles.After(plain, "(으)로 바뀌었습니다")
	case has("address-changed:"):
		return "Leafen’s address changed to " + plain
	case has("take-link-stopped:") && ko:
		return "‘" + plain + "’을(를) 다른 리펜에서 가져가는 링크가 멈췄습니다"
	case has("take-link-stopped:"):
		return "The link that lets other Leafens take “" + plain + "” stopped"
	case has("address-move-soon:") && ko:
		return "리펜의 옛 공개 주소의 넘김이 곧 끝납니다 — 아직 그 주소를 쓰는 연결을 " + plain + koreanparticles.After(plain, "(으)로 옮기세요")
	case has("address-move-soon:"):
		return "Leafen’s old public address stops forwarding soon: move the connections still using it to " + plain
	case has("address-move-ended:") && ko:
		return "리펜의 옛 공개 주소의 넘김이 끝났습니다 — 그 주소를 쓰던 연결을 " + plain + koreanparticles.After(plain, "(으)로 옮기세요")
	case has("address-move-ended:"):
		return "Leafen’s old public address stopped forwarding: move the connections that used it to " + plain
	case has("address-certificate:") && ko:
		return "이 서버가 발급받지 않은 " + plain + " 주소의 인증서가 발견되었습니다 — 관리자가 확인할 때까지 공개 주소를 끕니다"
	case has("address-certificate:"):
		return "A certificate for " + plain + " appeared that this server didn’t request: its public address is off until an administrator confirms it’s theirs"
	case has(takeoverWithoutActivityPrefix) && ko:
		return "전환할 때 오지 않은 데이터가 있습니다: " + plain + "개"
	case has(takeoverWithoutActivityPrefix):
		return "Data that didn’t come when this server took over: " + plain
	case has(takeoverChangesLeftActivityPrefix) && ko:
		return "옛 주 서버가 보내지 못하고 멈춘 변경이 있습니다: " + plain + "건"
	case has(takeoverChangesLeftActivityPrefix):
		return "Changes the old primary took and didn’t send before it stopped: " + plain
	case has(takeoverUntoldActivityPrefix) && ko:
		return "옛 주 서버(" + plain + ")가 마지막 변경을 다 보냈는지 알 수 없습니다"
	case has(takeoverUntoldActivityPrefix):
		return "Whether the old primary (" + plain + ") had sent its last changes isn’t known"
	case has(standbyHeldActivityPrefix) && ko:
		return "주 서버 " + plain + "가 응답하지 않지만 예비 서버가 전환하지 않았습니다"
	case has(standbyHeldActivityPrefix):
		return "The primary " + plain + " doesn’t answer, and the standby hasn’t taken over"
	case has(replicaRefilledActivityPrefix) && ko:
		return "복제본에 빠져 있던 것을 다시 보냈습니다: " + plain + "개"
	case has(replicaRefilledActivityPrefix):
		return "Missing from the replica and sent again: " + plain
	case has(replicaLostActivityPrefix) && ko:
		return "복제본에도 이 서버에도 없는 파일이 " + plain + "개 있습니다"
	case has(replicaLostActivityPrefix):
		return "Files neither the replica nor this server has: " + plain
	case has("server-disk:") && ko:
		return "서버 데이터 디스크가 거의 가득 찼습니다(남은 공간 " + plain + ") — 공간이 생길 때까지 업로드·가져오기·내보내기를 멈춥니다"
	case has("server-disk:"):
		return "The server’s data disk is almost full, with " + plain + " left: uploads, imports and exports are paused until space is freed"
	case has("server-files-disk:") && ko:
		return "파일을 두는 서버 디스크가 거의 가득 찼습니다(남은 공간 " + plain + ") — 공간이 생길 때까지 파일 업로드를 멈춥니다"
	case has("server-files-disk:"):
		return "The disk the server keeps files on is almost full, with " + plain + " left: file uploads are paused until space is freed"
	case has(serverAdministratorActivityPrefix), has(serverOwnerActivityPrefix):
		return serverRoleNoticeHeadline(ko, activityKey, actor)
	case has(accountsUnplacedActivityPrefix) && ko:
		return "조직 사람인지 확인할 계정이 " + plain + "개 있습니다 — 서버 관리 → 사용자에서 선택하세요"
	case has(accountsUnplacedActivityPrefix):
		return "Accounts to confirm as in the organization or outside: " + plain + ". Choose in Server admin → Users"
	case has(undoHeldActivityPrefix) && ko:
		return title + " 이동의 되돌리기가 하루 넘게 막혀 있습니다 — 서버 관리 → 백업에서 계속 기다릴지, 갈라진 채 놓을지 선택하세요"
	case has(undoHeldActivityPrefix):
		return "Reversing the move of " + title + " has been stuck for over a day: choose in Server admin → Backups to keep waiting or let it go split"
	case has("sign-in-return:") && ko:
		return plain + " 로그인 제공자에 서버의 새 리디렉션 URI를 추가해야 합니다 — 그때까지 로그인은 이전 주소를 거칩니다"
	case has("sign-in-return:"):
		return "Login with " + plain + " needs the server’s new redirect URI added at the provider: until then, logins go through the old address"
	}
	return plain
}

// systemNoticeLine is the line under a system notice's headline in words: a
// new address's notice keeps only the names of what of the person's keeps
// the old one, which the line spells out; any other notice's line is its
// own.
func systemNoticeLine(language, activityKey, preview string) string {
	ko := language == accountLanguageKo
	switch {
	case strings.HasPrefix(activityKey, quickAddressChangedActivityPrefix) && ko:
		return "끊긴 것: 옛 주소로 로그인한 기기와 폰, 그 주소로 보낸 초대와 페이지 링크, 외부 에이전트. " +
			"사람들에게 새 주소를 보내고, 비밀번호가 없는 사람에게는 서버 → 사용자에서 기기 코드를 주세요. 에이전트는 다시 연결합니다. " +
			"서버 → 외부에서 접속에서 선택한 고정 주소는 다시 켜도 바뀌지 않습니다."
	case strings.HasPrefix(activityKey, quickAddressChangedActivityPrefix):
		return "Cut off: devices and phones logged in at the old address, invitations and page links sent with it, and outside agents. " +
			"Send people the new address, and a device code from Server → Users to those without a password; agents connect again. " +
			"A fixed address chosen in Server → Access from outside stays the same across restarts."
	case strings.HasPrefix(activityKey, addressCutActivityPrefix) && ko:
		return "끊긴 것: 옛 주소로 로그인한 기기와 폰, 그 주소로 보낸 초대와 페이지 링크, 외부 에이전트. " +
			"사람들에게 새 주소를 보내고, 비밀번호가 없는 사람에게는 서버 → 사용자에서 기기 코드를 주세요. 에이전트는 다시 연결합니다."
	case strings.HasPrefix(activityKey, addressCutActivityPrefix):
		return "Cut off: devices and phones logged in at the old address, invitations and page links sent with it, and outside agents. " +
			"Send people the new address, and a device code from Server → Users to those without a password; agents connect again."
	case strings.HasPrefix(activityKey, takeoverWithoutActivityPrefix) && ko:
		return "옛 주 서버에만 있을 수 있습니다. 그 서버의 데이터 폴더를 지우지 말고, 서버 관리 → 복원 및 옮기기에서 무엇인지 보세요."
	case strings.HasPrefix(activityKey, takeoverWithoutActivityPrefix):
		return "It may be only on the old primary. Don’t delete that server’s data folder, and see what it is in Server admin → Restore and move."
	case strings.HasPrefix(activityKey, takeoverChangesLeftActivityPrefix) && ko:
		return "쓴 사람의 기기가 다시 보낸 것 말고는 이 서버에 없습니다. 서버 관리 → 예비 서버에서 무엇인지 보고, 옛 주 서버를 열어 필요한 것을 복사하세요. 그 서버의 데이터 폴더를 지우지 마세요."
	case strings.HasPrefix(activityKey, takeoverChangesLeftActivityPrefix):
		return "Except for what people’s devices sent again, they aren’t on this server. See what they are in Server admin → Standby server, and open the old primary to copy what you need. Don’t delete that server’s data folder."
	case strings.HasPrefix(activityKey, takeoverUntoldActivityPrefix) && ko:
		return "이전 버전이라 말해 주지 않습니다. 서버 관리 → 복원 및 옮기기에서 서비스마다 언제의 변경까지 왔는지 보세요. 빠진 것이 있으면 옛 주 서버의 데이터 폴더에 있으니 지우지 마세요."
	case strings.HasPrefix(activityKey, takeoverUntoldActivityPrefix):
		return "Its earlier version doesn’t say. See in Server admin → Restore and move how far each service goes. Anything missing is in the old primary’s data folder: don’t delete it."
	case strings.HasPrefix(activityKey, standbyHeldActivityPrefix) && ko:
		return "아직 다 받지 못한 것이 있습니다. 서버 관리 → 예비 서버에서 무엇이 없는지 보고, 있는 것만으로 전환할지 선택하세요."
	case strings.HasPrefix(activityKey, standbyHeldActivityPrefix):
		return "Not everything is here. See what is missing in Server admin → Standby server, and choose whether to take over with what is there."
	case strings.HasPrefix(activityKey, replicaLostActivityPrefix) && ko:
		return "복제본으로 복원하면 이 파일만 빠집니다. 가진 사람이 있으면 다시 업로드하세요."
	case strings.HasPrefix(activityKey, replicaLostActivityPrefix):
		return "A restore from the replica leaves these out. If someone has them, upload them again."
	case strings.HasPrefix(activityKey, accountsUnplacedActivityPrefix) && ko:
		return "페이지를 공유받았거나 조직 밖 사람이 멤버로 넣어서, 조직 사람인지 분명하지 않은 계정입니다."
	case strings.HasPrefix(activityKey, accountsUnplacedActivityPrefix):
		return "A page was shared with these accounts, or someone outside the organization made them members, so it isn’t clear whether they’re in it."
	case strings.HasPrefix(activityKey, startAddressUnreachedActivityPrefix):
		return startAddressUnreachedLine(ko, preview == setupPlatformRailway)
	// The apps that take most of a disk almost full (largestAppsLine).
	case (strings.HasPrefix(activityKey, "server-disk:") || strings.HasPrefix(activityKey, "server-files-disk:")) && preview != "":
		apps, erasable := diskNoticeParts(preview)
		words := []string{}
		if apps != "" && ko {
			words = append(words, "가장 많이 쓰는 앱: "+apps)
		} else if apps != "" {
			words = append(words, "The apps that take most: "+apps)
		}
		if erasable != "" && ko {
			words = append(words, "드라이브에서 영구 삭제한 파일과 지운 공유 드라이브 "+erasable)
		} else if erasable != "" {
			words = append(words, "Files deleted forever and deleted shared drives in Drive "+erasable)
		}
		return strings.Join(words, " · ")
	case strings.HasPrefix(activityKey, appCallsLostActivityPrefix) && ko:
		return "실행하지 못한 호출 " + preview + "개"
	case strings.HasPrefix(activityKey, appCallsLostActivityPrefix):
		return "Calls that never ran: " + preview
	case strings.HasPrefix(activityKey, "app-later-missed:") && ko:
		return "실행하지 않은 일 " + preview + "개"
	case strings.HasPrefix(activityKey, "app-later-missed:"):
		return "Not run: " + preview
	case strings.HasPrefix(activityKey, "app-later-held:") && ko:
		return "멈춰 둔 일 " + preview + "개"
	case strings.HasPrefix(activityKey, "app-later-held:"):
		return "On hold: " + preview
	case strings.HasPrefix(activityKey, "app-mail-low:") && preview != "":
		if ko {
			return "하루 수가 다 차서 보내지 못한 메일: " + preview + "통"
		}
		return "Not sent, as the day’s number is reached: " + preview
	case strings.HasPrefix(activityKey, "app-manage-address:") && preview != "":
		if ko {
			return "넣어 둔 비밀이나 계정이 지워졌습니다. 다시 넣어야 앱이 연결합니다."
		}
		return "The secret or account entered for it was removed. Enter it again so the app can connect."
	case strings.HasPrefix(activityKey, "app-manage-nobody:") && ko:
		return "관리하던 사람의 계정이 없어졌거나 정지되었습니다. 다시 맡거나 다른 사람에게 넘기기 전에는 아무도 앱의 파일을 보지 못합니다."
	case strings.HasPrefix(activityKey, "app-manage-nobody:"):
		return "The accounts of the people who managed it are gone or suspended. No one sees its files until you manage it again or pass it to someone else."
	// A paused automation's line says why, as its list does.
	case strings.HasPrefix(activityKey, databaseAutomationPausedActivityPrefix):
		return databaseAutomationPausedReasonWords(language, preview)
	case strings.HasPrefix(activityKey, "address-changed:"):
		words, cut := []string{}, false
		for _, fix := range strings.Split(preview, ",") {
			if fix = strings.TrimSpace(fix); fix == addressFixCut {
				cut = true
			} else if fix != "" {
				words = append(words, addressFixWords(ko, fix))
			}
		}
		switch {
		case cut && ko:
			return "옛 주소로는 더 이상 리펜에 닿지 않아 새 주소에서 다시 로그인해야 합니다. 새 주소로 고칠 것: " + strings.Join(words, " · ")
		case cut:
			return "The old address no longer reaches Leafen, so log in again at the new one. Update to the new address: " + strings.Join(words, " · ")
		case ko:
			return "로그인은 이어집니다. 새 주소로 고칠 것: " + strings.Join(words, " · ")
		}
		return "You stay logged in. Update to the new address: " + strings.Join(words, " · ")
	}
	return preview
}

// addressFixWords names one of what keeps a server's old address
// (server_address_change_notice.go), as the inbox row does.
func addressFixWords(ko bool, fix string) string {
	words := map[string][2]string{
		addressFixBookmarks:     {"bookmarks", "즐겨찾기·북마크"},
		addressFixNotifications: {"notifications (turn them on again there)", "알림(새 주소에서 다시 켜기)"},
		addressFixPasskeys:      {"passkeys (create new ones there)", "패스키(새 주소에서 새로 만들기)"},
		addressFixSync:          {"sync apps’ server address", "동기화 앱의 서버 주소"},
		addressFixWebhooks:      {"apps’ webhook addresses registered at external services", "외부 서비스에 등록한 앱 웹훅 주소"},
	}[fix]
	switch {
	case words[0] == "":
		return fix
	case ko:
		return words[1]
	}
	return words[0]
}

// startAddressUnreachedLine says where the start settings' address is
// changed: where the server is started, on Railway the service's variables.
func startAddressUnreachedLine(ko, railway bool) string {
	switch {
	case ko && railway:
		return "링크·초대·QR은 서버 시작 설정의 주소(LEAFEN_PUBLIC_URL)로 만들어집니다. Railway 서비스의 Variables에서 지금 여는 주소로 바꾸고 바뀐 것을 배포하세요."
	case ko:
		return "링크·초대·QR은 서버 시작 설정의 주소(LEAFEN_PUBLIC_URL)로 만들어집니다. 서버를 시작하는 곳에서 지금 여는 주소로 바꾸고 서버를 다시 배포하세요."
	case railway:
		return "Links, invitations and QR codes are made with the server’s start settings’ address (LEAFEN_PUBLIC_URL). Change it to the address you open now in the Railway service’s Variables and deploy the change."
	}
	return "Links, invitations and QR codes are made with the server’s start settings’ address (LEAFEN_PUBLIC_URL). Change it to the address you open now where the server is started, and deploy it again."
}
