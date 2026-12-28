package app

import (
	"context"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/agenttools"
)

// A service beside the documents keeps its person's notices itself — who
// asks for access to a file of theirs, what waits for their approval, a
// message to them — in an inbox of its own, as it draws them on its own
// screens; they are never mixed into the documents' inbox. An agent asked
// about notices calls leafen_inbox first, whose notices are the documents'
// alone, and came back with nothing while the drive held requests waiting
// for the person: so leafen_inbox's answer ends with a line for each service
// that names its tool for them (Service.NoticesTool), saying how to run it.

// checkServiceNoticesTool refuses, as a service is mounted, a notices tool
// that isn't one of its own tools, or one that does more than read.
func checkServiceNoticesTool(service Service) {
	checkServiceReadTool(service, "notices", service.NoticesTool)
}

// checkServiceReadTool refuses, as a service is mounted, a tool it names
// for what (its notices, its search) that isn't one of its own tools that
// only read.
func checkServiceReadTool(service Service, what, name string) {
	if name == "" {
		return
	}
	for _, group := range service.ToolGroups {
		for _, tool := range group.Tools {
			if tool.Name == name && tool.Reads {
				return
			}
		}
	}
	panic(fmt.Sprintf("leafen: service %q's %s tool %q isn't one of its tools that only read", service.Name, what, name))
}

// serviceNoticesLines are the lines saying where the services keep their
// person's notices: one for each service that answers now and whose notices
// tool this connection may call.
func serviceNoticesLines(ctx context.Context, app core.App, authority mcpAuthority) []string {
	return serviceToolLines(ctx, app, authority, func(service Service) string { return service.NoticesTool }, serviceNoticesLine)
}

// serviceToolLines are a line for each service that answers now and names
// a tool for it (tool), one this connection may call, as said; none for a
// connection that doesn't reach the services' tools.
func serviceToolLines(ctx context.Context, app core.App, authority mcpAuthority, tool func(Service) string,
	said func(Service, agenttools.Tool) string) []string {
	lines := []string{}
	if !slices.ContainsFunc(servicesOn(), func(service Service) bool { return tool(service) != "" }) ||
		!serviceAgentToolsReached(app, authority) {
		return lines
	}
	for _, service := range servicesOn() {
		if tool(service) == "" || !serviceAnswers(ctx, service) || !mcpToolOffered(authority, tool(service), false) {
			continue
		}
		if found, ok := findServiceAgentTool(tool(service)); ok {
			lines = append(lines, said(service, found.tool))
		}
	}
	return lines
}

// serviceNoticesLine is a service's line: that its notices aren't here, and
// the tool that reads them.
func serviceNoticesLine(service Service, tool agenttools.Tool) string {
	return fmt.Sprintf("Leafen's %s keeps its own notices, which aren't in this list: %s reads them.", serviceCalled(service), serviceToolRun(tool))
}

// serviceToolRun is how an agent runs a service's tool, with its title:
// with leafen_call where it is off the connection's first list.
func serviceToolRun(tool agenttools.Tool) string {
	run := tool.Name
	if !tool.Top {
		run = "leafen_call with tool " + tool.Name
	}
	if tool.Title != "" {
		run += " (" + tool.Title + ")"
	}
	return run
}
