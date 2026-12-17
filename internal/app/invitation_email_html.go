package app

import (
	"html"
	"strconv"
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// An invitation's mail is set in a column as wide as its button:
// the inviter's first letter in a ring alone on top; the sentence in large
// type, the inviter's name in bold and the name of what they invited to in
// bold, underlined and a link to it; the inviter's note; a line naming the
// address the invitation came to and that one who didn't expect it may
// ignore it; the wide blue button; the workspace's card — its icon or first
// letter in a ring, its name in bold and its people in grey — and a line over
// the mail's foot. The words are Leafen's.

// invitationMailPage is what an invitation's page says: who invited, the
// sentence and the name in it to link, the note, the address line, the way
// in, and the workspace.
type invitationMailPage struct {
	Language string
	Inviter  string
	// InviterEmail follows the inviter's name, in grey.
	InviterEmail string
	// Sentence begins with the inviter's name and holds Name once.
	Sentence string
	Name     string
	// Link is where the name and the button go; "" for a server whose
	// address no one else opens, which says Nowhere instead.
	Link       string
	Nowhere    string
	Note       string
	Address    string
	Workspace  string
	WorkIcon   string
	WorkPeople int
}

// invitationMailRing is the size of the rings: the inviter's and the
// workspace's.
const invitationMailRing = 36

// invitationMailBody is the column of an invitation mail's page.
func invitationMailBody(page invitationMailPage) string {
	var body strings.Builder
	body.WriteString(mailRing(page.Inviter, ""))
	head, rest := "", page.Sentence
	if page.Inviter != "" && strings.HasPrefix(rest, page.Inviter) {
		head, rest = `<strong style="font-weight:600">`+html.EscapeString(page.Inviter)+`</strong>`, rest[len(page.Inviter):]
		if page.InviterEmail != "" {
			space := " "
			if page.Language == accountLanguageKo {
				space = ""
			}
			head += `<span style="color:` + delivery.MailMuted + `">` + space + `(` + html.EscapeString(page.InviterEmail) + `)</span>`
		}
	}
	sentence := html.EscapeString(rest)
	if at := strings.Index(rest, page.Name); page.Name != "" && at >= 0 {
		name := `<strong style="font-weight:600">` + html.EscapeString(page.Name) + `</strong>`
		if page.Link != "" {
			name = `<a href="` + html.EscapeString(page.Link) + `" style="color:` + delivery.MailInk +
				`;font-weight:600;text-decoration:underline">` + html.EscapeString(page.Name) + `</a>`
		}
		sentence = html.EscapeString(rest[:at]) + name + html.EscapeString(rest[at+len(page.Name):])
	}
	body.WriteString(`<p style="margin:32px 0 0;font-size:20px;line-height:28px">` + head + sentence + `</p>`)
	if page.Note != "" {
		body.WriteString(`<p style="margin:24px 0 0;padding-inline-start:12px;border-inline-start:3px solid ` + delivery.MailInk +
			`;white-space:pre-wrap">` + html.EscapeString(page.Note) + `</p>`)
	}
	body.WriteString(`<p style="margin:40px 0 0">` + html.EscapeString(page.Address) + `</p>`)
	if page.Link != "" {
		body.WriteString(delivery.MailButtonAt(delivery.MailAction{Label: invitationMailAction(page.Language, page.Link).Label, URL: page.Link}, 8))
	} else if page.Nowhere != "" {
		body.WriteString(`<p style="margin:16px 0 0;color:` + delivery.MailMuted + `">` + html.EscapeString(page.Nowhere) + `</p>`)
	}
	body.WriteString(`<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin-top:48px"><tr>` +
		`<td width="` + strconv.Itoa(invitationMailRing) + `" valign="middle">` + mailRing(page.Workspace, page.WorkIcon) + `</td>` +
		`<td width="12"></td><td valign="middle"><div style="font-weight:600">` + html.EscapeString(page.Workspace) + `</div>` +
		`<div style="font-size:14px;line-height:20px;color:` + delivery.MailMuted + `">` +
		html.EscapeString(invitationMailPeople(page.Language, page.WorkPeople)) + `</div></td></tr></table>`)
	body.WriteString(`<div style="margin-top:32px;border-top:1px solid #e9e9e7"></div>`)
	return body.String()
}

// mailRing is a name's first letter in a ring, or its emoji icon in the ring's
// place.
func mailRing(name, icon string) string {
	size := strconv.Itoa(invitationMailRing - 2)
	if icon != "" {
		return `<div style="width:` + strconv.Itoa(invitationMailRing) + `px;height:` + strconv.Itoa(invitationMailRing) +
			`px;font-size:26px;line-height:` + strconv.Itoa(invitationMailRing) + `px;text-align:center">` + html.EscapeString(icon) + `</div>`
	}
	return `<div style="width:` + size + `px;height:` + size + `px;border:1px solid ` + delivery.MailInk + `;border-radius:50%;` +
		`font-size:16px;line-height:` + size + `px;text-align:center;color:` + delivery.MailInk + `">` + html.EscapeString(mailInitial(name)) + `</div>`
}

// invitationMailAddressLine names the address an invitation came to, what
// signing up with it opens, and that one who didn't expect it may ignore it.
func invitationMailAddressLine(language, address string, workspace bool) string {
	switch {
	case language == accountLanguageKo && workspace:
		return "이 주소(" + address + ")로 가입하면 워크스페이스에 들어갑니다. 이 초대를 기대하지 않았다면 이 메일은 무시해도 됩니다."
	case language == accountLanguageKo:
		return "이 주소(" + address + ")로 가입하면 페이지를 볼 수 있습니다. 이 초대를 기대하지 않았다면 이 메일은 무시해도 됩니다."
	case workspace:
		return "Sign up with this address (" + address + ") to join it. If you didn’t expect this invitation, you can ignore this email."
	}
	return "Sign up with this address (" + address + ") to open the page. If you didn’t expect this invitation, you can ignore this email."
}

// invitationMailPeople counts a workspace's people as its menu does.
func invitationMailPeople(language string, people int) string {
	switch {
	case language == accountLanguageKo:
		return strconv.Itoa(people) + "명의 멤버"
	case people == 1:
		return "1 member"
	}
	return strconv.Itoa(people) + " members"
}

// invitationMailWorkspace is a workspace's name as an invitation's card
// shows it, its emoji icon if it has one, and its people.
func invitationMailWorkspace(app core.App, workspace *core.Record, language string) (string, string, int, error) {
	name := notificationEmailLine(workspace.GetString("name"), notificationEmailTitleRunes)
	if name == "" && language == accountLanguageKo {
		name = "제목 없는 워크스페이스"
	} else if name == "" {
		name = "Untitled workspace"
	}
	people := 0
	if err := app.DB().NewQuery(`SELECT ` + workspaceMemberCountSQL("{:workspace}")).
		Bind(dbx.Params{"workspace": workspace.Id}).Row(&people); err != nil {
		return "", "", 0, err
	}
	return name, mailEmojiIcon(workspace.GetString("icon")), people, nil
}

// mailEmojiIcon is an icon that is an emoji, as a mail can show it; a
// picture's icon, kept on the server, isn't one.
func mailEmojiIcon(icon string) string {
	icon = strings.TrimSpace(icon)
	if icon == "" || len([]rune(icon)) > 8 {
		return ""
	}
	for _, letter := range icon {
		if unicode.IsLetter(letter) || unicode.IsDigit(letter) || letter == ':' || letter == '/' {
			return ""
		}
	}
	return icon
}
