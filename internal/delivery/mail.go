package delivery

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"html"
	"mime"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Every mail Leafen sends a person goes so, the documents' and every
// service's alike: a page a mail program shows — one column on white, what
// happened in a sentence naming who and where, the words it is about, a wide
// blue button to the place, and a foot naming the server it came from and
// where its mails are set — with the same words as plain text beside it for
// a program that shows no page (multipart/alternative). The column is written
// here alone, so every mail of the server looks one way; each kind of mail
// gives its words. A server whose address only its own computer opens gives
// its mails no Origin: they carry no links and no picture, the words saying
// where instead.

// The languages a mail's column is written in.
const (
	English = "en"
	Korean  = "ko"
)

// Sender is who a server's mail comes from, as the administrator set it.
type Sender struct {
	Name, Address string
}

// MailAction is a mail's button: its words and the address it opens.
type MailAction struct {
	Label string
	URL   string
}

// Mail is one mail to a person.
type Mail struct {
	Subject  string
	Language string
	// Plain is the mail's words as plain text, each line ending in CRLF.
	Plain string
	// Body is the column's own HTML, written with the pieces below; empty, the
	// column says Plain, a paragraph for each, the part after a "--" line as
	// its note.
	Body string
	// Action is the button under the words; none without an address.
	Action MailAction
	// Note is what a column with a Body of its own says under the button, in
	// small grey type: plain words, a paragraph for each.
	Note string
	// Files go with the mail (mail_files.go).
	Files []MailFile
	// Event is one for the reader's calendar (mail_event.go); nil for none.
	Event *MailEvent
	// ButtonLink is a small grey link under the button: a notice's page's
	// notification settings.
	ButtonLink MailAction
	// Narrow sets the column as wide as its button, as an invitation's is.
	Narrow bool
	// Origin is the server's address the foot names and takes its picture
	// from; "" for none.
	Origin string
	// FootLinks are the foot's links (the notification settings, stopping
	// these mails); FootNote says in words what they would, without an address.
	FootLinks []MailAction
	FootNote  string
	// Invitation is the link of the invitation a mail to an address carries,
	// as the server gave the service it, wherever the mail's words and button
	// hold it (mail_address.go); "" for mail to a person.
	Invitation string
	// InvitationNotice says the mail to an address is no invitation but a
	// notice to someone only invited, of what waits for them: it carries the
	// invitation's link, and goes again later (AddressMail.Notice).
	InvitationNotice bool
	// InvitationBy is the account that sends an invitation the service made
	// itself, to someone of another organization who takes it where they
	// work: its link, the service's own, lets no one into this server and
	// goes as it is (AddressMail.By). "" for one the server made the link of.
	InvitationBy string
	// Headers are more header lines, such as List-Unsubscribe.
	Headers []string
}

// The column's colours and type: its text, its greys, its blue button.
const (
	MailInk   = "#37352f"
	MailMuted = "#787774"
	MailFaint = "#9b9a97"
	MailBlue  = "#2383e2"
	// MailButtonWidth is the wide button's width, and a narrow column's.
	MailButtonWidth = "400px"
	MailFont        = `-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,'Apple Color Emoji',Arial,sans-serif,'Segoe UI Emoji','Segoe UI Symbol'`
)

// maxMailLine is the longest line of words sent as it is: a mail server may
// refuse or break one past 998 bytes.
const maxMailLine = 990

// WriteMail is a mail's bytes: its headers, then the plain words and
// the page in one multipart/alternative message, the page last as the one a
// mail program prefers, but for an invitation, which one that keeps a calendar
// shows with them.
func WriteMail(from Sender, recipient string, message Mail) []byte {
	marker := make([]byte, 12)
	_, _ = rand.Read(marker)
	boundary := "leafen-" + hex.EncodeToString(marker)
	headers := []string{
		"From: " + (&mail.Address{Name: from.Name, Address: from.Address}).String(),
		"To: " + (&mail.Address{Address: recipient}).String(),
		// A long subject goes on over lines: a mail server may refuse one past 998 letters.
		"Subject: " + strings.ReplaceAll(mime.QEncoding.Encode("UTF-8", message.Subject), "?= =?", "?=\r\n =?"),
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"Auto-Submitted: auto-generated",
		"MIME-Version: 1.0",
	}
	headers = append(headers, message.Headers...)
	plain := message.Plain
	if !strings.HasSuffix(plain, "\r\n") {
		plain += "\r\n"
	}
	var out bytes.Buffer
	out.WriteString(strings.Join(headers, "\r\n") + "\r\n")
	calendar, withIt := (*MailFile)(nil), message.Files
	if message.Event != nil {
		if beside, file, err := message.Event.parts(from, recipient); err == nil {
			calendar, withIt = beside, append(slices.Clone(withIt), file)
		}
	}
	files := openMailFiles(&out, withIt)
	out.WriteString(`Content-Type: multipart/alternative; boundary="` + boundary + `"` + "\r\n\r\n")
	out.WriteString("--" + boundary + "\r\n")
	if slices.ContainsFunc(strings.Split(plain, "\r\n"), func(line string) bool { return len(line) > maxMailLine }) {
		out.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		writeMailBase64(&out, []byte(plain))
	} else {
		out.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		out.WriteString(plain)
	}
	out.WriteString("--" + boundary + "\r\n")
	// The page goes as base64, whose lines a mail's length limit and no
	// header-like line can catch.
	out.WriteString("Content-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	writeMailBase64(&out, []byte(mailPage(message)))
	if calendar != nil {
		out.WriteString("--" + boundary + "\r\nContent-Type: " + calendar.Type + "\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		writeMailBase64(&out, calendar.Data)
	}
	out.WriteString("--" + boundary + "--\r\n")
	files()
	return out.Bytes()
}

// mailPage is the mail's page: the column with its words, its button and
// its foot.
func mailPage(message Mail) string {
	lang := "en"
	if message.Language == Korean {
		lang = "ko"
	}
	body := message.Body
	note := ""
	if body == "" {
		body, note = mailParagraphs(message.Plain, message.Action.URL)
	} else if message.Note != "" {
		note = mailNote(message.Note)
	}
	width := "600px"
	if message.Narrow {
		width = MailButtonWidth
	}
	var page strings.Builder
	page.WriteString(`<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light">` +
		`<title>` + html.EscapeString(message.Subject) + `</title></head>` +
		`<body style="margin:0;padding:0;background:#ffffff">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#ffffff">` +
		`<tr><td align="center" style="padding:40px 16px">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:` + width + `;` +
		`font-family:` + MailFont + `;font-size:16px;line-height:24px;color:` + MailInk + `"><tr><td>`)
	page.WriteString(body)
	if message.Action.URL != "" {
		page.WriteString(MailButton(message.Action))
		if message.ButtonLink.URL != "" {
			page.WriteString(`<p style="margin:16px 0 0;font-size:13px;line-height:20px;text-align:center">` +
				MailLink(message.ButtonLink, MailFaint) + `</p>`)
		}
	}
	page.WriteString(note)
	page.WriteString(mailFoot(message))
	page.WriteString(`</td></tr></table></td></tr></table></body></html>`)
	return page.String()
}

// MailButton is the wide blue button under a mail's words.
func MailButton(action MailAction) string {
	return MailButtonAt(action, 32)
}

// MailButtonAt is the wide blue button, gap pixels under what is above it.
func MailButtonAt(action MailAction, gap int) string {
	return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin-top:` +
		strconv.Itoa(gap) + `px">` +
		`<tr><td align="center"><a href="` + html.EscapeString(action.URL) + `" style="display:block;max-width:` + MailButtonWidth + `;` +
		`margin:0 auto;padding:14px 0;border-radius:4px;background:` + MailBlue + `;color:#ffffff;font-size:16px;` +
		`font-weight:600;line-height:22px;text-align:center;text-decoration:none">` + html.EscapeString(action.Label) +
		`</a></td></tr></table>`
}

// mailFoot names the server the mail came from — Leafen's mark and name and
// its address — and the mail's own links under it.
func mailFoot(message Mail) string {
	brand := "Leafen"
	if message.Language == Korean {
		brand = "리펜"
	}
	var foot strings.Builder
	foot.WriteString(`<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin-top:48px"><tr>`)
	if message.Origin != "" {
		foot.WriteString(`<td width="36" valign="middle"><img src="` + html.EscapeString(message.Origin+"/mark-128.png") +
			`" width="36" height="36" alt="" style="display:block;border:0;border-radius:8px"></td><td width="12"></td>`)
	}
	foot.WriteString(`<td valign="middle"><div style="font-size:15px;line-height:20px;font-weight:600;color:` + MailInk + `">` +
		brand + `</div>`)
	if message.Origin != "" {
		foot.WriteString(`<div style="font-size:13px;line-height:18px;color:` + MailMuted + `">` +
			MailLink(MailAction{Label: mailHostOf(message.Origin), URL: message.Origin}, MailMuted) + `</div>`)
	}
	foot.WriteString(`</td></tr></table>`)
	links := make([]string, 0, len(message.FootLinks))
	for _, link := range message.FootLinks {
		if link.URL != "" {
			links = append(links, MailLink(link, MailFaint))
		}
	}
	if len(links) > 0 {
		foot.WriteString(`<p style="margin:20px 0 0;font-size:12px;line-height:18px;color:` + MailFaint + `">` +
			strings.Join(links, " &middot; ") + `</p>`)
	} else if message.FootNote != "" {
		foot.WriteString(`<p style="margin:20px 0 0;font-size:12px;line-height:18px;color:` + MailFaint + `">` +
			html.EscapeString(message.FootNote) + `</p>`)
	}
	return foot.String()
}

// MailLink is a link in a mail's words, underlined in the colour given.
func MailLink(link MailAction, colour string) string {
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
					lines = append(lines, MailLink(MailAction{Label: line, URL: line}, MailBlue))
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
		paragraphs(note, mailNoteStyle) + `</div>`
}

// mailAddressLine says whether a line of a mail's words is an address alone.
func mailAddressLine(line string) bool {
	return (strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://")) &&
		!strings.ContainsAny(line, " \t")
}

// WrittenLanguage is the language, Korean or English, what the server sends
// a person — a mail, a push, a notice — is written in, for the language they
// read Leafen in (account.Checks.Language): Korean for Korean, English for
// every other, the documents' and every service's alike.
func WrittenLanguage(tag string) string {
	if tag == Korean {
		return Korean
	}
	return English
}

// MailLanguageOf is the language a mail's words are in, for a mail its
// writer names none of: Korean when they have Hangul in them.
func MailLanguageOf(words string) string {
	for _, letter := range words {
		if unicode.Is(unicode.Hangul, letter) {
			return Korean
		}
	}
	return English
}
