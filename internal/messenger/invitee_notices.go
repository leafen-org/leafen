package messenger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// Someone only invited — a person of the workspace with no account yet
// (store/invitees.go) — hears of a direct message or a mention by mail,
// where the server mails, as Slack mails its invited members: a notice with
// the invitation's link, at most one a day, a while after what called on
// them, saying what waits; the server lets it go to the address only while
// the invitation stands, and within its limits (app's
// service_invitations_mail.go). They can't answer by mail. Without mail,
// nothing is sent: what was said waits for them in the workspace.

// inviteeItem begins the outbox ID of a notice to an invited address: its
// invitation and the day, so one a day goes however many call on them.
const inviteeItem = "v:"

// inviteeLetterWords are such a mail's words in the two languages the server
// writes.
var inviteeLetterWords = map[string]map[string]string{
	delivery.Korean: {"subject": "%s님이 %s에서 메시지를 보냈습니다", "line": "메신저의 %s 워크스페이스에 읽지 않은 메시지가 있습니다. 참여하면 바로 읽을 수 있습니다.",
		"open": "참여하고 읽기"},
	delivery.English: {"subject": "%s sent you a message in %s", "line": "You have unread messages in %s, a workspace of the messenger. Join to read them.",
		"open": "Join and read"},
}

// addressLetter is the mail of an outbox item that goes to an address: an
// invitation, an invitation to direct messages or to a shared channel, or a
// notice to someone only invited.
func (service *Service) addressLetter(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Letter, error) {
	switch {
	case strings.HasPrefix(item.ID, connectItem):
		return service.connectLetter(ctx, item, now)
	case strings.HasPrefix(item.ID, dmItem):
		return service.dmLetter(ctx, item, now)
	case strings.HasPrefix(item.ID, inviteeItem):
		return service.inviteeLetter(ctx, item, now)
	}
	return service.inviteLetter(ctx, item, now)
}

// inviteeMails are the notices a message's spread mails to the invited people
// it called on — those of whom no account is known —, where the server mails.
func (service *Service) inviteeMails(ctx context.Context, data *store.Store, called []int64, accounts map[int64]string, now time.Time) ([]delivery.Queued, error) {
	service.mu.RLock()
	server := service.notices.server
	service.mu.RUnlock()
	items := []delivery.Queued{}
	for _, user := range called {
		if _, known := accounts[user]; known {
			continue
		}
		if server == nil {
			return nil, nil
		}
		if mails, err := server.Mails(ctx); err != nil || !mails {
			return nil, err
		}
		invite, err := data.InviteFor(ctx, user)
		if errors.Is(err, store.ErrNotFound) || err == nil && (invite.Email == "" || !invite.Waits(now)) {
			continue
		} else if err != nil {
			return nil, err
		}
		items = append(items, delivery.Queued{ID: fmt.Sprintf("%s%s:%s", inviteeItem, invite.ID, now.UTC().Format("20060102")), Place: Name,
			Address: invite.Email, Due: now.Add(mailDelay).UnixMilli()})
	}
	return items, nil
}

// inviteeLetter is a notice to someone only invited: who wrote to them or
// named them lately and where, with the invitation's link — none once the
// invitation is gone or nothing calls on them unread.
func (service *Service) inviteeLetter(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Letter, error) {
	letter := delivery.Letter{Skip: map[string]string{}}
	data := service.Data()
	if data == nil {
		return letter, errNotOpen
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(item.ID, inviteeItem), ":")
	invite, err := data.InviteByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) || err == nil && (invite.Invitee == 0 || !invite.Waits(now)) {
		letter.Skip[item.ID] = delivery.InvitationGone
		return letter, nil
	} else if err != nil {
		return letter, err
	}
	waiting, _, err := data.ActivityPage(ctx, invite.Invitee, store.ActivityQuery{Kinds: []string{store.ActivityDM, store.ActivityMention}, UnreadOnly: true, Limit: 3})
	if err != nil {
		return letter, err
	}
	if len(waiting) == 0 {
		letter.Skip[item.ID] = "read or quiet"
		return letter, nil
	}
	letter.Write = func(ctx context.Context) (delivery.Mail, error) {
		link, err := service.inviteLink(ctx, data, invite)
		if err != nil {
			return delivery.Mail{}, err
		}
		workspace, written, err := service.inviteWorkspace(ctx, data, invite)
		if err != nil {
			return delivery.Mail{}, err
		}
		words := inviteeLetterWords[written]
		if words == nil {
			words = inviteeLetterWords[delivery.English]
		}
		actors := []int64{}
		for _, one := range waiting {
			actors = append(actors, one.Actor)
		}
		people, err := data.PeopleByPK(ctx, workspace, actors)
		if err != nil {
			return delivery.Mail{}, err
		}
		var plain strings.Builder
		plain.WriteString(fmt.Sprintf(words["line"], workspace.Name) + "\r\n\r\n")
		for _, one := range waiting {
			if message, err := data.Message(ctx, one.Conversation, one.TS); err == nil && !message.Deleted {
				plain.WriteString(people[one.Actor].Name() + "\r\n  " + service.line(ctx, data, workspace.Org, message.Text, reader{language: written}) + "\r\n")
			}
		}
		service.mu.RLock()
		server := service.notices.server
		service.mu.RUnlock()
		origin := server.LinkOrigin()
		way, action := delivery.InvitationWay(written, origin, link, words["open"])
		plain.WriteString("\r\n" + way)
		subject := fmt.Sprintf(words["subject"], people[waiting[0].Actor].Name(), workspace.Name)
		return delivery.Mail{Subject: subject, Plain: plain.String(), Language: written, Origin: origin, Narrow: true, Invitation: link, InvitationNotice: true,
			Action: action}, nil
	}
	return letter, nil
}

// inviteWorkspace is an invitation's workspace and the language its mail is
// written in: the workspace's (admin › settings), else that of whoever
// invited — nothing is known of the invited one's.
func (service *Service) inviteWorkspace(ctx context.Context, data *store.Store, invite store.Invite) (store.Workspace, string, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, "", err
	}
	workspace := store.Workspace{ID: invite.Workspace}
	for _, one := range workspaces {
		if one.ID == invite.Workspace {
			workspace = one
		}
	}
	service.mu.RLock()
	language := service.language
	service.mu.RUnlock()
	tag := "en"
	if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.Locale != "" {
		tag = set.Locale
	} else if language != nil {
		if people, err := data.PeopleByPK(ctx, workspace, []int64{invite.InvitedBy}); err == nil {
			if read, err := language(ctx, people[invite.InvitedBy].AccountID); err == nil {
				tag = read
			}
		}
	}
	return workspace, delivery.WrittenLanguage(tag), nil
}
