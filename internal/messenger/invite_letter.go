package messenger

import (
	"context"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// inviteWords are an invitation mail's words in the two languages the server
// writes.
var inviteWords = map[string]map[string]string{
	delivery.Korean:  {"subject": "%s님이 %s에 초대했습니다", "line": "%s님이 메신저의 %s 워크스페이스에서 함께하자고 초대했습니다.", "open": "지금 참여하기"},
	delivery.English: {"subject": "%s invited you to %s", "line": "%s invited you to work together in %s, a workspace of the messenger.", "open": "Join now"},
}

// inviteLetter is the mail of an invitation to an address.
func (service *Service) inviteLetter(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Letter, error) {
	letter := delivery.Letter{Skip: map[string]string{}}
	data := service.Data()
	if data == nil {
		return letter, errNotOpen
	}
	invite, err := data.InviteByID(ctx, strings.TrimPrefix(item.ID, inviteItem))
	if errors.Is(err, store.ErrNotFound) || err == nil && !invite.Waits(now) {
		letter.Skip[item.ID] = delivery.InvitationGone
		return letter, nil
	} else if err != nil {
		return letter, err
	}
	letter.Write = func(ctx context.Context) (delivery.Mail, error) {
		link, err := service.inviteLink(ctx, data, invite)
		if err != nil {
			return delivery.Mail{}, err
		}
		workspaces, err := data.Workspaces(ctx)
		if err != nil {
			return delivery.Mail{}, err
		}
		workspace := store.Workspace{ID: invite.Workspace}
		for _, one := range workspaces {
			if one.ID == invite.Workspace {
				workspace = one
			}
		}
		people, err := data.PeopleByPK(ctx, workspace, []int64{invite.InvitedBy})
		if err != nil {
			return delivery.Mail{}, err
		}
		service.mu.RLock()
		server, language := service.notices.server, service.language
		service.mu.RUnlock()
		origin, tag := server.LinkOrigin(), "en"
		// In the workspace's language (admin › settings), else that of
		// whoever invites: nothing is known of theirs.
		if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.Locale != "" {
			tag = set.Locale
		} else if language != nil {
			if read, err := language(ctx, people[invite.InvitedBy].AccountID); err == nil {
				tag = read
			}
		}
		written := delivery.WrittenLanguage(tag)
		words := inviteWords[written]
		if words == nil {
			words = inviteWords[delivery.English]
		}
		by := people[invite.InvitedBy].Name()
		plain := strings.Replace(strings.Replace(words["line"], "%s", by, 1), "%s", workspace.Name, 1) + "\r\n"
		if invite.Message != "" {
			plain += "\r\n" + strings.ReplaceAll(invite.Message, "\n", "\r\n") + "\r\n"
		}
		// Without an address others open the server at, it goes with no link (delivery.InvitationWay).
		way, action := delivery.InvitationWay(written, origin, link, words["open"])
		return delivery.Mail{Subject: strings.Replace(strings.Replace(words["subject"], "%s", by, 1), "%s", workspace.Name, 1), Plain: plain + "\r\n" + way,
			Language: written, Origin: origin, Narrow: true, Invitation: link, Action: action}, nil
	}
	return letter, nil
}
