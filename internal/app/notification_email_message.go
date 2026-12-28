package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/tryapps"
)

const (
	notificationEmailTitleRunes   = 120
	notificationEmailPreviewRunes = 200
)

// configuredPublicOrigin is the server's public address, which emails,
// invitations, shares and agents' connections use: the address the
// administrator wrote first while no way out is chosen
// (server_tunnel_start_address.go), then the chosen way's (a tunnel of their
// own before a quick one, as only one runs). Without either an email carries
// no links and the others fall back to the address a request came to.
func configuredPublicOrigin() string {
	if written := standingStartAddress(); written != "" {
		return written
	}
	return chosenServerOrigin()
}

// othersLinkOrigin is the public address as links other people open carry it
// — mails, invitations, Slack messages: none where it is only this computer's
// (LEAFEN_PUBLIC_URL=http://127.0.0.1…), which no one else opens, so such a
// message says what one sent with no address says (2026-11-22). A home or
// office network's address stays: people there open it.
func othersLinkOrigin() string {
	origin := configuredPublicOrigin()
	if tryapps.Here() != nil {
		// Where apps are tried no one else opens anything: whoever does reads the mail there, links and all.
		return origin
	}
	if parsed, err := url.Parse(origin); err == nil && mcpLoopbackHost(parsed.Host) {
		return ""
	}
	return origin
}

// handOnOrigin is the address of a link someone makes with a request to hand
// on (account.Checks.HandOnOrigin): others' (othersLinkOrigin), else the one
// they made it at, "" where that is this computer's alone.
func handOnOrigin(request *http.Request) string {
	if origin := othersLinkOrigin(); origin != "" {
		return origin
	}
	origin, err := requestArrivalOrigin(request)
	if err != nil {
		return "" // An address that names no place opens nothing either.
	}
	if parsed, err := url.Parse(origin); err != nil || mcpLoopbackHost(parsed.Host) {
		return ""
	}
	return origin
}

// configuredServerAddress is the public address the administrator wrote
// (LEAFEN_PUBLIC_URL), if they did.
func configuredServerAddress() string {
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("LEAFEN_PUBLIC_URL")), "/")
	parsed, err := url.Parse(raw)
	if err != nil || raw == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" ||
		parsed.Fragment != "" {
		return ""
	}
	return parsed.String()
}

func notificationEmailLine(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return value
}

func notificationEmailActor(language string, actors map[string]string, actorID string) string {
	if name := notificationEmailLine(actors[actorID], 80); name != "" {
		return name
	}
	if language == accountLanguageKo {
		return koreanUnnamedActor
	}
	return "Someone"
}

// koreanUnnamedActor names, in a Korean notice, someone Leafen can't name.
const koreanUnnamedActor = "누군가"

// koreanNoticeSubject is a notice's actor as the subject of its Korean line,
// as the inbox says it (koreanActorSubject on screen): "〈name〉님이", and
// one Leafen can't name "누군가가".
func koreanNoticeSubject(actor string) string {
	if actor == "" || actor == koreanUnnamedActor {
		return koreanUnnamedActor + "가"
	}
	return actor + "님이"
}

// untitledNotificationPageTitle names an untitled page in a message as the
// app names it on screen ("새 페이지", "New page").
func untitledNotificationPageTitle(language string) string {
	if language == accountLanguageKo {
		return "새 페이지"
	}
	return "New page"
}

// quotedEmailTitle sets a page's, a teamspace's or an app's name apart from
// the sentence around it (2026-10-16: "운영 관리자님의 워크스페이스에 있는
// 시작하기에 회원님을" ran together), and names an untitled one in the
// reader's language as a page; a caller naming something else gives its own
// untitled name (quotedEmailWorkspaceName, untitledNotificationPageTitleOf).
func quotedEmailTitle(language string, title string) string {
	if title == "" {
		title = untitledNotificationPageTitle(language)
	}
	return "“" + title + "”"
}

// quotedEmailWorkspaceName sets a workspace's name apart as quotedEmailTitle
// does, an unnamed one as the app calls it on screen ("제목 없는 워크스페이스",
// "Untitled workspace"), not as a page.
func quotedEmailWorkspaceName(language string, name string) string {
	if name != "" {
		return quotedEmailTitle(language, name)
	}
	if language == accountLanguageKo {
		return quotedEmailTitle(language, "제목 없는 워크스페이스")
	}
	return quotedEmailTitle(language, "Untitled workspace")
}

// untitledNotificationPageTitleOf names an untitled page in a message by its
// kind, as the app names it (web/src/lib/pageTitle.ts
// untitledPageDisplayTitle): a full-page database "새 데이터베이스", one of
// several sources by them ("A 및 B"), or by the one of them its reader may
// know, a view block's page "제목 없음", else a page.
func untitledNotificationPageTitleOf(language string, kind pageNameKind) string {
	switch {
	case kind.Kind == pageKindDatabase && !kind.ViewBlock && len(kind.SourceTitles) > 0:
		return untitledDatabaseSourcesNameIn(language, kind.SourceTitles)
	case kind.Kind == pageKindDatabase && kind.ViewBlock && language == accountLanguageKo:
		return "제목 없음"
	case kind.Kind == pageKindDatabase && kind.ViewBlock:
		return "Untitled"
	case kind.Kind == pageKindDatabase && language == accountLanguageKo:
		return "새 데이터베이스"
	case kind.Kind == pageKindDatabase:
		return "New database"
	}
	return untitledNotificationPageTitle(language)
}

// notificationEmailTitle is the name of what a notice is about as its words
// say it, a database page's title naming a page closed to its reader
// "@찾을 수 없음" (notification_reader_mentions.go), an untitled one by its
// kind, and a request's page closed to its reader "사용 권한 없음"
// (accessRequestNoticeTitle).
func notificationEmailTitle(language string, item storedNotificationEmailItem) string {
	if said, closed := accessRequestNoticeTitle(language, item.Kind, item.ActivityKey, item.Title); closed {
		return said
	}
	plain := notificationEmailLine(closedMentionsInTitle(item.Title, language), notificationEmailTitleRunes)
	if plain == "" && noticeNamesItsItem(item.ActivityKey) {
		plain = untitledNotificationPageTitleOf(language, item.NameKind)
	}
	if plain == "" {
		plain = strings.Trim(quotedEmailTitle(language, plain), "“”")
	}
	return plain
}

// notificationEmailHeadline is a notice's headline in words.
func notificationEmailHeadline(language string, item storedNotificationEmailItem, actor string) string {
	if said, ok := noticeSaidOf(item.PreviewSpans); ok {
		item.Title = said.titleIn(language, item.Title)
	}
	plain := notificationEmailTitle(language, item)
	title := quotedEmailTitle(language, plain)
	switch {
	// A suggested edit's notice says so (suggestion_thread_words.go).
	case item.Suggestion != nil && (item.Kind == "comment" || item.Kind == "mention"):
		return suggestionNoticeHeadline(language, actor, title)
	case memberAddRequestNotice(item):
		return memberAddRequestHeadline(language, actor, plain)
	case item.Kind == "system":
		return systemNoticeHeadline(language, item.ActivityKey, systemNoticeSubject{Actor: actor, Quoted: title, Plain: plain, Name: item.Title})
	case language == accountLanguageKo && item.Kind == "mention":
		return koreanNoticeSubject(actor) + " " + title + "에서 회원님을 멘션했습니다"
	case language == accountLanguageKo && item.Kind == "page_edit":
		return koreanNoticeSubject(actor) + " " + title + " 페이지를 업데이트했습니다"
	case language == accountLanguageKo && item.Kind == "reminder":
		return "리마인더: " + plain
	case language == accountLanguageKo && item.Kind == "invite":
		return koreanNoticeSubject(actor) + " " + title + "에 회원님을 초대했습니다"
	case item.Kind == "access_request":
		return accessRequestHeadline(language, actor, item)
	case item.Kind == "invite":
		return actor + " invited you to " + title
	case item.Kind == "page_edit":
		return actor + " updated " + title
	case item.Kind == "reminder":
		return "Reminder: " + plain
	case language == accountLanguageKo:
		return koreanNoticeSubject(actor) + " " + title + "에 댓글을 남겼습니다"
	case item.Kind == "mention":
		return actor + " mentioned you in " + title
	default:
		return actor + " commented in " + title
	}
}

// buildNotificationEmail writes a person's notifications' mail
// (notificationEmailMail) from the administrator's sender.
func buildNotificationEmail(
	settings storedAdministratorSettings,
	recipient string,
	language string,
	items []storedNotificationEmailItem,
	actors map[string]string,
	origin string,
	unsubscribe string,
	clock ...*time.Location,
) []byte {
	return writeLeafenMail(settings, recipient, notificationEmailMail(language, items, actors, origin, unsubscribe, clock...))
}

// notificationEmailMail is one mail for a person's notifications — its
// subject, the one notice's sentence (several, how many) — as plain text
// and as a page (notification_email_html.go), with a one-click unsubscribe
// when the server has a public address. Times are on the reader's clock, UTC
// without one.
func notificationEmailMail(
	language string,
	items []storedNotificationEmailItem,
	actors map[string]string,
	origin string,
	unsubscribe string,
	clock ...*time.Location,
) delivery.Mail {
	location := time.UTC
	if len(clock) > 0 && clock[0] != nil {
		location = clock[0]
	}
	subject := ""
	if len(items) == 1 {
		subject = notificationEmailSentence(language, items[0], notificationEmailItemActor(language, actors, items[0]))
	} else if language == accountLanguageKo {
		subject = "리펜 새 알림 " + strconv.Itoa(len(items)) + "개"
	} else {
		subject = strconv.Itoa(len(items)) + " new notifications in Leafen"
	}
	var body strings.Builder
	for index, item := range items {
		if index > 0 {
			body.WriteString("\r\n")
		}
		body.WriteString(notificationEmailSentence(language, item, notificationEmailItemActor(language, actors, item)))
		body.WriteString("\r\n")
		if preview := notificationEmailPreview(language, item); preview != "" {
			body.WriteString("  " + strings.ReplaceAll(preview, "\n", "\r\n  ") + "\r\n")
		}
		if again := notificationEmailAgainLine(language, item); again != "" {
			body.WriteString("  " + again + "\r\n")
		}
		if origin != "" && strings.HasPrefix(item.Target, "/") {
			body.WriteString("  " + origin + pagesAddressOf(item.Target) + "\r\n")
		}
	}
	body.WriteString("\r\n--\r\n")
	settingsLink, stopLabel, note := "", "Stop activity emails", "Change email notifications in Settings → Notifications."
	if language == accountLanguageKo {
		stopLabel, note = "활동 이메일 받지 않기", "설정 → 알림에서 이메일 알림을 바꿀 수 있습니다."
	}
	pageSettings := pageNotificationSettingsLink(language, items, origin)
	if pageSettings.URL != "" {
		body.WriteString(pageSettings.Label + ": " + pageSettings.URL + "\r\n")
	}
	body.WriteString(note + "\r\n")
	if unsubscribe != "" {
		body.WriteString(stopLabel + ": " + unsubscribe + "\r\n")
	}
	if origin != "" {
		settingsLink = origin + pagesSettingsAddress("section=notifications")
	}
	message := delivery.Mail{
		Subject: subject, Language: language, Plain: body.String(), Origin: origin,
		Body:       notificationEmailBody(language, items, actors, origin, location),
		Action:     notificationEmailAction(language, items, origin),
		ButtonLink: pageSettings,
		FootLinks:  []delivery.MailAction{{Label: notificationEmailSettingsLabel(language), URL: settingsLink}, {Label: stopLabel, URL: unsubscribe}},
		FootNote:   note,
	}
	if unsubscribe != "" {
		message.Headers = []string{
			"List-Unsubscribe: <" + unsubscribe + ">",
			"List-Unsubscribe-Post: List-Unsubscribe=One-Click",
		}
	}
	return message
}

func notificationEmailUnsubscribeKey(secret string) []byte {
	digest := sha256.Sum256([]byte("leafen-notification-email-unsubscribe-v1\x00" + secret))
	return digest[:]
}

// notificationEmailUnsubscribeToken names one person and can only turn their
// activity emails off, so it may live in an email indefinitely.
func notificationEmailUnsubscribeToken(app core.App, userID string) (string, error) {
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	return userID + "." + notificationEmailUnsubscribeSignature(secret, userID), nil
}

func notificationEmailUnsubscribeUser(app core.App, request *http.Request) (string, bool, error) {
	token := strings.TrimSpace(request.URL.Query().Get("token"))
	userID, signature, found := strings.Cut(token, ".")
	if !found || userID == "" || len(userID) > maxWorkspacePermissionIdentifierLength {
		return "", false, nil
	}
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", false, err
	}
	if !hmac.Equal([]byte(signature), []byte(notificationEmailUnsubscribeSignature(secret, userID))) {
		return "", false, nil
	}
	if _, err := app.FindRecordById("users", userID); err != nil {
		return "", false, refusedUnlessStorage(nil, err)
	}
	return userID, true, nil
}

func notificationEmailUnsubscribeSignature(secret, userID string) string {
	mac := hmac.New(sha256.New, notificationEmailUnsubscribeKey(secret))
	mac.Write([]byte(userID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
