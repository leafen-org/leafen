package messenger

import (
	"net/http"
	"strings"
	"testing"
)

const agentManifest = `{"display_information":{"name":"Synthetic Coder"},"features":{"bot_user":{"display_name":"coder"}},
"oauth_config":{"scopes":{"bot":["chat:write","channels:history","channels:read","channels:manage","app_mentions:read"]}},
"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["agent_session_stopped","agent_session_title_changed","app_mention"]}}}`

// installedAgent makes an agent app and installs it: its ID, bot token and
// own connection's token.
func installedAgent(t *testing.T, routes http.Handler, who string) (app, bot, own string) {
	t.Helper()
	manifest := strings.ReplaceAll(agentManifest, "\n", "")
	app = ok(t, call(t, routes, who, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot = ok(t, call(t, routes, who, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own = ok(t, call(t, routes, who, "apps.tokens.create", map[string]string{"app_id": app}), "tokens")["app_token"].(string)
	return app, bot, own
}

// An agent works a thread as a session: its status shows to the thread's
// readers, a person's stop and rename reach it, and processing turns back
// to active after an hour.
func TestAgentSessions(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "builds")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	_, bot, own := installedAgent(t, routes, admin)
	agent := connect(t, routes, own, func(map[string]any) any { return nil })
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": ok(t, asToken(t, routes, bot, "auth.test", nil), "who")["user_id"].(string)}), "invite")
	parent := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic: fix the build"}), "ask")["ts"].(string)
	if got := asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": channel, "status": "processing"}); got["error"] != "thread_ts_required" {
		t.Fatalf("no thread: %v", got)
	}
	if got := asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": channel, "thread_ts": parent, "status": "busy"}); got["error"] != "invalid_status" {
		t.Fatalf("a status of none: %v", got)
	}
	set := ok(t, asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": channel, "thread_ts": parent, "status": "processing", "title": "Fix the build"}), "set")
	if set["status"] != "processing" || set["agent_status"] != "processing" || set["title"] != "Fix the build" || set["warning"] != nil {
		t.Fatalf("set: %v", set)
	}
	info := ok(t, call(t, routes, member, "agents.sessions.info", map[string]string{"channel_id": channel, "thread_ts": parent}), "info")["session"].(map[string]any)
	if info["status"] != "processing" || info["stoppable"] != true || info["initiator_user_id"] != ids[member] {
		t.Fatalf("info: %v", info)
	}
	ok(t, call(t, routes, member, "agents.sessions.stop", map[string]string{"channel_id": channel, "thread_ts": parent}), "stop")
	stopped := agent.next(t, "events_api")["event"].(map[string]any)
	for stopped["type"] != "agent_session_stopped" {
		stopped = agent.next(t, "events_api")["event"].(map[string]any)
	}
	if stopped["channel"] != channel || stopped["thread_ts"] != parent || stopped["user"] != ids[member] {
		t.Fatalf("stopped: %v", stopped)
	}
	ok(t, call(t, routes, member, "agents.sessions.setTitle", map[string]string{"channel_id": channel, "thread_ts": parent, "title": "Fix the nightly build"}), "rename")
	renamed := agent.next(t, "events_api")["event"].(map[string]any)
	for renamed["type"] != "agent_session_title_changed" {
		renamed = agent.next(t, "events_api")["event"].(map[string]any)
	}
	if renamed["title"] != "Fix the nightly build" || renamed["previous_title"] != "Fix the build" {
		t.Fatalf("renamed: %v", renamed)
	}
	done := ok(t, asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": channel, "thread_ts": parent, "status": "suspended"}), "suspend")
	if done["status"] != "suspended" || done["title"] != "Fix the nightly build" {
		t.Fatalf("suspended: %v", done)
	}
}

// An agent's Messages tab: it says what it is and what to ask it, and hears
// what its person was looking at as they came to it.
func TestAgentView(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "planning")
	bad := `{"display_information":{"name":"Synthetic Helper"},"features":{"bot_user":{"display_name":"helper"},"agent_view":{"agent_description":"` + strings.Repeat("a", 301) +
		`"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`
	if got := call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": bad}); got["error"] != "invalid_manifest" {
		t.Fatalf("too long a description: %v", got)
	}
	manifest := `{"display_information":{"name":"Synthetic Helper"},"features":{"bot_user":{"display_name":"helper"},"app_home":{"messages_tab_enabled":true},
"agent_view":{"agent_description":"Answers questions about plans","suggested_prompts":[{"title":"Summarize","message":"Summarize this channel"}],"actions":[{"name":"Draft a plan"}]}},
"oauth_config":{"scopes":{"bot":["chat:write","assistant:write"]}},"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["app_context_changed","app_home_opened"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": strings.ReplaceAll(manifest, "\n", "")}), "create")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "tokens")["app_token"].(string)
	agent := connect(t, routes, own, func(map[string]any) any { return nil })
	info := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["agent"].(map[string]any)
	if info["description"] != "Answers questions about plans" || len(info["suggested_prompts"].([]any)) != 1 || info["tasks"] != true {
		t.Fatalf("the agent: %v", info)
	}
	ok(t, call(t, routes, admin, "apps.home.open", map[string]string{"app_id": app, "tab": "messages", "context_channel_id": channel}), "open")
	heard := agent.next(t, "events_api")["event"].(map[string]any)
	for heard["type"] != "app_context_changed" {
		heard = agent.next(t, "events_api")["event"].(map[string]any)
	}
	entities := heard["context"].(map[string]any)["entities"].([]any)
	if heard["user"] != ids[admin] || entities[0].(map[string]any)["value"] != channel || entities[0].(map[string]any)["type"] != "slack#/types/channel_id" {
		t.Fatalf("the context: %v", heard)
	}
}
