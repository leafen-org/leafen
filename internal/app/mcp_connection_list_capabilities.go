package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an MCP token's row says under its name in the developer tools' list:
// what the tools its page shows on let it do — read, update and insert
// content, read and add comments, read people's details — in that order, so
// a token with tools turned off reads apart from one with every tool on. A
// tool beyond the scope it was made with counts as off, as its page shows it
// (mcp_token_settings.go). An agent connection does what its person may and
// an app what its grant says, so neither row lists any
// (mcp_connection_list.go).

var mcpTokenCapabilityOrder = []string{"readContent", "updateContent", "insertContent", "readComments", "insertComments", "userInfo"}

func mcpTokenCapabilities(app core.App, disabledTools, accessScope string) []string {
	disabled := parseMCPNameList(disabledTools)
	scope, _ := parseUserKeyScope(accessScope)
	held := map[string]bool{}
	for _, tool := range mcpToolCatalog(app) {
		if slices.Contains(disabled, tool.Name) || mcpToolScope(tool.Name) > scope {
			continue
		}
		switch tool.Group {
		case mcpToolGroupRead, mcpToolGroupUpdate, mcpToolGroupInsert:
			held[tool.Group] = true
		case mcpToolGroupComments:
			if mcpToolScope(tool.Name) <= userKeyScopeRead {
				held["readComments"] = true
			} else {
				held["insertComments"] = true
			}
		case mcpToolGroupUsers:
			held["userInfo"] = true
		}
	}
	capabilities := []string{}
	for _, capability := range mcpTokenCapabilityOrder {
		if held[capability] {
			capabilities = append(capabilities, capability)
		}
	}
	return capabilities
}
