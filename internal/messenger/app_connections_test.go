package messenger

import (
	"sync"
	"testing"

	"leafen.org/leafen/internal/messenger/realtime"
)

const signInManifest = `{
	"display_information": {"name": "Sign In"},
	"features": {"bot_user": {"display_name": "signin"}, "user_connections": {"is_enabled": true, "auth_hosts": ["auth.test"]}},
	"oauth_config": {"scopes": {"bot": ["chat:write"]}},
	"settings": {"socket_mode_enabled": true, "interactivity": {"is_enabled": true},
		"event_subscriptions": {"bot_events": ["user_connection", "user_connection_status_requested"]}}}`

// Standardized sign-in: asked once of a person it never said, the app says
// who is connected; Connect pressed, it opens its window by the trigger,
// whose Connect it hears; addresses off its hosts are refused.
func TestUserConnections(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	var mu sync.Mutex
	shown := []realtime.Event{}
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if kind, _ := event["type"].(string); kind == "app_connection_changed" || kind == "app_connect_window" {
			mu.Lock()
			shown = append(shown, event)
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	if got := call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Half"},"features":{"bot_user":{"display_name":"half"},
		"user_connections":{"is_enabled":true}},"oauth_config":{"scopes":{"bot":["chat:write"]}},"settings":{"socket_mode_enabled":true}}`}); got["error"] != "invalid_manifest" {
		t.Fatalf("sign-in without its events: %v", got)
	}
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": signInManifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "own token")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	if status := ok(t, call(t, routes, member, "apps.userConnection.status", map[string]string{"app_id": app}), "status")["status"]; status != "" {
		t.Fatalf("never said: %v", status)
	}
	if event := listening.next(t, "events_api")["event"].(map[string]any); event["type"] != "user_connection_status_requested" || event["user"] != ids[member] {
		t.Fatalf("asked: %v", event)
	}
	ok(t, call(t, routes, member, "apps.userConnection.status", map[string]string{"app_id": app}), "status again")
	ok(t, asToken(t, routes, bot, "apps.user.connection.update", map[string]any{"user_id": ids[member], "status": "connected"}), "update")
	if status := ok(t, call(t, routes, member, "apps.userConnection.status", map[string]string{"app_id": app}), "status")["status"]; status != "connected" {
		t.Fatalf("said: %v", status)
	}
	bulk := ok(t, asToken(t, routes, bot, "apps.user.connection.bulkUpdate", map[string]any{"disconnected_user_ids": []string{ids[member], "UNOBODY0000000"}}), "bulk")
	if changed := bulk["changed_user_ids"].([]any); len(changed) != 1 || len(bulk["failures"].([]any)) != 1 {
		t.Fatalf("bulk: %v", bulk)
	}
	ok(t, call(t, routes, member, "apps.userConnection.connect", map[string]string{"app_id": app}), "press Connect")
	var pressed map[string]any
	for pressed = listening.next(t, "events_api")["event"].(map[string]any); pressed["type"] != "user_connection"; pressed = listening.next(t, "events_api")["event"].(map[string]any) {
	}
	if pressed["subtype"] != "connect" || pressed["trigger_id"] == nil {
		t.Fatalf("pressed: %v", pressed)
	}
	provider := map[string]any{"value": "synthetic", "name": "Synthetic Service", "is_connected": false, "auth_url": "https://evil.test/a"}
	if got := asToken(t, routes, bot, "apps.user.connection.requestAuth", map[string]any{"trigger_id": pressed["trigger_id"], "primary_provider": provider}); got["error"] != "auth_url_host_not_registered" {
		t.Fatalf("an address off its hosts: %v", got)
	}
	provider["auth_url"] = "https://login.auth.test/start"
	ok(t, asToken(t, routes, bot, "apps.user.connection.requestAuth", map[string]any{"trigger_id": pressed["trigger_id"], "primary_provider": provider}), "open the window")
	until(t, "the window on the screen", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, event := range shown {
			if event["type"] == "app_connect_window" {
				return true
			}
		}
		return false
	})
	ok(t, call(t, routes, member, "apps.userConnection.press", map[string]string{"app_id": app, "action_id": "auth_provider_connect"}), "press the window's Connect")
	if told := listening.next(t, "interactive"); told["type"] != "block_actions" {
		t.Fatalf("told: %v", told)
	}
}
