package workflowdoc

import (
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/fillbound"
)

// fill is Fill counting what it makes against a budget; false where it
// stopped at the budget's end.
func (vars Vars) fill(words string, budget *fillbound.Budget) (string, bool) {
	found := named.FindAllStringSubmatchIndex(words, -1)
	if len(found) == 0 {
		return words, budget.Take(len(words))
	}
	made, done := strings.Builder{}, 0
	for _, at := range found {
		value := vars[words[at[2]:at[3]]].Words()
		if !budget.Take(at[0] - done + len(value)) {
			return made.String(), false
		}
		made.WriteString(words[done:at[0]])
		made.WriteString(value)
		done = at[1]
	}
	if !budget.Take(len(words) - done) {
		return made.String(), false
	}
	made.WriteString(words[done:])
	return made.String(), true
}

// Fits says whether a step's inputs, the values they name in their places —
// in its words, its conditions, its messages' variables —, make at most
// fillbound.Most together.
func (vars Vars) Fits(inputs map[string]json.RawMessage) bool {
	budget := &fillbound.Budget{}
	for _, raw := range inputs {
		var given any
		if json.Unmarshal(raw, &given) == nil && !vars.measure(given, budget) {
			return false
		}
	}
	return true
}

func (vars Vars) measure(given any, budget *fillbound.Budget) bool {
	switch is := given.(type) {
	case string:
		_, fits := vars.fill(is, budget)
		return fits
	case []any:
		for _, one := range is {
			if !vars.measure(one, budget) {
				return false
			}
		}
	case map[string]any:
		if name, _ := is["name"].(string); is["type"] == "variable" {
			return budget.Take(len(vars[name].Words()))
		}
		for _, one := range is {
			if !vars.measure(one, budget) {
				return false
			}
		}
	}
	return true
}
