package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Code channels, as Slack's (agents.conversations.*): a channel made for
// one agent's session — of a message it was asked in, whose author it
// invites, or by name — whose header shows its pull request's state, with a
// bar of links and actions above the composer and the agents' own commands
// in it. Their messages reach the agent as message.session.

func (w *web) registerAgentChannels(api *slackapi.API) {
	api.Handle("agents.conversations.create", changing(w.agentChannelCreate))
	api.Handle("agents.conversations.archive", changing(w.agentChannelArchive))
	api.Handle("agents.conversations.setProperties", changing(w.agentChannelProperties))
	api.Handle("agents.conversations.setCommands", changing(w.agentChannelCommands))
	// The messenger's own, for its screens: what a code channel shows, and a
	// person's press of an action in its bar.
	api.Handle("agents.conversations.info", reading(w.agentChannelInfo))
	api.Handle("agents.conversations.act", changing(w.agentChannelAct))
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
	if code := one.manifest.Features.CodeChannels; code == nil || !code.Enabled {
		return me, one, slackapi.Refuse("feature_disabled")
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
	name, private := arg(call, "name"), flag(call, "is_private")
	// The session's title: what it was asked, else the name it was given.
	title := name
	var origin store.Channel
	var asked store.Stored
	from, at := arg(call, "origin_channel_id"), arg(call, "origin_message_ts")
	if (from == "") != (at == "") {
		return nil, slackapi.Refuse("invalid_origin_link")
	}
	if from != "" {
		if origin, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, from); err != nil || !readable(me, origin) {
			return nil, slackapi.Refuse("invalid_origin_link")
		}
		ts, ok := store.ParseTS(at)
		if !ok {
			return nil, slackapi.Refuse("invalid_origin_link")
		}
		if asked, err = me.data.Message(ctx, origin.PK, ts); err != nil {
			return nil, slackapi.Refuse("invalid_origin_link")
		}
		if name == "" {
			words := strings.Fields(richtext.Words(asked.Blocks))
			if len(words) == 0 {
				words = strings.Fields(asked.Text)
			}
			name = nameOfTitle(strings.Join(words[:min(len(words), 6)], " "))
			title = strings.Join(words, " ")
		}
		if _, given := call.Args["is_private"]; !given {
			private = origin.Kind != "public"
		}
	}
	if name == "" {
		return nil, slackapi.Refuse("name_or_origin_required")
	}
	name = nameOfTitle(name)
	if runes := []rune(name); len(runes) > 72 {
		name = string(runes[:72])
	}
	free := name
	for at := 2; at < 100; at++ {
		taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, free, []string{me.workspace.ID}, 0)
		if err != nil {
			return nil, err
		}
		if !taken {
			break
		}
		free = fmt.Sprintf("%s-%d", name, at)
	}
	made, err := w.conversationsCreate(ctx, with(call, map[string]any{"name": free, "is_private": private}))
	if err != nil {
		var refusal *slackapi.Error
		if errors.As(err, &refusal) {
			return nil, err
		}
		return nil, errors.Join(err, slackapi.Refuse("channel_creation_failed"))
	}
	id := made["channel"].(conversationWire).ID
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err != nil {
		return nil, err
	}
	agent := store.AgentChannel{Conversation: channel.PK, App: me.app, Bot: me.user.PK, SessionID: session, Origin: origin.PK, OriginTS: asked.TS}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddAgentChannel(agent); err != nil {
			return err
		}
		if runes := []rune(title); len(runes) > 200 {
			title = string(runes[:200])
		}
		_, err := writer.OpenAgentSession(channel.PK, 0, title, asked.User, w.now().Unix())
		if err != nil {
			return err
		}
		return writer.SetAgentState(channel.PK, 0, store.AgentState{App: me.app, Bot: me.user.PK, Status: "active", Looks: "{}"})
	}); err != nil {
		return nil, err
	}
	// The one who asked comes along.
	if asked.User != 0 && asked.User != me.user.PK {
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{asked.User}); err == nil {
			if person, ok := people[asked.User]; ok && person.Here() {
				if _, err := w.addPeople(ctx, me, channel, []store.Person{person}); err != nil {
					return nil, errors.Join(err, slackapi.Refuse("invite_failed"))
				}
			}
		}
	}
	return slackapi.Result{"channel_id": channel.ID}, nil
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
	return object
}

// tellAgentChannel has everyone in a code channel see what it shows now.
func (w *web) tellAgentChannel(ctx context.Context, me caller, channel store.Channel) {
	coded, err := me.data.AgentChannelOf(ctx, channel.PK)
	if err != nil {
		return
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		event := realtime.Event{"type": "agent_channel_changed"}
		for name, value := range w.agentChannelObject(ctx, me, channel, coded) {
			event[name] = value
		}
		w.live.Send(accounts, event)
	}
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
	return slackapi.Result{"agent_channel": w.agentChannelObject(ctx, me, channel, coded)}, nil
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
