package messenger

import (
	"slices"
	"strings"
	"testing"
)

const everywhereAgentManifest = `{"display_information":{"name":"Everywhere Agent"},"features":{"bot_user":{"display_name":"everywhere"},
"app_home":{"home_tab_enabled":true,"messages_tab_enabled":true}},
"oauth_config":{"scopes":{"bot":["chat:write","channels:history","channels:read","users:read"]}},
"settings":{"org_deploy_enabled":true,"socket_mode_enabled":true,"event_subscriptions":{"bot_events":
["agent_session_stopped","agent_session_title_changed","app_home_opened","app_uninstalled","app_uninstalled_team"]}}}`

// An app installed in two workspaces of an organization hears each of its
// sessions' changes once; its home opened with the person's direct messages
// with it; taken out of one workspace, app_uninstalled_team and no
// app_uninstalled; and deleted, its bot stays among the people, deleted.
// Events reach an app in no promised order, so each is waited for by its
// name.
func TestAppHearsItsLifeOnce(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")["team"].(string)
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	manifest := strings.ReplaceAll(everywhereAgentManifest, "\n", "")
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest, "team_id": first}), "apps.manifest.create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": first}), "install in the first")["bot_token"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": second}), "install in the second")
	botID := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app, "team_id": first}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })

	channel := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "builds", "team_id": first}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botID}), "invite")
	parent := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic: fix the build"}), "ask")["ts"].(string)
	ok(t, asToken(t, routes, bot, "agents.sessions.setStatus", map[string]any{"channel_id": channel, "thread_ts": parent, "status": "processing"}), "set")
	ok(t, call(t, routes, admin, "agents.sessions.setTitle", map[string]string{"channel_id": channel, "thread_ts": parent, "title": "Fix it"}), "rename")
	ok(t, call(t, routes, admin, "agents.sessions.stop", map[string]string{"channel_id": channel, "thread_ts": parent}), "stop")
	ok(t, call(t, routes, admin, "apps.home.open", map[string]string{"app_id": app, "tab": "home", "team_id": first}), "home")
	// heardOnce waits for each of wanted, once, among what of kinds the app
	// is told.
	heardOnce := func(kinds []string, wanted ...string) {
		t.Helper()
		told := map[string]bool{}
		for range wanted {
			got := listening.heard(t, kinds...)
			kind, _ := got["type"].(string)
			if told[kind] || !slices.Contains(wanted, kind) {
				t.Fatalf("%v wanted once each, told %v after %v", wanted, got, told)
			}
			told[kind] = true
			if kind == "app_home_opened" && !strings.HasPrefix(got["channel"].(string), "D") {
				t.Fatalf("the home's channel: %v", got)
			}
		}
	}
	sessions := []string{"agent_session_title_changed", "agent_session_stopped", "app_home_opened"}
	heardOnce(sessions, sessions...)

	ok(t, call(t, routes, admin, "admin.apps.uninstall", map[string]string{"app_id": app, "team_id": second}), "out of the second")
	ok(t, call(t, routes, admin, "apps.home.open", map[string]string{"app_id": app, "tab": "home", "team_id": first}), "home again")
	heardOnce([]string{"app_uninstalled_team", "app_uninstalled", "app_home_opened"}, "app_uninstalled_team", "app_home_opened")

	ok(t, call(t, routes, admin, "apps.manifest.delete", map[string]string{"app_id": app, "team_id": first}), "delete")
	if got := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": botID}), "the bot")["user"].(map[string]any); got["deleted"] != true {
		t.Fatalf("the deleted app's bot: %v", got)
	}
}
