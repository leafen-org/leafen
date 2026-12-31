package app

import (
	"encoding/json"
	"html"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// A notice's mail sets the people its line mentions apart in grey, "@name",
// and under its button links the page's own notification settings —
// "페이지 알림 설정", the menu the page's address opens with
// "#page-notifications".

// pageNotificationSettingsFragment is the fragment a page's address opens its
// notification settings with (web/src/components/comments/commentLinks.ts).
const pageNotificationSettingsFragment = "#page-notifications"

// notificationEmailLineAsItStands is a notice's line as its mail says it
// (notificationLineAsItStands) and the spans its mentions are found by: those
// it keeps, or for a mention in a block, which keeps none unless a date is in
// it (sourceLineSpans), the block's line now while it still begins with what
// the notice said, as the inbox reads it now (noticeLinesNow); "" for none.
func notificationEmailLineAsItStands(app core.App, item storedNotificationEmailItem, language, screens string,
	location *time.Location, now time.Time) (string, string) {
	line := notificationLineAsItStands(item.Preview, item.PreviewSpans, language, screens, location, now)
	if item.PreviewSpans != "" || item.Kind != "mention" || item.BlockID == "" {
		return line, item.PreviewSpans
	}
	spans := blockLineSpans(app, item.PageID, item.BlockID)
	var words strings.Builder
	for _, span := range spans {
		words.WriteString(span.Text)
	}
	// Compared space for space as the mail says it (notificationEmailLine),
	// and to the length the notice kept of it.
	said := strings.Fields(line)
	if len(spans) == 0 || len(said) == 0 ||
		!strings.HasPrefix(strings.Join(strings.Fields(closedMentionsInLine(words.String(), language)), " "), strings.Join(said, " ")) {
		return line, ""
	}
	encoded, err := json.Marshal(spans)
	if err != nil {
		return line, ""
	}
	return line, string(encoded)
}

// notificationEmailPreviewHTML is a notice's words on its mail's page, the
// people its line mentions in grey.
func notificationEmailPreviewHTML(item storedNotificationEmailItem, preview string) string {
	spans := []graphTextSpan{}
	if item.Kind == "invite" || item.PreviewSpans == "" || json.Unmarshal([]byte(item.PreviewSpans), &spans) != nil {
		return strings.ReplaceAll(html.EscapeString(preview), "\n", "<br>")
	}
	var out strings.Builder
	at := 0
	for _, span := range spans {
		words := strings.Join(strings.Fields(span.Text), " ")
		if span.Mention != "person" || words == "" {
			continue
		}
		found := strings.Index(preview[at:], words)
		if found < 0 {
			continue
		}
		out.WriteString(html.EscapeString(preview[at : at+found]))
		out.WriteString(`<span style="color:` + delivery.MailMuted + `">` + html.EscapeString(words) + `</span>`)
		at += found + len(words)
	}
	out.WriteString(html.EscapeString(preview[at:]))
	return strings.ReplaceAll(out.String(), "\n", "<br>")
}

// pageNotificationSettingsLink is the link under a notice mail's button to
// its page's notification settings, for a mail of one notice whose button
// opens a page; none otherwise.
func pageNotificationSettingsLink(language string, items []storedNotificationEmailItem, origin string) delivery.MailAction {
	action := notificationEmailAction(language, items, origin)
	if _, page := pagesPageAt(items[0].Target); action.URL == "" || !page {
		return delivery.MailAction{}
	}
	page, _, _ := strings.Cut(items[0].Target, "#")
	page, _, _ = strings.Cut(page, "?")
	label := "Page notification settings"
	if language == accountLanguageKo {
		label = "페이지 알림 설정"
	}
	return delivery.MailAction{Label: label, URL: origin + pagesAddressOf(page) + pageNotificationSettingsFragment}
}
