package app

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The Notion-compatible address (/mcp, and /sse) lists Notion's tools alone,
// as Notion's MCP does, while Leafen's guide for agents and its answers name
// Leafen's own tools too (leafen_operations, leafen_call, leafen_bug_report
// …), which are at its own address, /api/leafen/mcp, under the same key
// (2026-12-02: an agent on /mcp read the guide, called leafen_operations and
// heard "unknown tool", with no word of where it was). On that address the
// guide says so first, and a call of one of Leafen's tools is answered with
// where it is.

// mcpStrictEntranceLine is what the Notion-compatible address's guide says
// first: what this address offers, and where the tools the guide names are.
func mcpStrictEntranceLine(authority mcpAuthority) string {
	native := mcpNativeAddress(authority)
	return "This connection came in at Leafen's Notion-compatible MCP address, which offers the notion-* tools alone; the leafen_* tools " +
		"the lines below name are at Leafen's own MCP address, " + native + ", under the same key."
}

// mcpNativeAddress is Leafen's own MCP address, where the connection reached
// the server.
func mcpNativeAddress(authority mcpAuthority) string {
	if address, err := mcpServerURL(authority.Resource, nativeMCPPath); err == nil {
		return address
	}
	return nativeMCPPath
}

// mcpStrictEntranceTools answers a call of one of Leafen's own tools on the
// Notion-compatible address with where the tool is, in place of the
// library's "unknown tool": one the native address has
// (checkedMCPToolArguments, read as its server was made).
func mcpStrictEntranceTools() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, request)
			call, ok := request.(*mcp.CallToolRequest)
			if err == nil || method != "tools/call" || !ok || call.Params == nil || !strings.HasPrefix(call.Params.Name, "leafen_") ||
				!strings.Contains(err.Error(), "unknown tool") || mcpCheckedToolArguments[mcpToolSurfaceNative].takes[call.Params.Name] == nil {
				return result, err
			}
			authority, authorityErr := mcpAuthorityFromContext(ctx)
			if authorityErr != nil {
				return result, err
			}
			native := mcpNativeAddress(authority)
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: errorCodeMCPToolInvalid + ": " +
				call.Params.Name + " is one of Leafen's own tools, at its own MCP address, " + native + ", under the same key: " +
				"this Notion-compatible address offers the notion-* tools alone."}}}, nil
		}
	}
}
