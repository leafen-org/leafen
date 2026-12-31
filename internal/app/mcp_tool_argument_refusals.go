package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A tool's arguments that its input schema refuses are answered in the
// words of the operations' refusals (api_error_missing.go): which arguments
// it doesn't take, which it needs, which have the wrong type, and every
// argument it takes, the needed ones marked — not the schema checker's own
// line alone (2026-11-26 scorecard: "validating root: unexpected additional
// properties [...]" left an agent guessing notion-update-data-source's
// arguments four times over and giving up). It is the one place every tool's
// schema refusal passes, on every MCP endpoint, whether the tool is called by
// its name or through leafen_call's tool (mcp_named_tools.go): the receiving
// middleware nearest the tools (mcp_transport.go).

// mcpArgumentsRefusalPrefix starts the line the MCP library answers a tool
// whose arguments its schema refuses with.
const mcpArgumentsRefusalPrefix = `validating "arguments": `

var (
	mcpArgumentsUnexpected = regexp.MustCompile(`^unexpected additional properties \[([^\]]*)\]`)
	mcpArgumentsMissing    = regexp.MustCompile(`missing properties: \[([^\]]*)\]`)
	// mcpArgumentsEnum is a value its argument's words don't list, as a
	// word its string form doesn't (notion-create-pages' parent).
	mcpArgumentsEnum   = regexp.MustCompile(`(?s)^enum: .* does not equal any of: \[([^\]]*)\]`)
	mcpArgumentsQuoted = regexp.MustCompile(`"([^"]+)"`)
)

// mcpToolArgument is one argument a tool's input schema names.
type mcpToolArgument struct {
	name, kind string
	required   bool
}

// mcpToolArgumentRefusals explains every tool call's schema refusal.
func mcpToolArgumentRefusals() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, request)
			call, isCall := request.(*mcp.CallToolRequest)
			if err != nil || method != "tools/call" || !isCall || call.Params == nil {
				return result, err
			}
			return mcpExplainArgumentsRefusal(ctx, next, call, call.Params.Name, result), nil
		}
	}
}

// mcpExplainArgumentsRefusal gives a tool's schema refusal the arguments it
// took amiss and those it takes; any other answer stays as it is.
func mcpExplainArgumentsRefusal(ctx context.Context, next mcp.MethodHandler, call *mcp.CallToolRequest, tool string, result mcp.Result) mcp.Result {
	answer, ok := result.(*mcp.CallToolResult)
	if !ok || answer == nil || !answer.IsError {
		return result
	}
	detail, refused := strings.CutPrefix(mcpToolResultText(answer), mcpArgumentsRefusalPrefix)
	if !refused {
		return result
	}
	arguments, mapped := mcpToolArguments(ctx, next, call, tool)
	words := mcpArgumentsRefusalWords(tool, detail, arguments, mapped)
	// A page's file given where the tool takes none: where it comes from (mcp_file_references.go).
	var given any
	if tool != "notion-get-file-download-urls" && tool != "notion-get-file-content" && json.Unmarshal(call.Params.Arguments, &given) == nil && mcpNamesFileBlock(given) {
		words += " " + mcpFileBlockWay
	}
	explained := *answer
	explained.Content = []mcp.Content{&mcp.TextContent{Text: words}}
	return &explained
}

// mcpArgumentsRefusalWords says what a schema refusal found and what the
// tool takes; mapped is the endpoint having leafen_operations, which gives
// each argument's description. Each thing found names its argument by where
// it stands in the call (mcpArgumentPlace), never by the schema's own forms.
func mcpArgumentsRefusalWords(tool, detail string, arguments []mcpToolArgument, mapped bool) string {
	kindOf := map[string]string{}
	for _, argument := range arguments {
		kindOf[argument.name] = argument.kind
	}
	// What was given that the tool doesn't take, what it needs, and what is
	// of another type or value, in that order.
	unexpected, missing, checks := []string{}, []string{}, []string{}
	for _, failure := range mcpArgumentsFailures(detail) {
		place := mcpArgumentPlace(failure.schema)
		if match := mcpArgumentsUnexpected.FindStringSubmatch(failure.found); match != nil {
			names := mcpArgumentsNames(match[1])
			if place == "" {
				unexpected = append(unexpected, fmt.Sprintf("%s doesn't take %s.", tool, strings.Join(names, ", ")))
				continue
			}
			unexpected = append(unexpected, fmt.Sprintf("%s doesn't take %s in %s.", tool, strings.Join(names, ", "), place))
			// One the call takes at its top was put inside (2026-12-02: an
			// agent gave workspace_id in parent, heard the tool takes none,
			// and found no way to make a private page): it says where it goes.
			for _, name := range names {
				if _, top := kindOf[name]; top || name == "workspace_id" {
					unexpected = append(unexpected, fmt.Sprintf("%s goes at the top of the call, not in %s.", name, place))
				}
			}
			continue
		}
		if match := mcpArgumentsMissing.FindStringSubmatch(failure.found); match != nil {
			needed := []string{}
			for _, name := range mcpArgumentsNames(match[1]) {
				if place == "" {
					name = mcpArgumentWithKind(name, kindOf[name])
				}
				needed = append(needed, name)
			}
			where := ""
			if place != "" {
				where = " in " + place
			}
			missing = append(missing, "Missing what this tool needs"+where+": "+strings.Join(needed, "; ")+".")
			continue
		}
		checks = append(checks, mcpArgumentCheck(failure, place, kindOf[place]))
	}
	parts := slices.Concat(unexpected, missing, checks)
	if len(parts) == 0 {
		parts = append(parts, "Check its arguments: "+detail+".")
	}
	if len(arguments) > 0 {
		takes := make([]string, 0, len(arguments))
		for _, argument := range arguments {
			words := argument.name + " (" + argument.kind
			if argument.required {
				words += ", required"
			}
			takes = append(takes, words+")")
		}
		parts = append(parts, fmt.Sprintf("%s takes: %s.", tool, strings.Join(takes, ", ")))
		// leafen_operations describes every tool but itself and leafen_call, whose descriptions the list holds.
		if mapped && tool != "leafen_operations" && tool != "leafen_call" {
			parts = append(parts, fmt.Sprintf("leafen_operations with operation %q gives each one's description.", tool))
		}
	}
	return strings.Join(parts, " ")
}

// mcpArgumentCheck says what is amiss in a value of another type or value
// than its argument takes; kind is the argument's own type at the call's top.
func mcpArgumentCheck(failure mcpArgumentsFailure, place, kind string) string {
	named := cmp.Or(place, "its arguments")
	switch {
	case strings.HasPrefix(failure.found, "type: "):
		got, wants := mcpArgumentsTypes(failure.found)
		return fmt.Sprintf("Check %s: it takes %s, not %s.", named, strings.Join(wants, " or "), got)
	case strings.HasPrefix(failure.found, "enum: "):
		listed := ""
		if match := mcpArgumentsEnum.FindStringSubmatch(failure.found); match != nil {
			listed = strings.Join(strings.Fields(match[1]), " or ")
		}
		// A word one of its forms lists (notion-create-pages' parent "memory").
		if _, form := mcpArgumentsFormOf(failure.schema); form && kind != "" {
			return fmt.Sprintf("Check %s: it takes %s, a string only as %s.", named, kind, listed)
		}
		return fmt.Sprintf("Check %s: it takes only %s.", named, listed)
	case strings.HasPrefix(failure.found, "oneOf: "):
		if kind != "" {
			return fmt.Sprintf("Check %s: it takes %s, in one of the forms input_schema gives it.", named, kind)
		}
		return fmt.Sprintf("Check %s: it takes one of the forms input_schema gives it.", named)
	}
	return fmt.Sprintf("Check %s: %s.", named, failure.found)
}

// mcpArgumentPlace is where in a call's arguments a schema refusal's place
// stands, "" at their top: "parent", "pages[]", "pages[].position",
// "headers.*" for a value of a map. The forms an argument takes (anyOf,
// oneOf, allOf and their numbers) are the schema's, not places in the call.
func mcpArgumentPlace(path string) string {
	place := ""
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for index := 0; index < len(segments); index++ {
		switch segment := segments[index]; segment {
		case "", "root", "properties":
		case "anyOf", "oneOf", "allOf":
			index++
		case "items":
			place += "[]"
		default:
			if segment == "additionalProperties" {
				segment = "*"
			}
			if place != "" {
				place += "."
			}
			place += segment
		}
	}
	return place
}

// mcpArgumentsNames are the quoted names a schema refusal lists.
func mcpArgumentsNames(list string) []string {
	names := []string{}
	for _, match := range mcpArgumentsQuoted.FindAllStringSubmatch(list, -1) {
		names = append(names, match[1])
	}
	return names
}

func mcpArgumentWithKind(name, kind string) string {
	if kind == "" {
		return name
	}
	return name + " (" + kind + ")"
}

// mcpToolArguments are the arguments a tool of the server's takes, the
// needed ones first and then by name, and whether the server has
// leafen_operations (the native endpoint).
func mcpToolArguments(ctx context.Context, next mcp.MethodHandler, call *mcp.CallToolRequest, tool string) ([]mcpToolArgument, bool) {
	var arguments []mcpToolArgument
	mapped, cursor := false, ""
	for range 10 {
		listed, err := next(ctx, "tools/list", &mcp.ListToolsRequest{Session: call.Session, Params: &mcp.ListToolsParams{Cursor: cursor}, Extra: call.Extra})
		typed, ok := listed.(*mcp.ListToolsResult)
		if err != nil || !ok {
			break
		}
		for _, candidate := range typed.Tools {
			switch candidate.Name {
			case tool:
				arguments = mcpListedSharedArguments(tool, mcpSchemaArguments(candidate.InputSchema))
			case "leafen_operations":
				mapped = true
			}
		}
		if cursor = typed.NextCursor; cursor == "" {
			break
		}
	}
	return arguments, mapped
}

// mcpListedSharedArguments are a tool's arguments with those tools/list adds
// to its schema (mcpListedArguments): workspace_id on a creation with no
// target, idempotency_key on a creating one.
func mcpListedSharedArguments(tool string, arguments []mcpToolArgument) []mcpToolArgument {
	has := func(name string) bool {
		return slices.ContainsFunc(arguments, func(argument mcpToolArgument) bool { return argument.name == name })
	}
	if mcpWorkspaceChoosingTools[tool] && !has("workspace_id") {
		arguments = append(arguments, mcpToolArgument{name: "workspace_id", kind: "string"})
	}
	if mcpIdempotentTools[tool] && !has("idempotency_key") {
		arguments = append(arguments, mcpToolArgument{name: "idempotency_key", kind: "string"})
	}
	slices.SortStableFunc(arguments, func(a, b mcpToolArgument) int {
		if a.required != b.required {
			if a.required {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	return arguments
}

// mcpSchemaArguments reads an input schema's properties: each one's name and
// type, and whether the schema requires it.
func mcpSchemaArguments(schema any) []mcpToolArgument {
	data, err := json.Marshal(schema)
	if err != nil {
		return nil
	}
	var read struct {
		Properties map[string]struct {
			Type any `json:"type"`
			// AnyOf are the kinds of one that takes several, as
			// notion-create-pages' parent takes "memory" or an object.
			AnyOf []struct {
				Type any `json:"type"`
			} `json:"anyOf"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if json.Unmarshal(data, &read) != nil {
		return nil
	}
	arguments := make([]mcpToolArgument, 0, len(read.Properties))
	for name, property := range read.Properties {
		kind := property.Type
		if kind == nil && len(property.AnyOf) > 0 {
			kinds := []any{}
			for _, one := range property.AnyOf {
				kinds = append(kinds, one.Type)
			}
			kind = kinds
		}
		arguments = append(arguments, mcpToolArgument{name: name, kind: mcpSchemaKind(kind), required: slices.Contains(read.Required, name)})
	}
	slices.SortFunc(arguments, func(a, b mcpToolArgument) int {
		if a.required != b.required {
			if a.required {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	return arguments
}

// mcpSchemaKind is a property's type as a word: its one type, or those other
// than null where it takes several.
func mcpSchemaKind(kind any) string {
	switch typed := kind.(type) {
	case string:
		return typed
	case []any:
		kinds := []string{}
		for _, one := range typed {
			if word, ok := one.(string); ok && word != "null" {
				kinds = append(kinds, word)
			}
		}
		return strings.Join(kinds, " or ")
	}
	return "any"
}
