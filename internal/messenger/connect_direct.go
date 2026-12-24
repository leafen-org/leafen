package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Inviting someone of an organization already connected, by name: no link —
// their server is sent the invitation (invite.direct), it waits among their
// invitations (listConnectInvites' incoming) and they accept it there by its
// ID; an app's bot invited so hears of it (shared_channel_invite_received).

// inviteByName invites a person of another server, known here, to a channel.
func (w *web) inviteByName(ctx context.Context, me caller, channel store.Channel, who string, call *slackapi.Call) (slackapi.Result, error) {
	server, _, err := me.data.RemotePerson(ctx, who)
	if err != nil {
		return nil, slackapi.Refuse("user_not_found")
	}
	invitee, _, err := me.data.UserPK(ctx, who)
	if err != nil {
		return nil, slackapi.Refuse("user_not_found")
	}
	limited := true
	if _, given := call.Args["external_limited"]; given {
		limited = flag(call, "external_limited")
	}
	sealed, err := me.data.Seal(newSecret("", 16))
	if err != nil {
		return nil, err
	}
	made := w.now()
	invite := store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Server: server, InvitedBy: me.user.PK, Status: "pending", CreatedAt: made.Unix(),
		MadeMs: made.UnixMilli(), Secret: sealed, Limited: limited, Direction: "outgoing", Note: strings.TrimSpace(arg(call, "message")), Invitee: invitee}
	if invite.Requested, err = w.asksFirst(ctx, me); err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AddConnectInvite(invite) }); err != nil {
		return nil, err
	}
	if invite.Requested == 1 {
		w.tellAsked(ctx, me, invite, map[string]any{"invite_id": invite.ID, "user_id": who})
		return slackapi.Answer(inviteSharedAnswer{InviteID: invite.ID, Requested: true}), nil
	}
	return slackapi.Answer(inviteSharedAnswer{InviteID: invite.ID}), w.sendDirect(ctx, me.data, invite)
}

// asksFirst is what an invitation of the caller's begins as: waiting on the
// workspace's administrators (1), with nothing sent yet, where they look at
// a member's first; else nothing to wait for.
func (w *web) asksFirst(ctx context.Context, me caller) (int, error) {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err == nil && set.ConnectRequests && !w.isAdminCaller(ctx, me) {
		return 1, nil
	}
	return 0, err
}

// tellAsked tells the workspace's apps an invitation waits on its
// administrators, and whom it is for.
func (w *web) tellAsked(ctx context.Context, me caller, invite store.ConnectInvite, target map[string]any) {
	w.tellInvite(ctx, me.data, invite.ID, "shared_channel_invite_requested", map[string]any{"actor": map[string]any{"id": me.user.ID, "name": me.account.Name},
		"is_external_limited": invite.Limited, "target_users": []map[string]any{target}})
}

// sendDirect sends an invitation made by name to its person's server, as its
// inviter's.
func (w *web) sendDirect(ctx context.Context, data *store.Store, invite store.ConnectInvite) error {
	by, err := w.callerOfConversation(ctx, data, invite)
	if err != nil {
		return err
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return err
	}
	people, err := data.PeopleByPK(ctx, by.workspace, []int64{invite.Invitee})
	if err != nil {
		return err
	}
	_, theirs, err := data.RemotePerson(ctx, people[invite.Invitee].ID)
	if err != nil {
		return found(err, "user_not_found")
	}
	secret, err := data.Unseal(invite.Secret)
	if err != nil {
		return err
	}
	w.outbox.putSealed(data, serverTarget+invite.Server, map[string]any{"op": "invite.direct", "invite_id": invite.ID, "secret": secret, "user": theirs, "message": invite.Note,
		"channel":       sharedName(channel),
		"inviting_team": map[string]any{"id": by.workspace.ID, "name": by.workspace.Name}, "inviting_user": map[string]any{"id": by.user.ID, "name": w.callerName(ctx, by)}})
	w.federation.send(invite.Server)
	return nil
}

// takeDirect is an invitation of another server's to someone here by name.
func (w *web) takeDirect(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Invite string `json:"invite_id"`
		Secret string `json:"secret"`
		User   string `json:"user"`
		// What the invitation says of itself, and no more of it, is kept.
		Channel struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Private bool   `json:"is_private"`
		} `json:"channel"`
		Team struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"inviting_team"`
		Inviter struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"inviting_user"`
		Note string `json:"message"`
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteInviteOK(told.Invite) || !store.RemoteInviteOK(told.Secret) || !store.RemoteIDOK(told.Channel.ID) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if theirs, err := data.TeamOf(ctx, told.Team.ID, server); err != nil || !theirs {
		return nil, errors.Join(err, slackapi.Refuse("not_connected"))
	}
	pk, kind, err := data.UserPK(ctx, told.User)
	if err != nil || kind == "remote" {
		return nil, slackapi.Refuse("user_not_found")
	}
	// A guest is sent none they couldn't answer; an app's bot hears of it.
	var where store.Workspace
	var ok bool
	if kind == "bot" {
		where, ok = w.personWorkspace(ctx, data, told.User)
	} else if where, ok, err = w.connectingWorkspace(ctx, data, told.User); err != nil {
		return nil, err
	}
	if ok {
		if set, err := settingsOf(ctx, data, where.ID); err != nil || !set.ConnectOn {
			return nil, slackapi.Refuse("restricted_action")
		}
	}
	if !store.RemoteIDOK(told.Inviter.ID) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// One whose sender they blocked never reaches them, and its sender isn't
	// told (connect_ignored.go).
	if blocked, err := blocksInviter(ctx, data, pk, server, told.Inviter.ID); err != nil || blocked {
		return map[string]any{}, err
	}
	about := map[string]any{"invite_id": told.Invite, "user": told.User,
		"channel":       map[string]any{"id": told.Channel.ID, "name": store.RemoteName(told.Channel.Name), "is_private": told.Channel.Private},
		"inviting_team": map[string]any{"id": told.Team.ID, "name": store.RemoteName(told.Team.Name)},
		"inviting_user": map[string]any{"id": told.Inviter.ID, "name": store.RemoteName(told.Inviter.Name)}}
	// Its note, no longer than one written here may be.
	if note := []rune(strings.TrimSpace(told.Note)); len(note) > 0 {
		about["message"] = string(note[:min(len(note), mostInviteNote)])
	}
	raw, _ := json.Marshal(about)
	came := w.now()
	secret, err := data.Seal(told.Secret)
	if err != nil {
		return nil, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddIncomingInvite(store.IncomingInvite{ID: told.Invite, Host: from, Server: server, Secret: secret, User: pk, About: string(raw),
			CreatedAt: came.Unix(), MadeMs: came.UnixMilli()})
	}); err != nil {
		return nil, err
	}
	// Taken at once where the workspace says so and asks no approval.
	if workspace, ok := w.personWorkspace(ctx, data, told.User); ok && kind != "bot" {
		if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.ConnectAutoAccept && !set.ConnectApproval {
			guard.Go("shared channel taken at once", func() { w.autoAccept(workspace.ID, pk, told.Invite, set.ConnectAutoPrivate) })
			return map[string]any{}, nil
		}
	}
	// An app's bot hears of it, its app alone where it is installed (the
	// channel is the other server's, of no workspace here); a person sees it
	// among their invitations.
	if kind == "bot" {
		event := realtime.Event{"type": "shared_channel_invite_received", "channel": about["channel"], "invite": map[string]any{"id": told.Invite,
			"date_created": w.now().Unix(), "inviting_team": about["inviting_team"], "inviting_user": about["inviting_user"], "recipient_user_id": told.User},
			placesKey: w.homeOf(ctx, data, pk), selfKey: told.User}
		w.apps.hear(event)
	} else if accounts, err := data.AccountsOf(ctx, []int64{pk}); err == nil {
		for _, account := range accounts {
			w.live.Send([]string{account}, inviteReceivedEvent(told.Invite))
		}
	}
	return map[string]any{}, nil
}

// incomingObjects are the invitations other servers sent to people here,
// as listConnectInvites says them.
func (w *web) incomingObjects(ctx context.Context, me caller, all bool) []connectInviteWire {
	// A guest or a frontline member may answer none (connectingWorkspace), so
	// is shown none, those sent before they were one too.
	if !all {
		person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
		if err != nil || isGuest(person.Role) || keptFromConnect(ctx, me.data, me.workspace.Org, me.user.PK) != nil {
			return nil
		}
	}
	invites, err := me.data.IncomingInvites(ctx, me.user.PK, all)
	if err != nil {
		return nil
	}
	listed := []connectInviteWire{}
	for _, one := range invites {
		// What its server told of it as it came (takeDirect).
		var about struct {
			Channel      *connectChannelWire `json:"channel"`
			InvitingTeam *connectTeamWire    `json:"inviting_team"`
			InvitingUser *connectUserWire    `json:"inviting_user"`
			Message      string              `json:"message"`
		}
		_ = json.Unmarshal([]byte(one.About), &about)
		people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{one.User})
		recipient := people[one.User].ID
		listed = append(listed, connectInviteWire{Direction: "incoming", Status: "sent", InviteType: "channel", DateLastUpdated: one.CreatedAt,
			Invite: connectInviteDetailWire{ID: one.ID, DateCreated: one.CreatedAt, InvitingTeam: about.InvitingTeam, InvitingUser: about.InvitingUser,
				RecipientUserID: &recipient, Message: &about.Message}, Channel: about.Channel})
	}
	return listed
}

// inviteReceivedEvent tells one an invitation of another organization's
// waits among theirs.
func inviteReceivedEvent(invite string) realtime.Event {
	return realtime.Event(slackapi.Fields(connectInviteReceivedEventWire{Type: connectInviteReceivedEvent, InviteID: invite}))
}

// autoAccept takes an invitation for its person, once the server that sent
// it has its answer.
func (w *web) autoAccept(workspace string, user int64, invite string, private bool) {
	ctx := context.Background()
	data := w.service.Data()
	if data == nil {
		return
	}
	me, err := w.callerOf(ctx, data, workspace, user)
	if err != nil {
		return
	}
	args := map[string]any{"invite_id": invite}
	if private {
		args["is_private"] = "true"
	}
	if _, err := w.api.Do(ctx, conversationsAcceptSharedInviteMethod, me, w.origin(), args); err != nil {
		// It waits among their invitations, for them to take: under another
		// name, for one.
		w.live.Send([]string{me.account.UserID}, inviteReceivedEvent(invite))
	}
}
