package appdoc

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/fillbound"
)

// named finds the values words of an app's workflow name: {{inputs.user}},
// {{steps.0.message_link}}, {{data.channel_id}}.
var named = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.\-]+)\s*\}\}`)

// Fill is a value written in JSON with what it names in its place, however
// deep: words that name one value alone become the value itself, whatever
// it is; among other words it is written out — stopping where what is
// written out passes fillbound.Most (a step whose inputs would is refused
// first, Fits).
func Fill(raw json.RawMessage, value func(name string) any) any {
	filled, _ := FillWithin(raw, value, &fillbound.Budget{})
	return filled
}

// FillWithin is Fill counting what it writes out against a budget: false
// where it stopped at the budget's end.
func FillWithin(raw json.RawMessage, value func(name string) any, budget *fillbound.Budget) (any, bool) {
	var given any
	if json.Unmarshal(raw, &given) != nil {
		return nil, !budget.Over()
	}
	filled := fill(given, value, budget)
	return filled, !budget.Over()
}

// Fits says whether inputs, what they name in their places, make at most
// fillbound.Most together.
func Fits(inputs map[string]json.RawMessage, value func(name string) any) bool {
	budget := &fillbound.Budget{}
	for _, raw := range inputs {
		if _, fits := FillWithin(raw, value, budget); !fits {
			return false
		}
	}
	return true
}

func fill(given any, value func(name string) any, budget *fillbound.Budget) any {
	if budget.Over() {
		return nil
	}
	switch is := given.(type) {
	case string:
		if found := named.FindStringSubmatch(is); found != nil && found[0] == strings.TrimSpace(is) {
			return value(found[1])
		}
		filled, _ := fillText(is, value, budget)
		return filled
	case []any:
		list := make([]any, 0, len(is))
		for _, one := range is {
			list = append(list, fill(one, value, budget))
		}
		return list
	case map[string]any:
		object := make(map[string]any, len(is))
		for name, one := range is {
			object[name] = fill(one, value, budget)
		}
		return object
	}
	return given
}

// FillText is words with the values they name written out in them, as much
// as fillbound.Most.
func FillText(words string, value func(name string) any) string {
	filled, _ := fillText(words, value, &fillbound.Budget{})
	return filled
}

func fillText(words string, value func(name string) any, budget *fillbound.Budget) (string, bool) {
	found := named.FindAllStringSubmatchIndex(words, -1)
	if len(found) == 0 {
		return words, budget.Take(len(words))
	}
	made, done := strings.Builder{}, 0
	for _, at := range found {
		written := Written(value(words[at[2]:at[3]]))
		if !budget.Take(at[0] - done + len(written)) {
			return made.String(), false
		}
		made.WriteString(words[done:at[0]])
		made.WriteString(written)
		done = at[1]
	}
	if !budget.Take(len(words) - done) {
		return made.String(), false
	}
	made.WriteString(words[done:])
	return made.String(), true
}

// Written is a value among words: words as they are, numbers without more
// places than they have, anything else as its JSON, nothing for none.
func Written(value any) string {
	switch is := value.(type) {
	case nil:
		return ""
	case string:
		return is
	case bool:
		return strconv.FormatBool(is)
	case float64:
		return strconv.FormatFloat(is, 'f', -1, 64)
	}
	text, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(text)
}

// Within is what stands at a path inside a value: an object's fields by
// name, a list's items by number; nil for nothing there.
func Within(value any, path []string) any {
	for _, name := range path {
		switch is := value.(type) {
		case map[string]any:
			value = is[name]
		case []any:
			at, err := strconv.Atoi(name)
			if err != nil || at < 0 || at >= len(is) {
				return nil
			}
			value = is[at]
		default:
			return nil
		}
	}
	return value
}

// namesIn are the values some inputs name.
func namesIn(inputs map[string]json.RawMessage) []string {
	names := []string{}
	for _, raw := range inputs {
		Fill(raw, func(name string) any {
			names = append(names, name)
			return nil
		})
	}
	return names
}
