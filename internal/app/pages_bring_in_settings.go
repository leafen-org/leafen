package app

import "strings"

// What the settings of what goes say of what doesn't. A formula, or a step of a
// button or an automation, that reads a database which stays behind is closed
// as one its reader can't open is (settings_closed_tables.go): the formula
// names that property by its ID, the step stays behind. One that uses a
// property which does — hidden, in the trash, or a relation to a database
// that stays — is dealt with alike here, and an automation that would do
// something else without such a step, or waits on one, stays behind whole.

// takenSettings knows the properties that stay behind.
type takenSettings struct {
	left map[string]bool
	// called are their names, by data source, where no property that goes is called so.
	called map[string]map[string]string
}

func (taken *takenPages) settingsOf(held *takenHeld) *takenSettings {
	taken.access.settings.opens = eachTableOpening(func(dataSourceID string) (bool, error) { return held.sources[dataSourceID], nil })
	settings := &takenSettings{left: map[string]bool{}, called: map[string]map[string]string{}}
	goes := map[[2]string]bool{}
	for source := range held.sources {
		settings.called[source] = map[string]string{}
		for id := range held.links.leftOut[source] {
			settings.left[id] = true
		}
	}
	for id, source := range held.of {
		if !settings.left[id] {
			goes[[2]string{source, held.names[id]}] = true
		}
	}
	for id, source := range held.of {
		if name := held.names[id]; settings.left[id] && settings.called[source] != nil && name != "" && !goes[[2]string{source, name}] {
			settings.called[source][name] = id
		}
	}
	return settings
}

// uses is whether a step or a trigger uses a property that stays behind: by its
// ID in a field or a list, or as a key, or by its name in a formula.
func (settings *takenSettings) uses(value any) bool {
	switch typed := value.(type) {
	case string:
		return settings.left[typed]
	case []any:
		for _, item := range typed {
			if settings.uses(item) {
				return true
			}
		}
	case map[string]any:
		for key, item := range typed {
			if settings.left[key] || settings.uses(item) {
				return true
			}
			if expression, _ := item.(string); (key == "expression" || key == "formula") && settings.reads(expression) {
				return true
			}
		}
	}
	return false
}

// reads is whether a step's formula, of whatever database it is, reads one.
func (settings *takenSettings) reads(expression string) bool {
	if expression == "" {
		return false
	}
	for _, call := range databaseFormulaEveryPropCall([]rune(expression)) {
		for _, called := range settings.called {
			if called[call.Name] != "" {
				return true
			}
		}
	}
	return false
}

// withoutSteps takes the steps that use one out of each button of a value, and
// says whether there was any.
func (settings *takenSettings) withoutSteps(value any) bool {
	took := false
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			took = settings.withoutSteps(item) || took
		}
	case map[string]any:
		if actions, _ := typed["actions"].([]any); actions != nil {
			kept := make([]any, 0, len(actions))
			for _, step := range actions {
				// A button it puts in keeps its own other steps.
				if inner, _ := step.(map[string]any); inner["blocks"] != nil {
					took = settings.withoutSteps(inner["blocks"]) || took
				}
				if settings.uses(step) {
					took = true
					continue
				}
				kept = append(kept, step)
			}
			typed["actions"] = kept
		}
		for key, item := range typed {
			if key != "actions" {
				took = settings.withoutSteps(item) || took
			}
		}
	}
	return took
}

// property names a property of a formula that stays behind by its ID.
func (settings *takenSettings) property(value map[string]any) {
	config, _ := value["config"].(map[string]any)
	called := settings.called[mapString(value, "dataSourceId")]
	if value["type"] != graphValueTypeFormula || len(called) == 0 {
		return
	}
	for _, key := range []string{"formula", "expression"} {
		if expression := mapString(config, key); strings.Contains(expression, "prop") {
			config[key] = formulaReadsRenamed(expression, func(call databaseFormulaPropCall) string {
				if call.Related {
					return call.Name
				}
				return firstNonempty(called[call.Name], call.Name)
			})
		}
	}
}
