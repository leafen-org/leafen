package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The organizations of other servers this one shares channels with, as
// Slack Connect's: listed with their channels (team.externalTeams.list),
// disconnected from every channel at once (team.externalTeams.disconnect)
// or from one (admin.conversations.disconnectShared), their people moved
// between posting only and inviting too
// (conversations.externalInvitePermissions.set); and whether someone of
// theirs is reachable by email (users.discoverableContacts.lookup). A
// server cut from a channel has its copy archived (channel.unshared), the
// history kept.

func (w *web) registerConnectTeams(api *slackapi.API) {
	api.Handle("team.externalTeams.list", reading(w.externalTeamsList))
	api.Handle("team.externalTeams.disconnect", changing(w.externalTeamsDisconnect))
	api.Handle("admin.conversations.disconnectShared", changing(w.disconnectShared))
	api.Handle("conversations.externalInvitePermissions.set", changing(w.externalInvitePermissions))
	api.Handle("users.discoverableContacts.lookup", reading(w.discoverableContacts))
}

func (w *web) externalTeamsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	status := arg(call, "connection_status_filter")
	organizations := []map[string]any{}
	for _, team := range teams {
		// A copy cut off from its host is shared no more: the invitation it
		// was taken by is revoked with it.
		counts, _, err := me.data.TeamChannels(ctx, me.workspace.Org, team.ID)
		if err != nil {
			return nil, err
		}
		state := "CONNECTED"
		if team.Ended != 0 {
			state = "DISCONNECTED"
		}
		if team.Waits {
			state = "IN_REVIEW"
		}
		if status != "" && status != state {
			continue
		}
		organization := map[string]any{"team_id": team.ID, "team_name": team.Name, "team_domain": "",
			"public_channel_count": counts["public"], "private_channel_count": counts["private"], "im_channel_count": 0, "mpim_channel_count": 0,
			"connected_workspaces": []map[string]any{{"workspace_id": me.workspace.ID, "workspace_name": me.workspace.Name}}, "slack_connect_prefs": map[string]any{},
			"connection_status": state, "last_active_timestamp": team.ConnectedAt, "is_sponsored": false}
		// Leafen's own: why a connection goes nowhere now (federation_plain.go).
		if stopped := w.stoppedWith(ctx, me.data, team.Server); stopped != "" && state != "DISCONNECTED" {
			organization["stopped"] = stopped
		}
		organizations = append(organizations, organization)
	}
	answer := slackapi.Result{"organizations": organizations, "total_count": len(organizations), "response_metadata": map[string]any{"next_cursor": ""}}
	if stopped := w.plainWith(""); stopped != "" {
		answer["stopped"] = stopped
	}
	return answer, nil
}

// unshare cuts a server from a channel kept here: its invitations end, its
// people leave, and the server is told to archive its copy.
func (w *web) unshare(ctx context.Context, me caller, channel store.Channel, server, team string) error {
	if err := w.letGo(ctx, me, channel, server, team); err != nil {
		return err
	}
	w.outbox.put(serverTarget+server, map[string]any{"op": "channel.unshared", "channel": channel.ID})
	w.federation.send(server)
	return nil
}

// letGo ends a channel's sharing with a server here.
func (w *web) letGo(ctx context.Context, me caller, channel store.Channel, server, team string) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Unshare(channel.PK, server, w.now()) }); err != nil {
		return err
	}
	// Direct messages with them are archived for everyone in them, as
	// Slack's, their history kept: nobody leaves them.
	if channel.Kind == "im" || channel.Kind == "mpim" {
		w.federation.forget()
		if channel.Archived {
			return nil
		}
		by := ""
		if me.user.PK == 0 {
			known, err := me.data.RemoteServerByID(ctx, server)
			if err != nil {
				return err
			}
			by = known.Name
		}
		return w.archiveBy(ctx, me, channel, true, by, false)
	}
	theirs, err := me.data.OwnIDs(ctx, server)
	if err != nil {
		return err
	}
	// The servers still sharing it hear each of them leave, as a copy keeps
	// its members by its host's word; the one let go hears of it whole.
	w.federation.forget()
	for here := range theirs {
		if pk, _, err := me.data.UserPK(ctx, here); err == nil {
			left := false
			_ = me.data.Write(ctx, func(writer *store.Writer) error {
				var failed error
				left, failed = writer.Leave(channel.PK, pk)
				return failed
			})
			w.canvases.recheckPerson(pk)
			if left {
				w.federation.hear(realtime.Event{"type": "member_left_channel", "user": here, "channel": channel.ID,
					"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
			}
		}
	}
	still, _ := me.data.SharedServers(ctx, channel.PK)
	w.tellChannel(ctx, me, channel, realtime.Event{"type": "channel_unshared", "previously_connected_team_id": team, "channel": channel.ID, "is_ext_shared": len(still) > 0})
	return nil
}

// unshareAll cuts every server from a channel about to be deleted, so none
// goes on with a copy that looks alive.
func (w *web) unshareAll(ctx context.Context, me caller, channel store.Channel) error {
	servers, err := me.data.SharedServers(ctx, channel.PK)
	if err != nil {
		return err
	}
	for _, server := range servers {
		if err := w.unshare(ctx, me, channel, server.ID, ""); err != nil {
			return err
		}
	}
	return nil
}

func (w *web) externalTeamsDisconnect(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	team := arg(call, "target_team")
	if team == "" {
		return nil, slackapi.Refuse("missing_argument")
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	server := ""
	for _, one := range teams {
		if one.ID == team {
			server = one.Server
		}
	}
	if server == "" {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	_, pks, err := me.data.TeamChannels(ctx, me.workspace.Org, team)
	if err != nil {
		return nil, err
	}
	for _, pk := range pks {
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk); err == nil {
			if host, _ := me.data.HostOf(ctx, pk); host == "" {
				if err := w.unshare(ctx, me, channel, server, team); err != nil {
					return nil, err
				}
			} else {
				// A copy of theirs here is kept as it was, archived and
				// frozen, and its host sends it nothing more.
				_ = w.freezeCopy(ctx, me, channel, "")
				w.outbox.put(serverTarget+host, map[string]any{"op": "channel.left", "channel": channel.ID})
				w.federation.send(host)
			}
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EndTeam(team, w.now()) }); err != nil {
		return nil, err
	}
	// The other side is cut off too, after what it was told of each channel.
	w.outbox.put(serverTarget+server, map[string]any{"op": "team.disconnected"})
	w.federation.send(server)
	w.canvases.recheckPasses(server)
	return slackapi.Result{}, nil
}

// takeTeamCut is a server's word that its organization disconnected from
// this one: as in Slack, disconnecting ends it for both, so its
// organizations are disconnected here too, until a new invitation connects
// them again. What it kept of each channel it told before.
func (w *web) takeTeamCut(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, _ []byte) (map[string]any, error) {
	server := "S" + strings.ToUpper(fingerprint(key))
	teams, err := data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, team := range teams {
		if team.Server == server && team.Ended == 0 {
			if err := data.Write(ctx, func(writer *store.Writer) error { return writer.TeamCutThere(team.ID, w.now()) }); err != nil {
				return nil, err
			}
		}
	}
	w.canvases.recheckPasses(server)
	return map[string]any{}, nil
}

// takeLeft is a server's word that its organization ended its copy of a
// channel kept here: the channel is shared with it no more.
func (w *web) takeLeft(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	channel, server, ok, err := w.sharedWith(ctx, data, key, body, &struct{}{})
	if err != nil || !ok {
		return map[string]any{}, err
	}
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	return map[string]any{}, w.letGo(ctx, me, channel, server, "")
}

// takeMemberLeft is a server's word that one of its people is in their copy
// of a channel kept here no more.
func (w *web) takeMemberLeft(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	channel, server, ok, err := w.sharedWith(ctx, data, key, body, &told)
	if err != nil || !ok {
		return map[string]any{}, err
	}
	user, err := data.RemoteUserOf(ctx, server, told.User.ID)
	if err != nil {
		return map[string]any{}, nil
	}
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	err = w.takeOut(ctx, me, channel, store.Person{PK: user.PK, ID: user.ID})
	if refusal := (*slackapi.Error)(nil); err != nil && !asRefusal(err, &refusal) {
		return nil, err
	}
	return map[string]any{}, nil
}

// sharedWith is the channel kept here a server's word names, where it is
// shared with that server.
func (w *web) sharedWith(ctx context.Context, data *store.Store, key ed25519.PublicKey, body []byte, into any) (store.Channel, string, bool, error) {
	var told struct {
		Channel string `json:"channel"`
	}
	if json.Unmarshal(body, &told) != nil || json.Unmarshal(body, into) != nil {
		return store.Channel{}, "", false, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	pk, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return store.Channel{}, server, false, nil
	}
	shared, err := data.SharedServers(ctx, pk)
	if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
		return store.Channel{}, server, false, err
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	return channel, server, err == nil, err
}

// tellLeft has the server keeping a channel know that someone here is in
// its copy no more, so it lets them in nowhere by it.
func (w *web) tellLeft(ctx context.Context, data *store.Store, channel store.Channel, user string) {
	if host, elsewhere := w.hostElsewhere(ctx, data, channel); elsewhere && host.ID != "" {
		w.outbox.put(serverTarget+host.ID, map[string]any{"op": "member.left", "channel": channel.ID, "user": map[string]any{"id": user}})
		w.federation.send(host.ID)
	}
}

func (w *web) disconnectShared(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	pk, err := me.data.ConversationPK(ctx, arg(call, "channel_id"))
	if err != nil {
		return nil, slackapi.Refuse("channel_not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
	if err != nil || channel.Org != me.workspace.Org {
		return nil, slackapi.Refuse("channel_not_found")
	}
	if host, _ := me.data.HostOf(ctx, pk); host != "" {
		// Another organization's channel: this one takes itself off it, as
		// Slack's "remove your organization" — its copy here kept archived,
		// frozen —, never its host.
		if leaving := listed(call, "leaving_team_ids"); len(leaving) != 1 || leaving[0] != me.workspace.ID || channel.Frozen {
			return nil, slackapi.Refuse("cannot_kick_home_team")
		}
		if err := w.freezeCopy(ctx, me, channel, ""); err != nil {
			return nil, err
		}
		w.outbox.put(serverTarget+host, map[string]any{"op": "channel.left", "channel": channel.ID})
		w.federation.send(host)
		return slackapi.Result{}, nil
	}
	servers, err := me.data.SharedServers(ctx, pk)
	if err != nil {
		return nil, err
	}
	if len(servers) == 0 {
		return nil, slackapi.Refuse("no_teams_to_disconnect")
	}
	leaving := listed(call, "leaving_team_ids")
	if len(leaving) > 1 {
		return nil, slackapi.Refuse("leaving_team_required")
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		team := ""
		for _, one := range teams {
			if one.Server == server.ID {
				team = one.ID
			}
		}
		if len(leaving) == 1 && leaving[0] != team {
			continue
		}
		if err := w.unshare(ctx, me, channel, server.ID, team); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, nil
}

func (w *web) externalInvitePermissions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	action := arg(call, "action")
	if action != "upgrade" && action != "downgrade" {
		return nil, slackapi.Refuse("invalid_action")
	}
	pk, err := me.data.ConversationPK(ctx, arg(call, "channel"))
	if err != nil {
		return nil, slackapi.Refuse("channel_not_found")
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	server := ""
	for _, one := range teams {
		if one.ID == arg(call, "target_team") {
			server = one.Server
		}
	}
	if server == "" {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	var changed int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		changed, err = writer.SetInviteLimited(pk, server, action == "downgrade")
		return err
	}); err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	return slackapi.Result{}, nil
}

func (w *web) discoverableContacts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	email := strings.TrimSpace(arg(call, "email"))
	if email == "" || len(email) > 254 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	found, err := me.data.AcceptedBy(ctx, me.workspace.Org, email)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"is_discoverable": found}, nil
}

// takeUnshared is a host's word that this server was cut from a channel:
// the copy here is archived, its history kept.
func (w *web) takeUnshared(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Channel string `json:"channel"`
	}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	pk, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return map[string]any{}, nil
	}
	host, err := data.HostOf(ctx, pk)
	if err != nil || host != "S"+strings.ToUpper(fingerprint(key)) {
		return nil, slackapi.Refuse("not_host")
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil || channel.Frozen {
		return map[string]any{}, nil
	}
	// Its line says which organization did it.
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	known, err := data.RemoteServerByID(ctx, host)
	if err != nil {
		return nil, err
	}
	return map[string]any{}, w.freezeCopy(ctx, me, channel, known.Name)
}
