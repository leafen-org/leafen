package app

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/delivery"
)

// A mail's unsubscribe link opens a page that asks first (delivery.StopPage);
// once the mails are off it says so and opens the notification settings, where
// they are turned on again.

// unsubscribePageWords are what one of the pages says.
type unsubscribePageWords struct {
	Title, Line string
	// Button stops the mails (the asking page); Settings opens the
	// notification settings.
	Button, Settings string
}

// notificationEmailUnsubscribePage is one of the pages (delivery.StopPage).
func notificationEmailUnsubscribePage(language string, words unsubscribePageWords, nonce string) string {
	page := delivery.StopPage{Language: language, Title: words.Title, Line: words.Line, Button: words.Button, Icon: appIconLink()}
	if words.Settings != "" {
		page.Link = delivery.MailAction{Label: words.Settings, URL: pagesSettingsAddress("section=notifications")}
	}
	return page.HTML(nonce)
}

func notificationEmailUnsubscribeResponse(event *core.RequestEvent, status int, language string, words unsubscribePageWords) error {
	nonce := security.RandomString(24)
	header := event.Response.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Content-Security-Policy", delivery.StopPagePolicy(nonce))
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
