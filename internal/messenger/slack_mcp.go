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

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/bugreport"
	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// Slack's own MCP server (mcp.slack.com/mcp), as the messenger answers it at
// /messenger/mcp: its tools under their names (slack_mcp_tools.go), each one
// or a few calls of the messenger's Web API with the person's user token;
// JSON-RPC over streamable HTTP with no event streams, and OAuth discovery
// pointing at the messenger's own sign-in for apps. An agent set up for
// Slack's server moves by its address. An app uses it once it was switched on
// for it (its settings' Agents page, is_mcp_enabled), and is offered the tools
// its person's token has the scopes for. It says its own name, the
// messenger's, to who connects, and that it is part of Leafen; and it offers,
// beside Slack's tools, the report of a problem in Leafen itself that Leafen's
// own endpoint offers, under the same name, in the same words and offered by
// the same line (internal/bugreport) — an agent connected here alone had no
// way to offer one (slackMCPBugReport).

const slackMCPPath = "mcp"

// slackMCPCall is a request to the server: itself, and the person's token it
// came with.
type slackMCPCall struct {
	request *http.Request
	token   *slackapi.Token
}

type slackMCPCallKey struct{}

// slackMCPCallOf is the request a tool runs for.
func slackMCPCallOf(ctx context.Context) slackMCPCall {
	call, _ := ctx.Value(slackMCPCallKey{}).(slackMCPCall)
	return call
}

// slackMCP is the server at /messenger/mcp.
func (w *web) slackMCP(api *slackapi.API) http.Handler {
	// Its tools never change while it runs: nobody is told of a new list.
	server := mcp.NewServer(&mcp.Implementation{Name: "Leafen Messenger", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: slackMCPInstructions,
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}}})
	tools := map[string]slackMCPTool{}
	for _, tool := range slackMCPAll() {
		one := tool
		tools[one.name] = one
		server.AddTool(one.listed(), func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := map[string]any{}
			if len(request.Params.Arguments) > 0 {
				if err := json.Unmarshal(request.Params.Arguments, &args); err != nil {
					return slackMCPRefusal(&mcpRefusal{"invalid_arguments"}), nil
				}
			}
			for _, name := range one.needs {
				if text, given := args[name]; !given || text == "" {
					if name == "message" {
						return slackMCPRefusal(&mcpRefusal{"no_text"}), nil
					}
					return slackMCPRefusal(&mcpRefusal{"missing_argument: " + name}), nil
				}
			}
			call := slackMCPCallOf(ctx)
			as, _ := call.token.As.(caller)
			said, err := one.run(ctx, &mcpCaller{api: api, outer: call.request, as: as, scopes: call.token.Scopes, web: w}, args)
			if err != nil {
				return slackMCPRefusal(err), nil
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: said}}}, nil
		})
	}
	w.slackMCPBugReport(server)
	server.AddReceivingMiddleware(offeredByScope(tools))
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		token, status, refusal := w.slackMCPToken(api, request)
		if refusal != "" {
			if status == http.StatusUnauthorized {
				response.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s"`, w.issuer()+"/.well-known/oauth-protected-resource"))
			}
			code := -32001
			if status == http.StatusBadRequest {
				code = jsonrpc.CodeInvalidRequest
			}
			response.Header().Set("Content-Type", "application/json")
			response.WriteHeader(status)
			_ = json.NewEncoder(response).Encode(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": code, "message": refusal}})
			return
		}
		streamable.ServeHTTP(response, request.WithContext(context.WithValue(request.Context(), slackMCPCallKey{}, slackMCPCall{request, token})))
	})
}

// slackMCPToken is the person's token a request comes with, or why it is
// refused: the server takes a person's token, never a bot's or an app's own,
// of an app it was switched on for.
func (w *web) slackMCPToken(api *slackapi.API, request *http.Request) (*slackapi.Token, int, string) {
	given := request.Header.Get("Authorization")
	if given == "" {
		return nil, http.StatusUnauthorized, "missing_authorization_header"
	}
	value, bearer := strings.CutPrefix(given, "Bearer ")
	if !bearer || api.Tokens == nil {
		return nil, http.StatusUnauthorized, "invalid_token"
	}
	token, err := api.Tokens(request.Context(), value)
	if err != nil {
		return nil, http.StatusUnauthorized, "invalid_token"
	}
	me, person := token.As.(caller)
	if token.Bot || token.App || token.Config || !person || me.app == "" {
		return nil, http.StatusUnauthorized, "invalid_token_type"
	}
	app, err := me.data.AppByID(request.Context(), me.app)
	manifest := appdoc.Manifest{}
	if err != nil || json.Unmarshal([]byte(app.Manifest), &manifest) != nil {
		return nil, http.StatusServiceUnavailable, "service_unavailable"
	}
	if !manifest.Settings.MCP {
		return nil, http.StatusBadRequest, "The app “" + app.Name + "” isn't switched on for the messenger's MCP server. Whoever looks after it switches it on in its settings › Agents › Model Context Protocol (MCP) server: " +
			w.issuer() + "/client/" + me.workspace.ID + "/platform/apps/" + app.ID
	}
	return token, 0, ""
}

// offeredByScope lists the tools a token has the scopes for, and refuses a
// call of any other before it runs.
func offeredByScope(tools map[string]slackMCPTool) mcp.Middleware {
	refuse := func(why string) error {
		return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Failed to run tool: " + why}
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			call := slackMCPCallOf(ctx)
			if asked, ok := request.(*mcp.CallToolRequest); ok && asked.Params != nil && asked.Params.Name != bugreport.ToolName {
				tool, known := tools[asked.Params.Name]
				if !known {
					return nil, refuse("tool_not_found")
				} else if !tool.offered(call.token.Scopes) {
					return nil, refuse("missing_scopes (it needs " + strings.Join(tool.scopes, " or ") + ")")
				}
			}
			result, err := next(ctx, method, request)
			listed, ok := result.(*mcp.ListToolsResult)
			if err != nil || !ok {
				return result, err
			}
			offered := *listed
			offered.Tools = []*mcp.Tool{}
			for _, one := range listed.Tools {
				tool, known := tools[one.Name]
				if known && !tool.offered(call.token.Scopes) {
					continue
				}
				if me, person := call.token.As.(caller); person && one.Name == slackSendTool {
					said := *one
					said.Description += " The person you write for has the user ID " + me.user.ID + ": send there what is for themselves."
					one = &said
				}
				offered.Tools = append(offered.Tools, one)
			}
			return &offered, nil
		}
	}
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
	"reactions:read", "reactions:write", "pins:read", "pins:write", "todos:read", "todos:write", "files:read", "files:write", "emoji:read", "lists:read", "lists:write"}

// mcpCaller runs the messenger's methods for a tool, as the person whose
// token came with the request.
type mcpCaller struct {
	api    *slackapi.API
	outer  *http.Request
	as     caller
	scopes map[string]bool
	web    *web
	me     string
	tz     *time.Location
	// people are those named so far, by their IDs.
	people map[string]mcpPerson
	// detail is what the last call refused said of it, beside its word.
	detail string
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
		needed, _ := answer["needed"].(string)
		c.detail = mcpArg(answer, "detail")
		return nil, &slackapi.Error{Code: code, Needed: needed}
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
