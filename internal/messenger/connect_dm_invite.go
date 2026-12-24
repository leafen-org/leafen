package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An invitation to direct messages with someone of an organization not yet
// connected, from a new message: by their email, a link mailed to them where
// the server mails and the inviter's to send besides. Taken in their own
// messenger as a channel's invitation is, it makes the direct messages here —
// kept by the inviter's server — and their copy there.

const (
	dmItem         = "d:"
	dmInvitePrefix = "IM"
)

// inviteSharedDM invites someone of another organization to direct messages
// (the messenger's own method).
func (w *web) inviteSharedDM(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	address, err := mail.ParseAddress(strings.TrimSpace(arg(call, "email")))
	if err != nil {
		return nil, slackapi.Refuse("invalid_email")
	}
	if err := w.outsideRefused(); err != nil {
		return nil, err
	}
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "dms"); err != nil {
		return nil, err
	}
	private, err := w.identity(ctx, me.data)
	if err != nil {
		return nil, err
	}
	// Its ID says it is one to direct messages (IM…), so the server taking it
	// knows before it is taken.
	made, secret := w.now(), newSecret("", 16)
	sealed, err := me.data.Seal(secret)
	if err != nil {
		return nil, err
	}
	invite := store.DMInvite{ID: newSecret(dmInvitePrefix, 8), InvitedBy: me.user.PK, Org: me.workspace.Org, Workspace: me.workspace.ID, Email: strings.ToLower(address.Address),
		Secret: sealed, CreatedAt: made.Unix(), MadeMs: made.UnixMilli()}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AddDMInvite(invite) }); err != nil {
		return nil, err
	}
	w.mailDM(ctx, invite)
	return slackapi.Answer(inviteSharedDMAnswer{InviteID: invite.ID, URL: inviteLink(w.issuer(), invite.ID, secret, private)}), nil
}

// mayAcceptDM is the invitation to direct messages another server's person
// takes, as far as they may.
func (w *web) mayAcceptDM(ctx context.Context, data *store.Store, key ed25519.PublicKey, asked accepted) (store.DMInvite, error) {
	invite, err := data.DMInviteByID(ctx, asked.Invite)
	if err != nil {
		return invite, found(err, "invite_not_found")
	}
	switch {
	case !isSecret(data, invite.Secret, asked.Secret):
		return invite, slackapi.Refuse("invalid_link")
	case !strings.EqualFold(invite.Email, asked.User.Email):
		return invite, slackapi.Refuse("email_does_not_match")
	}
	if err := refuseBeforeCut(ctx, data, "S"+strings.ToUpper(fingerprint(key)), invite.MadeMs); err != nil {
		return invite, err
	}
	if invite.Status != "pending" {
		// Whoever took it, and had their server stop half way, is given the
		// same.
		taken, err := data.RemoteUserOf(ctx, "S"+strings.ToUpper(fingerprint(key)), asked.User.ID)
		if err == nil {
			_, err = data.DirectMessage(ctx, invite.Org, invite.InvitedBy, taken.PK)
		}
		if err != nil {
			return invite, found(err, "invite_used")
		}
	}
	if set, err := settingsOf(ctx, data, invite.Workspace); err != nil || !set.ConnectOn {
		return invite, slackapi.Refuse("restricted_action")
	}
	return invite, nil
}

// takeDMAccepted is an invitation to direct messages taken on another
// server: the direct messages, made here.
func (w *web) takeDMAccepted(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, asked accepted) (map[string]any, error) {
	invite, err := w.mayAcceptDM(ctx, data, key, asked)
	if err != nil {
		return nil, err
	}
	server := store.RemoteServer{ID: "S" + strings.ToUpper(fingerprint(key)), Name: asked.Team.Name, Address: from,
		PublicKey: base64.StdEncoding.EncodeToString(key), Trust: "trusted", CreatedAt: w.now().Unix()}
	var person store.User
	aside := ""
	if err := data.Write(ctx, func(writer *store.Writer) error {
		// One not known yet had its key fetched at the address it asks from
		// (verify): it takes the place of another known there before.
		var err error
		if aside, err = writer.KnowServerInPlace(server, w.now()); err != nil {
			return err
		}
		if err := writer.KnowTeam(asked.Team.ID, server.ID, asked.Team.Name, w.now()); err != nil {
			return err
		}
		// Read again where it is written, its organization's cuts with it:
		// one cut off meanwhile stays so.
		if err := writer.MadeBeforeCut(server.ID, invite.MadeMs); err != nil {
			return err
		}
		person, err = writer.RemoteUser(invite.Org, server.ID, asked.User.ID, asked.User.Name, "", w.now())
		return err
	}); err != nil {
		return nil, wordsRefused(err)
	}
	w.letGoSetAside(ctx, data, aside)
	conversation, err := data.DirectMessage(ctx, invite.Org, invite.InvitedBy, person.PK)
	made := false
	if errors.Is(err, store.ErrNotFound) {
		var fresh store.Made
		if err = data.Write(ctx, func(writer *store.Writer) error {
			if fresh, err = writer.Conversation(store.Conversation{Kind: "im", Org: invite.Org, CreatedBy: invite.InvitedBy, At: w.now(),
				Members: []int64{invite.InvitedBy, person.PK}}); err != nil {
				return err
			}
			if fresh.There {
				return writer.TakeDMInvite(invite.ID, fresh.PK, w.now().Unix())
			}
			if err := writer.AddConnectInvite(store.ConnectInvite{ID: newSecret("I", 8), Conversation: fresh.PK, Server: server.ID, InvitedBy: invite.InvitedBy,
				Status: "approved", CreatedAt: w.now().Unix(), Direction: "outgoing"}); err != nil {
				return err
			}
			return writer.TakeDMInvite(invite.ID, fresh.PK, w.now().Unix())
		}); err != nil {
			return nil, err
		}
		conversation, made = fresh.ID, !fresh.There
	} else if err != nil {
		return nil, err
	}
	w.federation.forget()
	workspace := store.Workspace{ID: invite.Workspace, Org: invite.Org}
	people, err := data.PeopleByPK(ctx, workspace, []int64{invite.InvitedBy})
	if err != nil {
		return nil, err
	}
	inviter := people[invite.InvitedBy]
	if made {
		if accounts, err := data.AccountsOf(ctx, []int64{invite.InvitedBy}); err == nil {
			w.live.Send([]string{accounts[invite.InvitedBy]}, realtime.Event{"type": "im_created", "user": person.ID, "channel": map[string]any{"id": conversation}})
		}
	}
	teamName := ""
	if workspaces, err := data.Workspaces(ctx); err == nil {
		for _, one := range workspaces {
			if one.ID == invite.Workspace {
				teamName = one.Name
			}
		}
	}
	return map[string]any{"dm": true, "implicit_approval": true, "channel": map[string]any{"id": conversation},
		"inviter": map[string]any{"id": inviter.ID, "name": inviter.Name()}, "team": map[string]any{"id": invite.Workspace, "name": teamName}}, nil
}

// takeDMCopy keeps the copy of direct messages another server made as an
// invitation to them was taken here, made at sent in Unix milliseconds.
func (w *web) takeDMCopy(ctx context.Context, me caller, host string, key ed25519.PublicKey, invite string, sent int64, answer map[string]any) (slackapi.Result, error) {
	channel, _ := answer["channel"].(map[string]any)
	inviter, _ := answer["inviter"].(map[string]any)
	team, _ := answer["team"].(map[string]any)
	id, by, byName := mcpArg(channel, "id"), mcpArg(inviter, "id"), mcpArg(inviter, "name")
	if !store.RemoteIDOK(id) || !store.RemoteIDOK(by) {
		return nil, slackapi.Refuse("invalid_link")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if pk, err := me.data.ConversationPK(ctx, id); err == nil {
		_ = pk
		return slackapi.Answer(acceptSharedInviteAnswer{ImplicitApproval: true, ChannelID: id, InviteID: invite, IsIM: true}), nil
	}
	var made store.Made
	var opener store.User
	aside := ""
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Its key was fetched at its address, or known there: it takes the
		// place of another known there before.
		var err error
		if aside, err = writer.KnowServerInPlace(store.RemoteServer{ID: server, Name: mcpArg(team, "name"), Address: host, PublicKey: base64.StdEncoding.EncodeToString(key),
			Trust: "trusted", CreatedAt: w.now().Unix()}, w.now()); err != nil {
			return err
		}
		if err := writer.KnowTeam(mcpArg(team, "id"), server, mcpArg(team, "name"), w.now()); err != nil {
			return err
		}
		// Its host answered in between, and its organization's cuts are read
		// with it: one cut off here meanwhile stays so.
		if err := writer.MadeBeforeCut(server, sent); err != nil {
			return err
		}
		if opener, err = writer.RemoteUser(me.workspace.Org, server, by, byName, "", w.now()); err != nil {
			return err
		}
		if made, err = writer.ImportedConversation(id, store.Conversation{Kind: "im", Org: me.workspace.Org, CreatedBy: opener.PK, At: w.now(),
			Members: []int64{me.user.PK, opener.PK}}); err != nil {
			return err
		}
		if err := writer.HostedBy(made.PK, server); err != nil {
			return err
		}
		// What the two said before this copy was, if they did, comes.
		if err := writer.Fill(made.PK); err != nil {
			return err
		}
		return writer.TookInvite(store.ConnectInvite{ID: invite, Conversation: made.PK, Server: server, InvitedBy: opener.PK, Status: "approved",
			CreatedAt: w.now().Unix(), Direction: "incoming", Host: host})
	}); err != nil {
		return nil, wordsRefused(err)
	}
	w.letGoSetAside(ctx, me.data, aside)
	w.federation.fill(made.PK)
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "im_created", "user": opener.ID, "channel": map[string]any{"id": made.ID}})
	return slackapi.Answer(acceptSharedInviteAnswer{ImplicitApproval: true, ChannelID: made.ID, InviteID: invite, IsIM: true}), nil
}

var dmWords = map[string]map[string]string{
	delivery.Korean: {"subject": "%s님이 다이렉트 메시지로 초대했습니다",
		"line": "%s님이 리펜 메신저의 다이렉트 메시지로 초대했습니다. 내 회사의 리펜 메신저에서 ‘채널 추가 › 초대 링크로 참여’에 아래 링크를 붙여넣으면 대화가 열립니다.", "open": "초대 보기"},
	delivery.English: {"subject": "%s invited you to direct messages",
		"line": "%s invited you to talk in direct messages on Leafen messenger. Paste the link below into Add channels › Join a channel by its invitation link in your own organization’s Leafen messenger to open the conversation.",
		"open": "See the invitation"},
}

// mailDM has an invitation to direct messages mailed to its address, where
// the server mails.
func (w *web) mailDM(ctx context.Context, invite store.DMInvite) {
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
	if outbox.Queue(ctx, nil, now, delivery.Queued{ID: dmItem + invite.ID, Place: Name, Address: invite.Email, Due: now}) == nil {
		outbox.Wake()
	}
}

// dmLetter is the mail of an invitation to direct messages.
func (service *Service) dmLetter(ctx context.Context, item delivery.Queued, _ time.Time) (delivery.Letter, error) {
	letter := delivery.Letter{Skip: map[string]string{}}
	data := service.Data()
	if data == nil {
		return letter, errNotOpen
	}
	invite, err := data.DMInviteByID(ctx, strings.TrimPrefix(item.ID, dmItem))
	if err != nil || invite.Status != "pending" {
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
		people, err := data.PeopleByPK(ctx, store.Workspace{Org: invite.Org, ID: invite.Workspace}, []int64{invite.InvitedBy})
		if err != nil {
			return delivery.Mail{}, err
		}
		tag := "en"
		if set, err := settingsOf(ctx, data, invite.Workspace); err == nil && set.Locale != "" {
			tag = set.Locale
		}
		written := delivery.WrittenLanguage(tag)
		words := dmWords[written]
		if words == nil {
			words = dmWords[delivery.English]
		}
		by := people[invite.InvitedBy].Name()
		link := inviteLink(methods.issuer(), invite.ID, secret, private)
		origin := ""
		if server != nil {
			origin = server.LinkOrigin()
		}
		return delivery.Mail{Subject: strings.Replace(words["subject"], "%s", by, 1), Plain: strings.Replace(words["line"], "%s", by, 1) + "\r\n\r\n" + link + "\r\n",
			Language: written, Origin: origin, Narrow: true, Invitation: link, InvitationBy: people[invite.InvitedBy].AccountID,
			Action: delivery.MailAction{Label: words["open"], URL: link}}, nil
	}
	return letter, nil
}
