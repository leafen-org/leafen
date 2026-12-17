package app

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A call the server's stop cut after its tool had answered — a creation that
// made all it was asked, or made a part and said which (mcpCreatedPagesPartly,
// mcpMadeUnfinished)
// — was told 503, its answer lost or its tool's words inside an HTTP error,
// and an agent that took a 503 for "try again" sent the call as it was and
// made what it had made a second time (a create-pages of 60 rows stopped at
// 20). The library writes no answer once the request's context ends, so the
// request keeps its call's JSON-RPC id (mcpCallMayWrite) and its tool's
// answer as the outermost middleware saw it, and answerMCPRequestCutByStop
// writes that answer as the library would have: the call's result, 200, its
// connection closed. A tool that failed without saying what it made is told,
// as before, that some of what it changed was saved.

// mcpToolAnswerKept keeps a tool call's answer on the request it serves, and
// notes there that a message was answered with a failure or a refusal.
func mcpToolAnswerKept() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, request)
			held, ok := ctx.Value(mcpRequestServerKey{}).(*mcpRequestServer)
			if !ok {
				return result, err
			}
			called, isCall := result.(*mcp.CallToolResult)
			if isCall && err == nil && method == "tools/call" {
				held.answered.Store(called)
			}
			if err != nil || isCall && called != nil && called.IsError {
				held.failed.Store(true)
			}
			return result, err
		}
	}
}

// mcpKeptAnswerBody is the JSON-RPC answer the library would have written
// for the request's call; nil without its id or its tool's answer, and for a
// refusal that doesn't say what was made.
func mcpKeptAnswerBody(held *mcpRequestServer) []byte {
	answered := held.answered.Load()
	if answered == nil || len(held.id) == 0 || string(held.id) == "null" ||
		answered.IsError && held.partly.Load() == nil {
		return nil
	}
	body, err := json.Marshal(struct {
		JSONRPC string              `json:"jsonrpc"`
		ID      json.RawMessage     `json:"id"`
		Result  *mcp.CallToolResult `json:"result"`
	}{JSONRPC: "2.0", ID: held.id, Result: answered})
	if err != nil {
		return nil
	}
	return body
}
