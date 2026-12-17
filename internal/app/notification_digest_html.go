package app

import (
	"html"
	"leafen.org/leafen/internal/delivery"
	"net/url"
	"strconv"
)

// A digest's page is laid out so: the digest's name as its heading, a grey
// line
// saying what it holds, a blue button to the server, and each page under it
// — its name in bold, a link to it, and in grey who changed it or how many
// read it.

// notificationDigestShown is what a digest lists: a page updates digest
// given more pages than it lists, the last changed of them, and that there
// are more (collectPageUpdateDigest).
func notificationDigestShown(kind string, items []notificationDigestItem) ([]notificationDigestItem, bool) {
	if kind == notificationDigestPageUpdates && len(items) > notificationDigestItemLimit {
		return items[:notificationDigestItemLimit], true
	}
	return items, false
}

// notificationDigestMoreWords says a page updates digest lists only the
// pages changed last, not every one: how many others changed in all isn't
// counted, so no count stands for it.
func notificationDigestMoreWords(language string) string {
	if language == accountLanguageKo {
		return "팔로우하거나 만든 페이지 중 다른 사람이 바꾼 페이지가 " + strconv.Itoa(notificationDigestItemLimit) +
			"개를 넘습니다. 가장 최근에 바뀐 " + strconv.Itoa(notificationDigestItemLimit) + "개입니다."
	}
	return "Others changed more than " + strconv.Itoa(notificationDigestItemLimit) + " pages you follow or made; here are the " +
		strconv.Itoa(notificationDigestItemLimit) + " changed last."
}

// notificationDigestBody is the column of a digest's page.
func notificationDigestBody(
	language, kind, heading string, items []notificationDigestItem, more bool, editors map[string]string, origin string,
) string {
	korean := language == accountLanguageKo
	lead := strconv.Itoa(len(items)) + " pages you follow or made were changed by others."
	switch {
	case more:
		lead = notificationDigestMoreWords(language)
	case kind == notificationDigestWorkspace && korean:
		lead = "지난 한 주 동안 멤버가 가장 많이 읽은 페이지입니다."
	case kind == notificationDigestWorkspace:
		lead = "The pages members read most over the last week."
	case korean:
		lead = "팔로우하거나 만든 페이지 " + strconv.Itoa(len(items)) + "개를 다른 사람이 바꿨습니다."
	}
	body := `<div style="font-size:24px;line-height:32px;font-weight:700">` + html.EscapeString(heading) + `</div>` +
		`<div style="margin-top:8px;font-size:16px;line-height:24px;color:` + delivery.MailMuted + `">` + html.EscapeString(lead) + `</div>`
	if origin != "" {
		label := "Go to Leafen"
		if korean {
			label = "리펜으로 이동"
		}
		body += delivery.MailButton(delivery.MailAction{Label: label, URL: origin})
	}
	for _, item := range items {
		title := notificationEmailLine(closedMentionsInTitle(item.Title, language), notificationEmailTitleRunes)
		if title == "" {
			title = untitledNotificationPageTitleOf(language, item.NameKind)
		}
		name := html.EscapeString(title)
		if origin != "" {
			name = `<a href="` + html.EscapeString(origin+pagesPagePath(url.PathEscape(item.PageID))) + `" style="color:` + delivery.MailInk +
				`;text-decoration:underline">` + name + `</a>`
		}
		said := notificationDigestItemWords(language, kind, item, editors)
		body += `<div style="margin-top:28px;font-size:18px;line-height:26px;font-weight:600">📄 ` + name + `</div>` +
			`<div style="margin-top:4px;font-size:14px;line-height:20px;color:` + delivery.MailFaint + `">` + html.EscapeString(said) + `</div>`
	}
	return body
}

// notificationDigestItemWords says what a digest's page is there for: who
// changed it, or how many members read it.
func notificationDigestItemWords(language, kind string, item notificationDigestItem, editors map[string]string) string {
	editor := notificationEmailActor(language, editors, item.Editor)
	switch {
	case kind == notificationDigestWorkspace && language == accountLanguageKo:
		return "멤버 " + strconv.Itoa(item.Views) + "명이 읽음"
	case kind == notificationDigestWorkspace:
		return "read by " + strconv.Itoa(item.Views) + " members"
	case language == accountLanguageKo:
		return koreanNoticeSubject(editor) + " 편집함"
	}
	return "edited by " + editor
}
