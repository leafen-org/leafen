package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A button property's state in a data source's fetch says what pressing it
// does and the call that presses it. Its type alone left an agent asked to
// press one looking for the property's ID and its steps in an operation meant
// for writing automations (2026-12-22).

// mcpButtonState adds a button's words, its steps in order and the call that
// presses it to its state. A step says its kind, another database it works
// in, and the properties of this one it sets, as far as the reader sees them
// (byID); an address, a message and whom it goes to stay the screen's to show.
func mcpButtonState(
	app core.App, location mcpDataSourceLocation, property notionMCPDataSourceProperty, byID map[string]notionMCPDataSourceProperty, entry map[string]any,
) {
	if label := databaseButtonGivenLabel(property.Name, property.Config); label != "" && label != property.Name {
		entry["label"] = label
	}
	document := interactiveAutomationDocument{}
	if encoded, err := json.Marshal(property.Config["button"]); err != nil || json.Unmarshal(encoded, &document) != nil {
		document = interactiveAutomationDocument{}
	}
	steps := make([]string, 0, len(document.Actions))
	for _, action := range document.Actions {
		steps = append(steps, mcpButtonStep(app, location, action, byID))
	}
	entry["steps"] = steps
	if len(steps) > 0 {
		entry["press"] = fmt.Sprintf(`leafen_call POST /pages/%s/databases/%s/rows/{rowId}/buttons/%s/execute, rowId the page ID of the row, `+
			`body {"executionId": "<a new ID of your own for this press>"}; the answer's unsent names each step whose email, webhook or Slack message didn't go out, and why`, location.PageID, location.ID, property.ID)
	}
}

// mcpButtonStep is a step in a few words: its kind, where and what it sets.
func mcpButtonStep(app core.App, location mcpDataSourceLocation, action interactiveAutomationAction, byID map[string]notionMCPDataSourceProperty) string {
	said, databaseID := action.Type, action.DatabaseID
	target := struct {
		DatabaseID string `json:"databaseId"`
	}{}
	if databaseID == "" && json.Unmarshal(action.Target, &target) == nil {
		databaseID = target.DatabaseID
	}
	if databaseID != "" && databaseID != location.ID {
		said += " in " + mcpDataSourceURL(app, databaseID)
	}
	set := []string{}
	for _, change := range slices.Concat(action.Properties, action.Changes) {
		if name := byID[change.PropertyID].Name; name != "" && !slices.Contains(set, name) {
			set = append(set, name)
		}
	}
	if name := byID[action.PropertyID].Name; name != "" {
		set = append(set, name)
	}
	if len(set) > 0 {
		said += ": sets " + strings.Join(set, ", ")
	}
	return said
}
