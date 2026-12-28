package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/agenttools"
)

// A service's tools for a person's agent (internal/agenttools) are on
// Leafen's own MCP endpoint beside Leafen's tools, by their own names
// (drive-…, messenger-…): while their service answers, to a connection that
// reaches its person's own routes — all their workspaces, as the service's
// routes ask of a key (serviceKeyRule) — and its scope allowing them (read
// for one that only reads, content for any other; mcpToolScope). Its first
// list holds those the service marks as its common work, the rest in the
// service's groups of leafen_operations (service_agent_tool_groups.go). A call
// runs the request the tool makes through the server's own routes as the
// connection's person (service_agent_tool_call.go), so what the service's
// routes decide of a person holds for their agent as for them.

// serviceAgentToolName is a tool's name: lowercase words joined by dashes,
// the first its service's name.
var serviceAgentToolName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)

// serviceAgentApprovalArgument is the argument a tool that asks its person
// takes for their yes.
const serviceAgentApprovalArgument = "approval"

var serviceAgentApprovalSchema = map[string]any{"type": "string",
	"description": "The approvalId of the request you asked your person about in the conversation, once they said yes " +
		"(with :hour after it where they said yes for an hour), calling again with the same input."}

// serviceAgentTool is one of a mounted service's tools, with the name of its
// group.
type serviceAgentTool struct {
	service Service
	group   string
	tool    agenttools.Tool
}

// checkServiceAgentTools refuses, as a service is mounted, a tool the server
// couldn't list or call as it is written, or a group of them the map
// couldn't list; the server doesn't start with one.
func checkServiceAgentTools(service Service) {
	tools := []agenttools.Tool{}
	for _, group := range service.ToolGroups {
		tools = append(tools, group.Tools...)
	}
	for index, tool := range tools {
		if problem := serviceAgentToolProblem(service, tools, index); problem != "" {
			panic(fmt.Sprintf("leafen: service %q's tool %q %s", service.Name, tool.Name, problem))
		}
	}
	checkServiceAgentToolGroups(service)
}

// serviceAgentToolProblem is what keeps one of the tools a service is
// mounted with from being listed and called as it is written, "" for
// nothing.
func serviceAgentToolProblem(service Service, tools []agenttools.Tool, index int) string {
	tool := tools[index]
	if _, err := serviceAgentToolSchema(tool); err != nil {
		return err.Error()
	}
	_, taken := findServiceAgentTool(tool.Name)
	taken = taken || slices.ContainsFunc(tools[:index], func(each agenttools.Tool) bool { return each.Name == tool.Name })
	switch {
	case !strings.HasPrefix(tool.Name, service.Name+"-") || !serviceAgentToolName.MatchString(tool.Name):
		return fmt.Sprintf("isn't named %s- and lowercase words joined by dashes", service.Name)
	case !agentToolNameFits(tool.Name):
		return fmt.Sprintf("is longer than the %d characters a tool's name may have", agentLongestToolName)
	case taken:
		return "is another tool's name too"
	case strings.TrimSpace(tool.Description) == "":
		return "has no description"
	case utf16Length(asServerProgram(tool.Description)) > mcpToolDescriptionLimit:
		return fmt.Sprintf("has a description past the %d characters an agent reads", mcpToolDescriptionLimit)
	case tool.Request == nil:
		return "makes no request"
	case tool.Opens != nil && (tool.Asks != "" || tool.Reads):
		return "says which of its calls open something, and asks about all of them or none"
	case tool.RouteAsks && (tool.Asks != "" || tool.Opens != nil || tool.Reads):
		return "leaves the asking to its route, and asks by itself or only reads"
	case tool.RouteAsks && service.AgentAsks == nil:
		return "leaves the asking to its route, and its service's routes ask about nothing"
	case tool.Check != nil && tool.Asks == "":
		return "checks before asking its person, and asks them nothing"
	case tool.Asks != "" && !slices.Contains([]agenttools.Ask{agenttools.AskDelete, agenttools.AskSharing, agenttools.AskMembers}, tool.Asks):
		return fmt.Sprintf("asks about %q, which is no kind of change the server asks about", tool.Asks)
	}
	return ""
}

// serviceAgentToolSchema is a tool's input schema as its connection's list
// shows it: an object's, with the argument for its person's yes where it may
// ask; one without an input takes none.
func serviceAgentToolSchema(tool agenttools.Tool) (map[string]any, error) {
	schema := map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	if len(tool.Input) > 0 {
		schema = map[string]any{}
		if err := json.Unmarshal(tool.Input, &schema); err != nil || schema["type"] != "object" {
			return nil, fmt.Errorf("has an input schema that isn't an object's")
		}
	}
	properties, _ := schema["properties"].(map[string]any)
	if properties == nil {
		properties = map[string]any{}
	}
	if serviceAgentToolMayAsk(tool) {
		if _, named := properties[serviceAgentApprovalArgument]; named {
			return nil, fmt.Errorf("asks its person and names an argument %q, which the server adds for their yes", serviceAgentApprovalArgument)
		}
		properties[serviceAgentApprovalArgument] = serviceAgentApprovalSchema
	}
	schema["properties"] = properties
	return schema, nil
}

// serviceAgentToolMayAsk is whether a tool's calls wait for its person's yes:
// all of them, those that open something to more people, or those its
// route asks about.
func serviceAgentToolMayAsk(tool agenttools.Tool) bool {
	return tool.Asks != "" || tool.Opens != nil || tool.RouteAsks
}

// findServiceAgentTool is a mounted service's tool by its name.
func findServiceAgentTool(name string) (serviceAgentTool, bool) {
	for _, service := range servicesOn() {
		for _, group := range service.ToolGroups {
			for _, tool := range group.Tools {
				if tool.Name == name {
					return serviceAgentTool{service: service, group: group.Name, tool: tool}, true
				}
			}
		}
	}
	return serviceAgentTool{}, false
}

// serviceAgentToolScope is what a service's tool needs of a connection.
func serviceAgentToolScope(name string) (userKeyScope, bool) {
	found, ok := findServiceAgentTool(name)
	if !ok {
		return userKeyScopeClosed, false
	}
	if found.tool.Reads {
		return userKeyScopeRead, true
	}
	return userKeyScopeContent, true
}

// serviceAnswers says whether a service answers now.
func serviceAnswers(ctx context.Context, service Service) bool {
	return service.Answers == nil || service.Answers(ctx)
}

// serviceCalled is what a service is called to a person or an agent: its
// Title, or its Name where it has none.
func serviceCalled(service Service) string {
	if service.Title != "" {
		return service.Title
	}
	return service.Name
}

// serviceAgentToolsReached says whether the connection reaches the services'
// routes: a key reaching only some of its person's workspaces doesn't reach
// their own routes.
func serviceAgentToolsReached(app core.App, authority mcpAuthority) bool {
	reaches, err := userKeyReachesAllWorkspaces(app, mcpNativeKey(authority))
	// dropped read: what the connection is told of only; unread, it leaves them off, and a call is judged by the routes' own key rule
	return err == nil && reaches
}

// serviceAgentToolsListed are the services' tools the connection's list
// holds now, each made anew for the list: a group that offers its person
// nothing now (agenttools.Group.Offers) left out, though its tools still
// answer a call by name.
func serviceAgentToolsListed(ctx context.Context, app core.App, authority mcpAuthority) []*mcp.Tool {
	listed := []*mcp.Tool{}
	if !slices.ContainsFunc(servicesOn(), func(service Service) bool { return len(service.ToolGroups) > 0 }) {
		return listed
	}
	if !serviceAgentToolsReached(app, authority) {
		return listed
	}
	for _, service := range servicesOn() {
		if len(service.ToolGroups) == 0 || !serviceAnswers(ctx, service) {
			continue
		}
		for _, group := range service.ToolGroups {
			if group.Offers != nil && len(group.Offers(ctx, authority.owner())) == 0 {
				continue
			}
			for _, tool := range group.Tools {
				schema, _ := serviceAgentToolSchema(tool)
				annotations := &mcp.ToolAnnotations{ReadOnlyHint: tool.Reads, DestructiveHint: boolPointer(tool.Asks == agenttools.AskDelete),
					OpenWorldHint: boolPointer(false)}
				listed = append(listed, &mcp.Tool{Name: tool.Name, Title: tool.Title, Description: tool.Description,
					InputSchema: schema, Annotations: annotations})
			}
		}
	}
	return listed
}

// serviceAgentToolsMiddleware lists the services' tools on the connection's
// list and answers a call of one; the scope guard around it has held the
// call to what the tool needs (mcp_tool_scope.go).
func serviceAgentToolsMiddleware(app core.App) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			switch method {
			case "tools/call":
				call, ok := request.(*mcp.CallToolRequest)
				if !ok || call.Params == nil {
					break
				}
				found, isServiceTool := findServiceAgentTool(call.Params.Name)
				if !isServiceTool {
					break
				}
				authority, err := mcpAuthorityFromContext(ctx)
				if err != nil {
					return nil, err
				}
				return callServiceAgentTool(ctx, app, authority, found, call.Params.Arguments), nil
			case "tools/list":
				result, err := next(ctx, method, request)
				listed, ok := result.(*mcp.ListToolsResult)
				if err != nil || !ok || listed == nil || listed.NextCursor != "" {
					return result, err
				}
				if authority, authorityErr := mcpAuthorityFromContext(ctx); authorityErr == nil {
					listed.Tools = append(listed.Tools, serviceAgentToolsListed(ctx, app, authority)...)
				}
				return listed, nil
			}
			return next(ctx, method, request)
		}
	}
}
