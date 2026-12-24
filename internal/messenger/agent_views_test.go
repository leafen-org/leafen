package messenger

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"leafen.org/leafen/internal/messenger/store"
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
	// The agent's own methods are an app's: a person reads the canvas as any
	// canvas, and whoever the agent let only comment on it writes nothing.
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

// A page that is a file is its agent's own: not one somebody else put up,
// though the agent reads it, nor one that isn't a page. The tab shares it with
// the channel, where it stays once the tab is gone; made of another file it is
// another tab. What is refused changes neither the tabs nor the files.
func TestAgentPageFile(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := strings.ReplaceAll(strings.ReplaceAll(viewAgentManifest, "\n", ""), `"canvases:read"`, `"canvases:read","files:write","files:read","groups:read"`)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	agent := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	code := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"name": "synthetic work"}), "create")["channel_id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": code}), "join")
	hidden := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hidden", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": hidden, "users": agent}), "invite the agent")
	put := func(by func(method string, args map[string]any) map[string]any, name, body string, more map[string]any) string {
		t.Helper()
		got := ok(t, by("files.getUploadURLExternal", map[string]any{"filename": name, "length": strconv.Itoa(len(body))}), "url")
		if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("upload: %d", status)
		}
		args := map[string]any{"files": `[{"id":"` + got["file_id"].(string) + `"}]`}
		for key, value := range more {
			args[key] = value
		}
		ok(t, by("files.completeUploadExternal", args), "complete")
		return got["file_id"].(string)
	}
	asBot := func(method string, args map[string]any) map[string]any { return asToken(t, routes, bot, method, args) }
	asAdmin := func(method string, args map[string]any) map[string]any {
		said := map[string]string{}
		for key, value := range args {
			said[key] = value.(string)
		}
		return call(t, routes, admin, method, said)
	}
	set := func(key, file string) map[string]any {
		return asBot("agents.conversations.setView", map[string]any{"channel_id": code, "view_key": key, "file_id": file})
	}
	tabs := func() []any {
		return ok(t, call(t, routes, member, "agents.conversations.views", map[string]string{"channel_id": code}), "views")["session_views"].([]any)
	}
	shared := func() int {
		return len(ok(t, call(t, routes, member, "files.list", map[string]string{"channel": code}), "files")["files"].([]any))
	}
	theirs := put(asAdmin, "page.html", "<p>Synthetic pay</p>", map[string]any{"channel_id": hidden})
	for what, one := range map[string]struct{ file, refused string }{
		"another's it reads": {theirs, "file_not_found"},
		"one not HTML":       {put(asBot, "words.txt", "Synthetic", nil), "invalid_file_type"},
		"one not UTF-8":      {put(asBot, "latin.html", "<p>\xe9\xe8</p>", nil), "invalid_file_encoding"},
		"one too large":      {put(asBot, "large.html", strings.Repeat("x", mostViewContent+1), nil), "content_too_large"},
	} {
		if got := set("page", one.file); got["error"] != one.refused {
			t.Fatalf("%s: %v", what, got)
		}
		if len(tabs()) != 0 || shared() != 0 {
			t.Fatalf("%s changed the channel", what)
		}
	}
	file := put(asBot, "own.html", "<p>Synthetic page</p>", nil)
	if got := call(t, routes, member, "files.info", map[string]string{"file": file}); got["error"] != "file_not_found" {
		t.Fatalf("read before it was a tab: %v", got)
	}
	view := ok(t, set("page", file), "its own")["view_id"].(string)
	shown := func(id string) map[string]any {
		return call(t, routes, member, "agents.conversations.getView", map[string]string{"channel_id": code, "view_id": id})
	}
	if got := ok(t, shown(view), "shown")["view"].(map[string]any)["content"]; got != "<p>Synthetic page</p>" {
		t.Fatalf("shown: %v", got)
	}
	ok(t, call(t, routes, member, "files.info", map[string]string{"file": file}), "shared with the channel")
	if got := set("other", file); got["error"] != "file_already_attached" {
		t.Fatalf("under another key: %v", got)
	}
	if got := asBot("agents.conversations.setView", map[string]any{"channel_id": code, "view_key": "page", "content": "<p>x</p>"}); got["error"] != "view_source_conflict" {
		t.Fatalf("content where a file was: %v", got)
	}
	next := ok(t, set("page", put(asBot, "next.html", "<p>Synthetic next</p>", nil)), "another file")["view_id"].(string)
	if next == view || len(tabs()) != 1 || shown(view)["error"] != "view_not_found" {
		t.Fatalf("another file under its key: %v, tabs %v", next, tabs())
	}
	ok(t, asBot("agents.conversations.removeView", map[string]any{"channel_id": code, "view_key": "page"}), "remove")
	if got := shared(); got != 2 {
		t.Fatalf("shared once the tab is gone: %d", got)
	}
}

// A tab that was made of somebody else's file, before a page had to be its
// agent's own, shows what the file says only to who reads it themselves; to
// anyone else it is a tab without a name.
func TestAgentPageOfAnothersFile(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": strings.ReplaceAll(viewAgentManifest, "\n", "")}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	agent := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	code := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"name": "synthetic work"}), "create")["channel_id"].(string)
	for _, who := range []string{admin, member} {
		call(t, routes, who, "conversations.join", map[string]string{"channel": code})
	}
	hidden := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hidden", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": hidden, "users": agent}), "invite the agent")
	const body = "<p>Synthetic pay</p>"
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "page.html", "length": strconv.Itoa(len(body))}), "url")
	if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	file := got["file_id"].(string)
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": hidden}), "complete")
	// As a server before kept it.
	view := ok(t, asToken(t, routes, bot, "agents.conversations.setView", map[string]any{"channel_id": code, "view_key": "pay", "name": "Salaries", "content": "x"}), "tab")["view_id"].(string)
	data := service.Data()
	channel, err := data.ConversationByID(t.Context(), 1, must(data.Workspaces(t.Context()))[0], code)
	if err != nil {
		t.Fatal(err)
	}
	views, err := data.AgentViews(t.Context(), channel.PK)
	if err != nil || len(views) != 1 {
		t.Fatalf("kept: %v %v", views, err)
	}
	views[0].Body = `{"file_id":"` + file + `"}`
	if err := data.Write(t.Context(), func(writer *store.Writer) error { return writer.PutAgentView(views[0]) }); err != nil {
		t.Fatal(err)
	}
	seen := func(who string) (map[string]any, map[string]any) {
		listed := ok(t, call(t, routes, who, "agents.conversations.views", map[string]string{"channel_id": code}), "views")["session_views"].([]any)
		return listed[0].(map[string]any), call(t, routes, who, "agents.conversations.getView", map[string]string{"channel_id": code, "view_id": view})
	}
	if tab, shown := seen(admin); tab["name"] != "Salaries" || ok(t, shown, "to who reads it")["view"].(map[string]any)["content"] != body {
		t.Fatalf("to who reads it: %v %v", tab, shown)
	}
	tab, shown := seen(member)
	if shown["error"] != "file_not_found" || tab["name"] != nil || tab["view_key"] != nil || tab["file_id"] != nil {
		t.Fatalf("to who doesn't: %v %v", tab, shown)
	}
	ok(t, call(t, routes, admin, "conversations.kick", map[string]string{"channel": hidden, "user": agent}), "the agent out")
	if _, shown := seen(admin); shown["error"] != "file_not_found" {
		t.Fatalf("once the agent doesn't read it: %v", shown)
	}
}
