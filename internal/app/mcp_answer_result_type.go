package app

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// From its revision of 2026-07-28 on, MCP has every result say in resultType
// whether it is "complete" or needs the client's input first, and a client
// that holds a server to it refuses a result without one. The SDK says it of
// a tool's answer, a prompt and a resource read only as its own handler of a
// registered one returns. What Leafen answers around those handlers went out
// without it: the services' tools, the page plugins' prompts and resources,
// and every refusal the checks around the tools write — so OpenCode refused
// each drive-list-files and drive-read-file, done as they were, with
// "missing required resultType" (2026-12-18). So it is said here once, as an
// answer leaves the server, whoever made it.

// mcpRevisionNamingResults is the first revision whose results say it; an
// answer under an earlier one stays as it was.
const mcpRevisionNamingResults = "2026-07-28"

// An answer of each kind that says it is complete and holds nothing else.
// The SDK keeps the field to itself but reads it from JSON, so each is read
// once, and an answer's own fields are put in a copy of it: the answer isn't
// written out and read back, which would cost a large one twice its writing
// and could change its numbers and its empty lists.
var (
	mcpCompleteToolAnswer     = mcpReadComplete[mcp.CallToolResult]()
	mcpCompletePromptAnswer   = mcpReadComplete[mcp.GetPromptResult]()
	mcpCompleteResourceAnswer = mcpReadComplete[mcp.ReadResourceResult]()
)

func mcpReadComplete[Answer any]() Answer {
	var complete Answer
	if err := json.Unmarshal([]byte(`{"resultType":"complete"}`), &complete); err != nil {
		panic("reading a complete MCP answer: " + err.Error())
	}
	return complete
}

// mcpAnswersSayComplete has every answer under a revision that asks for it
// say it is complete, but one that asks for the client's input. The lists,
// and the rest the SDK marks as they leave whoever made them, need nothing
// here.
func mcpAnswersSayComplete() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, request)
			asked, ok := request.(interface{ ProtocolVersion() string })
			if err != nil || !ok || asked.ProtocolVersion() < mcpRevisionNamingResults {
				return result, err
			}
			switch answer := result.(type) {
			case *mcp.CallToolResult:
				if answer != nil && answer.InputRequests == nil && !answer.NeedsInput() {
					return mcpSaidComplete(answer, mcpCompleteToolAnswer), nil
				}
			case *mcp.GetPromptResult:
				if answer != nil && answer.InputRequests == nil && !answer.NeedsInput() {
					return mcpSaidComplete(answer, mcpCompletePromptAnswer), nil
				}
			case *mcp.ReadResourceResult:
				if answer != nil && answer.InputRequests == nil && !answer.NeedsInput() {
					return mcpSaidComplete(answer, mcpCompleteResourceAnswer), nil
				}
			}
			return result, nil
		}
	}
}

// mcpSaidComplete is an answer that says it is complete: complete, a copy of
// its kind's, holding every field the answer sends, the same values.
func mcpSaidComplete[Answer any](answer *Answer, complete Answer) *Answer {
	from, to := reflect.ValueOf(answer).Elem(), reflect.ValueOf(&complete).Elem()
	for index := range from.NumField() {
		if from.Type().Field(index).IsExported() {
			to.Field(index).Set(from.Field(index))
		}
	}
	return &complete
}
