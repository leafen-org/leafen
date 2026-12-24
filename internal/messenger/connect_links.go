package messenger

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A channel's link for other organizations: anyone who has it may post and
// invite their coworkers, for 14 days. One in the channel makes a new one each
// time they copy it (conversations.inviteSharedLink); its secret is kept here
// only as a hash, so the link is given once, as it is made. Whoever of another
// server takes it comes in as one invited by email does (connect_invites.go),
// by an invitation of their own the link makes as they take it, which their
// server keeps by its ID. Its maker or the workspace's administrators turn it
// off (conversations.disableSharedInviteLink), and those who took it and wait
// on an administrator's approval are let go with it.

// shareLinkLife is how long a share link lets people in.
const shareLinkLife = 14 * 24 * time.Hour

func (w *web) registerShareLinks(api *slackapi.API) {
	api.Handle(conversationsInviteSharedLinkMethod, changing(w.inviteSharedLink))
	api.Handle(conversationsDisableSharedInviteLinkMethod, changing(w.disableSharedInviteLink))
}

func (w *web) inviteSharedLink(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return nil, slackapi.Refuse("invalid_channel_type")
	case channel.Archived:
		return nil, slackapi.Refuse("channel_archived")
	case channel.General:
		return nil, slackapi.Refuse("cannot_share_mandatory_channel")
	case !channel.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	case channel.Copy:
		// Another server's channel: its host invites other organizations.
		return nil, slackapi.Refuse("restricted_action")
	}
	if err := w.refuseAct(ctx, me, channel, "can_invite_external"); err != nil {
		return nil, err
	}
	if err := w.mayInviteOutside(ctx, me); err != nil {
		return nil, err
	}
	// A workspace whose administrators look at invitations first has no
	// link for anyone made by a member.
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	if set.ConnectRequests && !w.isAdminCaller(ctx, me) {
		return nil, slackapi.Refuse("restricted_action")
	}
	private, err := w.identity(ctx, me.data)
	if err != nil {
		return nil, err
	}
	made, secret := w.now(), newSecret("", 16)
	link := store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, InvitedBy: me.user.PK, Status: "pending", CreatedAt: made.Unix(), MadeMs: made.UnixMilli(),
		Direction: "outgoing", SecretHash: store.ShareLinkHash(secret), ExpiresAt: made.Add(shareLinkLife).Unix()}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AddConnectInvite(link) }); err != nil {
		return nil, err
	}
	return slackapi.Answer(inviteSharedLinkAnswer{InviteID: link.ID, URL: inviteLink(w.issuer(), link.ID, secret, private), DateExpire: link.ExpiresAt}), nil
}

func (w *web) disableSharedInviteLink(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	link, err := me.data.ConnectInviteByID(ctx, arg(call, "invite_id"))
	if err != nil || link.ExpiresAt == 0 || link.Direction != "outgoing" {
		return nil, refusedFor(err, "invite_not_found")
	}
	if channel, err := me.data.ChannelByPK(ctx, 0, link.Conversation); err != nil || channel.Org != me.workspace.Org {
		return nil, slackapi.Refuse("invite_not_found")
	}
	if link.InvitedBy != me.user.PK && !w.isAdminCaller(ctx, me) {
		return nil, slackapi.Refuse("restricted_action")
	}
	var waiting []string
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		waiting, err = writer.EndLink(link.ID, w.now())
		return err
	}); errors.Is(err, store.ErrMoved) {
		// Off already, by another or as it ran out: as asked.
		return slackapi.Result{}, nil
	} else if err != nil {
		return nil, err
	}
	// Those waiting on approval are let go: their servers put the copies away.
	for _, id := range waiting {
		if taken, err := me.data.ConnectInviteByID(ctx, id); err == nil && taken.Server != "" {
			w.outbox.put(serverTarget+taken.Server, map[string]any{"op": "invite.declined", "invite_id": keptAs(taken)})
			w.federation.send(taken.Server)
		}
	}
	return slackapi.Result{}, nil
}

// linkTaken is what another server's person takes by a share link: the
// invitation they took by it before — taking it again gives them the
// same — or, the link still letting people in, the link itself, of which
// takeAccepted makes theirs.
func linkTaken(ctx context.Context, data *store.Store, key ed25519.PublicKey, asked accepted, link store.ConnectInvite, now time.Time) (store.ConnectInvite, bool, error) {
	if link.Direction != "outgoing" || subtle.ConstantTimeCompare([]byte(link.SecretHash), []byte(store.ShareLinkHash(asked.Secret))) != 1 {
		return store.ConnectInvite{}, false, slackapi.Refuse("invalid_link")
	}
	taken, err := data.LinkTaken(ctx, link.ID, "S"+strings.ToUpper(fingerprint(key)), asked.User.ID)
	switch {
	case err == nil && (taken.Status == "accepted" || taken.Status == "approved"):
		return taken, true, nil
	case err == nil:
		// Declined, or let go as the link was turned off.
		return store.ConnectInvite{}, false, slackapi.Refuse("invite_used")
	case !errors.Is(err, store.ErrNotFound):
		return store.ConnectInvite{}, false, err
	case !linkOpen(link, now):
		return store.ConnectInvite{}, false, slackapi.Refuse("invite_expired")
	}
	return link, false, nil
}

// linkOpen says whether a share link still lets people in.
func linkOpen(link store.ConnectInvite, now time.Time) bool {
	return link.Status == "pending" && now.Unix() < link.ExpiresAt
}

// takenByLink is the invitation someone of another server takes by a share
// link, theirs from then on.
func takenByLink(link store.ConnectInvite, server, team, email, status, accepting string, now time.Time) store.ConnectInvite {
	return store.ConnectInvite{ID: newSecret("I", 8), Conversation: link.Conversation, Server: server, Email: email, Team: team, InvitedBy: link.InvitedBy, Status: status,
		CreatedAt: now.Unix(), MadeMs: link.MadeMs, Limited: link.Limited, Direction: "outgoing", Accepting: accepting, Link: link.ID}
}

// declinedLeaves takes out of a copy shared still by others' invitations
// the one whose own invitation was declined or let go with its link.
func (w *web) declinedLeaves(ctx context.Context, me caller, channel store.Channel) error {
	if me.user.PK == 0 {
		return nil
	}
	left := false
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		left, err = writer.Leave(channel.PK, me.user.PK)
		return err
	}); err != nil || !left {
		return err
	}
	w.live.Send([]string{me.account.UserID}, leftEvent(channel, me.user.ID, ""))
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "member_left_channel", "user": me.user.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
	}
	return nil
}

// keptByLink is what a server older than share links accepts by one with:
// it keeps the invitation by the link's ID, which it asked with, not by the
// one made of the link for its person — so what becomes of it is told to
// it by the link's (keptAs).
func keptByLink(accepting []byte, link string) []byte {
	var fields map[string]any
	if json.Unmarshal(accepting, &fields) != nil {
		return accepting
	}
	fields["kept_as"] = link
	if again, err := json.Marshal(fields); err == nil {
		return again
	}
	return accepting
}

// keptAs is the ID the accepting server keeps an invitation by: its own,
// or the share link's it was taken by (keptByLink).
func keptAs(invite store.ConnectInvite) string {
	var kept struct {
		As string `json:"kept_as"`
	}
	if json.Unmarshal([]byte(invite.Accepting), &kept) == nil && kept.As != "" {
		return kept.As
	}
	return invite.ID
}
