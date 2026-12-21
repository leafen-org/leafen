package appdoc

import (
	"regexp"
	"strconv"
	"strings"
)

// Filter keeps a trigger to the happenings it holds for, as Slack's: a
// statement comparing two values, or AND, OR or NOT of others.
type Filter struct {
	Version int         `json:"version"`
	Root    FilterBlock `json:"root"`
}

// FilterBlock is a comparison (Statement) or an Operator over Inputs.
type FilterBlock struct {
	Statement string        `json:"statement,omitempty"`
	Operator  string        `json:"operator,omitempty"`
	Inputs    []FilterBlock `json:"inputs,omitempty"`
}

// mostFilterDepth is how deep a filter's blocks may stand in each other.
const mostFilterDepth = 5

var comparison = regexp.MustCompile(`^\s*(.+?)\s*(==|!=|>=|<=|>|<|\bCONTAINS\b)\s*(.+?)\s*$`)

// problem says what is wrong with a block, "" for nothing.
func (block FilterBlock) problem(depth int) string {
	if depth > mostFilterDepth {
		return "Blocks stand at most 5 deep"
	}
	switch block.Operator {
	case "":
		if !comparison.MatchString(block.Statement) {
			return "A statement compares two values: " + strconv.Quote(block.Statement)
		}
		return ""
	case "AND", "OR":
		if len(block.Inputs) == 0 {
			return block.Operator + " takes at least one input"
		}
	case "NOT":
		if len(block.Inputs) != 1 {
			return "NOT takes one input"
		}
	default:
		return "Unknown operator " + strconv.Quote(block.Operator)
	}
	for _, one := range block.Inputs {
		if said := one.problem(depth + 1); said != "" {
			return said
		}
	}
	return ""
}

// Passes says whether a filter holds for what happened; none always does.
func (filter *Filter) Passes(value func(name string) any) bool {
	return filter == nil || filter.Root.holds(value)
}

func (block FilterBlock) holds(value func(name string) any) bool {
	switch block.Operator {
	case "AND":
		for _, one := range block.Inputs {
			if !one.holds(value) {
				return false
			}
		}
		return true
	case "OR":
		for _, one := range block.Inputs {
			if one.holds(value) {
				return true
			}
		}
		return false
	case "NOT":
		return len(block.Inputs) == 1 && !block.Inputs[0].holds(value)
	}
	parts := comparison.FindStringSubmatch(block.Statement)
	if parts == nil {
		return false
	}
	left, right := operand(parts[1], value), operand(parts[3], value)
	switch parts[2] {
	case "==":
		return same(left, right)
	case "!=":
		return !same(left, right)
	case "CONTAINS":
		in, ok := left.(string)
		words, also := right.(string)
		return ok && also && strings.Contains(in, words)
	}
	one, ok := left.(float64)
	other, also := right.(float64)
	if !ok || !also {
		return false
	}
	switch parts[2] {
	case ">":
		return one > other
	case "<":
		return one < other
	case ">=":
		return one >= other
	}
	return one <= other
}

// operand is one side of a comparison: a value named, words in quotes or
// without, a number, true, false or null.
func operand(words string, value func(name string) any) any {
	if found := named.FindStringSubmatch(words); found != nil && found[0] == words {
		return value(found[1])
	}
	if len(words) > 1 && (words[0] == '\'' || words[0] == '"') && words[len(words)-1] == words[0] {
		return FillText(words[1:len(words)-1], value)
	}
	switch words {
	case "null":
		return nil
	case "true":
		return true
	case "false":
		return false
	}
	if number, err := strconv.ParseFloat(words, 64); err == nil {
		return number
	}
	return FillText(words, value)
}

// same compares two values; a number written as words is the number.
func same(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return Written(left) == Written(right)
}
