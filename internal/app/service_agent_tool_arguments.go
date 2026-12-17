package app

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/agenttools"
)

// A service's tool takes the arguments its input schema names and refuses
// any other, as Leafen's own tools do, in their words
// (mcp_tool_argument_refusals.go): a name it doesn't know — misspelled, or
// another tool's, or a route's query word — would otherwise be dropped as the
// service reads the call, and the call go on as if it hadn't been given, its
// answer telling the agent nothing was amiss. Only the names are held to the
// schema here; what a known argument holds the tool reads itself, as it did.
// Both ways a tool is called pass here: by its name, and through leafen_call,
// which calls it by its name again (mcp_named_tools.go).

// serviceAgentToolNames are the tools' schemas kept to the names they take,
// resolved once each, by the tool's name.
var serviceAgentToolNames sync.Map

// serviceAgentToolArgumentsRefused is the refusal of arguments a tool's
// schema doesn't name, as the MCP library answers Leafen's own tools'
// (validating "arguments": …); nil where it names them all.
func serviceAgentToolArgumentsRefused(tool agenttools.Tool, arguments map[string]any) *mcp.CallToolResult {
	names, err := serviceAgentToolNamesSchema(tool)
	if err != nil {
		// A schema the server couldn't read leaves the call to the tool, as before.
		return nil
	}
	if err := names.Validate(arguments); err != nil {
		refused := &mcp.CallToolResult{}
		refused.SetError(fmt.Errorf("validating \"arguments\": %v", err))
		return refused
	}
	return nil
}

// serviceAgentToolNamesSchema is a tool's schema as its connection's list
// shows it (serviceAgentToolSchema), kept to the names it takes.
func serviceAgentToolNamesSchema(tool agenttools.Tool) (*jsonschema.Resolved, error) {
	if kept, held := serviceAgentToolNames.Load(tool.Name); held {
		return kept.(*jsonschema.Resolved), nil
	}
	listed, err := serviceAgentToolSchema(tool)
	if err != nil {
		return nil, err
	}
	written, err := json.Marshal(serviceAgentToolNamesOnly(listed))
	if err != nil {
		return nil, err
	}
	schema := &jsonschema.Schema{}
	if err := json.Unmarshal(written, schema); err != nil {
		return nil, err
	}
	resolved, err := schema.Resolve(&jsonschema.ResolveOptions{})
	if err != nil {
		return nil, err
	}
	serviceAgentToolNames.Store(tool.Name, resolved)
	return resolved, nil
}

// serviceAgentToolNamesOnly is what of a schema says which names an object
// takes: its properties, each kept so, an array's items, and
// additionalProperties where it is false. Types, what is required, values
// and the forms of anyOf or oneOf are the tool's to read.
func serviceAgentToolNamesOnly(schema map[string]any) map[string]any {
	kept := map[string]any{}
	if properties, ok := schema["properties"].(map[string]any); ok {
		names := map[string]any{}
		for name, property := range properties {
			inner, _ := property.(map[string]any)
			names[name] = serviceAgentToolNamesOnly(inner)
		}
		kept["properties"] = names
	}
	if items, ok := schema["items"].(map[string]any); ok {
		kept["items"] = serviceAgentToolNamesOnly(items)
	}
	if open, ok := schema["additionalProperties"].(bool); ok && !open {
		kept["additionalProperties"] = false
	}
	return kept
}
