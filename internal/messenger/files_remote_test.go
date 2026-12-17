package messenger

import (
	"strings"
	"testing"
)

// TestRemoteFiles has an app tell of a file it keeps elsewhere, share it in
// a channel, say more of it and take it back; an installed app and a person
// have no such files.
func TestRemoteFiles(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"},"features":{"bot_user":{"display_name":"docs"}},
		"oauth_config":{"scopes":{"bot":["remote_files:read","remote_files:write","remote_files:share","channels:join"]}}}`}), "make the app")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	told := map[string]any{"external_id": "D-1", "external_url": "https://docs.test/d/1", "title": "The plan", "indexable_file_contents": "autumn"}
	if got := call(t, routes, member, "files.remote.add", map[string]string{"external_id": "D-1", "external_url": "https://docs.test/d/1", "title": "The plan"}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("a person tells of one: %v", got)
	}
	if got := asToken(t, routes, bot, "files.remote.add", map[string]any{"external_id": "D-0", "external_url": "javascript:alert(1)", "title": "No"}); got["error"] != "invalid_external_url" {
		t.Fatalf("an address that is none: %v", got)
	}
	file := ok(t, asToken(t, routes, bot, "files.remote.add", told), "add")["file"].(map[string]any)
	if file["mode"] != "external" || file["url_private"] != "https://docs.test/d/1" || file["external_id"] != "D-1" {
		t.Fatalf("what it told of: %v", file)
	}
	if got := asToken(t, routes, bot, "files.remote.share", map[string]any{"external_id": "D-1", "channels": plans}); got["error"] != "not_in_channel" {
		t.Fatalf("shared where it isn't: %v", got)
	}
	ok(t, asToken(t, routes, bot, "conversations.join", map[string]any{"channel": plans}), "join")
	ok(t, asToken(t, routes, bot, "files.remote.share", map[string]any{"external_id": "D-1", "channels": plans}), "share")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	last := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans, "limit": "5"}), "history")["messages"].([]any)
	shared := map[string]any{}
	for _, one := range last {
		if files, with := one.(map[string]any)["files"].([]any); with {
			shared = files[0].(map[string]any)
		}
	}
	if shared["id"] != file["id"] || shared["title"] != "The plan" || !strings.HasPrefix(shared["url_private"].(string), "https://docs.test/") {
		t.Fatalf("what its channel shows: %v", shared)
	}
	if changed := ok(t, asToken(t, routes, bot, "files.remote.update", map[string]any{"external_id": "D-1", "title": "The autumn plan"}), "update")["file"].(map[string]any); changed["id"] != file["id"] || changed["title"] != "The autumn plan" {
		t.Fatalf("told more: %v", changed)
	}
	if list := ok(t, asToken(t, routes, bot, "files.remote.list", map[string]any{"channel": plans}), "list")["files"].([]any); len(list) != 1 {
		t.Fatalf("its files: %v", list)
	}
	ok(t, asToken(t, routes, bot, "files.remote.remove", map[string]any{"file": file["id"]}), "remove")
	if got := asToken(t, routes, bot, "files.remote.info", map[string]any{"external_id": "D-1"}); got["error"] != "file_not_found" {
		t.Fatalf("one taken back: %v", got)
	}
	ok(t, asToken(t, routes, bot, "files.remote.add", told), "told of again")
}
