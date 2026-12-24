package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// mcpPersonToken is a person's token of an app switched on for the MCP
// server, asking every scope its tools need.
func mcpPersonToken(t *testing.T, routes http.Handler, who string) string {
	t.Helper()
	token, _ := mcpTokenWith(t, routes, who, true, slackMCPScopes)
	return token
}

// mcpTokenWith is a person's token of an app of its own, with some scopes, and
// the app.
func mcpTokenWith(t *testing.T, routes http.Handler, who string, on bool, asked []string) (token, app string) {
	t.Helper()
	scopes, _ := json.Marshal(asked)
	manifest := `{"display_information":{"name":"Synthetic Agent"},"settings":{"is_mcp_enabled":` + strconv.FormatBool(on) + `},"oauth_config":{"redirect_urls":["https://agent.test/back"],"scopes":{"user":` + string(scopes) + `}}}`
	app = ok(t, call(t, routes, who, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	about := ok(t, call(t, routes, who, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["credentials"].(map[string]any)
	asks := map[string]string{"client_id": about["client_id"].(string), "user_scope": strings.Join(asked, ","), "redirect_uri": "https://agent.test/back"}
	back, err := url.Parse(ok(t, call(t, routes, who, "oauth.v2.allow", asks), "allow")["redirect"].(string))
	if err != nil {
		t.Fatal(err)
	}
	given := ok(t, call(t, routes, "", "oauth.v2.user.access", map[string]string{"client_id": about["client_id"].(string), "client_secret": about["client_secret"].(string),
		"code": back.Query().Get("code")}), "trade")
	return given["access_token"].(string), app
}

// mcpRefused is why the server refused a request before any tool of it.
func mcpRefused(answer map[string]any) string {
	refusal, _ := answer["error"].(map[string]any)
	why, _ := refusal["message"].(string)
	return why
}

// mcpAsk sends one JSON-RPC request to /messenger/mcp.
func mcpAsk(t *testing.T, routes http.Handler, token, method string, params any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	request := httptest.NewRequest(http.MethodPost, "/messenger/mcp", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	_ = json.Unmarshal(response.Body.Bytes(), &answer)
	return response.Code, answer
}

// mcpTool calls a tool and gives its text, or fails the test on an error.
func mcpTool(t *testing.T, routes http.Handler, token, name string, args map[string]any) string {
	t.Helper()
	_, answer := mcpAsk(t, routes, token, "tools/call", map[string]any{"name": name, "arguments": args})
	result, _ := answer["result"].(map[string]any)
	content, _ := result["content"].([]any)
	if len(content) == 0 || result["isError"] == true {
		t.Fatalf("%s: %v", name, answer)
	}
	return content[0].(map[string]any)["text"].(string)
}

// An agent set up for Slack's MCP server works the messenger by its address:
// refused without a person's token, it lists Slack's tools and sends, reads,
// searches and reacts through them.
func TestSlackMCP(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	if code, answer := mcpAsk(t, routes, "", "tools/list", nil); code != http.StatusUnauthorized || mcpRefused(answer) != "missing_authorization_header" {
		t.Fatalf("no token: %d %v", code, answer)
	}
	// Its discovery names whole addresses, even before any other call.
	for _, path := range []string{"oauth-protected-resource", "oauth-authorization-server"} {
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/messenger/.well-known/"+path, nil))
		if said := response.Body.String(); !strings.Contains(said, `"http`) || strings.Contains(said, `"/messenger`) {
			t.Fatalf("%s: %s", path, said)
		}
	}
	_, bot, _ := installedBot(t, routes, admin)
	if code, answer := mcpAsk(t, routes, bot, "tools/list", nil); code != http.StatusUnauthorized || mcpRefused(answer) != "invalid_token_type" {
		t.Fatalf("a bot's token: %d %v", code, answer)
	}
	token := mcpPersonToken(t, routes, member)
	_, listed := mcpAsk(t, routes, token, "tools/list", map[string]any{})
	tools, _ := listed["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, one := range tools {
		names[one.(map[string]any)["name"].(string)] = true
	}
	for _, name := range []string{"slack_search_public", "slack_send_message", "slack_read_channel", "slack_read_thread", "slack_create_canvas", "slack_complete_file_upload"} {
		if !names[name] {
			t.Fatalf("no %s among %v", name, names)
		}
	}
	sent := mcpTool(t, routes, token, "slack_send_message", map[string]any{"channel_id": channel, "message": "Synthetic **plan** with [a link](https://example.com/x)"})
	var context struct {
		Link    string `json:"message_link"`
		Context struct {
			TS string `json:"message_ts"`
		} `json:"message_context"`
	}
	if json.Unmarshal([]byte(sent), &context) != nil || context.Context.TS == "" || !strings.Contains(context.Link, "/archives/") {
		t.Fatalf("sent: %s", sent)
	}
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any)
	if first := history[0].(map[string]any); first["text"] != "Synthetic *plan* with <https://example.com/x|a link>" || first["user"] != ids[member] || first["via"] != "Synthetic Agent" {
		t.Fatalf("the message, its markup and its app: %v", first)
	}
	read := mcpTool(t, routes, token, "slack_read_channel", map[string]any{"channel_id": channel})
	if !strings.Contains(read, "Synthetic *plan*") || !strings.Contains(read, "Message TS: "+context.Context.TS) {
		t.Fatalf("read: %s", read)
	}
	mcpTool(t, routes, token, "slack_add_reaction", map[string]any{"channel_id": channel, "message_ts": context.Context.TS, "emoji": "eyes"})
	if got := mcpTool(t, routes, token, "slack_get_reactions", map[string]any{"channel_id": channel, "message_ts": context.Context.TS}); !strings.Contains(got, ":eyes: × 1 — ") || !strings.Contains(got, "("+ids[member]+")") {
		t.Fatalf("reactions: %s", got)
	}
	secret := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "private")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": secret, "text": "Synthetic plan kept quiet"}), "post privately")
	public := mcpTool(t, routes, token, "slack_search_public", map[string]any{"keywords": []string{"plan"}, "filters": "in:<#" + channel + ">"})
	every := mcpTool(t, routes, token, "slack_search_public_and_private", map[string]any{"query": "plan"})
	if !strings.Contains(public, "#plans (ID: "+channel+")") || strings.Contains(public, "kept quiet") || !strings.Contains(every, "kept quiet") {
		t.Fatalf("search: public %s / all %s", public, every)
	}
	if got := mcpTool(t, routes, token, "slack_search_public", map[string]any{"keywords": []string{"nothing-like-this"}}); !strings.Contains(got, "No results found.") {
		t.Fatalf("no results: %s", got)
	}
	if got := mcpTool(t, routes, token, "slack_search_users", map[string]any{"keywords": []string{"admin"}}); !strings.Contains(got, ids[admin]) {
		t.Fatalf("users: %s", got)
	}
	if got := mcpTool(t, routes, token, "slack_search_channels", map[string]any{"keywords": []string{"plan"}, "response_format": "concise"}); !strings.Contains(got, "#plans ("+channel+")") {
		t.Fatalf("channels: %s", got)
	}
	if got := mcpTool(t, routes, token, "slack_read_user_profile", nil); !strings.Contains(got, "User ID: "+ids[member]) {
		t.Fatalf("own profile: %s", got)
	}
	made := mcpTool(t, routes, token, "slack_create_canvas", map[string]any{"title": "Synthetic notes", "content": "## Agenda\n\nFirst item"})
	var canvas struct {
		ID string `json:"canvas_id"`
	}
	if json.Unmarshal([]byte(made), &canvas) != nil || canvas.ID == "" {
		t.Fatalf("canvas: %s", made)
	}
	mcpTool(t, routes, token, "slack_update_canvas", map[string]any{"canvas_id": canvas.ID, "content": "Second item"})
	if got := mcpTool(t, routes, token, "slack_read_canvas", map[string]any{"canvas_id": canvas.ID}); !strings.Contains(got, "First item") || !strings.Contains(got, "Second item") {
		t.Fatalf("canvas read: %s", got)
	}
	// A person's ID names the direct message with them.
	mcpTool(t, routes, token, "slack_send_message", map[string]any{"channel_id": ids[admin], "message": "Synthetic hello"})
	if got := mcpTool(t, routes, token, "slack_list_user_channels", nil); !strings.Contains(got, channel) {
		t.Fatalf("own channels: %s", got)
	}
}

// An app reaches the server once it is switched on for it, and no longer once
// it is off, the token it holds with it; and its person's token is offered the
// tools it has the scopes for, and refused any other.
func TestSlackMCPSwitchAndScopes(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "plans")
	token, app := mcpTokenWith(t, routes, admin, false, []string{"channels:history", "chat:write", "reactions:write", "search:read.public", "users:read"})
	if code, answer := mcpAsk(t, routes, token, "tools/list", nil); code != http.StatusBadRequest || !strings.Contains(mcpRefused(answer), "/platform/apps/"+app) {
		t.Fatalf("an app switched off: %d %v", code, answer)
	}
	turn := func(on bool) {
		t.Helper()
		manifest := ok(t, call(t, routes, admin, "apps.manifest.export", map[string]string{"app_id": app}), "export")["manifest"].(map[string]any)
		manifest["settings"].(map[string]any)["is_mcp_enabled"] = on
		said, _ := json.Marshal(manifest)
		ok(t, call(t, routes, admin, "apps.manifest.update", map[string]string{"app_id": app, "manifest": string(said)}), "update")
	}
	turn(true)
	_, listed := mcpAsk(t, routes, token, "tools/list", map[string]any{})
	names := []string{}
	for _, one := range listed["result"].(map[string]any)["tools"].([]any) {
		if name := one.(map[string]any)["name"].(string); strings.HasPrefix(name, "slack_") {
			names = append(names, name)
		}
	}
	if got := strings.Join(names, " "); got != "slack_add_reaction slack_read_channel slack_read_thread slack_schedule_message slack_search_channels slack_search_public slack_send_message slack_send_message_draft" {
		t.Fatalf("offered %s", got)
	}
	for tool, want := range map[string]string{"slack_create_canvas": "Failed to run tool: missing_scopes", "slack_nothing": "Failed to run tool: tool_not_found"} {
		if _, answer := mcpAsk(t, routes, token, "tools/call", map[string]any{"name": tool, "arguments": map[string]any{"title": "x", "content": "y"}}); !strings.HasPrefix(mcpRefused(answer), want) {
			t.Errorf("%s: %v", tool, answer)
		}
	}
	// What it reads names people and the channel without more scopes.
	mcpTool(t, routes, token, "slack_send_message", map[string]any{"channel_id": channel, "message": "Synthetic words"})
	if got := mcpTool(t, routes, token, "slack_read_channel", map[string]any{"channel_id": channel}); !strings.Contains(got, "Channel: #plans ("+channel+")") || !strings.Contains(got, "*Sent using* Synthetic Agent") {
		t.Errorf("read: %s", got)
	}
	turn(false)
	if code, _ := mcpAsk(t, routes, token, "tools/list", nil); code != http.StatusBadRequest {
		t.Errorf("switched off again: %d", code)
	}
}

func TestMrkdwn(t *testing.T) {
	for markdown, want := range map[string]string{
		"**bold** and *it* and ~~gone~~": "*bold* and _it_ and ~gone~",
		"# Head\n- item":                 "*Head*\n- item",
		"see `**code**` here":            "see `**code**` here",
		"```\n**kept**\n```":             "```\n**kept**\n```",
	} {
		if got := mrkdwn(markdown); got != want {
			t.Errorf("%q: %q, want %q", markdown, got, want)
		}
	}
}
