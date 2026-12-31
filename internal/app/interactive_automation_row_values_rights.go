package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Values a button or an automation sets go into the rows whoever it runs as
// may edit, a row's sharing being its own. The others are left as they are,
// before any value is worked out for them: a later step that reads one reads
// what it holds, and a run's undo has nothing of it to take back. A row's
// lock keeps nothing from them (interactive_automation_press_rights.go).
//
// A button whose run did nothing but leave such rows is refused, as its
// presser's own edit is (interactiveAutomationProgress.settle). An automation
// that did nothing goes on running: the next row may be one it can edit.

// interactiveAutomationSettled is what a run came to so far, over its turns.
type interactiveAutomationSettled struct {
	// Did is set once it did something: wrote, sent or opened.
	Did bool `json:"did,omitzero"`
	// LeftEdit is why it left the first row it was to set values in and
	// couldn't, "" where it left none it tells of.
	LeftEdit string `json:"leftEdit,omitempty"`
}

// editPages sets a step's changes on the rows of a database its target names.
func (plan *interactiveAutomationPlan) editPages(
	app core.App,
	authorization pageAuthorization,
	action interactiveAutomationAction,
	properties map[string]interactiveAutomationProperty,
	variables map[string]json.RawMessage,
	triggerValues map[string]json.RawMessage,
	executionTime time.Time,
) error {
	databaseID, ids, err := plan.targetRows(app, authorization, action)
	if err != nil {
		return err
	}
	if ids, err = plan.edits(databaseID, ids); err != nil {
		return err
	}
	for _, rowID := range ids {
		if _, err := plan.setChanges(rowID, databaseID, action.Changes, properties, variables, triggerValues, executionTime); err != nil {
			return err
		}
	}
	return nil
}

// editThisPage sets the changes on the row the button is on.
func (plan *interactiveAutomationPlan) editThisPage(
	source interactiveAutomationSource,
	action interactiveAutomationAction,
	properties map[string]interactiveAutomationProperty,
	variables map[string]json.RawMessage,
	triggerValues map[string]json.RawMessage,
	executionTime time.Time,
) error {
	if source.TriggerRowID == "" {
		return errAutomationNoTriggerRow
	}
	if edits, err := plan.editsRow(source.TriggerDatabaseID, source.TriggerRowID); err != nil || !edits {
		return err
	}
	_, err := plan.setChanges(source.TriggerRowID, source.TriggerDatabaseID, action.Changes, properties, variables, triggerValues, executionTime)
	return err
}

// edits gives, of the rows a step sets values in, those the run may write, and
// notes the others.
func (plan *interactiveAutomationPlan) edits(databaseID string, rowIDs []string) ([]string, error) {
	run := plan.run
	kept := map[string]string{}
	access, err := interactiveAutomationRowAccess(run.app, run.authorization.Workspace.PrincipalID, rowIDs)
	if err != nil {
		return nil, err
	}
	for _, id := range rowIDs {
		if access.hides(id) {
			kept[id] = ""
		} else if access.readOnly(id) {
			kept[id] = interactiveAutomationLeftReadOnly
		}
	}
	if len(kept) == 0 {
		return rowIDs, nil
	}
	if plan.left == nil {
		plan.left = interactiveAutomationLeftPages{}
	}
	editable := make([]string, 0, len(rowIDs))
	for _, id := range rowIDs {
		why, left := kept[id]
		if !left {
			editable = append(editable, id)
			continue
		}
		plan.left[id] = why
		if plan.leftEdit == "" {
			plan.leftEdit = why
		}
	}
	return editable, nil
}

// editsRow is edits of one row.
func (plan *interactiveAutomationPlan) editsRow(databaseID, rowID string) (bool, error) {
	editable, err := plan.edits(databaseID, []string{rowID})
	return len(editable) == 1, err
}

// settle notes what a turn of a button's run came to and, where the run ends
// having done nothing but leave rows it was to edit, refuses it as the
// presser's own edit of them is.
func (progress *interactiveAutomationProgress) settle(plan *interactiveAutomationPlan) error {
	progress.Did = progress.Did || len(plan.Rows) > 0 || len(plan.Blocks) > 0 || len(plan.Archives) > 0 || len(plan.PageIcons) > 0 ||
		len(plan.Deliveries) > 0 || len(plan.Outcomes) > 0 || len(progress.CopyJobs) > 0
	if progress.LeftEdit == "" {
		progress.LeftEdit = plan.leftEdit
	}
	if !progress.Done || progress.Did || progress.LeftEdit == "" {
		return nil
	}
	return unlinkedRowDeniedError()
}
