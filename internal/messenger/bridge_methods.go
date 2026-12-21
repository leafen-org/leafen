package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// The messenger's own methods with which administrators join a workspace to
// one on Slack and choose its channels.

func (w *web) registerBridges(api *slackapi.API) {
	api.Handle("bridges.info", reading(w.bridgesInfo))
	api.Handle("bridges.connect", changing(w.bridgesConnect))
	api.Handle("bridges.disconnect", changing(w.bridgesDisconnect))
	api.Handle("bridges.channels", reading(w.bridgesChannels))
	api.Handle("bridges.add", changing(w.bridgesAdd))
	api.Handle("bridges.remove", changing(w.bridgesRemove))
}

// bridgeApp is the app a company makes in its workspace on Slack for this.
var bridgeApp = map[string]any{
	"display_information": map[string]any{"name": "Leafen", "description": "Joins channels here to channels on Leafen", "background_color": "#1f6fc5"},
	"features":            map[string]any{"bot_user": map[string]any{"display_name": "Leafen", "always_online": true}},
	"oauth_config": map[string]any{"scopes": map[string]any{"bot": []string{"channels:history", "channels:join", "channels:read", "chat:write", "chat:write.customize", "files:read", "files:write",
		"groups:history", "groups:read", "reactions:read", "reactions:write", "users:read", "users:read.email"}}},
	"settings": map[string]any{"socket_mode_enabled": true, "org_deploy_enabled": false, "token_rotation_enabled": false,
		"event_subscriptions": map[string]any{"bot_events": []string{"message.channels", "message.groups", "reaction_added", "reaction_removed"}}},
}

// bridgeAppAddress opens Slack's page that makes that app.
func bridgeAppAddress() string {
	manifest, _ := json.Marshal(bridgeApp)
	return "https://api.slack.com/apps?new_app=1&manifest_json=" + url.QueryEscape(string(manifest))
}

// linkOf is the caller's workspace's connection to Slack, ErrNotFound for
// none.
func linkOf(ctx context.Context, me caller) (store.SlackLink, error) {
	links, err := me.data.SlackLinks(ctx)
	for _, link := range links {
		if link.Workspace == me.workspace.ID {
			return link, err
		}
	}
	return store.SlackLink{}, errors.Join(err, store.ErrNotFound)
}

func (w *web) bridgesInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	answer := slackapi.Result{"app_url": bridgeAppAddress(), "connected": false, "bridges": []any{}}
	link, err := linkOf(ctx, me)
	if errors.Is(err, store.ErrNotFound) {
		return answer, nil
	} else if err != nil {
		return nil, err
	}
	bridges, err := me.data.Bridges(ctx, link.Team)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for _, one := range bridges {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation)
		if err != nil {
			return nil, err
		}
		list = append(list, map[string]any{"id": one.ID, "channel": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private", "slack_channel": one.Channel, "slack_name": one.Name, "date_created": one.CreatedAt})
	}
	answer["connected"], answer["bridges"] = true, list
	answer["team"] = map[string]any{"id": link.Team, "name": link.TeamName, "url": link.TeamURL}
	answer["trouble"] = link.Trouble
	return answer, nil
}

// slackSays is what a refusal while asking Slack for an administrator is
// here.
func slackSays(err error, code string) error {
	if slackline.Refused(err, "missing_scope", "not_in_channel", "channel_not_found", "is_archived") {
		return slackapi.Refuse("slack_" + whyOf(err))
	}
	if slackline.Refused(err) {
		return slackapi.Refuse(code)
	}
	return slackapi.Refuse("slack_unreachable")
}

func (w *web) bridgesConnect(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	link := store.SlackLink{Workspace: me.workspace.ID, CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	bot, app := arg(call, "bot_token"), arg(call, "app_token")
	if !strings.HasPrefix(bot, "xoxb-") {
		return nil, slackapi.Refuse("invalid_bot_token")
	}
	if !strings.HasPrefix(app, "xapp-") {
		return nil, slackapi.Refuse("invalid_app_token")
	}
	who := struct {
		Team   string `json:"team_id"`
		Name   string `json:"team"`
		URL    string `json:"url"`
		User   string `json:"user_id"`
		Bot    string `json:"bot_id"`
		Failed string `json:"error"`
	}{}
	if err := w.bridges.client(bot).Call(ctx, "auth.test", nil, &who); err != nil {
		return nil, slackSays(err, "invalid_bot_token")
	}
	if err := w.bridges.client(app).Call(ctx, "apps.connections.open", nil, nil); err != nil {
		return nil, slackSays(err, "invalid_app_token")
	}
	link.Team, link.TeamName, link.TeamURL, link.BotUser, link.BotID = who.Team, who.Name, who.URL, who.User, who.Bot
	if link.ID, err = ids.Named("Sl", 10); err != nil {
		return nil, err
	}
	if link.BotToken, err = me.data.Seal(bot); err != nil {
		return nil, err
	}
	if link.AppToken, err = me.data.Seal(app); err != nil {
		return nil, err
	}
	// Two workspaces here joined to one there would say everything twice.
	links, err := me.data.SlackLinks(ctx)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(links, func(one store.SlackLink) bool { return one.Team == link.Team && one.Workspace != link.Workspace }) {
		return nil, slackapi.Refuse("slack_team_taken")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.PutSlackLink(link); err != nil {
			return err
		}
		return w.auditBridge(writer, me, "slack_connected", link, nil)
	}); err != nil {
		return nil, err
	}
	w.bridgeChanged(ctx, me)
	return w.bridgesInfo(ctx, call)
}

func (w *web) auditBridge(writer *store.Writer, me caller, action string, link store.SlackLink, more map[string]any) error {
	about := map[string]any{"slack_team": link.Team, "slack_team_name": link.TeamName}
	for name, value := range more {
		about[name] = value
	}
	return w.audit(writer, me, action, map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, about)
}

// bridgeChanged opens the lines anew and tells the screens.
func (w *web) bridgeChanged(ctx context.Context, me caller) {
	w.bridges.anew()
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "bridge_changed"})
}

// linkedAdmin is an administrator of a workspace joined to Slack.
func (w *web) linkedAdmin(ctx context.Context, call *slackapi.Call) (caller, store.SlackLink, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, store.SlackLink{}, err
	}
	link, err := linkOf(ctx, me)
	return me, link, found(err, "not_connected")
}

func (w *web) bridgesDisconnect(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, link, err := w.linkedAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.DropSlackLink(me.workspace.ID, w.now(), ""); err != nil {
			return err
		}
		return w.auditBridge(writer, me, "slack_disconnected", link, nil)
	}); err != nil {
		return nil, err
	}
	w.bridgeChanged(ctx, me)
	return slackapi.Result{}, nil
}

type slackChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Private  bool   `json:"is_private"`
	Member   bool   `json:"is_member"`
	Archived bool   `json:"is_archived"`
	Members  int    `json:"num_members"`
}

// bridgesChannels are the channels on Slack that can be joined: its public
// ones, and private ones its app was invited to.
func (w *web) bridgesChannels(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, link, err := w.linkedAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	bridges, err := me.data.Bridges(ctx, link.Team)
	if err != nil {
		return nil, err
	}
	bot, err := me.data.Unseal(link.BotToken)
	if err != nil {
		return nil, err
	}
	// Twenty thousand at a time, the rest from where it stopped (next_cursor).
	list, next := []map[string]any{}, ""
	for cursor := arg(call, "cursor"); ; {
		page := struct {
			Channels []slackChannel `json:"channels"`
			More     struct {
				Cursor string `json:"next_cursor"`
			} `json:"response_metadata"`
		}{}
		if err := w.bridges.client(bot).Call(ctx, "conversations.list", map[string]any{"types": "public_channel,private_channel", "exclude_archived": true, "limit": 1000, "cursor": cursor}, &page); err != nil {
			return nil, slackSays(err, "invalid_bot_token")
		}
		for _, one := range page.Channels {
			if !slices.ContainsFunc(bridges, func(bridge store.Bridge) bool { return bridge.Channel == one.ID }) {
				list = append(list, map[string]any{"id": one.ID, "name": one.Name, "is_private": one.Private, "num_members": one.Members})
			}
		}
		if cursor = page.More.Cursor; cursor == "" {
			break
		}
		if len(list) >= 20000 {
			next = cursor
			break
		}
	}
	slices.SortFunc(list, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	return slackapi.Result{"channels": list, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// bridgesAdd joins a channel on Slack to one here, or to a new one of its
// name.
func (w *web) bridgesAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, link, err := w.linkedAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	bot, err := me.data.Unseal(link.BotToken)
	if err != nil {
		return nil, err
	}
	slack := w.bridges.client(bot)
	answer := struct {
		Channel slackChannel `json:"channel"`
	}{}
	if err := slack.Call(ctx, "conversations.info", map[string]any{"channel": arg(call, "slack_channel")}, &answer); err != nil {
		return nil, slackSays(err, "slack_channel_not_found")
	}
	there := answer.Channel
	if there.Archived {
		return nil, slackapi.Refuse("slack_is_archived")
	}
	if !there.Member {
		if there.Private {
			return nil, slackapi.Refuse("slack_not_in_channel")
		}
		if err := slack.Call(ctx, "conversations.join", map[string]any{"channel": there.ID}, nil); err != nil {
			return nil, slackSays(err, "slack_not_in_channel")
		}
	}
	bridge := store.Bridge{Team: link.Team, Channel: there.ID, Name: there.Name, CreatedAt: w.now().Unix()}
	if bridge.ID, err = ids.Named("Br", 10); err != nil {
		return nil, err
	}
	var into store.Channel
	if id := arg(call, "channel"); id != "" {
		if into, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err != nil || into.Org != me.workspace.Org || into.Kind != "public" && (into.Kind != "private" || !into.IsMember) {
			return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
		}
		if into.Archived {
			return nil, slackapi.Refuse("is_archived")
		}
		// What came from Slack would stand in this server's copy alone.
		if _, elsewhere := w.hostElsewhere(ctx, me.data, into); elsewhere {
			return nil, slackapi.Refuse("channel_kept_elsewhere")
		}
		// What everyone here reads isn't made of what only some there do.
		if there.Private && into.Kind == "public" {
			return nil, slackapi.Refuse("slack_channel_is_private")
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		made := store.Made{PK: into.PK, ID: into.ID}
		if made.PK == 0 {
			conversation := store.Conversation{Kind: "public", Org: me.workspace.Org, Workspaces: []string{me.workspace.ID}, CreatedBy: me.user.PK, At: w.now(), Members: []int64{me.user.PK}}
			if there.Private {
				conversation.Kind = "private"
			}
			var err error
			if conversation.Name, err = writer.ChannelName(me.workspace.Org, there.Name); err != nil {
				return err
			}
			if made, err = writer.Conversation(conversation); err != nil {
				return err
			}
		}
		bridge.Conversation = made.PK
		if err := writer.AddBridge(bridge, link.ID, me.user.PK); err != nil {
			return err
		}
		if err := writer.Bring(link.Team, there.ID, "conversation", made.ID, ""); err != nil {
			return err
		}
		return w.auditBridge(writer, me, "slack_channel_connected", link, map[string]any{"slack_channel": there.ID, "channel": made.ID})
	}); errors.Is(err, store.ErrTaken) {
		return nil, slackapi.Refuse("already_connected")
	} else if err != nil {
		return nil, err
	}
	if into.PK == 0 {
		w.sendToWorkspace(ctx, me, realtime.Event{"type": "workspace_changed"})
	}
	w.bridgeChanged(ctx, me)
	return w.bridgesInfo(ctx, call)
}

func (w *web) bridgesRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, link, err := w.linkedAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	bridges, err := me.data.Bridges(ctx, link.Team)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(bridges, func(one store.Bridge) bool { return one.ID == arg(call, "id") })
	if at < 0 {
		return nil, slackapi.Refuse("bridge_not_found")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.StopBridge(bridges[at].ID, w.now()); err != nil {
			return err
		}
		return w.auditBridge(writer, me, "slack_channel_disconnected", link, map[string]any{"slack_channel": bridges[at].Channel})
	}); err != nil {
		return nil, err
	}
	w.bridgeChanged(ctx, me)
	return w.bridgesInfo(ctx, call)
}
