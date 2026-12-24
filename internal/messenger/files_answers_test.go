package messenger

import (
	"strings"
	"testing"
)

// Files, canvases and lists answer as the Web API's methods do: a canvas's
// content as Markdown or HTML, a file whole with its comments beside it, a link
// for anyone with its paging, an app's remote files read and shared by a
// person's token of it too, a comment that can't be deleted cant_delete, a file
// of nothing missing_argument and a list changed in nothing missing_arguments.
func TestFilesAnswerAsSlack(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")

	canvas := ok(t, call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": plans,
		"document_content": `{"type":"markdown","markdown":"# Plan\n\n- [x] done"}`}), "a canvas")["canvas_id"].(string)
	if got := ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": canvas}), "markdown"); !strings.HasPrefix(got["content"].(string), "# Plan") {
		t.Fatalf("as Markdown: %v", got)
	}
	if got := ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": canvas, "content_type": "html"}), "html"); !strings.Contains(got["content"].(string), "<h1>Plan</h1>") {
		t.Fatalf("as HTML: %v", got)
	}

	file := textFile(t, routes, admin, plans, "plan.txt", "synthetic")
	info := ok(t, call(t, routes, admin, "files.info", map[string]string{"file": file}), "files.info")
	whole := info["file"].(map[string]any)
	if info["comments"] == nil || info["response_metadata"] == nil || whole["permalink"] == "" || whole["channels"].([]any)[0] != plans {
		t.Fatalf("files.info: %v", info)
	}
	if shared := ok(t, call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": file}), "a link"); shared["comments"] == nil || shared["paging"] == nil {
		t.Fatalf("files.sharedPublicURL: %v", shared)
	}

	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"},"features":{"bot_user":{"display_name":"docs"}},
		"oauth_config":{"scopes":{"bot":["remote_files:write","remote_files:read"],"user":["remote_files:read","files:write"]}}}`}), "an app")["app_id"].(string)
	tokens := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	ok(t, asToken(t, routes, tokens["bot_token"].(string), "files.remote.add", map[string]any{"external_id": "D-1", "external_url": "https://docs.test/d/1", "title": "Synthetic"}), "add")
	if got := ok(t, asToken(t, routes, tokens["user_token"].(string), "files.remote.info", map[string]any{"external_id": "D-1"}), "a person's token reads it")["file"].(map[string]any); got["file_access"] == nil || got["has_rich_preview"] != false {
		t.Fatalf("a remote file: %v", got)
	}
	if got := asToken(t, routes, tokens["user_token"].(string), "files.comments.delete", map[string]any{"file": canvas, "id": "Fc404"}); got["error"] != "cant_delete" {
		t.Fatalf("no such comment: %v", got)
	}

	if got := call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "none.txt", "length": "0"}); got["error"] != "missing_argument" {
		t.Fatalf("a file of nothing: %v", got)
	}
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Synthetic list"}), "a list")["list_id"].(string)
	if got := call(t, routes, admin, "slackLists.update", map[string]string{"id": list}); got["error"] != "missing_arguments" {
		t.Fatalf("a list changed in nothing: %v", got)
	}
}
