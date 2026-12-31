package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/agenttools"
)

// A call of a service's tool runs the request the tool makes from its
// arguments through the server's own routes, under the connection's key as
// leafen_call's operations run (serveInnerOperation): the key rule of the
// service's routes (serviceKeyRule), the service's handler reading the
// connection's person (account.Identity, with the connection's id), and the
// service's answer handed back as leafen_call hands an operation's — its
// status and its body, JSON as it is, words as they came, bytes in base64 or
// a download address past 200 KiB. A tool whose change is of a kind Leafen
// asks about first asks the person as Leafen's own actions of that kind do
// (mcp_action_approvals.go): unless the connection was handed everything
// without asking, or the person said yes for the hour, the agent asks them
// in the conversation and passes their yes on with the request's id; one that
// asks only where a call opens something to more people looks at that first
// (service_agent_tool_opening.go). What the call couldn't do anyway —
// arguments that make no request, a place that isn't there or isn't theirs to
// open, where the tool says what to look at (agenttools.Tool.Check) — is
// answered before they are asked.

var (
	serviceAgentAskDo = mcpWords{"에이전트가 리펜 %s에서 “%s” 도구를 쓰려고 합니다.", "An agent wants to use “%[2]s” in Leafen’s %[1]s."}
	// A service's people are its own place's — a channel's, a shared drive's —, not a workspace's.
	serviceAgentAskMembers = mcpWords{"그곳에 누가 있고 무엇을 할 수 있는지가 달라집니다.", "It changes who is in it and what they can do."}
)

// callServiceAgentTool calls a service's tool for the connection.
func callServiceAgentTool(ctx context.Context, app core.App, authority mcpAuthority, found serviceAgentTool, raw json.RawMessage) *mcp.CallToolResult {
	if !serviceAnswers(ctx, found.service) {
		return serviceAgentToolRefusal(mcpInvalid("%s is off on this server now", serviceCalled(found.service)))
	}
	ctx = withServiceToolUploads(ctx, app, authority)
	arguments := map[string]any{}
	if len(raw) > 0 && string(raw) != "null" && json.Unmarshal(raw, &arguments) != nil {
		return serviceAgentToolRefusal(mcpInvalid("give the tool's input as a JSON object"))
	}
	// A name its schema doesn't take is refused, not dropped (service_agent_tool_arguments.go).
	if refused := serviceAgentToolArgumentsRefused(found.tool, arguments); refused != nil {
		return refused
	}
	approval := ""
	if serviceAgentToolMayAsk(found.tool) {
		approval, _ = arguments[serviceAgentApprovalArgument].(string)
		delete(arguments, serviceAgentApprovalArgument)
	}
	input, err := json.Marshal(arguments)
	if err != nil {
		return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err))
	}
	// Made before the person is asked: arguments it can't be made of are told at once.
	made, err := serviceAgentToolRequest(ctx, found, found.tool.Request, input)
	if err == nil && made == nil {
		err = serviceAgentToolBroken(found, "made no request")
	}
	if err != nil {
		return serviceAgentToolRefusal(err)
	}
	if found.tool.RouteAsks {
		if made.Header == nil {
			made.Header = http.Header{}
		}
		made.Header.Set(userKeyConfirmationHeader, approval)
		return callServiceAgentRouteAsks(runServiceAgentToolRequest(ctx, app, authority, found.tool, made), func(id string) string {
			return mcpPassYesOn(ctx, found.tool.Name, serviceAgentApprovalArgument, id, found.tool.Top)
		})
	}
	if serviceAgentToolMayAsk(found.tool) {
		if answer, err := askServiceAgentTool(ctx, app, authority, found, arguments, input, approval); err != nil {
			return serviceAgentToolRefusal(err)
		} else if answer != nil {
			return answer
		}
	}
	return runServiceAgentToolRequest(ctx, app, authority, found.tool, made)
}

// serviceAgentToolRequest is the request one of a tool's makers (its Request,
// its Check or its Opens) makes of a call's input, to one of its service's own
// routes; nil where it makes none.
func serviceAgentToolRequest(ctx context.Context, found serviceAgentTool,
	maker func(context.Context, json.RawMessage) (*http.Request, error), input json.RawMessage) (*http.Request, error) {
	made, err := maker(ctx, input)
	switch {
	case err != nil && mcpSaysItsCode(err):
		// The server's own word on what the call named — an upload that isn't
		// there, one the connection may not read — is the refusal already.
		return nil, err
	case err != nil:
		return nil, mcpInvalid("%s", err.Error())
	}
	if made != nil && (made.URL == nil || !serviceAgentToolRoute(found.service, made.URL.Path)) {
		return nil, serviceAgentToolBroken(found, "made a request outside its routes")
	}
	return made, nil
}

// serviceAgentToolBroken is a tool that does what none of a service's may.
func serviceAgentToolBroken(found serviceAgentTool, does string) error {
	return failedBecause(errMCPToolFailed, fmt.Errorf("service %q's tool %q %s", found.service.Name, found.tool.Name, does))
}

// runServiceAgentToolRequest runs a request a tool made through the server's
// own routes under the connection's key, its answer the tool's. A body whose
// length the tool gives goes on as the route reads it — an uploaded file from
// where it is kept (agenttools.Upload.Request) —, any other is read whole
// for its length first. An answer that refuses what was asked is the tool's
// error, whether its status says so or its body (agenttools.Tool.Refused): an
// agent whose program goes by that mark took a message refused for one sent.
func runServiceAgentToolRequest(ctx context.Context, app core.App, authority mcpAuthority, tool agenttools.Tool,
	made *http.Request) *mcp.CallToolResult {
	body := innerRequestBody{Reader: http.NoBody}
	if made.Body != nil {
		defer made.Body.Close()
		body = innerRequestBody{Reader: made.Body, length: made.ContentLength}
		if body.length <= 0 {
			whole, err := io.ReadAll(made.Body)
			if err != nil {
				return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err))
			}
			body = innerRequestBytes(whole)
		}
	}
	result, err := serveInnerOperation(withOperationAnswerDownloads(ctx, app), mcpNativeKey(authority), made.Method,
		made.URL.RequestURI(), made.URL.Path, made.URL.RawQuery, body, made.Header.Clone(), "")
	if err != nil {
		return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err))
	}
	// A large answer's download address is under the server the agent connected to.
	if result.DownloadURL != "" {
		if result.DownloadURL, err = mcpServerURL(authority.Resource, result.DownloadURL); err != nil {
			return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err))
		}
	}
	data, err := mcpFetchJSON(result)
	if err != nil {
		return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err))
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: data}}, StructuredContent: result,
		IsError: operationAnswerFailed(result.Status) || tool.Refused != nil && tool.Refused(result.Body)}
}

// serviceAgentToolRoute says whether a path is one of the service's own
// routes: under the prefix of one of its registrations, naming no folder
// above it.
func serviceAgentToolRoute(service Service, path string) bool {
	if strings.Contains("/"+path+"/", "/../") || strings.Contains("/"+path+"/", "/./") {
		return false
	}
	for _, mounted := range servicesOn() {
		if mounted.Name == service.Name && strings.HasPrefix(path, mounted.Prefix) {
			return true
		}
	}
	return false
}

// serviceAgentToolRefusal is a call's refusal or failure as the tool's
// answer, which the reasons around it word (mcp_tool_errors.go).
func serviceAgentToolRefusal(err error) *mcp.CallToolResult {
	answer := &mcp.CallToolResult{}
	answer.SetError(err)
	return answer
}

// askServiceAgentTool decides a call of a tool that asks its person first:
// nil to go on, else the answer that it waits for them or that they said no.
func askServiceAgentTool(ctx context.Context, app core.App, authority mcpAuthority, found serviceAgentTool, arguments map[string]any,
	input json.RawMessage, approval string) (*mcp.CallToolResult, error) {
	kind := string(found.tool.Asks)
	if found.tool.Opens != nil {
		kind = "sharing"
	}
	asks, outside, err := mcpConnectionAsks(app, authority.ConnectionID, kind)
	if err != nil || !asks {
		return nil, err
	}
	// A yes for the hour is the tool's on this connection, as an action's is.
	if !outside {
		if allowed, err := mcpServiceAllowedForHour(app, authority, "", found.tool.Name); err != nil || allowed {
			return nil, err
		}
	}
	inputHash, canonical := mcpServiceInputHash("", found.tool.Name, arguments)
	opening := serviceToolOpening{}
	if found.tool.Opens != nil {
		refused := (*mcp.CallToolResult)(nil)
		if opening, refused, err = readServiceToolOpening(ctx, app, authority, found, input); err != nil || refused != nil || !opening.opens() {
			return refused, err
		}
		inputHash = opening.heldBy(inputHash)
	} else if strings.TrimSpace(approval) == "" {
		if refused, err := checkServiceAgentTool(ctx, app, authority, found, input); err != nil || refused != nil {
			return refused, err
		}
	}
	ask := serviceAgentToolAsk(app, authority, found, opening, canonical)
	if outside {
		if ask, err = askedAfterOutside(app, authority, ask); err != nil {
			if refused := mcpRefusalOf(err); refused != nil {
				err = refused
			}
			return nil, err
		}
	}
	if ask, err = sayToolPlaces(app, authority, ask, input); err != nil {
		return nil, err
	}
	outcome, err := askPerson(mcpApprovalRequests{app: app, authority: authority, tool: found.tool.Name, inputHash: inputHash,
		preview: canonical}, personAskCall{PassedOn: approval}, ask)
	switch {
	case err != nil:
		return nil, err
	case outcome.Proceed:
		return nil, nil
	case outcome.Declined:
		return mcpDeclinedByPerson(), nil
	}
	message := personAskConversation(ask, mcpPassYesOn(ctx, found.tool.Name, serviceAgentApprovalArgument, outcome.ID, found.tool.Top))
	return mcpWaitsForPerson(outcome, ask, message), nil
}

// checkServiceAgentTool is the answer of a call that couldn't be made
// whatever its person says — the tool's own check (agenttools.Tool.Check)
// answered 404 or 403 —, given before they are asked; nil to ask them.
func checkServiceAgentTool(ctx context.Context, app core.App, authority mcpAuthority, found serviceAgentTool,
	input json.RawMessage) (*mcp.CallToolResult, error) {
	if found.tool.Check == nil {
		return nil, nil
	}
	made, err := serviceAgentToolRequest(ctx, found, found.tool.Check, input)
	if err != nil || made == nil {
		return nil, err
	}
	if !serviceRequestReads(found.service, made) {
		return nil, serviceAgentToolBroken(found, "checks with a request that may change what the service keeps")
	}
	answer := runServiceAgentToolRequest(ctx, app, authority, found.tool, made)
	if result, ran := answer.StructuredContent.(nativeOperationResult); ran &&
		(result.Status == http.StatusNotFound || result.Status == http.StatusForbidden) {
		return answer, nil
	}
	return nil, nil
}

// serviceAgentToolAsk is the question for a service's tool, in the person's
// language: which tool of which service, whom the call opens something to
// where it is asked about for that, what a yes to its kind of change lets
// happen and why the connection asks, and its input.
func serviceAgentToolAsk(app core.App, authority mcpAuthority, found serviceAgentTool, opening serviceToolOpening, canonical string) personAsk {
	language, err := serverTextLanguage(app, authority.owner(), nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	kind := found.tool.Asks
	if opening.opens() {
		kind = agenttools.AskSharing
	}
	final := kind == agenttools.AskDelete
	effect := mcpActionAskEffect("", string(kind), nil, final, authority.Agent, language)
	if kind == agenttools.AskMembers {
		effect = strings.Join([]string{serviceAgentAskMembers.in(language), mcpActionAskChangedBack.In(language),
			mcpActionAskEffect("", "", nil, false, authority.Agent, language)}, " ")
	}
	question := append([]string{fmt.Sprintf(serviceAgentAskDo.in(language), serviceCalled(found.service), firstNonempty(found.tool.Title, found.tool.Name))},
		opening.lines(language)...)
	return personAsk{Question: strings.Join(question, "\n"),
		Effect: effect, Input: canonical, ForHour: mcpActionAskForHour.in(language), Language: language, counted: opening.counts()}
}
