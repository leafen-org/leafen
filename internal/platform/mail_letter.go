package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/delivery"
)

// An app's mail as it goes. The app writes its subject and its words, and
// nothing else of it: Leafen writes whom it is from — the server, by its mail
// settings —, where an answer goes (the contact its administrator gave, or who
// invites to the date in it: invitations.go), the button, the event for a
// calendar, and the end, which says which app sent it, that no one asks for a
// password by mail, and how to have no more of that app's. What Leafen writes
// is in Korean or English, as all its mail is.

// mailSays are Leafen's own words in an app's mail.
var mailSays = map[string]map[string]string{
	delivery.Korean: {
		"open":     "{app} 열기",
		"from":     "{server} 서버의 ‘{app}’ 앱이 보낸 메일입니다. 이 앱도 리펜도 메일로 비밀번호를 묻지 않습니다.",
		"stop":     "이 앱의 메일 그만 받기",
		"stopAsk":  "이 앱의 메일을 그만 받으려면 {contact}에 알려 주세요.",
		"question": "궁금한 점은 {contact}에 물어보세요.",
		"answers":  "초대에 대한 답과 이 메일의 답장은 {name} 님에게 갑니다.",
	},
	delivery.English: {
		"open":     "Open {app}",
		"from":     "The app “{app}” on {server} sent this mail. Neither it nor Leafen ever asks for a password by mail.",
		"stop":     "Stop this app’s mails",
		"stopAsk":  "To have no more of this app’s mails, tell {contact}.",
		"question": "Questions go to {contact}.",
		"answers":  "Your answer to the invitation, and a reply to this mail, go to {name}.",
	},
}

// saysIn is one of Leafen's own lines, its places filled: given in pairs.
func saysIn(words map[string]string, line string, places ...string) string {
	return strings.NewReplacer(places...).Replace(words[line])
}

// mailWords is what a mail an app asked for will say, in the language of whom
// it goes to: texts are those kept that it names, by their IDs.
func (service *Service) mailWords(ctx context.Context, app *installed, asked mailAsked, texts map[string]keptText, tag string, guest bool) (keptMail, error) {
	kept := keptMail{Language: tag, Subject: asked.Subject, Text: asked.Text, ICS: asked.ICS}
	if asked.Say != "" {
		values, fixed := asked.saidAsked, ""
		if guest {
			values.Values, fixed = leadingNowhere(values.Values), "subject"
		}
		values.Values = withKept(values.Values, asked.Kept, texts)
		words, in, err := service.said(ctx, app, tag, values, fixed, "subject", "text")
		if err != nil {
			return kept, err
		}
		kept.Language, kept.Subject, kept.Text = in, saidShort(words["subject"], maxMailSubject), words["text"]
	} else if strings.ContainsAny(kept.Subject, "\r\n") {
		return kept, saysNo(reasonRequest, "a mail's subject is one line")
	}
	if kept.ICS != nil {
		date := *kept.ICS
		if guest {
			date.Title, date.Place = unlinked(date.Title), unlinked(date.Place)
		}
		if date.PlaceKept != "" {
			date.Place, date.PlaceKept = saidShort(string(texts[date.PlaceKept]), maxMailSubject), ""
		}
		kept.ICS = &date
	}
	if kept.Subject = oneLine(kept.Subject); kept.Subject == "" {
		return kept, saysNo(reasonRequest, "a mail has a subject")
	}
	if strings.TrimSpace(kept.Text) == "" || len([]rune(kept.Text)) > maxMailText {
		return kept, saysNo(reasonSize, "a mail's text is 1–%d characters", maxMailText)
	}
	kept.Text = strings.Map(func(letter rune) rune {
		if unicode.IsControl(letter) && letter != '\n' && letter != '\t' {
			return -1
		}
		return letter
	}, strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(kept.Text, "\uFFFD")))
	return kept, nil
}

// leadingNowhere are values with no name of a site in them that a mail
// program would make a link of. One with a whole address is refused before
// (leadsAway); "J.Kim" is as good a name as any and is let stand.
func leadingNowhere(values map[string]any) map[string]any {
	left := make(map[string]any, len(values))
	for name, value := range values {
		if text, is := value.(string); is {
			value = unlinked(text)
		}
		left[name] = value
	}
	return left
}

// unlinked is a text whose dots within a word a mail program reads as no
// site's: a letter that isn't seen (U+200B) stands after each.
func unlinked(text string) string {
	letters, out := []rune(text), strings.Builder{}
	for index, letter := range letters {
		out.WriteRune(letter)
		if letter == '.' && index > 0 && index+1 < len(letters) && !strings.ContainsRune(" \t0123456789", letters[index+1]) {
			out.WriteRune('\u200b')
		}
	}
	return out.String()
}

// mailLetter is a waiting mail as its turn comes: whom it is to and how it
// reads, or why it doesn't go any more. What stopped the app, or the
// administrator closed, since it was asked for doesn't go.
func (service *Service) mailLetter(ctx context.Context, userID string, due []delivery.Queued, now time.Time) (delivery.Letter, error) {
	id := due[0].ID
	skip := func(why string) (delivery.Letter, error) {
		return delivery.Letter{Skip: map[string]string{id: why}}, nil
	}
	appID, address, digest, whole, at := "", "", "", "", ""
	err := service.records().QueryRowContext(ctx, `SELECT app_id, address, address_key, mail, at FROM app_mails WHERE id = ?`, id).
		Scan(&appID, &address, &digest, &whole, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return skip("mail_gone")
	}
	if err != nil {
		return delivery.Letter{}, err
	}
	kept := keptMail{}
	if json.Unmarshal([]byte(whole), &kept) != nil || kept.Subject == "" {
		return skip("mail_gone")
	}
	app := service.appByID(appID)
	switch {
	case app == nil:
		return skip("app_gone")
	case !app.runs():
		return skip("app_paused")
	}
	if err := service.doorOpen(ctx, app, "network.mail"); err != nil {
		// What couldn't be read is read again; what the administrator closed is closed.
		if no := (*hostNo)(nil); errors.As(err, &no) && no.Reason != reasonFailed {
			return skip(no.Reason)
		}
		return delivery.Letter{}, err
	}
	if restored, err := service.fromBackup(ctx, at); err != nil {
		return delivery.Letter{}, err
	} else if restored {
		// It may have gone after the backup was made.
		return skip("restored")
	}
	if userID != "" {
		if reached, err := service.reaches(ctx, app, userID); err != nil {
			return delivery.Letter{}, err
		} else if !reached {
			return skip(mailNotGiven)
		}
		// The address they have now is where it goes, and what they stopped is its.
		to, err := service.mailAddress(ctx, userID)
		if err != nil {
			return delivery.Letter{}, err
		}
		key, err := service.mailKey(ctx)
		if err != nil {
			return delivery.Letter{}, err
		}
		if to == "" {
			return skip(mailNone)
		}
		address, digest = to, addressKey(key, to)
	}
	if stopped, err := service.mailStopped(ctx, appID, digest); err != nil {
		return delivery.Letter{}, err
	} else if stopped {
		return skip(mailNone)
	}
	files, why, err := service.mailFiles(ctx, app, appfiles.MailTo{UserID: userID, Address: address}, kept.Files)
	if err != nil {
		return delivery.Letter{Unread: err}, nil
	}
	if why != "" {
		return skip(why)
	}
	event, err := service.mailEvent(ctx, app, kept, at)
	if err != nil {
		return delivery.Letter{}, err
	}
	service.mailTried(app, id, userID, kept.Language)
	return delivery.Letter{Address: address, Write: func(ctx context.Context) (delivery.Mail, error) {
		return service.writtenMail(ctx, app, id, address, digest, kept, event, files)
	}}, nil
}

// mailEvent is the date in a mail as a calendar gets it, asked for at a
// moment, and nil for none: its organizer is read as the mail goes, so one who
// took back what they let the app do is in no mail that still waited.
func (service *Service) mailEvent(ctx context.Context, app *installed, kept keptMail, at string) (*delivery.MailEvent, error) {
	date := kept.ICS
	if date == nil {
		return nil, nil
	}
	key, err := service.mailKey(ctx)
	if err != nil {
		return nil, err
	}
	asked, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return nil, err
	}
	organizer, err := service.organizer(ctx, app, date.Organizer, oneLine(app.manifest.NameIn(kept.Language)))
	if err != nil {
		return nil, err
	}
	event := delivery.MailEvent{UID: keyed(key, "event", app.manifest.ID, date.ID) + "@leafen", Title: date.Title, Place: date.Place,
		Start: date.Start, End: date.End, Cancelled: date.Cancelled, Asked: asked, Organizer: organizer}
	return &event, event.Check()
}

// writtenMail is a mail as delivery sends it.
func (service *Service) writtenMail(ctx context.Context, app *installed, id, address, digest string, kept keptMail, event *delivery.MailEvent, files []delivery.MailFile) (delivery.Mail, error) {
	language := delivery.WrittenLanguage(kept.Language)
	words, origin := mailSays[language], service.linkOrigin()
	name := oneLine(app.manifest.NameIn(kept.Language))
	contact, answers, err := service.mailContact(ctx)
	if err != nil {
		return delivery.Mail{}, err
	}
	written := delivery.Mail{Subject: kept.Subject, Language: language, Origin: origin, Body: delivery.MailWords(kept.Text), Files: files, Event: event,
		// The same for each try, so a mail program that is handed one twice shows one.
		Headers: []string{"Message-ID: <" + strings.ToLower(id) + "@" + mailHost(origin) + ">"}}
	invites := event != nil && event.Invites(address)
	if invites {
		answers = (&mail.Address{Name: event.Organizer.Name, Address: event.Organizer.Address}).String()
	}
	if answers != "" {
		written.Headers = append(written.Headers, "Reply-To: "+answers)
	}
	switch {
	case kept.Link != "":
		written.Action = delivery.MailAction{Label: saysIn(words, "open", "{app}", name), URL: kept.Link}
	case kept.Open != "" && origin != "":
		written.Action = delivery.MailAction{Label: saysIn(words, "open", "{app}", name), URL: origin + appLink(app, kept.Open)}
	}
	notes := []string{saysIn(words, "from", "{app}", name, "{server}", service.serverName(ctx, language))}
	if invites {
		notes = append([]string{saysIn(words, "answers", "{name}", event.Organizer.Name)}, notes...)
	}
	if contact != "" {
		notes = append(notes, saysIn(words, "question", "{contact}", contact))
	}
	stop, err := service.mailStopAddress(ctx, app.manifest.ID, digest)
	if err != nil {
		return delivery.Mail{}, err
	}
	switch {
	case origin != "":
		written.FootLinks = []delivery.MailAction{{Label: words["stop"], URL: origin + stop}}
		written.Headers = append(written.Headers, "List-Unsubscribe: <"+origin+stop+">", "List-Unsubscribe-Post: List-Unsubscribe=One-Click")
	case contact != "":
		notes = append(notes, saysIn(words, "stopAsk", "{contact}", contact))
	}
	written.Note = strings.Join(notes, "\n\n")
	plain := strings.TrimRight(kept.Text, "\n") + "\n\n"
	if written.Action.URL != "" {
		plain += written.Action.Label + ":\n" + written.Action.URL + "\n\n"
	}
	plain += "--\n" + strings.Join(notes, "\n") + "\n"
	if len(written.FootLinks) > 0 {
		plain += words["stop"] + ": " + origin + stop + "\n"
	}
	written.Plain = strings.ReplaceAll(plain, "\n", "\r\n")
	return written, nil
}

// mailHost is the server's own name in a mail's ID.
func mailHost(origin string) string {
	_, host, _ := strings.Cut(origin, "://")
	if host, _, _ = strings.Cut(host, ":"); host == "" || strings.ContainsAny(host, "[]") {
		return "leafen.invalid"
	}
	return host
}

// mailContact is whom the server says to ask, as a mail names them, and the
// header an answer goes by where that is a mail address.
func (service *Service) mailContact(ctx context.Context) (said, answers string, err error) {
	name, err := service.platformSetting(ctx, settingContactName)
	if err != nil {
		return "", "", err
	}
	address, err := service.platformSetting(ctx, settingContact)
	if err != nil {
		return "", "", err
	}
	if plainAddress(address) {
		answers = (&mail.Address{Name: name, Address: address}).String()
	}
	switch {
	case name == "":
		return address, answers, nil
	case address == "":
		return name, answers, nil
	}
	return name + " (" + address + ")", answers, nil
}

// serverName is what the server is called, to someone who reads language.
func (service *Service) serverName(ctx context.Context, language string) string {
	if service.checks.ServerName != nil {
		if name, _, err := service.checks.ServerName(ctx, language); err == nil && name != "" {
			return oneLine(name)
		}
	}
	return "Leafen"
}

// linkOrigin is the address a mail's links lead to the server at, "" for none people elsewhere can open.
func (service *Service) linkOrigin() string {
	service.notices.mu.Lock()
	server := service.notices.server
	service.notices.mu.Unlock()
	if server == nil {
		return ""
	}
	return strings.TrimRight(server.LinkOrigin(), "/")
}

// fromBackup says whether what was kept at a time came back with a backup: the
// file came back after it, so it waited there as the backup was made, and may
// have been sent since.
func (service *Service) fromBackup(ctx context.Context, at string) (bool, error) {
	restored := false
	err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM restored_marks WHERE service IN ('', ?) AND substr(at, 1, 19) >= substr(?, 1, 19))`, Name, at).Scan(&restored)
	return restored, err
}
