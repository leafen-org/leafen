package app

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/agenttools"
)

// Where an agent is told of the services beside the documents when a tool of
// the documents' reaches only them. Asked for words that were in a message
// and a file as well as a page, an agent searched with leafen_search, found
// the page alone and told its person that was all there was; one handed a
// drive file's or a message's link fetched it as a page and said there was
// nothing (2026-12-16). Each service says in its contract the tool that
// searches what it keeps (Service.SearchTool) and the addresses of its own
// a person copies, with the tool reading each (Service.Links), and every
// such place takes its words from there: leafen_search's answer ends with a
// line naming each search tool, as leafen_inbox's names each notices tool
// (service_agent_notices.go); the refusal of the Notion-compatible search over
// connected apps names them too (mcp_tool_unsupported.go); a page tool handed
// such an address answers with its call (service_agent_links.go); and the
// instructions name the services' tools beside Leafen's own
// (mcp_instructions.go). None of them searches or reads anything itself: each
// points at a tool the agent has. A connection that doesn't reach the services'
// tools — an MCP token held to some workspaces, which lists none of them by
// design — is told instead that they take an agent connection.

// checkServiceSearchTool refuses, as a service is mounted, a search tool
// that isn't one of its own tools that only read.
func checkServiceSearchTool(service Service) {
	checkServiceReadTool(service, "search", service.SearchTool)
}

// serviceSearchLines are the lines saying where the services' own things
// are searched, for leafen_search's answer and a refusal to search connected
// apps: one for each service that answers now and whose search tool this
// connection may call; for a connection that reaches none of the services'
// tools, the line saying they take an agent connection.
func serviceSearchLines(ctx context.Context, app core.App, authority mcpAuthority) []string {
	if !serviceAgentToolsReached(app, authority) {
		if line := serviceAgentConnectionLine(ctx); line != "" {
			return []string{line}
		}
		return []string{}
	}
	return serviceToolLines(ctx, app, authority, func(service Service) string { return service.SearchTool }, serviceSearchLine)
}

// serviceSearchLine is a service's line: that it isn't searched here, and
// the tool that searches it.
func serviceSearchLine(service Service, tool agenttools.Tool) string {
	return fmt.Sprintf("Leafen's %s isn't searched here: %s searches it.", serviceCalled(service), serviceToolRun(tool))
}

// serviceKeepers are the mounted services that keep their person's things
// and search them (Service.SearchTool), named as the agent is told of them;
// all of them, or only those that answer now.
func serviceKeepers(ctx context.Context, answering bool) []Service {
	keepers := []Service{}
	for _, service := range servicesOn() {
		if service.SearchTool != "" && (!answering || serviceAnswers(ctx, service)) {
			keepers = append(keepers, service)
		}
	}
	return keepers
}

// serviceAgentConnectionLine says, to a connection that doesn't reach the
// services' tools, that those that answer have tools of their own, which
// take an agent connection, and how one is made; "" where none answers.
func serviceAgentConnectionLine(ctx context.Context) string {
	keepers := serviceKeepers(ctx, true)
	if len(keepers) == 0 {
		return ""
	}
	return fmt.Sprintf("Leafen's %s have tools of their own, which this connection doesn't reach: they take an agent connection, "+
		"which your person makes by a connection code or `%s connect`.", serviceNamesAnd(keepers), leafenTypedProgram())
}

// serviceToolWords are the instructions' words for the services' tools,
// beside the documents' (mcpNativeInstructionsText): each answering
// service's tools by their names' first word and the service, where the
// connection may call its search tool; to a connection that reaches none,
// that they take an agent connection; "" for none.
func serviceToolWords(ctx context.Context, app core.App, authority mcpAuthority) string {
	keepers := serviceKeepers(ctx, true)
	if len(keepers) == 0 {
		return ""
	}
	if !serviceAgentToolsReached(app, authority) {
		return serviceToolWordsUnreached(keepers)
	}
	offered := []Service{}
	for _, service := range keepers {
		if mcpToolOffered(authority, service.SearchTool, false) {
			offered = append(offered, service)
		}
	}
	return serviceToolWordsReached(offered)
}

// serviceToolWordsReached names each service's tools: "drive-* its Drive, ".
func serviceToolWordsReached(keepers []Service) string {
	if len(keepers) == 0 {
		return ""
	}
	named := []string{}
	for _, service := range keepers {
		named = append(named, service.Name+"-* its "+serviceCalled(service))
	}
	return strings.Join(named, ", ") + "; "
}

// serviceToolWordsUnreached says the services' tools take an agent connection.
func serviceToolWordsUnreached(keepers []Service) string {
	return "its " + serviceNamesAnd(keepers) + " need an agent connection; "
}

// serviceToolWordsLongest are the longest the services' words come to, as
// the instructions' room is checked (mcp_instructions_room.go).
func serviceToolWordsLongest() string {
	keepers := serviceKeepers(context.Background(), false)
	if len(keepers) == 0 {
		return ""
	}
	reached, unreached := serviceToolWordsReached(keepers), serviceToolWordsUnreached(keepers)
	if utf16Length(reached) >= utf16Length(unreached) {
		return reached
	}
	return unreached
}

// serviceNamesAnd names services as a person does: "Drive and Messenger".
func serviceNamesAnd(keepers []Service) string {
	names := []string{}
	for _, service := range keepers {
		names = append(names, serviceCalled(service))
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
