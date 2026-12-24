package app

import (
	"encoding/json"
	"fmt"
)

// fillInteractiveAutomationAction gives a step written without a field that
// only one thing can fill that thing: its ID its place among the steps, its
// target the one its type takes, a page added an empty title and a
// confirmation its button's word. The app reads such a step the same way
// (automationStepsRead.ts), so one it shows whole runs. Any other field left
// out is one still to choose: the step is refused with its name, and the app
// marks it so.
func fillInteractiveAutomationAction(action *interactiveAutomationAction, index int) {
	if action.ID == "" {
		action.ID = fmt.Sprintf("step-%d", index+1)
	}
	switch action.Type {
	case interactiveAutomationActionEditProperty, interactiveAutomationActionInsertBlocks, interactiveAutomationActionSetPageIcon:
		if len(action.Target) == 0 {
			action.Target = json.RawMessage(`"trigger_page"`)
		}
	case interactiveAutomationActionAddPage:
		if len(action.Target) == 0 {
			action.Target = json.RawMessage(`"database"`)
		}
		if len(action.Title) == 0 {
			action.Title = json.RawMessage(`""`)
		}
	case interactiveAutomationActionShowConfirmation:
		if action.ConfirmLabel == "" {
			action.ConfirmLabel = "Continue"
		}
	}
}
