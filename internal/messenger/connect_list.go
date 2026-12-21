package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The invitations to share a channel with another organization, as the
// directory's "초대" tab and Slack's conversations.listConnectInvites list
// them: those sent here — by email, or a share link — and those taken here.

// inviteObject is an invitation as listConnectInvites says it.
func (w *web) inviteObject(ctx context.Context, me caller, invite store.ConnectInvite) map[string]any {
	channel, _ := me.data.ChannelByPK(ctx, me.user.PK, invite.Conversation)
	people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{invite.InvitedBy})
	inviter := map[string]any{"id": people[invite.InvitedBy].ID, "name": people[invite.InvitedBy].RealName}
	status := map[string]string{"pending": "sent", "accepted": "accepted", "approved": "approved", "declined": "declined", "revoked": "revoked"}[invite.Status]
	// A share link's secret is kept as a hash: it is given once, as it is made.
	// One no longer waiting — declined, revoked, taken — opens nothing, and
	// isn't given again.
	link := ""
	if private, err := w.identity(ctx, me.data); err == nil && invite.Direction == "outgoing" && invite.Status == "pending" && invite.Requested != 1 && invite.Secret.Kept() {
		if secret, err := me.data.Unseal(invite.Secret); err == nil {
			link = inviteLink(w.issuer(), invite.ID, secret, private)
		}
	}
	// One taken here was the other organization's: its server's, as known.
	team := map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}
	if teams, err := me.data.ExternalTeams(ctx); err == nil && invite.Direction == "incoming" {
		for _, one := range teams {
			if one.Server == invite.Server {
				team = map[string]any{"id": one.ID, "name": one.Name}
				break
			}
		}
	}
	object := map[string]any{"direction": invite.Direction, "status": status, "invite_type": "channel", "date_last_updated": max(invite.DecidedAt, invite.CreatedAt),
		"invite": map[string]any{"id": invite.ID, "date_created": invite.CreatedAt, "inviting_team": team,
			"inviting_user": inviter, "recipient_email": invite.Email, "link": link},
		"channel": map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private", "is_im": false}}
	// A share link says until when it lets people in, and that it ran out.
	if invite.ExpiresAt > 0 {
		object["invite"].(map[string]any)["date_expire"] = invite.ExpiresAt
		if invite.Status == "pending" && !linkOpen(invite, w.now()) {
			object["status"] = "expired"
		}
	}
	if invite.Accepting != "" {
		var accepting map[string]any
		_ = json.Unmarshal([]byte(invite.Accepting), &accepting)
		approval := map[string]string{"accepted": "pending_approval", "approved": "approved", "declined": "declined"}[invite.Status]
		accepting["approval_status"], accepting["date_accepted"] = approval, invite.DecidedAt
		// The ID another server keeps it by is the two servers' own.
		delete(accepting, "kept_as")
		object["acceptances"] = []map[string]any{accepting}
	}
	return object
}

func (w *web) listConnectInvites(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// Slack's method lists those still waiting; the directory's "초대" tab
	// lists every one, decided or turned off too (include_decided, ours).
	invites, err := me.data.ConnectInvites(ctx, me.workspace.Org, !flag(call, "include_decided"))
	if err != nil {
		return nil, err
	}
	listed := []map[string]any{}
	for _, invite := range invites {
		// One's own, and an administrator's every one; one waiting on its
		// administrators is a request, not yet an invitation; a share link
		// run out waits on nothing.
		if invite.Requested == 1 || !flag(call, "include_decided") && invite.ExpiresAt > 0 && !linkOpen(invite, w.now()) {
			continue
		}
		// Direct messages shared with another server are no invitation.
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, invite.Conversation); err == nil && channel.Kind == "im" {
			continue
		}
		if invite.InvitedBy == me.user.PK || w.isAdminCaller(ctx, me) {
			listed = append(listed, w.inviteObject(ctx, me, invite))
		}
	}
	listed = append(listed, w.incomingObjects(ctx, me, w.isAdminCaller(ctx, me))...)
	return slackapi.Result{"invites": listed, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}
