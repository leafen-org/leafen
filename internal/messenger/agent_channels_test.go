package messenger

import (
	"strings"
	"testing"
)

const codeAgentManifest = `{"display_information":{"name":"Synthetic Coder"},"features":{"bot_user":{"display_name":"coder"},"code_channels":{"enabled":true}},
"oauth_config":{"scopes":{"bot":["chat:write","channels:history","channels:read","code_channels:manage","app_mentions:read"]}},
"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["message.session","app_mention","code_channel_action"]}}}`

// An agent makes a code channel of the message it was asked in: the asker
// comes along, its messages reach the agent as message.session, its header
// and bar show what the agent sets, its commands are the agent's, and a press
// of an action in its bar reaches the agent.
func TestCodeChannels(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "general-work")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	manifest := strings.ReplaceAll(codeAgentManifest, "\n", "")
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "tokens")["app_token"].(string)
	agent := connect(t, routes, own, func(map[string]any) any { return nil })
	botUser := ok(t, asToken(t, routes, bot, "auth.test", nil), "who")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite")
	asked := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic: Fix the login page"}), "ask")["ts"].(string)
	if got := asToken(t, routes, bot, "agents.conversations.create", map[string]any{}); got["error"] != "name_or_origin_required" {
		t.Fatalf("neither: %v", got)
	}
	made := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"origin_channel_id": channel, "origin_message_ts": asked, "session_id": "s-1"}), "create")
	code := made["channel_id"].(string)
	if again := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"name": "other", "session_id": "s-1"}), "again"); again["channel_id"] != code {
		t.Fatalf("the same session made another: %v", again)
	}
	info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": code}), "info")["channel"].(map[string]any)
	if info["name"] != "Synthetic: Fix the login page" || info["record_channel"].(map[string]any)["record_type"] != "agent_channel" {
		t.Fatalf("the channel: %v", info)
	}
	if session := ok(t, call(t, routes, member, "agents.sessions.info", map[string]string{"channel_id": code}), "session")["session"].(map[string]any); session["title"] != "Synthetic: Fix the login page" {
		t.Fatalf("its session: %v", session)
	}
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": code, "text": "Synthetic: also the footer"}), "in the code channel")
	// The code channel began with what was asked, by the one who asked, under a line saying where it is from: past it.
	origin := func(event map[string]any) bool {
		blocks, _ := event["blocks"].([]any)
		return len(blocks) > 0 && blocks[0].(map[string]any)["block_id"] == "agent_channel_origin_context"
	}
	heard := agent.next(t, "events_api")["event"].(map[string]any)
	for heard["type"] != "message" || heard["channel"] != code || heard["subtype"] != nil || origin(heard) {
		heard = agent.next(t, "events_api")["event"].(map[string]any)
	}
	if heard["user"] != ids[member] || heard["text"] != "Synthetic: also the footer" {
		t.Fatalf("message.session: %v", heard)
	}
	if got := asToken(t, routes, bot, "agents.conversations.setProperties", map[string]any{"channel_id": code, "code_channel": map[string]any{"pr_status": "shipped"}}); got["error"] != "invalid_pr_status" {
		t.Fatalf("a status of none: %v", got)
	}
	set := ok(t, asToken(t, routes, bot, "agents.conversations.setProperties", map[string]any{"channel_id": code, "code_channel": map[string]any{"pr_status": "open",
		"context_bar_items": []map[string]any{{"key": "branch", "label": "fix/login", "icon": "branch", "url": "https://git.test/fix"}, {"key": "rerun", "label": "Run the checks again", "item_type": "action"}}}}), "set")
	if set["warning"] != nil {
		t.Fatalf("set: %v", set)
	}
	if got := asToken(t, routes, bot, "agents.conversations.setCommands", map[string]any{"channel_id": code, "commands": []map[string]any{{"name": "remind", "description": "x"}}}); got["error"] != "colliding_with_builtin" {
		t.Fatalf("a built-in's name: %v", got)
	}
	ok(t, asToken(t, routes, bot, "agents.conversations.setCommands", map[string]any{"channel_id": code, "commands": []map[string]any{{"name": "create-pr", "description": "Opens a pull request", "argument_hint": "[title]"}}}), "commands")
	shown := ok(t, call(t, routes, member, "agents.conversations.info", map[string]string{"channel_id": code}), "shown")["agent_channel"].(map[string]any)
	if shown["pr_status"] != "open" || len(shown["context_bar_items"].([]any)) != 2 || shown["commands"].([]any)[0].(map[string]any)["command"] != "/create-pr" {
		t.Fatalf("shown: %v", shown)
	}
	ok(t, call(t, routes, member, "agents.conversations.act", map[string]string{"channel_id": code, "key": "rerun"}), "press")
	pressed := agent.next(t, "events_api")["event"].(map[string]any)
	for pressed["type"] != "code_channel_action" {
		pressed = agent.next(t, "events_api")["event"].(map[string]any)
	}
	if pressed["channel"] != code || pressed["user"] != ids[member] || pressed["action"].(map[string]any)["key"] != "rerun" {
		t.Fatalf("pressed: %v", pressed)
	}
	ok(t, call(t, routes, member, "apps.commands.run", map[string]string{"channel": code, "command": "/create-pr", "text": "Fix login"}), "the agent's command")
	ran := agent.next(t, "slash_commands")
	if ran["command"] != "/create-pr" || ran["channel_id"] != code || ran["text"] != "Fix login" || ran["api_app_id"] != app {
		t.Fatalf("the command: %v", ran)
	}
	// All of what was written goes to the app, names in place of IDs.
	long := strings.Repeat("a long log ", 500)
	ok(t, call(t, routes, member, "apps.commands.run", map[string]string{"channel": code, "command": "/create-pr", "text": long + "<@" + ids[member] + ">"}), "a long command")
	if ran := agent.next(t, "slash_commands"); !strings.HasPrefix(ran["text"].(string), long+"@") {
		t.Fatalf("the command's words: %d letters", len(ran["text"].(string)))
	}
	if got := asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": code, "thread_ts": asked, "status": "processing"}); got["error"] != "thread_ts_not_allowed" {
		t.Fatalf("a code channel's thread: %v", got)
	}
	ok(t, asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": code, "status": "processing"}), "working")
	summary := ok(t, asToken(t, routes, bot, "chat.postMessage", map[string]any{"channel": code, "text": "Synthetic: fixed, PR opened"}), "summary")["ts"].(string)
	ok(t, asToken(t, routes, bot, "agents.conversations.archive", map[string]any{"channel_id": code, "summary_message_ts": summary}), "archive")
	replies := ok(t, call(t, routes, member, "conversations.replies", map[string]string{"channel": channel, "ts": asked}), "replies")["messages"].([]any)
	if last := replies[len(replies)-1].(map[string]any); last["text"] != "Synthetic: fixed, PR opened" || last["user"] != botUser {
		t.Fatalf("the summary in the asking thread: %v", replies)
	}
	if got := asToken(t, routes, bot, "agents.conversations.archive", map[string]any{"channel_id": code}); got["error"] != "already_archived" {
		t.Fatalf("archived twice: %v", got)
	}
}
