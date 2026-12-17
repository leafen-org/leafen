package app

import (
	"html"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A mail's unsubscribe link opens a page of Leafen's own look, as its sign-in
// screens are drawn (AuthGate): Leafen's mark and name over a column of 360,
// the step's title and its line, and the step's button full width, in the
// person's light or dark look — not a browser's bare white page, which read
// as broken (2026-12-09). It asks first, so a link scanner that follows the
// link changes nothing; once the mails are off it says so and opens the
// notification settings, where they are turned on again.

// unsubscribePageWords are what one of the pages says.
type unsubscribePageWords struct {
	Title, Line string
	// Button stops the mails (the asking page); Settings opens the
	// notification settings.
	Button, Settings string
}

// notificationEmailUnsubscribePage is one of the pages. The look the person
// chose in Leafen comes from the browser's own keeping of it (lib/theme.ts,
// "leafen:theme"), the system's look while none is kept.
func notificationEmailUnsubscribePage(language string, words unsubscribePageWords, nonce string) string {
	lang := "ko"
	if language != accountLanguageKo {
		lang = "en"
	}
	page := `<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark">` +
		`<title>` + html.EscapeString(words.Title) + ` | Leafen</title>` + appIconLink() +
		`<script nonce="` + nonce + `">try{const p=localStorage.getItem("leafen:theme")||"system";` +
		`document.documentElement.dataset.theme=p==="dark"||(p==="system"&&matchMedia("(prefers-color-scheme: dark)").matches)?"dark":"light"}catch{}</script>` +
		`<style nonce="` + nonce + `">` + notificationEmailUnsubscribeStyle + `</style></head><body><main>` +
		`<div class="brand"><img src="/icon-96.png" alt="" width="48" height="48"><h1>Leafen</h1></div>` +
		`<div class="step"><strong>` + html.EscapeString(words.Title) + `</strong>`
	if words.Line != "" {
		page += `<p>` + html.EscapeString(words.Line) + `</p>`
	}
	page += `</div>`
	if words.Button != "" {
		page += `<form method="post"><button class="primary" type="submit">` + html.EscapeString(words.Button) + `</button></form>`
	}
	if words.Settings != "" {
		class := "primary"
		if words.Button != "" {
			class = "quiet"
		}
		page += `<a class="` + class + `" href="` + pagesSettingsAddress("section=notifications") + `">` + html.EscapeString(words.Settings) + `</a>`
	}
	return page + `</main></body></html>`
}

// notificationEmailUnsubscribeStyle is the sign-in screen's look: its
// colours, light and dark (globals.css), its column and its button.
const notificationEmailUnsubscribeStyle = `:root{--bg:#ffffff;--ink:#2c2c2b;--muted:#7d7a75;--hover:rgba(33,27,23,.05)}` +
	`:root[data-theme="dark"]{--bg:#191919;--ink:#f0efed;--muted:#ada9a3;--hover:rgba(255,255,255,.055)}` +
	`@media (prefers-color-scheme:dark){:root:not([data-theme]){--bg:#191919;--ink:#f0efed;--muted:#ada9a3;--hover:rgba(255,255,255,.055)}}` +
	`body{margin:0;background:var(--bg);color:var(--ink);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI Variable Display","Segoe UI",` +
	`"Apple SD Gothic Neo","Noto Sans KR",Helvetica,Arial,sans-serif}` +
	`main{box-sizing:border-box;width:min(100%,408px);margin:0 auto;padding:max(24px,12vh) 24px 24px;display:grid;gap:10px}` +
	`main:lang(ko){word-break:keep-all}` +
	`.brand{display:flex;align-items:center;justify-content:center;gap:12px;margin-bottom:24px;direction:ltr}` +
	`.brand img{width:48px;height:48px;object-fit:contain}` +
	`.brand h1{margin:0;font-size:22px;line-height:1.15;font-weight:650}` +
	`.step{display:grid;gap:8px;margin-bottom:8px;text-align:center}` +
	`.step strong{font-size:20px;line-height:26px;font-weight:600}` +
	`.step p{margin:0;color:var(--muted)}` +
	`form{margin:0}` +
	`.primary,.quiet{box-sizing:border-box;display:flex;align-items:center;justify-content:center;width:100%;min-height:40px;` +
	`border:0;border-radius:6px;font:inherit;font-weight:550;text-decoration:none;cursor:pointer}` +
	`.primary{background:var(--ink);color:var(--bg)}` +
	`.quiet{min-height:32px;background:none;color:var(--muted)}` +
	`.quiet:hover{color:var(--ink)}`

func notificationEmailUnsubscribeResponse(event *core.RequestEvent, status int, language string, words unsubscribePageWords) error {
	nonce := security.RandomString(24)
	header := event.Response.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Content-Security-Policy", "default-src 'none'; "+appIconPolicy+"; style-src 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+
		"'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	return event.HTML(status, notificationEmailUnsubscribePage(language, words, nonce))
}

// notificationEmailUnsubscribeSettingsWords names the way to the
// notification settings.
func notificationEmailUnsubscribeSettingsWords(language string) string {
	if language == accountLanguageKo {
		return "알림 설정 열기"
	}
	return "Open notification settings"
}

// notificationEmailUnsubscribeLanguage is the account's language for its
// unsubscribe pages, or the language the request asks for when the account
// cannot be read.
func notificationEmailUnsubscribeLanguage(event *core.RequestEvent, userID string) string {
	language, err := serverTextLanguage(event.App, userID, event.Request)
	// dropped read: words' language only; unread, the request's is used
	if err != nil {
		return requestTextLanguageIn(event.App, event.Request)
	}
	return language
}

// notificationEmailUnsubscribeInvalid answers a link that names no account
// in the language the request asks for; a call, which no email's link is,
// hears it as the API's error (api_page_refusals.go).
func notificationEmailUnsubscribeInvalid(event *core.RequestEvent) error {
	language := requestTextLanguageIn(event.App, event.Request)
	title := "이 링크를 사용할 수 없습니다."
	if language != accountLanguageKo {
		title = "This link cannot be used."
	}
	return apiPageRefusal(event, http.StatusNotFound, errorCodeNotificationEmailLinkNotFound, notificationEmailUnsubscribeCallWords, func() error {
		return notificationEmailUnsubscribeResponse(event, http.StatusNotFound, language, unsubscribePageWords{
			Title: title, Settings: notificationEmailUnsubscribeSettingsWords(language),
		})
	}, apiErrorField{Name: "?token", Problem: "not one of an email Leafen sent"})
}

const (
	errorCodeNotificationEmailLinkNotFound = "LEAFEN_NOTIFICATION_EMAIL_LINK_NOT_FOUND"
	notificationEmailUnsubscribeCallWords  = "Check token: that unsubscribe link isn't one of an email Leafen sent. This is the page " +
		"an activity email's link opens; PATCH /account/notifications with emailActivity false stops the person's activity emails."
)

// notificationEmailUnsubscribeLabel names the emails an unsubscribe link
// stops: activity emails, or one of the digests.
func notificationEmailUnsubscribeLabel(request *http.Request, language string) string {
	kind := request.URL.Query().Get("kind")
	switch {
	case language == accountLanguageKo && kind == notificationDigestPageUpdates:
		return "페이지 업데이트 이메일"
	case language == accountLanguageKo && kind == notificationDigestWorkspace:
		return "워크스페이스 요약 이메일"
	case language == accountLanguageKo:
		return "활동 이메일"
	case kind == notificationDigestPageUpdates:
		return "page update emails"
	case kind == notificationDigestWorkspace:
		return "workspace digest emails"
	default:
		return "activity emails"
	}
}

// confirmNotificationEmailUnsubscribe only asks; a link scanner that follows
// the email link changes nothing.
func confirmNotificationEmailUnsubscribe(event *core.RequestEvent) error {
	userID, valid, err := notificationEmailUnsubscribeUser(event.App, event.Request)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed, "Couldn’t load the notification settings.", err)
	}
	if !valid {
		return notificationEmailUnsubscribeInvalid(event)
	}
	language := notificationEmailUnsubscribeLanguage(event, userID)
	words := unsubscribePageWords{
		Title:  notificationEmailUnsubscribeLabel(event.Request, language) + "을 더 받지 않을까요?",
		Line:   "설정 → 알림에서 언제든 다시 켤 수 있습니다.",
		Button: "이메일 받지 않기", Settings: notificationEmailUnsubscribeSettingsWords(language),
	}
	if language != accountLanguageKo {
		words = unsubscribePageWords{
			Title:  "Stop Leafen " + notificationEmailUnsubscribeLabel(event.Request, language) + "?",
			Line:   "You can turn them back on any time in Settings → Notifications.",
			Button: "Stop emails", Settings: notificationEmailUnsubscribeSettingsWords(language),
		}
	}
	return notificationEmailUnsubscribeResponse(event, http.StatusOK, language, words)
}

// unsubscribeNotificationEmail turns activity emails off, from the confirm
// page or a mail client's one-click unsubscribe.
func unsubscribeNotificationEmail(event *core.RequestEvent) error {
	userID, valid, err := notificationEmailUnsubscribeUser(event.App, event.Request)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed, "Couldn’t save the notification settings.", err)
	}
	if !valid {
		return notificationEmailUnsubscribeInvalid(event)
	}
	off := false
	input := notificationSettingsInput{EmailActivity: &off}
	switch event.Request.URL.Query().Get("kind") {
	case notificationDigestPageUpdates:
		input = notificationSettingsInput{EmailPageUpdates: &off}
	case notificationDigestWorkspace:
		input = notificationSettingsInput{EmailDigest: &off}
	}
	if _, err := saveNotificationSettings(event.App, userID, input, time.Now().UTC()); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed, "Couldn’t save the notification settings.", err)
	}
	language := notificationEmailUnsubscribeLanguage(event, userID)
	words := unsubscribePageWords{
		Title:    notificationEmailUnsubscribeLabel(event.Request, language) + "을 더 보내지 않습니다.",
		Line:     "설정 → 알림에서 다시 켤 수 있습니다.",
		Settings: notificationEmailUnsubscribeSettingsWords(language),
	}
	if language != accountLanguageKo {
		words = unsubscribePageWords{
			Title:    "Leafen " + notificationEmailUnsubscribeLabel(event.Request, language) + " are off.",
			Line:     "Turn them back on in Settings → Notifications.",
			Settings: notificationEmailUnsubscribeSettingsWords(language),
		}
	}
	return notificationEmailUnsubscribeResponse(event, http.StatusOK, language, words)
}
