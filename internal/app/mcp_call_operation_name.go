package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafen_call takes an operation by its name too, the way a group or a
// search of leafen_operations lists it beside its id (searchCoverImages for
// GET /cover-images/unsplash): an agent that sent the name it was shown was
// told it was a tool's, which it wasn't. A name is read before any tool of
// the same name, as an operation is what operation names.

// leafenCallOperationName reads an operation given by its name: the one
// operation of that name runs where its path names no values; one whose
// path names values says its id, to send with them filled in; several of
// one name say their ids; a name no operation has is a tool's, run with
// tool and arguments, or nothing's.
func leafenCallOperationName(ctx context.Context, input *leafenMCPCallInput, name string) error {
	if strings.TrimSpace(input.Method) != "" || strings.TrimSpace(input.Path) != "" {
		return mcpInvalid("give operation, or method and path, not both")
	}
	operations, err := listNativeOperations()
	if err != nil {
		return err
	}
	found := nativeOperationsLookedUp(operations, name)
	switch len(found) {
	case 0:
		for _, tool := range mcpCallToolsListed(ctx) {
			if tool.name == name {
				return mcpInvalid("%s is a tool's name: give it as tool, with its input as arguments", name)
			}
		}
		return mcpInvalid(leafenCallNoOperationNamed, name)
	case 1:
		method, path, _ := strings.Cut(found[0].ID, " ")
		if strings.ContainsAny(path, "{}") {
			return mcpInvalid("%s is %s: give that as operation with the values its path names filled in", name, found[0].ID)
		}
		input.Method, input.Path = method, path
		return nil
	}
	ids := []string{}
	for _, operation := range found[:min(len(found), nativeOperationLookupMax)] {
		ids = append(ids, operation.ID)
	}
	slices.Sort(ids)
	if len(ids) < len(found) {
		ids = append(ids, fmt.Sprintf("and %d more", len(found)-len(ids)))
	}
	return mcpInvalid("%s is the name of %d operations: %s. Give one's id as operation, its path's values filled in",
		name, len(found), strings.Join(ids, ", "))
}

// leafenCallNoOperationNamed is what a name neither an operation nor a tool
// has is answered with.
const leafenCallNoOperationNamed = "No operation or tool is named %q: give an operation's id as leafen_operations lists it " +
	"(METHOD /path, its values filled in) or its name, or a tool's name as tool."

// mcpCallOperationIsName is whether an operation is given by a name — no
// method, no path — rather than by its id.
func mcpCallOperationIsName(operation string) bool {
	operation = strings.TrimSpace(operation)
	return operation != "" && !strings.ContainsAny(operation, " /")
}

// mcpCallGivesOperationName is whether a leafen_call gives its operation by
// a name.
func mcpCallGivesOperationName(raw json.RawMessage) bool {
	var input struct {
		Operation string `json:"operation"`
	}
	return json.Unmarshal(raw, &input) == nil && mcpCallOperationIsName(input.Operation)
}

type mcpCallToolsKey struct{}

// mcpCallWithToolsListed has the connection's tools at hand for a call
// giving its operation by a name, listed only when no operation has the
// name: listing them takes several times the call itself.
func mcpCallWithToolsListed(ctx context.Context, next mcp.MethodHandler, call *mcp.CallToolRequest) context.Context {
	return context.WithValue(ctx, mcpCallToolsKey{}, func() []nativeOperationTool {
		tools, _ := mcpConnectionTools(ctx, next, call)
		return tools
	})
}

// mcpCallToolsListed are the connection's tools, where the call has them at
// hand.
func mcpCallToolsListed(ctx context.Context) []nativeOperationTool {
	if listed, ok := ctx.Value(mcpCallToolsKey{}).(func() []nativeOperationTool); ok {
		return listed()
	}
	return nil
}
