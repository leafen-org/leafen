package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Leafen's entry in an agent's settings is named in the room the longest
// tool's name leaves of Claude's 64 characters for mcp__<entry>__<tool>
// (agent_entry_names.go), so every tool it lists keeps within
// agentLongestToolName. Leafen's own are checked as an endpoint's first MCP
// server is made, beside their descriptions (checkedMCPToolArguments): a new
// tool past it stops the server's start until the room is made again, rather
// than going past Claude's limit unseen. An app's tool listed by its own
// name, app_<slug>__<key>, may come to 94 characters as a manifest names it
// (a slug of 40, a key of 48): one longer than the room is listed only
// through leafen_app_call and leafen_app_tools, as an app the person reaches
// in more than one organization is (appAgentOwnTools), and its name past
// Claude's limit no longer reaches an agent (2026-11-28: the room assumed
// Leafen's own longest, 34, while a connection held to chosen apps could
// list app tools of up to 94). Of Notion's tools Leafen lacks, listed so an
// agent learns it lacks them, those past the room aren't listed — four of
// Notion's meeting and calendar tools, of up to 42 — and answer as before
// when called (mcpUnsupportedToolsLast).

// agentToolNameFits says whether a tool's name keeps within the room.
func agentToolNameFits(name string) bool {
	return len(name) <= agentLongestToolName
}

// checkMCPToolNameRoom says which of a server's own tools have a name past
// the room, but for Notion's tools it lacks, which aren't listed then
// (mcpUnsupportedToolsLast).
func checkMCPToolNameRoom(tools []*mcp.Tool) error {
	problems := []string{}
	for _, tool := range tools {
		if !agentToolNameFits(tool.Name) && !notionMCPToolUnsupported(tool.Name) {
			problems = append(problems, fmt.Sprintf("%s: %d of %d", tool.Name, len(tool.Name), agentLongestToolName))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return errors.New("MCP tool names run past the room Leafen's entry name leaves of Claude's 64 characters (agent_tool_name_room.go): " +
		strings.Join(problems, "; "))
}
