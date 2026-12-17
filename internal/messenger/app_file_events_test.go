package messenger

import (
	"encoding/json"
	"testing"
)

// An app hears its files as Slack's Events API tells them: a link made
// for anyone (file_public), a canvas edited by the API (file_change), and
// its bot named in a canvas once — as the canvas is made, then for each new
// mention alone.
func TestAppHearsFilesAndCanvases(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	files := listeningFor(t, routes, admin, []string{"files:read", "channels:read"}, []string{"file_public", "file_change"}, nil, nil)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Named"},"features":{"bot_user":{"display_name":"named"}},
		"oauth_config":{"scopes":{"bot":["app_mentions:read","channels:read"]}},"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["app_mention"]}}}`}), "an app")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	botID := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	named := connect(t, routes, ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "token")["app_token"].(string), func(map[string]any) any { return nil })
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": botID}), "invite")

	file := textFile(t, routes, admin, plans, "plan.txt", "synthetic")
	ok(t, call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": file}), "a link for anyone")
	if got := files.heard(t, "file_public"); got["file_id"] != file {
		t.Fatalf("file_public: %v", got)
	}

	markdown := func(text string) string {
		said, _ := json.Marshal(map[string]any{"type": "markdown", "markdown": text})
		return string(said)
	}
	canvas := ok(t, call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": plans, "document_content": markdown("Hi ![](@" + botID + ") first")}), "a canvas")["canvas_id"].(string)
	first := named.heard(t, "app_mention")
	if first["subtype"] != "document_mention" || first["document_mention"].(map[string]any)["file_id"] != canvas {
		t.Fatalf("named as it was made: %v", first)
	}
	changes, _ := json.Marshal([]any{map[string]any{"operation": "insert_at_end", "document_content": map[string]any{"type": "markdown", "markdown": "Again ![](@" + botID + ") second"}}})
	ok(t, call(t, routes, admin, "canvases.edit", map[string]string{"canvas_id": canvas, "changes": string(changes)}), "edit")
	if got := files.heard(t, "file_change"); got["file_id"] != canvas {
		t.Fatalf("file_change: %v", got)
	}
	again := named.heard(t, "app_mention")
	if section := again["document_mention"].(map[string]any)["section_id"]; section == first["document_mention"].(map[string]any)["section_id"] {
		t.Fatalf("the first mention told again: %v", again)
	}
}
