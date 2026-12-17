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

// Inviting someone of an organization already connected, by name, as Slack
// Connect does between organizations that know each other: no link — their
// server is sent the invitation (invite.direct), it waits among their
// invitations (listConnectInvites' incoming) and they accept it there by its
// ID; an app's bot invited so hears of it (shared_channel_invite_received).

// inviteByName invites a person of another server, known here, to a channel.
func (w *web) inviteByName(ctx context.Context, me caller, channel store.Channel, who string, call *slackapi.Call) (slackapi.Result, error) {
	server, theirs, err := me.data.RemotePerson(ctx, who)
	if err != nil {
		return nil, slackapi.Refuse("user_not_found")
	}
	limited := true
	if _, given := call.Args["external_limited"]; given {
		limited = flag(call, "external_limited")
	}
	made := w.now()
	invite := store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Server: server, InvitedBy: me.user.PK, Status: "pending", CreatedAt: made.Unix(),
		MadeMs: made.UnixMilli(), Secret: newSecret("", 16), Limited: limited, Direction: "outgoing", Note: strings.TrimSpace(arg(call, "message"))}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AddConnectInvite(invite) }); err != nil {
		return nil, err
	}
	w.outbox.put(serverTarget+server, map[string]any{"op": "invite.direct", "invite_id": invite.ID, "secret": invite.Secret, "user": theirs, "message": invite.Note,
		"channel":       map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private"},
		"inviting_team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}, "inviting_user": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me)}})
	w.federation.send(server)
	return slackapi.Result{"invite_id": invite.ID, "is_legacy_shared_channel": false}, nil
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
	if workspace, ok := w.personWorkspace(ctx, data, told.User); ok {
		if set, err := settingsOf(ctx, data, workspace.ID); err != nil || !set.ConnectOn {
			return nil, slackapi.Refuse("restricted_action")
		}
	}
	if !store.RemoteIDOK(told.Inviter.ID) {
		return nil, slackapi.Refuse("invalid_arguments")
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
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddIncomingInvite(store.IncomingInvite{ID: told.Invite, Host: from, Server: server, Secret: told.Secret, User: pk, About: string(raw),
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
			w.live.Send([]string{account}, realtime.Event{"type": "connect_invite_received", "invite_id": told.Invite})
		}
	}
	return map[string]any{}, nil
}

// incomingObjects are the invitations other servers sent to people here,
// as listConnectInvites says them.
func (w *web) incomingObjects(ctx context.Context, me caller, all bool) []map[string]any {
	invites, err := me.data.IncomingInvites(ctx, me.user.PK, all)
	if err != nil {
		return nil
	}
	listed := []map[string]any{}
	for _, one := range invites {
		about := map[string]any{}
		_ = json.Unmarshal([]byte(one.About), &about)
		people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{one.User})
		note, _ := about["message"].(string)
		listed = append(listed, map[string]any{"direction": "incoming", "status": "sent", "invite_type": "channel", "date_last_updated": one.CreatedAt,
			"invite": map[string]any{"id": one.ID, "date_created": one.CreatedAt, "inviting_team": about["inviting_team"], "inviting_user": about["inviting_user"],
				"recipient_user_id": people[one.User].ID, "message": note}, "channel": about["channel"]})
	}
	return listed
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
	if _, err := w.api.Do(ctx, "conversations.acceptSharedInvite", me, w.origin(), args); err != nil {
		// It waits among their invitations, for them to take: under another
		// name, for one.
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "connect_invite_received", "invite_id": invite})
	}
}
