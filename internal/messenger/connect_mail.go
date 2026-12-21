package messenger

import (
	"context"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// An invitation to another organization's person by email is mailed to
// them too, where the server mails: who invites, the channel, and the link
// to take in their own messenger. The link is the inviter's to send besides.

const connectItem = "c:"

var connectWords = map[string]map[string]string{
	delivery.Korean: {"subject": "%s님이 #%s 채널을 함께 쓰자고 초대했습니다",
		"line": "%s님이 #%s 채널을 함께 쓰자고 초대했습니다. 내 회사의 리펜 메신저에서 ‘채널 추가 › 초대 링크로 참여’에 아래 링크를 붙여넣으면 참여합니다.", "open": "초대 보기"},
	delivery.English: {"subject": "%s invited you to the channel #%s",
		"line": "%s invited you to work together in the channel #%s. Paste the link below into Add channels › Join a channel by its invitation link in your own organization’s Leafen messenger.", "open": "See the invitation"},
}

// mailConnect has an invitation's link mailed to its address, where the
// server mails; nothing is said when it doesn't.
func (w *web) mailConnect(ctx context.Context, invite store.ConnectInvite) {
	if invite.Email == "" {
		return
	}
	if mails, err := w.mails(ctx); err != nil || !mails {
		return
	}
	w.service.mu.RLock()
	outbox := w.service.notices.mail
	w.service.mu.RUnlock()
	if outbox == nil {
		return
	}
	now := w.now().UnixMilli()
	if outbox.Queue(ctx, nil, now, delivery.Queued{ID: connectItem + invite.ID, Place: Name, Address: invite.Email, Due: now}) == nil {
		outbox.Wake()
	}
}

// connectLetter is the mail of an invitation to share a channel.
func (service *Service) connectLetter(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Letter, error) {
	letter := delivery.Letter{Skip: map[string]string{}}
	data := service.Data()
	if data == nil {
		return letter, errNotOpen
	}
	invite, err := data.ConnectInviteByID(ctx, strings.TrimPrefix(item.ID, connectItem))
	if err != nil || invite.Status != "pending" || invite.Requested == 1 || invite.Requested == 3 {
		letter.Skip[item.ID] = delivery.InvitationGone
		return letter, nil
	}
	letter.Write = func(ctx context.Context) (delivery.Mail, error) {
		service.mu.RLock()
		methods := service.web
		server := service.notices.server
		service.mu.RUnlock()
		private, err := methods.identity(ctx, data)
		if err != nil {
			return delivery.Mail{}, err
		}
		secret, err := data.Unseal(invite.Secret)
		if err != nil {
			return delivery.Mail{}, err
		}
		channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
		if err != nil {
			return delivery.Mail{}, err
		}
		people, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org, ID: firstWorkspace(channel)}, []int64{invite.InvitedBy})
		if err != nil {
			return delivery.Mail{}, err
		}
		tag := "en"
		if set, err := settingsOf(ctx, data, firstWorkspace(channel)); err == nil && set.Locale != "" {
			tag = set.Locale
		}
		written := delivery.WrittenLanguage(tag)
		words := connectWords[written]
		if words == nil {
			words = connectWords[delivery.English]
		}
		by, link := people[invite.InvitedBy].Name(), inviteLink(methods.issuer(), invite.ID, secret, private)
		said := func(shape string) string {
			return strings.Replace(strings.Replace(shape, "%s", by, 1), "%s", channel.Name, 1)
		}
		origin := ""
		if server != nil {
			origin = server.LinkOrigin()
		}
		plain := said(words["line"]) + "\r\n"
		// What the inviter wrote to them, under it.
		if invite.Note != "" {
			plain += "\r\n" + strings.ReplaceAll(invite.Note, "\n", "\r\n") + "\r\n"
		}
		// The link is the messenger's own, which the server mails as it is, by
		// the limits its invitation mails keep, as the inviter's.
		return delivery.Mail{Subject: said(words["subject"]), Plain: plain + "\r\n" + link + "\r\n", Language: written, Origin: origin, Narrow: true,
			Invitation: link, InvitationBy: people[invite.InvitedBy].AccountID, Action: delivery.MailAction{Label: words["open"], URL: link}}, nil
	}
	return letter, nil
}
