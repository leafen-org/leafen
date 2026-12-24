package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Code channels (the Web API's agents.conversations.*): a channel made for one
// agent's session — of a message it was asked in, whose author it invites, or
// by name — whose header shows its pull request's state, with a bar of links
// and actions above the composer and the agents' own commands in it. Their
// messages reach the agent as message.session.

func (w *web) registerAgentChannels(api *slackapi.API) {
	api.Handle("agents.conversations.create", changing(w.agentChannelCreate))
	api.Handle("agents.conversations.archive", changing(w.agentChannelArchive))
	api.Handle("agents.conversations.setProperties", changing(w.agentChannelProperties))
	api.Handle("agents.conversations.setCommands", changing(w.agentChannelCommands))
	// The messenger's own, for its screens: what a code channel shows, a
	// person's press of an action in its bar, and a person's own code
	// channel from a message (agent_channel_made.go).
	api.Handle("agents.conversations.info", reading(w.agentChannelInfo))
	api.Handle("agents.conversations.act", changing(w.agentChannelAct))
	api.Handle("agents.conversations.start", changing(w.agentChannelStart))
}

// codeAgent is the app a call comes from, when it works in code channels.
func (w *web) codeAgent(ctx context.Context, call *slackapi.Call) (caller, heardBy, error) {
	me, err := appMe(call)
	if err != nil || me.bot == "" {
		return me, heardBy{}, errors.Join(err, slackapi.Refuse("not_allowed_token_type"))
	}
	one, err := w.used(ctx, me, me.app)
	if err != nil {
		return me, one, err
	}
	// One that works in none makes none (feature_disabled), and is no
	// channel's agent to change one (not_authorized), as the Web API's methods
	// say.
	if code := one.manifest.Features.CodeChannels; code == nil || !code.Enabled {
		if call.Method == "agents.conversations.create" {
			return me, one, slackapi.Refuse("feature_disabled")
		}
		return me, one, slackapi.Refuse("not_authorized")
	}
	return me, one, nil
}

// agentChannel is the code channel a call names, its agent's.
func (w *web) agentChannel(ctx context.Context, me caller, id string) (store.Channel, store.AgentChannel, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err != nil {
		return channel, store.AgentChannel{}, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	coded, err := me.data.AgentChannelOf(ctx, channel.PK)
	if err != nil {
		return channel, coded, found(err, "not_agent_channel")
	}
	return channel, coded, nil
}

func (w *web) agentChannelCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.codeAgent(ctx, call)
	if err != nil {
		return nil, err
	}
	session := arg(call, "session_id")
	if session != "" {
		if made, err := me.data.AgentChannelBySession(ctx, me.app, session); err == nil {
			if channel, err := me.data.ChannelByPK(ctx, me.user.PK, made.Conversation); err == nil {
				return slackapi.Result{"channel_id": channel.ID}, nil
			}
		}
	}
	_, given := call.Args["is_private"]
	made, err := w.makeAgentChannel(ctx, call, me, codeChannelAsked{app: me.app, bot: me.user.PK, session: session, name: arg(call, "name"),
		private: flag(call, "is_private"), privateGiven: given, from: arg(call, "origin_channel_id"), at: arg(call, "origin_message_ts")})
	if err != nil {
		return nil, err
	}
	// The one who asked comes along, and begins it with what they asked. Its
	// card on their message is told once they are in, by its name to them too;
	// it is there all the same where they couldn't come.
	var asker store.Person
	if made.asked.User != 0 && made.asked.User != me.user.PK {
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{made.asked.User}); err == nil && people[made.asked.User].Here() {
			asker = people[made.asked.User]
		}
	}
	var kept error
	if asker.PK != 0 {
		_, kept = w.bringIn(ctx, me, made.channel, []store.Person{asker}, false)
	}
	if err := w.markMade(ctx, me, made); err != nil {
		return nil, err
	}
	if kept != nil {
		return nil, errors.Join(kept, slackapi.Refuse("invite_failed"))
	}
	if asker.PK != 0 {
		if err := w.sayOrigin(ctx, me, made.origin, made.asked, made.channel, asker); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{"channel_id": made.channel.ID}, nil
}

func (w *web) agentChannelArchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.codeAgent(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, coded, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	if coded.App != me.app {
		return nil, slackapi.Refuse("not_authorized")
	}
	if channel.Archived {
		return nil, slackapi.Refuse("already_archived")
	}
	if summary := arg(call, "summary_message_ts"); summary != "" {
		if coded.Origin == 0 {
			return nil, slackapi.Refuse("no_origin_link")
		}
		ts, ok := store.ParseTS(summary)
		said, err := me.data.Message(ctx, channel.PK, ts)
		if !ok || err != nil {
			return nil, slackapi.Refuse("summary_message_not_found")
		}
		origin, err := me.data.ChannelByPK(ctx, me.user.PK, coded.Origin)
		if err != nil {
			return nil, slackapi.Refuse("origin_channel_not_found")
		}
		if _, err := me.data.Message(ctx, origin.PK, coded.OriginTS); err != nil {
			return nil, slackapi.Refuse("origin_message_not_found")
		}
		// The summary goes back to the thread the work was asked in.
		if _, err := w.chatPostMessage(ctx, with(call, map[string]any{"channel": origin.ID, "thread_ts": store.TS(coded.OriginTS), "text": said.Text,
			"blocks": said.Blocks})); err != nil {
			return nil, err
		}
	}
	if err := w.archiveChannel(ctx, me, channel, true); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

var contextIcons = []string{"branch", "folder", "hierarchy", "life-ring", "link", "globe", "terminal", "code", "search", "lock"}
var prStatuses = []string{"", "open", "draft", "merged", "closed", "blocked"}

// builtinCommands are the messenger's own commands, which no agent's takes.
var builtinCommands = []string{"/archive", "/collapse", "/expand", "/feed", "/invite", "/leave", "/me", "/msg", "/mute", "/open", "/remind", "/remove",
	"/rename", "/search", "/shrug", "/status", "/topic", "/who", "/dnd", "/away", "/active", "/apps", "/call", "/huddle"}

// agentChannelObject is what a code channel shows, as its screens are told.
func (w *web) agentChannelObject(ctx context.Context, me caller, channel store.Channel, coded store.AgentChannel) map[string]any {
	var items []map[string]any
	_ = json.Unmarshal([]byte(coded.ContextBar), &items)
	all := map[string][]agentCommand{}
	_ = json.Unmarshal([]byte(coded.Commands), &all)
	installed, _ := w.apps.installed(ctx)
	commands := []map[string]any{}
	for app, set := range all {
		name, bot := app, ""
		for _, one := range installed {
			if one.app.ID == app {
				name, bot = one.app.Name, one.bot.ID
			}
		}
		for _, command := range set {
			commands = append(commands, map[string]any{"command": "/" + command.Name, "description": command.Description, "usage_hint": command.Hint,
				"app_id": app, "app_name": name, "bot_user_id": bot})
		}
	}
	slices.SortFunc(commands, func(a, b map[string]any) int { return strings.Compare(a["command"].(string), b["command"].(string)) })
	object := map[string]any{"channel_id": channel.ID, "pr_status": coded.PRStatus, "context_bar_items": items, "commands": commands, "app_id": coded.App}
	if items == nil {
		object["context_bar_items"] = []any{}
	}
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{coded.Bot}); err == nil {
		object["agent_user_id"] = people[coded.Bot].ID
	}
	return object
}

// tellCodeWatchers puts an event about a code channel, or an agent's session in
// any conversation, on the live line of whoever sees its state (CodeWatchers).
func (w *web) tellCodeWatchers(ctx context.Context, me caller, channel store.Channel, coded store.AgentChannel, event realtime.Event) {
	if accounts, err := me.data.CodeWatchers(ctx, channel.PK, coded.Origin); err == nil {
		w.live.Send(accounts, event)
	}
}

// tellAgentChannel has everyone who sees a code channel's state see what it shows now.
func (w *web) tellAgentChannel(ctx context.Context, me caller, channel store.Channel) {
	coded, err := me.data.AgentChannelOf(ctx, channel.PK)
	if err != nil {
		return
	}
	event := realtime.Event{"type": "agent_channel_changed"}
	for name, value := range w.agentChannelObject(ctx, me, channel, coded) {
		event[name] = value
	}
	w.tellCodeWatchers(ctx, me, channel, coded, event)
}

func (w *web) agentChannelInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, coded, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("channel_not_found")
	}
	object := w.agentChannelObject(ctx, me, channel, coded)
	// The message it was made from, to whoever reads it.
	origins, err := me.data.ReadableIDs(ctx, me.user.PK, []int64{coded.Origin})
	if err != nil {
		return nil, err
	}
	if origin := origins[coded.Origin]; origin != "" {
		object["origin_link"] = map[string]any{"channel_id": origin, "ts": store.TS(coded.OriginTS)}
	}
	return slackapi.Result{"agent_channel": object}, nil
}

// agentChannelAct is a person's press of an action in a code channel's
// bar: its agent hears of it (code_channel_action).
func (w *web) agentChannelAct(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, coded, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	var items []contextItem
	_ = json.Unmarshal([]byte(coded.ContextBar), &items)
	at := slices.IndexFunc(items, func(one contextItem) bool { return one.Key == arg(call, "key") && one.Type == "action" })
	if at < 0 {
		return nil, slackapi.Refuse("item_not_found")
	}
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return nil, err
	}
	for _, one := range installed {
		if one.app.ID == coded.App {
			w.tellApp(ctx, one.installation, realtime.Event{"type": "code_channel_action", "channel": channel.ID, "user": me.user.ID,
				"action": map[string]any{"key": items[at].Key, "label": items[at].Label}})
		}
	}
	return slackapi.Result{}, nil
}

// agentCommandsIn are a code channel's agents' commands, as the apps'
// commands are kept: each sent to its agent's address for them.
func (w *web) agentCommandsIn(ctx context.Context, me caller, channel store.Channel) []store.SlashCommand {
	coded, err := me.data.AgentChannelOf(ctx, channel.PK)
	if err != nil {
		return nil
	}
	all := map[string][]agentCommand{}
	_ = json.Unmarshal([]byte(coded.Commands), &all)
	installed, _ := w.apps.installed(ctx)
	found := []store.SlashCommand{}
	for _, one := range installed {
		code := one.manifest.Features.CodeChannels
		if code == nil {
			continue
		}
		for _, command := range all[one.app.ID] {
			found = append(found, store.SlashCommand{App: one.app.ID, Command: "/" + command.Name, URL: code.CommandsURL, Description: command.Description,
				UsageHint: command.Hint, Escapes: command.Escape})
		}
	}
	return found
}
