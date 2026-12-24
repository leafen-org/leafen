package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A request to bring someone onto a page whom only the workspace's owners
// may let in — a guest where only owners invite them, a restricted member
// the policy wants an owner's approval for (requestGuestInvite) — reaches
// those owners in their inbox and by mail, as a member's request to add
// someone does (access_request_member_notices.go): the owner's inbox shows
// "〈사람〉님이 다음 페이지에 사용 권한을 요청함 〈페이지〉" over "〈주소〉님의
// 사용 권한을 요청했습니다." with 승인, 거부 and 모두 보기 — before, only Settings › 요청
// showed it. Its key tells it from a member's request
// ("access-request:guest:<id>"); it names the workspace where a page would
// be, as the owners decide it there whether or not they open the page, the
// page's title as its title and the one asked for as its line, and opens
// Settings › 요청. An owner who may not open the page — a member's private
// one — is never told its title: their notice keeps a page closed to them
// (guestRequestNoticeTitle), which their inbox and agent say "사용 권한
// 없음" and their mail, push and Settings › 요청 call a page
// (accessRequestPageNamedTo, accessRequestHeadline). What the one asking wrote goes to the one
// invited once approved, not to the owners.

// guestRequestActivityPrefix begins a guest request's notice key, the
// request's own key after it.
const guestRequestActivityPrefix = accessRequestActivityPrefix + "guest:"

// askGuestInvite keeps a guest's request, one waiting for the same widened
// (upsertAccessRequest), and tells the owners of a new one.
func askGuestInvite(app core.App, page *core.Record, request storedAccessRequest) (storedAccessRequest, error) {
	stored, fresh, err := upsertAccessRequest(app, request)
	if err != nil || !fresh {
		return stored, err
	}
	return stored, notifyGuestInviteRequest(app, page, stored)
}

// notifyGuestInviteRequest tells the workspace's owners, but the one asking,
// of a request to bring someone onto the page, or to a database of it.
func notifyGuestInviteRequest(app core.App, page *core.Record, request storedAccessRequest) error {
	label, err := guestRequestLabel(app, request)
	if err != nil {
		return err
	}
	if page == nil {
		if page, err = app.FindRecordById(pagesCollection, request.PageID); err != nil {
			return err
		}
	}
	return notifyRequestDeciders(app, request, guestRequestActivityPrefix+request.ID, func(owner string) (string, error) {
		title := page.GetString("title")
		// One for a database alone is named by it, as its share window asked.
		if request.ContainerID != "" {
			names, err := databaseContainerNamesFor(app, readerCloser(app, owner), []string{request.ContainerID})
			if err != nil {
				return "", err
			}
			title = names[request.ContainerID].Title
		}
		return guestRequestNoticeTitle(app, request, title, owner)
	}, label)
}

// guestRequestNoticeTitle is the title of a guest request's notice to one
// of the owners: the page's while they may open it, else one closed mark —
// no title of a page they may not open is kept for them.
func guestRequestNoticeTitle(app core.App, request storedAccessRequest, title, owner string) (string, error) {
	named, err := accessRequestPageNamedTo(app, request, owner)
	if err != nil || named {
		return title, err
	}
	return string(closedMentionMark), nil
}

// guestRequestLabel is who a guest's request asks for, as the owners know
// them: an address as typed, an account by its address, else its name.
func guestRequestLabel(app core.App, request storedAccessRequest) (string, error) {
	if request.PrincipalType != publicMutationPrincipalUser {
		return request.PrincipalID, nil
	}
	user, err := app.FindRecordById("users", request.PrincipalID)
	if err != nil {
		return "", err
	}
	if email := strings.TrimSpace(user.Email()); email != "" {
		return email, nil
	}
	return strings.TrimSpace(user.GetString("name")), nil
}

// guestRequestNotice says whether a notice is of a guest's request.
func guestRequestNotice(kind, activityKey string) bool {
	return kind == "access_request" && strings.HasPrefix(activityKey, guestRequestActivityPrefix)
}

// accessRequestNoticeTitle is an access request notice's title in words,
// where its words aren't its title as kept: a guest's request for a page
// closed to its reader (guestRequestNoticeTitle) "사용 권한 없음", where an
// agent reads its place, as its inbox row says it; its sentence names no
// page (accessRequestHeadline).
func accessRequestNoticeTitle(language, kind, activityKey, title string) (string, bool) {
	if guestRequestNotice(kind, activityKey) && title == string(closedMentionMark) {
		return closedMentionLabel(language), true
	}
	return "", false
}

// accessRequestHeadline is a request for a page in words, in its mail, push,
// Slack message and desktop notice and to an agent, as Settings › 요청 says
// it: "〈사람〉님이 “〈페이지〉” 사용 권한을 요청했습니다", "… requested access to
// “…”". A page closed to its reader, which no title names, is a page there —
// "〈사람〉님이 페이지 사용 권한을 요청했습니다", "… requested access to a page" —
// not its closed mark read as a title.
func accessRequestHeadline(language, actor string, item storedNotificationEmailItem) string {
	_, closed := accessRequestNoticeTitle(language, item.Kind, item.ActivityKey, item.Title)
	switch {
	case closed && language == accountLanguageKo:
		return koreanNoticeSubject(actor) + " 페이지 사용 권한을 요청했습니다"
	case closed:
		return actor + " requested access to a page"
	}
	title := quotedEmailTitle(language, notificationEmailTitle(language, item))
	if language == accountLanguageKo {
		return koreanNoticeSubject(actor) + " " + title + " 사용 권한을 요청했습니다"
	}
	return actor + " requested access to " + title
}

// accessRequestNoticeLine is the line under an access request's notice, as
// its inbox row shows it, in mail and to an agent alike: a guest's names who
// it asks for, a member's request to add someone says its reason, and a
// page's says only whether it asks to edit, its role being all it holds.
func accessRequestNoticeLine(language, activityKey, pageID, preview string) string {
	switch {
	case guestRequestNotice("access_request", activityKey) && language == accountLanguageKo:
		return preview + "님의 사용 권한을 요청했습니다."
	case guestRequestNotice("access_request", activityKey):
		return "Requested access for " + preview
	case strings.HasPrefix(pageID, workspaceNoticePagePrefix):
		return preview
	case preview != "edit":
		return ""
	case language == accountLanguageKo:
		return "편집 권한을 요청했습니다."
	}
	return "Requested edit access"
}
