package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// Slack's own MCP server (mcp.slack.com/mcp), as the messenger answers it at
// /messenger/mcp: its tools under their names (slack_mcp_tools.go), each one
// or a few calls of the messenger's Web API with the person's user token,
// answering in the Markdown Slack's do; JSON-RPC over streamable HTTP with
// no event streams, and OAuth discovery pointing at the messenger's own
// sign-in for apps. An agent set up for Slack's server moves by its address.
// Slack's limits on who may connect (Marketplace and internal apps only, an
// administrator's switch) are not kept: any app's person token works. It
// says its own name, the messenger's, to who connects, and that it is part
// of Leafen; and it offers, beside Slack's tools, the report of a problem in
// Leafen itself that Leafen's own endpoint offers, under the same name, in
// the same words and offered by the same line (internal/bugreport) — an
// agent connected here alone had no way to offer one (slackMCPBugReport).

const slackMCPPath = "mcp"

type slackMCPRequestKey struct{}

// slackMCP is the server at /messenger/mcp.
func (w *web) slackMCP(api *slackapi.API) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "Leafen Messenger", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: slackMCPInstructions})
	for _, tool := range slackMCPAll() {
		one := tool
		schema := map[string]any{"type": "object", "properties": one.input}
		if one.input == nil {
			schema["properties"] = map[string]any{}
		}
		if len(one.needs) > 0 {
			schema["required"] = one.needs
		}
		raw, _ := json.Marshal(schema)
		open := false
		annotations := &mcp.ToolAnnotations{Title: one.title, ReadOnlyHint: one.reads, OpenWorldHint: &open}
		server.AddTool(&mcp.Tool{Name: one.name, Description: one.about, InputSchema: json.RawMessage(raw), Annotations: annotations},
			func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				outer, _ := ctx.Value(slackMCPRequestKey{}).(*http.Request)
				args := map[string]any{}
				if len(request.Params.Arguments) > 0 {
					if err := json.Unmarshal(request.Params.Arguments, &args); err != nil {
						return slackMCPRefusal("invalid_arguments"), nil
					}
				}
				for _, name := range one.needs {
					if text, given := args[name]; !given || text == "" {
						return slackMCPRefusal("missing_argument: " + name), nil
					}
				}
				said, err := one.run(ctx, &mcpCaller{api: api, outer: outer, web: w}, args)
				if err != nil {
					return slackMCPRefusal(err.Error()), nil
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: said}}}, nil
			})
	}
	w.slackMCPBugReport(server)
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		token, _ := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
		refusal := ""
		if token == "" {
			refusal = "missing_token"
		} else if api.Tokens == nil {
			refusal = "invalid_token"
		} else if found, err := api.Tokens(request.Context(), token); err != nil || found.Bot || found.App {
			// Slack's server takes a person's token, never a bot's or an app's own.
			refusal = "invalid_token"
		}
		if refusal != "" {
			response.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s"`, w.issuer()+"/.well-known/oauth-protected-resource"))
			response.Header().Set("Content-Type", "application/json")
			response.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(response).Encode(map[string]any{"code": -32001, "message": refusal})
			return
		}
		streamable.ServeHTTP(response, request.WithContext(context.WithValue(request.Context(), slackMCPRequestKey{}, request)))
	})
}

func slackMCPRefusal(why string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "Error: " + why}}}
}

// serveSlackMCPResource is the protected resource's metadata (RFC 9728),
// which the server's refusals point at.
func (w *web) serveSlackMCPResource(response http.ResponseWriter, _ *http.Request) {
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{"resource": w.issuer() + "/" + slackMCPPath, "authorization_servers": []string{w.issuer()},
		"scopes_supported": slackMCPScopes, "bearer_methods_supported": []string{"header"}, "resource_name": "Leafen Messenger"})
}

// serveSlackMCPAuthorization is the authorization server's metadata (RFC
// 8414): an app's person sign-in, its code traded with PKCE.
func (w *web) serveSlackMCPAuthorization(response http.ResponseWriter, _ *http.Request) {
	issuer := w.issuer()
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/oauth/v2_user/authorize",
		"token_endpoint": issuer + "/api/oauth.v2.user.access", "scopes_supported": slackMCPScopes, "response_types_supported": []string{"code"},
		"grant_types_supported": []string{"authorization_code", "refresh_token"}, "code_challenge_methods_supported": []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"}})
}

// slackMCPScopes are the person scopes the tools ask, as Slack's server's.
var slackMCPScopes = []string{"search:read.public", "search:read.private", "search:read.mpim", "search:read.im", "search:read.files", "search:read.users",
	"chat:write", "channels:history", "groups:history", "mpim:history", "im:history", "channels:read", "groups:read", "mpim:read", "im:read",
	"channels:write", "groups:write", "mpim:write", "im:write", "canvases:read", "canvases:write", "users:read", "users:read.email",
	"reactions:read", "reactions:write", "files:read", "files:write", "emoji:read", "lists:read", "lists:write"}

// mcpCaller runs the messenger's methods for a tool, as the person whose
// token came with the request.
type mcpCaller struct {
	api   *slackapi.API
	outer *http.Request
	web   *web
	me    string
	tz    *time.Location
}

// call runs a method with the request's token, as an app calling the Web
// API would; a refusal is its Slack error.
func (c *mcpCaller) call(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	body, _ := json.Marshal(args)
	inner := c.outer.Clone(slackapi.ThroughServer(ctx))
	inner.Method, inner.URL.Path, inner.URL.RawQuery = http.MethodPost, Prefix+"api/"+method, ""
	inner.Body, inner.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	inner.Header = http.Header{"Authorization": c.outer.Header.Values("Authorization"), "Content-Type": {"application/json"}}
	for _, name := range []string{"X-Forwarded-Proto", "X-Forwarded-Host", "X-Forwarded-For"} {
		if value := c.outer.Header.Get(name); value != "" {
			inner.Header.Set(name, value)
		}
	}
	inner.SetPathValue("method", method)
	recorder := httptest.NewRecorder()
	c.api.ServeHTTP(recorder, inner)
	answer := map[string]any{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		return nil, fmt.Errorf("%s: no answer", method)
	}
	if ok, _ := answer["ok"].(bool); !ok {
		code, _ := answer["error"].(string)
		if needed, _ := answer["needed"].(string); needed != "" {
			code += " (needs " + needed + ")"
		}
		return nil, &slackapi.Error{Code: code}
	}
	return answer, nil
}

// self is the person the token is for.
func (c *mcpCaller) self(ctx context.Context) (string, error) {
	if c.me == "" {
		answer, err := c.call(ctx, "auth.test", nil)
		if err != nil {
			return "", err
		}
		c.me, _ = answer["user_id"].(string)
	}
	return c.me, nil
}
