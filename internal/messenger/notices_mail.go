package messenger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
)

// A person's notices by mail: those still unread as they fall due, in one
// mail, with a link to each; a mail to an address (invitee_notices.go).

// letterWords are a mail's words in the two languages the server writes.
var letterWords = map[string]map[string]string{
	delivery.Korean:  {"subject": "메신저에 읽지 않은 메시지가 있습니다", "more": "외 %d건", "open": "메신저에서 열기"},
	delivery.English: {"subject": "You have unread messages in the messenger", "more": "and %d more", "open": "Open in the messenger"},
}

func (service *Service) letterOf(ctx context.Context, userID string, due []delivery.Queued, now time.Time) (delivery.Letter, error) {
	// A mail to an address goes there, each on its own (invitee_notices.go).
	if len(due) > 0 && due[0].Address != "" {
		return service.addressLetter(ctx, due[0], now)
	}
	letter := delivery.Letter{Skip: map[string]string{}}
	lines := []told{}
	for _, item := range due {
		notice, goes, err := service.readNotice(ctx, item.ID, now, false)
		if err != nil {
			return delivery.Letter{}, err
		}
		if !goes {
			letter.Skip[item.ID] = "read or quiet"
			continue
		}
		lines = append(lines, notice)
	}
	if len(lines) == 0 {
		return letter, nil
	}
	letter.Write = func(context.Context) (delivery.Mail, error) {
		service.mu.RLock()
		server := service.notices.server
		service.mu.RUnlock()
		origin := ""
		if server != nil {
			origin = server.LinkOrigin()
		}
		language := delivery.WrittenLanguage(lines[0].language)
		words := letterWords[language]
		if words == nil {
			words = letterWords[delivery.English]
		}
		var plain strings.Builder
		for _, line := range lines {
			plain.WriteString(line.title + "\r\n  " + line.line + "\r\n")
			if origin != "" {
				plain.WriteString("  " + origin + line.link + "\r\n")
			}
		}
		subject := words["subject"]
		if len(lines) == 1 {
			subject = lines[0].title + ": " + lines[0].line
		} else {
			subject += " — " + lines[0].title + " " + fmt.Sprintf(words["more"], len(lines)-1)
		}
		mail := delivery.Mail{Subject: subject, Plain: plain.String(), Language: language, Origin: origin}
		if origin != "" {
			mail.Action = delivery.MailAction{Label: words["open"], URL: origin + lines[0].link}
		}
		return mail, nil
	}
	return letter, nil
}
