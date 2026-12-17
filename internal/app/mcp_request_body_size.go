package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A call to Leafen's own MCP carries what leafen_call sends an operation,
// one part of a resumable upload among them: the API's parts are
// fileTransferPartBytes (8 MiB), which as body_base64 in a call come to about
// 11 MB. The SDK's own bound, 4 MiB, cut such a call off before it was read,
// and an agent had no way to put a large file in (2026-12-02: a 41 MB
// picture's first part ended the connection). Leafen's MCP takes a call that
// size, and is still bounded; it is read only once the call's key is taken
// (newMCPAuthenticatedHandler). The Notion-compatible MCP keeps the SDK's
// bound: its file tools go by their own upload address. Each endpoint's
// route holds a call to the bound its surface reads (requestBodyLimit), so a
// call past it is refused with how much a call may hold, the same whether
// its length says so or it runs past as it is read — not with the server's
// larger limit, which no call reaches, nor with the SDK's refusal, which says
// no amount.

// mcpNativeRequestBodyBytes is an upload part as base64 with room for the call around it.
const mcpNativeRequestBodyBytes = int64(fileTransferPartBytes)*4/3 + 1<<20

// mcpEventsRequestBodyBytes is what a call over the event-stream endpoint
// may hold: the server's own limit, as its session reads a call whole
// (mcp_sse_session_calls.go).
const mcpEventsRequestBodyBytes = apis.DefaultMaxBodySize

// mcpRequestBodyBytes is the largest call a surface reads.
func mcpRequestBodyBytes(surface mcpToolSurface) int64 {
	if surface == mcpToolSurfaceNative {
		return mcpNativeRequestBodyBytes
	}
	return mcp.DefaultMaxRequestBodyBytes
}
