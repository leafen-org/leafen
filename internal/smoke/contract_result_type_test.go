package smoke

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// keepsAnswers passes a client's requests on and keeps the last answer as it
// came: the SDK's client reads an answer with a field missing as one with it,
// which other programs' don't.
type keepsAnswers struct {
	next http.RoundTripper

	mu   sync.Mutex
	last []byte
}

func (k *keepsAnswers) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := k.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	response.Body = io.NopCloser(bytes.NewReader(raw))
	k.mu.Lock()
	k.last = raw
	k.mu.Unlock()
	return response, nil
}

// result is the last answer's result, its fields as they came.
func (k *keepsAnswers) result(t *testing.T, what string) map[string]json.RawMessage {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	var answer struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(k.last, &answer); err != nil || answer.Result == nil {
		t.Fatalf("%s answered no JSON-RPC result (%v): %.300s", what, err, k.last)
	}
	return answer.Result
}

// A result says it is complete in resultType, which the protocol of
// 2026-07-28 requires of every result and a client may refuse one without:
// a tool's of Leafen's own, a service's, one run by name through leafen_call,
// a refusal — the input's, a service tool's, Leafen's own — a resource, a
// page plugin's prompt and a list. Under the protocol of 2025-11-25, which
// doesn't have the field, none says it.
func (m *mcpContract) resultsSayComplete(t *testing.T) {
	calls := []struct {
		what, tool string
		arguments  map[string]any
		refused    bool
	}{
		{"a page tool", "notion-fetch", map[string]any{"id": m.pageID}, false},
		{"the search", "leafen_search", map[string]any{"query": searchWord}, false},
		{"a drive tool", "drive-list-files", map[string]any{}, false},
		{"a messenger tool", "messenger-list-channels", map[string]any{}, false},
		{"a messenger tool of a channel that isn't there", "messenger-read-channel", map[string]any{"channel": "C0NOTTHERE"}, true},
		{"a tool run by name", "leafen_call", map[string]any{"tool": "drive-list-files", "arguments": map[string]any{}}, false},
		{"an input that doesn't fit", "notion-fetch", map[string]any{}, true},
		{"a service tool's input that doesn't fit", "drive-read-file", map[string]any{}, true},
		{"a page that isn't there", "notion-fetch", map[string]any{"id": madeUpID(t)}, true},
	}
	// The messenger answers with ok: false, under a status of success, until
	// someone makes its first workspace: told as the refusal it is.
	if answer := callTool(t, m.session, "messenger-list-channels", map[string]any{}); !answer.IsError {
		t.Fatalf("a messenger with no workspace answered rather than refused: %s", toolText(answer))
	}
	if answer := callTool(t, m.session, "leafen_call", map[string]any{"tool": "messenger-create-workspace",
		"arguments": map[string]any{"team_name": "Contract Team", "team_domain": "contract-team"}}); answer.IsError {
		t.Fatalf("making the messenger's first workspace: %s", toolText(answer))
	}
	var plugin framePackage
	frameRaw(t, m.c.origin+apiPath+"/admin/apps/packages", "", m.c.key, "application/octet-stream", promptPluginPackage(t), &plugin)
	api(t, m.c.origin, m.c.key, http.MethodPost, "/admin/apps/installs", map[string]any{
		"packageHash": plugin.PackageHash, "acceptPermissionsHash": plugin.PermissionsHash}, nil, http.StatusOK)
	for _, version := range []string{mcpProtocolNow, mcpProtocolOlder} {
		wire := &keepsAnswers{next: bearer{key: m.c.key, next: http.DefaultTransport}}
		ctx, cancel := context.WithTimeout(context.Background(), requestWait)
		session, err := mcp.NewClient(&mcp.Implementation{Name: "leafen-contract-test", Version: "1"}, nil).Connect(ctx,
			&mcp.StreamableClientTransport{Endpoint: m.c.mcpURL, HTTPClient: &http.Client{Transport: wire, Timeout: requestWait},
				DisableStandaloneSSE: true}, &mcp.ClientSessionOptions{ProtocolVersion: version})
		cancel()
		if err != nil {
			t.Fatalf("connecting under %s: %v", version, err)
		}
		t.Cleanup(func() { _ = session.Close() })
		if got := session.InitializeResult().ProtocolVersion; got != version {
			t.Fatalf("the connection asked for under %s is under %s", version, got)
		}
		says := func(what string) {
			t.Helper()
			said, named := wire.result(t, what)["resultType"]
			if version == mcpProtocolNow && string(said) != `"complete"` {
				t.Errorf("under %s, %s answered without saying it is complete (resultType %q): %.300s", version, what, said, wire.last)
			}
			if version == mcpProtocolOlder && named {
				t.Errorf("under %s, %s answered with resultType %s, which that protocol doesn't have", version, what, said)
			}
		}
		for _, call := range calls {
			if answer := callTool(t, session, call.tool, call.arguments); answer.IsError != call.refused {
				t.Fatalf("under %s, %s (%s) answered as a refusal: %t: %s", version, call.what, call.tool, answer.IsError, toolText(answer))
			}
			says(call.what + " (" + call.tool + ")")
		}
		listTools(t, session)
		says("the list of tools")
		readsResourceAndPrompt(t, session, says)
	}
}

// readsResourceAndPrompt reads the first resource listed, and the prompt of
// the page plugin promptPluginPackage makes.
func readsResourceAndPrompt(t *testing.T, session *mcp.ClientSession, says func(string)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	prompts, err := session.ListPrompts(ctx, nil)
	if err != nil || len(prompts.Prompts) != 1 {
		t.Fatalf("the list of prompts: %v, %+v", err, prompts)
	}
	says("the list of prompts")
	prompt, err := session.GetPrompt(ctx, &mcp.GetPromptParams{Name: prompts.Prompts[0].Name})
	if err != nil || len(prompt.Messages) != 1 {
		t.Fatalf("the prompt %s: %v, %+v", prompts.Prompts[0].Name, err, prompt)
	}
	says("the page plugin's prompt " + prompts.Prompts[0].Name)
	listed, err := session.ListResources(ctx, nil)
	if err != nil || len(listed.Resources) == 0 {
		t.Fatalf("the list of resources: %v, %+v", err, listed)
	}
	says("the list of resources")
	if _, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: listed.Resources[0].URI}); err != nil {
		t.Fatalf("reading %s: %v", listed.Resources[0].URI, err)
	}
	says("the resource " + listed.Resources[0].URI)
}

// promptPluginPackage is a page plugin's package with a prompt for agents.
func promptPluginPackage(t *testing.T) []byte {
	t.Helper()
	manifest := jsonBody(t, map[string]any{
		"schema": 1, "id": "test.example.promptcheck", "slug": "prompt-check", "version": "1.0.0",
		"name": map[string]string{"en": "Prompt Check"}, "developer": map[string]string{"name": "Example Labs"},
		"category": "work", "personAccess": "read",
		"surfaces": map[string]any{"fullPage": map[string]string{"entry": "ui/index.html"}},
		"agent": map[string]any{"prompts": []any{
			map[string]any{"key": "plan", "name": "Plan the day", "template": "List what is due today."},
		}},
	})
	var packed bytes.Buffer
	writer := zip.NewWriter(&packed)
	for name, data := range map[string][]byte{
		"leafen-app.json": manifest,
		"ui/index.html":   []byte(`<!doctype html><meta charset="utf-8"><title>Prompt Check</title>`),
	} {
		entry, err := writer.Create(name)
		if err == nil {
			_, err = entry.Write(data)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}
