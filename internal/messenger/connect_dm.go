package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Direct messages with a person of another Leafen server (Slack Connect DMs):
// one met in a shared channel is opened as anyone else is, by
// conversations.open. The opener's server keeps it, as a shared channel's
// host does, and shares it with the other's server; that one keeps a copy,
// told of it by dm.open through the outbox ahead of what is said in it. One
// met in a channel a third server keeps is the other's own server's to
// share with, which that third introduces first: it never carries them.

// openRemoteDM is the caller's direct messages with a person of another
// server, made when there are none yet.
func (w *web) openRemoteDM(ctx context.Context, me caller, person int64, server, theirs string, call *slackapi.Call) (slackapi.Result, error) {
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || known.Trust == "blocked" {
		return nil, slackapi.Refuse("user_not_found")
	}
	if !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "connect"); err != nil {
		return nil, err
	}
	if err := keptFromConnect(ctx, me.data, me.workspace.Org, me.user.PK); err != nil {
		return nil, err
	}
	found, err := me.data.DirectMessage(ctx, me.workspace.Org, me.user.PK, person)
	if err == nil {
		if there, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, found); err == nil && arg(call, "prevent_creation") == "" {
			if err := w.putAway(ctx, me, there, false); err != nil {
				return nil, err
			}
		}
		return opened(found, true), nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if arg(call, "prevent_creation") == "true" || arg(call, "prevent_creation") == "1" {
		return slackapi.Answer(conversationsOpenAnswer{NoOp: true}), nil
	}
	if err := w.outsideRefused(); err != nil {
		return nil, err
	}
	// One met through a server not theirs is reached at theirs, which the
	// first introduces this one to (connect_homes.go).
	home, id, err := w.reachHome(ctx, me, person)
	if err != nil {
		return nil, err
	}
	known, server, theirs = home, home.ID, id
	// Their server says they are its own; one not reached now is told later.
	if _, err := w.federate(ctx, me.data, known.Address, "group.check", map[string]any{"users": []string{theirs}}); err != nil {
		var refusal *slackapi.Error
		if asRefusal(err, &refusal) {
			return nil, refusal
		}
	}
	var made store.Made
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		made, err = writer.Conversation(store.Conversation{Kind: "im", Org: me.workspace.Org, CreatedBy: me.user.PK, At: w.now(), Members: []int64{me.user.PK, person}})
		if err != nil || made.There {
			return err
		}
		return writer.AddConnectInvite(store.ConnectInvite{ID: newSecret("I", 8), Conversation: made.PK, Server: server, InvitedBy: me.user.PK, Status: "approved",
			CreatedAt: w.now().Unix(), Direction: "outgoing"})
	}); err != nil {
		return nil, err
	}
	if made.There {
		return opened(made.ID, true), nil
	}
	w.federation.forget()
	w.outbox.put(serverTarget+server, map[string]any{"op": "dm.open", "channel": made.ID, "user": theirs,
		"from": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me)}, "team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}})
	w.federation.send(server)
	// Made now: the opener's other screens put it on their list too.
	w.sayOpen(me, "im", made.ID, true)
	return opened(made.ID, false), nil
}

// takeDMOpen is another server's word that one of its people opened direct
// messages with someone here: a copy of them, kept by that server.
func (w *web) takeDMOpen(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Channel string `json:"channel"`
		User    string `json:"user"`
		From    struct{ ID, Name string }
		Team    struct{ ID, Name string }
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteIDOK(told.Channel) || !store.RemoteIDOK(told.From.ID) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	// An organization an administrator cut off isn't connected again by its
	// own people's asking.
	if theirs, err := data.TeamOf(ctx, told.Team.ID, server); err != nil || !theirs {
		return nil, errors.Join(err, slackapi.Refuse("not_connected"))
	}
	if _, err := data.ConversationPK(ctx, told.Channel); err == nil {
		return map[string]any{}, nil
	}
	pk, kind, err := data.UserPK(ctx, told.User)
	if err != nil || kind == "remote" {
		return nil, slackapi.Refuse("user_not_found")
	}
	workspace, ok, err := w.connectingWorkspace(ctx, data, told.User)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, slackapi.Refuse("user_not_found")
	}
	if set, err := settingsOf(ctx, data, workspace.ID); err != nil || !set.ConnectOn {
		return nil, slackapi.Refuse("restricted_action")
	}
	var opener store.User
	var made store.Made
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KnowTeam(told.Team.ID, server, told.Team.Name, w.now()); err != nil {
			return err
		}
		if opener, err = writer.RemoteUser(workspace.Org, server, told.From.ID, told.From.Name, "", w.now()); err != nil {
			return err
		}
		if made, err = writer.ImportedConversation(told.Channel, store.Conversation{Kind: "im", Org: workspace.Org, CreatedBy: opener.PK, At: w.now(),
			Members: []int64{pk, opener.PK}}); err != nil {
			return err
		}
		if err := writer.HostedBy(made.PK, server); err != nil {
			return err
		}
		return writer.AddConnectInvite(store.ConnectInvite{ID: newSecret("I", 8), Conversation: made.PK, Server: server, InvitedBy: opener.PK, Status: "approved",
			CreatedAt: w.now().Unix(), Direction: "incoming", Host: from})
	}); err != nil {
		return nil, err
	}
	if accounts, err := data.AccountsOf(ctx, []int64{pk}); err == nil {
		w.live.Send([]string{accounts[pk]}, realtime.Event{"type": "im_created", "user": opener.ID, "channel": map[string]any{"id": made.ID}})
	}
	return map[string]any{}, nil
}

// personWorkspace is a workspace a person here is in.
func (w *web) personWorkspace(ctx context.Context, data *store.Store, id string) (store.Workspace, bool) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, false
	}
	for _, workspace := range workspaces {
		if person, err := data.PersonByID(ctx, workspace, id); err == nil && person.Here() && !person.Deactivated {
			return workspace, true
		}
	}
	return store.Workspace{}, false
}

// connectingWorkspace is a workspace a person here takes another
// organization's invitations in — a channel's by name, a direct message's —
// as Slack Connect's are all members' by default but not guests' or
// frontline members' (frontline_connect.go): one they are a member of. One
// here only as either is refused (user_is_restricted), as they couldn't
// answer it; found is false for one here in none.
func (w *web) connectingWorkspace(ctx context.Context, data *store.Store, id string) (place store.Workspace, found bool, err error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return place, false, err
	}
	for _, workspace := range workspaces {
		person, err := data.PersonByID(ctx, workspace, id)
		if err != nil || !person.Here() || person.Deactivated {
			continue
		}
		if !isGuest(person.Role) {
			frontline, err := data.IsFrontline(ctx, workspace.Org, person.PK)
			if err != nil {
				return place, false, err
			} else if !frontline {
				return workspace, true, nil
			}
		}
		found = true
	}
	if found {
		return place, true, slackapi.Refuse("user_is_restricted")
	}
	return place, false, nil
}
