package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A schema refusal's text (mcp_tool_argument_refusals.go) holds one line
// per thing its checker found amiss, each behind the schema places it
// passed through ("validating /properties/parent: …"); where an argument
// takes several forms (anyOf, as notion-create-pages' parent takes "memory"
// or an object), a line for every form the value missed. Read whole, a
// value of one form was answered with another form's type mismatch and the
// schema's own form path: an object parent with a field it doesn't take
// was told it "takes string or object, not object", "in parent.anyOf.1".

// mcpArgumentsFailure is one thing a schema refusal found amiss: the schema
// place it was found at (a JSON pointer, "root" at the top) and what was
// found there, in the checker's words.
type mcpArgumentsFailure struct{ schema, found string }

var (
	mcpArgumentsValidating = regexp.MustCompile(`^validating (\S+): `)
	// mcpArgumentsFormStep is a step into one of an argument's forms.
	mcpArgumentsFormStep  = regexp.MustCompile(`/(?:anyOf|oneOf)/\d+`)
	mcpArgumentsTypeFound = regexp.MustCompile(`(?s)^type: (?:.* )?has type "([^"]+)", want (?:one of )?"([^"]+)"`)
)

// mcpArgumentsFailures are what a schema refusal found amiss, each at the
// deepest place it names. Where a value has the type of one of the forms
// its argument takes, the other forms' type mismatches are left out — what
// is amiss lies in the form it has; where it has none's, they are one type
// mismatch naming every form's type.
func mcpArgumentsFailures(detail string) []mcpArgumentsFailure {
	failures := []mcpArgumentsFailure{}
	for index, line := range strings.Split(detail, "\nvalidating ") {
		if index > 0 {
			line = "validating " + line
		}
		failure := mcpArgumentsFailure{schema: "root", found: line}
		for {
			match := mcpArgumentsValidating.FindStringSubmatch(failure.found)
			if match == nil {
				break
			}
			failure.schema, failure.found = match[1], failure.found[len(match[0]):]
		}
		// The line heading its forms' own lines, which follow it.
		if strings.HasPrefix(failure.found, "anyOf: did not validate") {
			continue
		}
		failures = append(failures, failure)
	}
	// The argument places whose value has one of their forms' type.
	fits := map[string]bool{}
	for _, failure := range failures {
		group, wrongForm := mcpArgumentsWrongForm(failure)
		for _, step := range mcpArgumentsFormStep.FindAllStringIndex(failure.schema, -1) {
			if place := failure.schema[:step[0]]; !wrongForm || place != group {
				fits[place] = true
			}
		}
	}
	kept, merged := []mcpArgumentsFailure{}, map[string]int{}
	for _, failure := range failures {
		group, wrongForm := mcpArgumentsWrongForm(failure)
		switch {
		case !wrongForm:
			kept = append(kept, failure)
		case fits[group]:
		default:
			got, wants := mcpArgumentsTypes(failure.found)
			at, seen := merged[group]
			if !seen {
				merged[group] = len(kept)
				kept = append(kept, mcpArgumentsFailure{schema: group, found: fmt.Sprintf("type: has type %q, want %q", got, strings.Join(wants, " or "))})
				continue
			}
			_, before := mcpArgumentsTypes(kept[at].found)
			for _, want := range wants {
				if !slices.Contains(before, want) {
					before = append(before, want)
				}
			}
			kept[at].found = fmt.Sprintf("type: has type %q, want %q", got, strings.Join(before, " or "))
		}
	}
	return kept
}

// mcpArgumentsWrongForm says whether a failure is a value missing one of
// its argument's forms by type, and that argument's schema place.
func mcpArgumentsWrongForm(failure mcpArgumentsFailure) (string, bool) {
	if !strings.HasPrefix(failure.found, "type: ") {
		return "", false
	}
	return mcpArgumentsFormOf(failure.schema)
}

// mcpArgumentsFormOf says whether a schema place is one of an argument's
// forms itself, and that argument's schema place.
func mcpArgumentsFormOf(schema string) (string, bool) {
	steps := mcpArgumentsFormStep.FindAllStringIndex(schema, -1)
	if len(steps) == 0 || steps[len(steps)-1][1] != len(schema) {
		return "", false
	}
	return schema[:steps[len(steps)-1][0]], true
}

// mcpArgumentsTypes are a type mismatch's type given and the types wanted,
// null left out (it stands for an argument left out).
func mcpArgumentsTypes(found string) (string, []string) {
	match := mcpArgumentsTypeFound.FindStringSubmatch(found)
	if match == nil {
		return "", nil
	}
	wants := []string{}
	for _, want := range strings.FieldsFunc(match[2], func(char rune) bool { return char == ',' || char == ' ' }) {
		if want != "null" && want != "or" && !slices.Contains(wants, want) {
			wants = append(wants, want)
		}
	}
	return match[1], wants
}
