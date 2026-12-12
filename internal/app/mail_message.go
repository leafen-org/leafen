package app

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"html"
	"mime"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Every mail Leafen sends a person goes so: a page a mail
// program shows — one column on white, what happened in a sentence naming
// who and where, the words it is about, a wide blue button to the place, and
// a foot naming the server it came from and where its mails are set — with
// the same words as plain text beside it for a program that shows no page
// (multipart/alternative). The column is written here alone, so every mail
// of the server looks one way; each kind of mail gives its words. A server
// whose address only this computer opens sends no links and no picture
// (othersLinkOrigin), the words saying where instead.

// mailAction is a mail's button: its words and the address it opens.
type mailAction struct {
	Label string
	URL   string
}

// leafenMail is one mail to a person.
type leafenMail struct {
	Subject  string
	Language string
	// Plain is the mail's words as plain text, each line ending in CRLF.
	Plain string
	// Body is the column's own HTML, written with the pieces below; empty, the
	// column says Plain, a paragraph for each, the part after a "--" line as
	// its note.
	Body string
	// Action is the button under the words; none without an address.
	Action mailAction
	// ButtonLink is a small grey link under the button: a notice's page's
	// notification settings.
	ButtonLink mailAction
	// Narrow sets the column as wide as its button, as an invitation's is
	// (invitation_email_html.go).
	Narrow bool
	// Origin is the server's address the foot names and takes its picture
	// from; "" for none.
	Origin string
	// FootLinks are the foot's links (the notification settings, stopping
	// these mails); FootNote says in words what they would, without an address.
	FootLinks []mailAction
	FootNote  string
	// Headers are more header lines, such as List-Unsubscribe.
	Headers []string
}

// The column's colours and type: its text, its greys, its blue button.
const (
	mailInk   = "#37352f"
	mailMuted = "#787774"
	mailFaint = "#9b9a97"
	mailBlue  = "#2383e2"
	// mailButtonWidth is the wide button's width, and a narrow column's.
	mailButtonWidth = "400px"
	mailFont        = `-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,'Apple Color Emoji',Arial,sans-serif,'Segoe UI Emoji','Segoe UI Symbol'`
)

// writeLeafenMail is a mail's bytes: its headers, then the plain words and
// the page in one multipart/alternative message, the page last as the one a
// mail program prefers.
func writeLeafenMail(settings storedAdministratorSettings, recipient string, message leafenMail) []byte {
	marker := make([]byte, 12)
	_, _ = rand.Read(marker)
	boundary := "leafen-" + hex.EncodeToString(marker)
	headers := []string{
		"From: " + (&mail.Address{Name: settings.SenderName, Address: settings.SenderAddress}).String(),
		"To: " + (&mail.Address{Address: recipient}).String(),
		"Subject: " + mime.QEncoding.Encode("UTF-8", message.Subject),
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"Auto-Submitted: auto-generated",
		"MIME-Version: 1.0",
		`Content-Type: multipart/alternative; boundary="` + boundary + `"`,
	}
	headers = append(headers, message.Headers...)
	plain := message.Plain
	if !strings.HasSuffix(plain, "\r\n") {
		plain += "\r\n"
	}
	var out strings.Builder
	out.WriteString(strings.Join(headers, "\r\n") + "\r\n\r\n")
	out.WriteString("--" + boundary + "\r\n")
	out.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	out.WriteString(plain)
	out.WriteString("--" + boundary + "\r\n")
	// The page goes as base64, whose lines a mail's length limit and no
	// header-like line can catch.
	out.WriteString("Content-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(mailPage(message)))
	for len(encoded) > 76 {
		out.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	out.WriteString(encoded + "\r\n")
	out.WriteString("--" + boundary + "--\r\n")
	return []byte(out.String())
}

// mailPage is the mail's page: the column with its words, its button and
// its foot.
func mailPage(message leafenMail) string {
	lang := "en"
	if message.Language == accountLanguageKo {
		lang = "ko"
	}
	body := message.Body
	note := ""
	if body == "" {
		body, note = mailParagraphs(message.Plain, message.Action.URL)
	}
	width := "600px"
	if message.Narrow {
		width = mailButtonWidth
	}
	var page strings.Builder
	page.WriteString(`<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light">` +
		`<title>` + html.EscapeString(message.Subject) + `</title></head>` +
		`<body style="margin:0;padding:0;background:#ffffff">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#ffffff">` +
		`<tr><td align="center" style="padding:40px 16px">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:` + width + `;` +
		`font-family:` + mailFont + `;font-size:16px;line-height:24px;color:` + mailInk + `"><tr><td>`)
	page.WriteString(body)
	if message.Action.URL != "" {
		page.WriteString(mailButton(message.Action))
		if message.ButtonLink.URL != "" {
			page.WriteString(`<p style="margin:16px 0 0;font-size:13px;line-height:20px;text-align:center">` +
				mailLink(message.ButtonLink, mailFaint) + `</p>`)
		}
	}
	page.WriteString(note)
	page.WriteString(mailFoot(message))
	page.WriteString(`</td></tr></table></td></tr></table></body></html>`)
	return page.String()
}

// mailButton is the wide blue button under a mail's words.
func mailButton(action mailAction) string {
	return mailButtonAt(action, 32)
}

// mailButtonAt is the wide blue button, gap pixels under what is above it.
func mailButtonAt(action mailAction, gap int) string {
	return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin-top:` +
		strconv.Itoa(gap) + `px">` +
		`<tr><td align="center"><a href="` + html.EscapeString(action.URL) + `" style="display:block;max-width:` + mailButtonWidth + `;` +
		`margin:0 auto;padding:14px 0;border-radius:4px;background:` + mailBlue + `;color:#ffffff;font-size:16px;` +
		`font-weight:600;line-height:22px;text-align:center;text-decoration:none">` + html.EscapeString(action.Label) +
		`</a></td></tr></table>`
}

// mailFoot names the server the mail came from — Leafen's mark and name and
// its address — and the mail's own links under it.
func mailFoot(message leafenMail) string {
	brand := "Leafen"
	if message.Language == accountLanguageKo {
		brand = "리펜"
	}
	var foot strings.Builder
	foot.WriteString(`<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin-top:48px"><tr>`)
	if message.Origin != "" {
		foot.WriteString(`<td width="36" valign="middle"><img src="` + html.EscapeString(message.Origin+"/mark-128.png") +
			`" width="36" height="36" alt="" style="display:block;border:0;border-radius:8px"></td><td width="12"></td>`)
	}
	foot.WriteString(`<td valign="middle"><div style="font-size:15px;line-height:20px;font-weight:600;color:` + mailInk + `">` +
		brand + `</div>`)
	if message.Origin != "" {
		foot.WriteString(`<div style="font-size:13px;line-height:18px;color:` + mailMuted + `">` +
			mailLink(mailAction{Label: mailHostOf(message.Origin), URL: message.Origin}, mailMuted) + `</div>`)
	}
	foot.WriteString(`</td></tr></table>`)
	links := make([]string, 0, len(message.FootLinks))
	for _, link := range message.FootLinks {
		if link.URL != "" {
			links = append(links, mailLink(link, mailFaint))
		}
	}
	if len(links) > 0 {
		foot.WriteString(`<p style="margin:20px 0 0;font-size:12px;line-height:18px;color:` + mailFaint + `">` +
			strings.Join(links, " &middot; ") + `</p>`)
	} else if message.FootNote != "" {
		foot.WriteString(`<p style="margin:20px 0 0;font-size:12px;line-height:18px;color:` + mailFaint + `">` +
			html.EscapeString(message.FootNote) + `</p>`)
	}
	return foot.String()
}

// mailLink is a link in a mail's words, underlined in the colour given.
func mailLink(link mailAction, colour string) string {
	return `<a href="` + html.EscapeString(link.URL) + `" style="color:` + colour + `;text-decoration:underline">` +
		html.EscapeString(link.Label) + `</a>`
}

// mailHostOf is the address a foot names: its host.
func mailHostOf(origin string) string {
	if parsed, err := url.Parse(origin); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return origin
}

// mailParagraphs is a mail's plain words as the column's paragraphs: a
// paragraph for each run of lines, a line that is an address a link — the
// button's own address left to the button — and what follows a "--" line,
// the mail's note, in small grey type after the button.
func mailParagraphs(plain, button string) (string, string) {
	plain = strings.ReplaceAll(strings.ReplaceAll(plain, "\r\n", "\n"), "\r", "\n")
	main, note, noted := strings.Cut(plain, "\n--\n")
	if !noted && strings.HasPrefix(plain, "--\n") {
		main, note = "", strings.TrimPrefix(plain, "--\n")
	}
	paragraphs := func(text string, style string) string {
		var out strings.Builder
		for _, block := range strings.Split(strings.Trim(text, "\n"), "\n\n") {
			lines := []string{}
			for _, line := range strings.Split(block, "\n") {
				line = strings.TrimSpace(line)
				switch {
				case line == "":
				case button != "" && line == button:
				case mailAddressLine(line):
					lines = append(lines, mailLink(mailAction{Label: line, URL: line}, mailBlue))
				default:
					lines = append(lines, html.EscapeString(line))
				}
			}
			if len(lines) > 0 {
				out.WriteString(`<p style="` + style + `">` + strings.Join(lines, "<br>") + `</p>`)
			}
		}
		return out.String()
	}
	body := paragraphs(main, "margin:0 0 16px")
	if note == "" {
		return body, ""
	}
	return body, `<div style="margin-top:32px">` +
		paragraphs(note, "margin:0 0 8px;font-size:13px;line-height:20px;color:"+mailMuted) + `</div>`
}

// mailAddressLine says whether a line of a mail's words is an address alone.
func mailAddressLine(line string) bool {
	return (strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://")) &&
		!strings.ContainsAny(line, " \t")
}

// mailLanguageOf is the language a mail's words are in, for a mail its
// writer names none of: Korean when they have Hangul in them.
func mailLanguageOf(words string) string {
	for _, letter := range words {
		if unicode.Is(unicode.Hangul, letter) {
			return accountLanguageKo
		}
	}
	return accountLanguageEn
}
