package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/agenttools"
)

// Each group of leafen_operations' map is short enough for an agent to read
// at once: forty operations and tools at most. A group's own answer is read
// only when an agent opens it, while the map is what it reads first, so
// groups hold this many before more groups lengthen the map (forty puts the
// longest answer near two thousand tokens). Which group each one is in is
// written by hand in the data (native_operation_groups.json), so an
// operation put into a full group made it longer with no one seeing (two
// groups once held 33 when the most was thirty, found only when a check of
// the answers ran). The server checks the data as it makes its first MCP
// server, beside the map's own budget (native_operation_map_room.go), and
// doesn't start when a group holds more, or when an operation or tool is put
// in a group the data doesn't name, which the map would show as one more
// group no line describes and this count would miss — nor when a tool of
// the server's own has no group in the data, which the map shows the same
// way (a tool added without its line sat in "other" until a check of the
// answers ran).
// An installed app's own tools join the apps group where a connection lists
// them, past what the data holds (mcpToolGroupEntryOf).

// nativeOperationGroupMost is how many operations and tools a group holds at
// most, a group of a service's tools as well.
const nativeOperationGroupMost = agenttools.GroupMost

// nativeOperationGroupsHeld is how many operations and tools the data puts
// in each group.
func nativeOperationGroupsHeld(data nativeOperationGroupsData) map[string]int {
	held := map[string]int{}
	for _, entry := range data.Operations {
		held[entry.Group]++
	}
	for _, entry := range data.Tools {
		held[entry.Group]++
	}
	return held
}

// checkNativeOperationGroupRoom says which groups hold more than they may,
// which operations and tools are in a group the data doesn't name, and which
// of the server's own tools the data gives no group.
func checkNativeOperationGroupRoom(tools []*mcp.Tool) error {
	data, err := nativeOperationGroupsParsed()
	if err != nil {
		return err
	}
	held := nativeOperationGroupsHeld(data)
	named := map[string]bool{}
	full := []string{}
	for _, group := range data.Groups {
		named[group.Name] = true
		if held[group.Name] > nativeOperationGroupMost {
			full = append(full, fmt.Sprintf("%s holds %d", group.Name, held[group.Name]))
		}
	}
	unnamed := []string{}
	for id, entry := range data.Operations {
		if !named[entry.Group] {
			unnamed = append(unnamed, fmt.Sprintf("%s in %q", id, entry.Group))
		}
	}
	for name, entry := range data.Tools {
		if !named[entry.Group] {
			unnamed = append(unnamed, fmt.Sprintf("%s in %q", name, entry.Group))
		}
	}
	slices.Sort(unnamed)
	ungrouped := []string{}
	for _, tool := range tools {
		// The map itself, Notion's tools Leafen answers only as unsupported
		// (no connection's map lists them) and installed apps' own.
		if tool.Name == "leafen_operations" || tool.Name == "leafen_call" || notionMCPToolUnsupported(tool.Name) || mcpAppOwnTool(tool.Name) {
			continue
		}
		if entry, kept := data.Tools[tool.Name]; !kept || entry.Group == "" {
			ungrouped = append(ungrouped, tool.Name)
		}
	}
	slices.Sort(ungrouped)
	problems := []string{}
	if len(full) > 0 {
		problems = append(problems, fmt.Sprintf("groups past %d operations and tools — move some to a group they fit, "+
			"or split one in two, each named for what a person sets out to do: %s", nativeOperationGroupMost, strings.Join(full, ", ")))
	}
	if len(unnamed) > 0 {
		problems = append(problems, "in a group the data doesn't name: "+strings.Join(unnamed, ", "))
	}
	if len(ungrouped) > 0 {
		problems = append(problems, "tools in no group — give each its group and the other names it goes by: "+strings.Join(ungrouped, ", "))
	}
	if len(problems) > 0 {
		return fmt.Errorf("leafen_operations' groups (native_operation_groups.json): %s", strings.Join(problems, "; "))
	}
	return nil
}
