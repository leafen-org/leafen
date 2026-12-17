package messenger

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const viewAgentManifest = `{"display_information":{"name":"Synthetic Coder"},"features":{"bot_user":{"display_name":"coder"},"code_channels":{"enabled":true}},
"oauth_config":{"scopes":{"bot":["chat:write","channels:history","channels:read","code_channels:manage","canvases:write","canvases:read"]}}}`

// An agent's tabs in its code channel: a page, the Code tab's diff, a pull
// request's link and a canvas, listed, changed by their owner alone and
// taken away; the canvas read with its comments and written back whole,
// the sections that stayed keeping their comments.
func TestAgentViews(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := strings.ReplaceAll(viewAgentManifest, "\n", "")
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	code := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"name": "synthetic work"}), "create")["channel_id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": code}), "join")
	if got := asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "type": "html"}); got["error"] != "missing_required_arg" {
		t.Fatalf("a page of nothing: %v", got)
	}
	page := ok(t, asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "view_key": "preview", "name": "Preview",
		"content": "<h1>Synthetic</h1>", "csp": []string{"https://cdn.test"}}), "page")
	again := ok(t, asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "view_key": "preview", "content": "<h1>Synthetic 2</h1>"}), "page again")
	if again["view_id"] != page["view_id"] || again["content_version"].(float64) != 2 {
		t.Fatalf("the page again: %v / %v", page, again)
	}
	if got := ok(t, asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "type": "diff", "content": "--- a\n+++ b\n@@ -1 +1 @@\n-old\n+new\n"}), "code"); got["view_id"] != "code" {
		t.Fatalf("the Code tab: %v", got)
	}
	if got := asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "type": "pull_request", "view_key": "o/r#1", "pr_url": "https://git.test/o/r/pull/1"}); got["error"] != "unsupported_pr_host" {
		t.Fatalf("another host: %v", got)
	}
	pr := ok(t, asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "type": "pull_request", "view_key": "o/r#1", "pr_url": "https://github.com/o/r/pull/1"}), "pr")
	if pr["warning"] != "github_not_connected" {
		t.Fatalf("a pull request: %v", pr)
	}
	canvas := ok(t, asToken(t, routes, bot, "canvases.create", map[string]any{"title": "Plan", "document_content": map[string]any{"type": "markdown", "markdown": "## Goal\n\nShip it\n\nSecond line\n"}}), "canvas")["canvas_id"].(string)
	ok(t, asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "type": "canvas", "canvas_id": canvas, "access_level": "comment"}), "canvas tab")
	// Slack's listViews is the agent's; the screens list a channel's tabs by their own.
	if got := call(t, routes, member, "agents.conversations.listViews", map[string]string{"channel_id": code}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("a person's listViews: %v", got)
	}
	listed := ok(t, call(t, routes, member, "agents.conversations.views", map[string]string{"channel_id": code}), "list")
	if views := listed["session_views"].([]any); len(views) != 4 || len(listed["views"].([]any)) != 1 {
		t.Fatalf("listed: %v", listed)
	}
	shown := ok(t, call(t, routes, member, "agents.conversations.getView", map[string]string{"channel_id": code, "view_id": page["view_id"].(string)}), "shown")["view"].(map[string]any)
	if shown["content"] != "<h1>Synthetic 2</h1>" || shown["csp"].([]any)[0] != "https://cdn.test" {
		t.Fatalf("shown: %v", shown)
	}
	ok(t, call(t, routes, member, "files.comments.add", map[string]string{"file": canvas, "text": "Which date?", "quote": "Ship it"}), "comment")
	read := ok(t, asToken(t, routes, bot, "agents.conversations.getCanvas", map[string]any{"channel": code, "canvas_id": canvas}), "read")
	comments := read["comments"].([]any)
	if !strings.Contains(read["content"].(string), "Ship it") || len(comments) != 1 || comments[0].(map[string]any)["quoted_text"] != "Ship it" {
		t.Fatalf("read: %v", read)
	}
	same := ok(t, asToken(t, routes, bot, "agents.conversations.setCanvasContent", map[string]any{"channel": code, "canvas_id": canvas, "content": read["content"]}), "same")
	if same["sections_changed_count"].(float64) != 0 {
		t.Fatalf("the same content: %v", same)
	}
	// The agent's own methods are an app's, as Slack's: a person reads the
	// canvas as any canvas, and whoever the agent let only comment on it
	// writes nothing.
	for _, method := range []string{"agents.conversations.setCanvasContent", "agents.conversations.getCanvas"} {
		if got := call(t, routes, member, method, map[string]string{"channel": code, "canvas_id": canvas, "content": "x"}); got["error"] != "not_allowed_token_type" {
			t.Fatalf("a person's %s: %v", method, got)
		}
	}
	ok(t, call(t, routes, member, "canvases.getContent", map[string]string{"canvas_id": canvas}), "a reader reads it")
	if got := call(t, routes, member, "canvases.edit", map[string]string{"canvas_id": canvas,
		"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"x"}}]`}); got["ok"] == true {
		t.Fatalf("a reader wrote it: %v", got)
	}
	changed := ok(t, asToken(t, routes, bot, "agents.conversations.setCanvasContent", map[string]any{"channel": code, "canvas_id": canvas,
		"content": "## Goal\n\nShip it\n\nShip on Friday\n"}), "changed")
	if changed["sections_changed_count"].(float64) != 1 {
		t.Fatalf("one section changed: %v", changed)
	}
	after := ok(t, asToken(t, routes, bot, "agents.conversations.getCanvas", map[string]any{"channel": code, "canvas_id": canvas}), "after")["content"].(string)
	if after != "## Goal\n\nShip it\n\nShip on Friday\n" {
		t.Fatalf("after: %q", after)
	}
	ok(t, asToken(t, routes, bot, "agents.conversations.removeView", map[string]any{"channel_id": code, "view_key": "preview"}), "remove")
	if got := asToken(t, routes, bot, "agents.conversations.removeView", map[string]any{"channel_id": code, "view_key": "preview"}); got["error"] != "view_not_found" {
		t.Fatalf("removed twice: %v", got)
	}
}

// A page that is a file is one its agent may read: not one it only knows
// the ID of, not one larger than a page may be, and nothing once the file is
// deleted or the agent no longer reads where it was shared.
func TestAgentPageFile(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": strings.ReplaceAll(viewAgentManifest, "\n", "")}), "create")["app_id"].(string)
	installed := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	bot := installed["bot_token"].(string)
	agent := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	code := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"name": "synthetic work"}), "create")["channel_id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": code}), "join")
	hidden := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hidden", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	share := func(body string) string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "page.html", "length": strconv.Itoa(len(body))}), "url")
		if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("upload: %d", status)
		}
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": hidden}), "complete")
		return got["file_id"].(string)
	}
	set := func(file string) map[string]any {
		return asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "view_key": "page", "file_id": file})
	}
	file := share("<p>Synthetic pay</p>")
	if got := set(file); got["error"] != "file_not_found" {
		t.Fatalf("a file of a channel the agent isn't in: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": hidden, "users": agent}), "invite the agent")
	if got := set(share(strings.Repeat("x", mostViewContent+1))); got["error"] != "content_too_large" {
		t.Fatalf("a file too large for a page: %v", got)
	}
	view := ok(t, set(file), "a file it reads")["view_id"].(string)
	shown := func() map[string]any {
		return call(t, routes, member, "agents.conversations.getView", map[string]string{"channel_id": code, "view_id": view})
	}
	if got := ok(t, shown(), "shown")["view"].(map[string]any)["content"]; got != "<p>Synthetic pay</p>" {
		t.Fatalf("shown: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.kick", map[string]string{"channel": hidden, "user": agent}), "the agent out")
	if got := shown(); got["error"] != "file_not_found" {
		t.Fatalf("shown once the agent may not read it: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": hidden, "users": agent}), "the agent in again")
	ok(t, shown(), "shown again")
	ok(t, call(t, routes, admin, "files.delete", map[string]string{"file": file}), "delete")
	if got := shown(); got["error"] != "file_not_found" {
		t.Fatalf("shown once deleted: %v", got)
	}
}
