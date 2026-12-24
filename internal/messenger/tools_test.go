package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"leafen.org/leafen/internal/agenttools"
)

// TestTools has an agent's tools call the methods they name, with the
// arguments those take: each tool's method is there, says of itself as the
// tool does whether it reads, and the everyday ones do what they say.
func TestTools(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	named := map[string]agenttools.Tool{}
	top := 0
	for _, group := range ToolGroups() {
		if len(group.About) > 240 || len(group.Tools) == 0 || len(group.Tools) > agenttools.GroupMost {
			t.Fatalf("the group %s: %d tools, a line of %d", group.Name, len(group.Tools), len(group.About))
		}
		for _, tool := range group.Tools {
			if named[tool.Name].Name != "" || !strings.HasPrefix(tool.Name, Name+"-") || tool.Description == "" {
				t.Fatalf("the tool %q", tool.Name)
			}
			named[tool.Name] = tool
			if tool.Top {
				top++
			}
		}
	}
	if top > 15 || named[NoticesTool].Name == "" {
		t.Fatalf("the first list: %d", top)
	}
	for _, tools := range [][]apiTool{messageTools(), channelTools(), documentTools(), adminTools(), analyticsTools(), complianceTools()} {
		for _, tool := range tools {
			effect, ok := service.web.api.Effect(tool.method)
			if !ok || effect != tool.reads {
				t.Fatalf("messenger-%s calls %s, which reads: %v, there: %v", tool.name, tool.method, effect, ok)
			}
		}
	}
	use := func(who, name string, args map[string]any) map[string]any {
		t.Helper()
		encoded, _ := json.Marshal(args)
		request, err := named[Name+"-"+name].Request(t.Context(), encoded)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		request.Header.Set("X-Test-Account", who)
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		answer := map[string]any{}
		if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil || response.Code != http.StatusOK {
			t.Fatalf("%s: %d %v", name, response.Code, err)
		}
		return ok(t, answer, name)
	}
	channel := use(admin, "create-channel", map[string]any{"name": "plans"})["channel"].(map[string]any)["id"].(string)
	use(admin, "invite-to-channel", map[string]any{"channel": channel, "users": ids[member]})
	sent := use(admin, "send-message", map[string]any{"channel": "#plans", "text": "Shall we, <@" + ids[member] + ">?"})["ts"].(string)
	use(member, "send-message", map[string]any{"channel": channel, "text": "We shall", "thread_ts": sent})
	use(member, "react", map[string]any{"channel": channel, "timestamp": sent, "name": "eyes"})
	read := use(admin, "read-channel", map[string]any{"channel": channel, "limit": 1})["messages"].([]any)
	if len(read) != 1 {
		t.Fatalf("one message asked for: %v", read)
	}
	if message := read[0].(map[string]any); message["username"] != "Ada Admin" || message["reply_count"] != 1.0 || message["blocks"] != nil || len(message["reactions"].([]any)) != 1 {
		t.Fatalf("a message as an agent reads it: %v", message)
	}
	if thread := use(admin, "read-thread", map[string]any{"channel": channel, "ts": sent})["messages"].([]any); len(thread) != 2 {
		t.Fatalf("the thread: %v", thread)
	}
	if people := use(member, "find-people", map[string]any{"query": "ada"})["members"].([]any); len(people) != 1 || people[0].(map[string]any)["id"] != ids[admin] {
		t.Fatalf("who is found: %v", people)
	}
	if notices := use(member, "notices", map[string]any{"unread_only": true})["items"].([]any); len(notices) == 0 {
		t.Fatalf("the notices: %v", notices)
	}
	canvas := use(admin, "create-canvas", map[string]any{"title": "Plan", "document_content": map[string]any{"type": "markdown", "markdown": "# Monday\nCall them"}})["canvas_id"].(string)
	if words := use(admin, "read-canvas", map[string]any{"canvas_id": canvas})["document_content"].(map[string]any)["markdown"].(string); !strings.Contains(words, "Call them") {
		t.Fatalf("the canvas: %q", words)
	}
	// What a tool doesn't take is said, before anything is done.
	if _, err := named["messenger-send-message"].Request(t.Context(), json.RawMessage(`{"channel":"C1","words":"x"}`)); err == nil || !strings.Contains(err.Error(), "words") {
		t.Fatalf("an argument it hasn't: %v", err)
	}
	if _, err := named["messenger-send-message"].Request(t.Context(), json.RawMessage(`{"channel":"C1"}`)); err == nil || !strings.Contains(err.Error(), "give text") {
		t.Fatalf("a message with no words: %v", err)
	}
}
