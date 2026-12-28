package app

import (
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/agenttools"
)

// A service's tools are in groups of leafen_operations' map of their own, as
// many as the service gives (Service.ToolGroups), each named after the
// service (drive, drive-sharing) and listed with the line the service gives
// it, while the connection's list holds its tools — while the service
// answers, to a connection that reaches its person's own routes
// (service_agent_tools.go). The connection's first list holds only the ones
// the service marks as its common work (agenttools.Tool.Top), so a service
// with many tools doesn't bury Leafen's own: the rest an agent finds in
// their group or by the English words of their names, and runs with
// leafen_call by name, as Leafen's own tools past its first list. A group
// holds what any other group may (nativeOperationGroupMost) — a service with
// more tools gives more groups —, and its line is no longer than the map's
// own lines run: the map of Leafen's own groups is held to its budget
// (native_operation_map_room.go), and each group of a service's tools adds
// its line on top of it.

// serviceAgentTopMost is how many of a service's tools its first list holds
// at most.
const serviceAgentTopMost = 15

// serviceAgentToolsAboutMost is how long the line of a group of a service's
// tools may be, in UTF-16 units as an agent's client counts them: about as
// long as the longest of the map's own lines.
const serviceAgentToolsAboutMost = 240

// checkServiceAgentToolGroups refuses, as a service is mounted, groups the
// map couldn't list as they are written: one named other than after its
// service, or as one of the map's own groups or another group of a mounted
// service's, one with no tools, no line or one too long, one past what a
// group may hold, and a first list past its most — counted over every
// registration of the service.
func checkServiceAgentToolGroups(service Service) {
	data, _ := nativeOperationGroupsParsed()
	top := 0
	for _, mounted := range servicesOn() {
		if mounted.Name == service.Name {
			top += serviceAgentTopOf(mounted)
		}
	}
	for index, group := range service.ToolGroups {
		_, mountedGroup := serviceAgentToolGroupNamed(group.Name)
		taken := mountedGroup || slices.ContainsFunc(service.ToolGroups[:index], func(each agenttools.Group) bool { return each.Name == group.Name }) ||
			slices.ContainsFunc(data.Groups, func(own nativeOperationGroupDefinition) bool { return own.Name == group.Name }) ||
			group.Name == nativeOperationOtherGroup || group.Name == nativeOperationAppsGroup
		problem := ""
		switch {
		case group.Name != service.Name && !(strings.HasPrefix(group.Name, service.Name+"-") && serviceAgentToolName.MatchString(group.Name)):
			problem = fmt.Sprintf("isn't named %s, or %s- and lowercase words joined by dashes", service.Name, service.Name)
		case taken:
			problem = "is named as one of leafen_operations' own groups or another group of a service's tools"
		case len(group.Tools) == 0:
			problem = "holds no tools"
		case group.About == "":
			problem = "has no line for leafen_operations' map (About)"
		case utf16Length(asServerProgram(group.About)) > serviceAgentToolsAboutMost:
			problem = fmt.Sprintf("has a line past the %d characters a group's line may have", serviceAgentToolsAboutMost)
		case len(group.Tools) > nativeOperationGroupMost:
			problem = fmt.Sprintf("holds %d tools, past the %d a group of leafen_operations holds: give the rest in another group",
				len(group.Tools), nativeOperationGroupMost)
		}
		if problem != "" {
			panic(fmt.Sprintf("leafen: service %q's tool group %q %s", service.Name, group.Name, problem))
		}
	}
	if top += serviceAgentTopOf(service); top > serviceAgentTopMost {
		panic(fmt.Sprintf("leafen: service %q's tools put %d on the first list, past the %d a service puts there", service.Name, top,
			serviceAgentTopMost))
	}
}

// serviceAgentTopOf counts a registration's tools on the first list.
func serviceAgentTopOf(service Service) int {
	top := 0
	for _, group := range service.ToolGroups {
		for _, tool := range group.Tools {
			if tool.Top {
				top++
			}
		}
	}
	return top
}

// serviceAgentToolGroupNamed is the group of that name of a mounted
// service's tools.
func serviceAgentToolGroupNamed(name string) (agenttools.Group, bool) {
	for _, service := range servicesOn() {
		for _, group := range service.ToolGroups {
			if group.Name == name {
				return group, true
			}
		}
	}
	return agenttools.Group{}, false
}

// serviceAgentToolGroupAbout is the line of the group of a service's tools of
// that name, false for a name no such group has.
func serviceAgentToolGroupAbout(name string) (string, bool) {
	group, ok := serviceAgentToolGroupNamed(name)
	return group.About, ok
}
