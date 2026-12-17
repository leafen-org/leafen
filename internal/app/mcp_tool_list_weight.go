package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// What tools/list gives weighs on every agent that loads all of a server's
// tools at once (2026-11-28, a review of 0.2.0: 65 tools came to about
// 114,000 characters of descriptions and input schemas). It keeps every
// tool's name, input shape and behaviour, and says what an agent needs to
// choose a tool and call it once: an object met again at another place in
// the same input schema — the same fields under another name, as
// page_layout's main, sidebar and tab modules — keeps its fields'
// descriptions where it comes first, in the order of its properties' names,
// and the later ones say where that is. A tool's description, likewise,
// leaves to its fields' own descriptions what they say (a default, a
// cursor, what a switch adds), to the server's instructions what they say
// for every tool, and to a refusal what it tells a call that went wrong: a
// field says how it is written and what it does, not every way it is refused.

// mcpListedSchema is a tool's input schema as tools/list gives it, and
// whether it differs from the tool's own.
func mcpListedSchema(tool *mcp.Tool) (map[string]any, bool) {
	schema := map[string]any{}
	if data, err := json.Marshal(tool.InputSchema); err != nil || json.Unmarshal(data, &schema) != nil {
		return nil, false
	}
	seen := map[string]string{}
	return schema, mcpSchemaFieldsOnce(schema, "", seen)
}

// mcpSchemaFieldsOnce walks an object's properties and an array's items in
// order, keeping a repeated object's fields' descriptions only at its first
// place; it says whether it took any away.
func mcpSchemaFieldsOnce(node map[string]any, path string, seen map[string]string) bool {
	changed := false
	if items, ok := node["items"].(map[string]any); ok {
		changed = mcpSchemaFieldsOnce(items, path+"[]", seen) || changed
	}
	properties, ok := node["properties"].(map[string]any)
	if !ok || len(properties) == 0 {
		return changed
	}
	shape := map[string]any{}
	for key, value := range node {
		if key != "description" {
			shape[key] = value
		}
	}
	if data, err := json.Marshal(shape); err == nil && path != "" {
		key := string(data)
		if first, met := seen[key]; met {
			if mcpSchemaDescriptionsDropped(properties) {
				node["description"] = strings.TrimSpace(mcpSchemaString(node["description"]) + " Its fields as at " + first + ".")
				return true
			}
			return changed
		}
		seen[key] = path
	}
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		if child, ok := properties[name].(map[string]any); ok {
			changed = mcpSchemaFieldsOnce(child, strings.TrimPrefix(path+"."+name, "."), seen) || changed
		}
	}
	return changed
}

// mcpSchemaDescriptionsDropped takes the descriptions off properties and
// all they hold, saying whether there were any.
func mcpSchemaDescriptionsDropped(properties map[string]any) bool {
	dropped := false
	for _, value := range properties {
		child, ok := value.(map[string]any)
		if !ok {
			continue
		}
		if _, has := child["description"]; has {
			delete(child, "description")
			dropped = true
		}
		if inner, ok := child["properties"].(map[string]any); ok {
			dropped = mcpSchemaDescriptionsDropped(inner) || dropped
		}
		if items, ok := child["items"].(map[string]any); ok {
			if _, has := items["description"]; has {
				delete(items, "description")
				dropped = true
			}
			if inner, ok := items["properties"].(map[string]any); ok {
				dropped = mcpSchemaDescriptionsDropped(inner) || dropped
			}
		}
	}
	return dropped
}

func mcpSchemaString(value any) string {
	text, _ := value.(string)
	return text
}
