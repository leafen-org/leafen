package app

import (
	"html"
	"leafen.org/leafen/internal/delivery"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// A notice's mail says: its subject "〈사람〉님이 〈page〉에서
// 나를 멘션했습니다." or "…에 댓글을 달았습니다." — the page's name bare,
// with a full stop — and in its page, for each notice, the sender's first
// letter in a ring, that sentence with the sender's name in bold and the
// page's name a link to the place it happened, the time on the reader's
// clock in grey, the comment's writer in grey over its words, and, for the
// one notice, a wide blue "페이지로 이동".

// notificationEmailSentence is the sentence a notice's mail says it in:
// its own for a mention or a comment in Korean, the notice's headline for
// the rest.
func notificationEmailSentence(language string, item storedNotificationEmailItem, actor string) string {
	if language != accountLanguageKo || item.Suggestion != nil {
		return notificationEmailHeadline(language, item, actor)
	}
	switch item.Kind {
	case "mention":
		return koreanNoticeSubject(actor) + " " + notificationEmailTitle(language, item) + "에서 나를 멘션했습니다."
	case "comment":
		return koreanNoticeSubject(actor) + " " + notificationEmailTitle(language, item) + "에 댓글을 달았습니다."
	}
	return notificationEmailHeadline(language, item, actor)
}

// notificationEmailPreview is the words a notice is about, as its mail
// shows them under its sentence: Leafen's own notice whose line is names
// spelled out, an invitation's message whole and between quotation marks,
// lines apart by "\n".
func notificationEmailPreview(language string, item storedNotificationEmailItem) string {
	if item.Kind == "invite" {
		message := strings.ReplaceAll(strings.ReplaceAll(item.Preview, "\r\n", "\n"), "\r", "\n")
		return inviteMessageQuoted(item.Kind, message)
	}
	if line := systemNoticeLine(language, item.ActivityKey, item.Preview); item.Kind == "system" && line != item.Preview {
		return line
	}
	// An access request's line in words, as its inbox row says it, not the role it keeps.
	if item.Kind == "access_request" {
		return notificationEmailLine(accessRequestNoticeLine(language, item.ActivityKey, item.PageID, item.Preview), notificationEmailPreviewRunes)
	}
	return notificationEmailLine(item.Preview, notificationEmailPreviewRunes)
}

// notificationEmailAgainLine is what a deadline's mail adds: that Leafen
// tells again until it is acknowledged.
func notificationEmailAgainLine(language string, item storedNotificationEmailItem) string {
	switch {
	case !strings.HasPrefix(item.ActivityKey, deadlineActivityPrefix):
		return ""
	case language == accountLanguageKo:
		return "리펜에서 [확인]을 누를 때까지 다시 알립니다."
	}
	return "Leafen tells you again until you press Acknowledge there."
}

// notificationEmailSettingsLabel names the link to the notification settings.
func notificationEmailSettingsLabel(language string) string {
	if language == accountLanguageKo {
		return "이메일 알림 설정"
	}
	return "Email notification settings"
}

// notificationEmailAction is the button of a mail of one notice: to its page,
// or the place in Leafen it opens. Several notices link their places in
// their sentences instead, and a server whose address no one else opens has
// none.
func notificationEmailAction(language string, items []storedNotificationEmailItem, origin string) delivery.MailAction {
	if len(items) != 1 || origin == "" || !strings.HasPrefix(items[0].Target, "/") {
		return delivery.MailAction{}
	}
	label := "Open in Leafen"
	_, page := pagesPageAt(items[0].Target)
	switch {
	case page && language == accountLanguageKo:
		label = "페이지로 이동"
	case page:
		label = "Go to page"
	case language == accountLanguageKo:
		label = "리펜에서 열기"
	}
	return delivery.MailAction{Label: label, URL: origin + pagesAddressOf(items[0].Target)}
}

// notificationEmailBody is the column of a notice mail's page: a block for
// each notice.
func notificationEmailBody(
	language string, items []storedNotificationEmailItem, actors map[string]string, origin string, location *time.Location,
) string {
	var body strings.Builder
	for index, item := range items {
		actor := notificationEmailItemActor(language, actors, item)
		link := ""
		if origin != "" && strings.HasPrefix(item.Target, "/") {
			link = origin + pagesAddressOf(item.Target)
		}
		gap := ""
		if index > 0 {
			gap = "margin-top:32px;"
		}
		body.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="` + gap + `"><tr>` +
			`<td width="28" valign="top"><div style="width:26px;height:26px;border:1px solid ` + delivery.MailInk + `;border-radius:50%;` +
			`font-size:14px;line-height:26px;text-align:center;color:` + delivery.MailInk + `">` + html.EscapeString(mailInitial(actor)) +
			`</div></td><td width="10"></td><td valign="top">`)
		body.WriteString(`<div style="font-size:16px;line-height:24px">` +
			markNoticeSentence(notificationEmailSentence(language, item, actor), actor, notificationEmailTitle(language, item), link) + `</div>`)
		if moment := notificationEmailTime(language, item.OccurredAt, location); moment != "" {
			body.WriteString(`<div style="margin-top:2px;font-size:14px;line-height:20px;color:` + delivery.MailFaint + `">` + moment + `</div>`)
		}
		if preview := notificationEmailPreview(language, item); preview != "" {
			body.WriteString(`<div style="margin-top:16px">`)
			if notificationFromComment(item.Kind, item.CommentID) {
				body.WriteString(`<div style="font-size:14px;line-height:20px;color:` + delivery.MailFaint + `">` + html.EscapeString(actor) + `</div>`)
			}
			body.WriteString(`<div style="font-size:16px;line-height:24px;color:` + delivery.MailInk + `">` +
				notificationEmailPreviewHTML(item, preview) + `</div></div>`)
		}
		if again := notificationEmailAgainLine(language, item); again != "" {
			body.WriteString(`<div style="margin-top:8px;font-size:14px;line-height:20px;color:` + delivery.MailMuted + `">` + html.EscapeString(again) + `</div>`)
		}
		body.WriteString(`</td></tr></table>`)
	}
	return body.String()
}

// markNoticeSentence is a notice's sentence on its mail's page: the sender's
// name that begins it in bold, the name of what it is about in bold too and,
// with an address, a link to the place it happened — its quotation marks
// left out, as the bold sets it apart.
func markNoticeSentence(sentence, actor, title, link string) string {
	head, rest := "", sentence
	if actor != "" && strings.HasPrefix(rest, actor) {
		head, rest = `<strong style="font-weight:600">`+html.EscapeString(actor)+`</strong>`, rest[len(actor):]
	}
	if title == "" {
		return head + html.EscapeString(rest)
	}
	at, width := strings.Index(rest, "“"+title+"”"), len("“"+title+"”")
	if at < 0 {
		at, width = strings.Index(rest, title), len(title)
	}
	if at < 0 {
		return head + html.EscapeString(rest)
	}
	name := `<strong style="font-weight:600">` + html.EscapeString(title) + `</strong>`
	if link != "" {
		name = `<a href="` + html.EscapeString(link) + `" style="color:` + delivery.MailInk + `;font-weight:600;text-decoration:underline">` +
			html.EscapeString(title) + `</a>`
	}
	return head + html.EscapeString(rest[:at]) + name + html.EscapeString(rest[at+width:])
}

// notificationEmailTime is when a notice happened, on its reader's clock:
// "2026년 11월 7일 오전 11:39".
func notificationEmailTime(language string, at int64, location *time.Location) string {
	if at <= 0 {
		return ""
	}
	local := time.UnixMilli(at).In(location)
	if language != accountLanguageKo {
		return local.Format("January 2, 2006 3:04 PM")
	}
	meridiem := "오전"
	if local.Hour() >= 12 {
		meridiem = "오후"
	}
	return local.Format("2006년 1월 2일 ") + meridiem + " " + strconv.Itoa((local.Hour()+11)%12+1) + local.Format(":04")
}

// mailInitial is the first letter of a name, in capitals, for its ring.
func mailInitial(name string) string {
	for _, letter := range strings.TrimSpace(name) {
		return string(unicode.ToUpper(letter))
	}
	return "?"
}
