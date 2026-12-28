package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation runs as whoever last saved or turned it on, and reads and
// writes what they may of its database's properties. So what waits on a value,
// reads one or sets one that person may not is refused as they save it or turn
// it on, and one made before, or whose properties were closed since, stops and
// tells them (databaseAutomationPausedReasonProperty): run on, it would do
// something else than it was made to, or tell of a value by whether it ran.
// A property closed to them altogether is, as they name it, one the database
// doesn't have (databaseAutomationPropertyRefusal).

var errAutomationTriggerClosed = refuse(errInteractiveAutomationPropertyHidden,
	"the automation waits on a property this account can't see: someone with full access to the database can open the property to it")

// triggerClosed is whether an automation waits on a value of the page that
// whoever it runs as doesn't see there.
func (state *databaseAutomationEvaluationState) triggerClosed(
	app core.App, candidate databaseAutomationEvaluationCandidate, trigger databaseAutomationTrigger,
) (bool, error) {
	if candidate.EventType == databaseAutomationScheduleEvent {
		return false, nil
	}
	for _, condition := range trigger.Conditions {
		if condition.PropertyID == "" {
			continue
		}
		key := candidate.RunnerID + "\x00" + candidate.DatabaseID
		reader, read := state.readers[key]
		if !read {
			var err error
			if reader, err = newDatabasePropertyAccessReader(app, candidate.RunnerID, []string{candidate.DatabaseID}); err != nil {
				return false, err
			}
			state.readers[key] = reader
		}
		if !reader.restricted(candidate.DatabaseID, condition.PropertyID) {
			continue
		}
		row, err := storedPropertyAccessRow(app, candidate.RowID)
		if err != nil {
			return false, err
		}
		level, err := reader.level(candidate.DatabaseID, condition.PropertyID, row)
		if err != nil || !propertyAccessShowsValues(level) {
			return err == nil, err
		}
	}
	return false, nil
}

// databaseAutomationViewClosed is whether a view's filters compare a property
// whose values someone doesn't see: an automation on it would run by them.
func databaseAutomationViewClosed(app core.App, readerID, databaseID string, config json.RawMessage) (bool, error) {
	view, filters := map[string]any{}, map[string]any{}
	if len(config) == 0 || json.Unmarshal(config, &view) != nil {
		return false, nil
	}
	for _, key := range []string{"filterGroup", "filters", "quickFilters"} {
		filters[key] = view[key]
	}
	sight, err := settingsSightFor(app, readerID)
	if err != nil || sight == nil {
		return false, err
	}
	return sight.closed(filters, databaseID, unseen)
}

// databaseAutomationClosedRefusal is why someone can't save an automation of
// the database, which would run as them: what it waits on or a step reads or
// sets a property they don't see or can't change. nil for one they can.
func databaseAutomationClosedRefusal(
	app core.App, actorID, databaseID, viewID string, trigger databaseAutomationTrigger, document interactiveAutomationDocument,
) error {
	if ruled, err := anyPropertyAccessRule(app); err != nil || !ruled {
		return err
	}
	sight := newSettingsSight(app, actorID)
	refused := func(at, words string) error {
		return refuseFields(errDatabaseAutomationPropertyHidden, apiErrorField{Name: at, Problem: at + " " + words + ": the automation would run as this account"})
	}
	if viewID != "" {
		config, err := sight.storedSettings(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`, viewID)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		if closed, err := databaseAutomationViewClosed(app, actorID, databaseID, encoded); err != nil {
			return err
		} else if closed {
			return refused("scope.viewId", "names a view that filters by a property whose values this account can't see")
		}
	}
	for index, condition := range trigger.Conditions {
		if closed, err := sight.propertyClosed(condition.PropertyID, unseen); err != nil {
			return err
		} else if closed {
			return refused(fmt.Sprintf("trigger.conditions[%d]", index), "waits on a property whose values this account can't see")
		}
	}
	for index, action := range document.Actions {
		at := fmt.Sprintf("actionDocument.actions[%d]", index)
		step, err := settingObject(action)
		if err != nil {
			return err
		}
		if closed, err := sight.closed(step, databaseID, unseen); err != nil {
			return err
		} else if closed {
			return refused(at, "uses a property whose values this account can't see")
		}
		for _, change := range automationStepChanges(action) {
			if closed, err := sight.propertyClosed(change, func(shown databasePropertySight) bool { return !shown.Edits }); err != nil {
				return err
			} else if closed {
				return refused(at, "sets a property this account can't change")
			}
		}
	}
	return nil
}

// automationStepChanges are the properties a step sets.
func automationStepChanges(action interactiveAutomationAction) []string {
	changes := []string{}
	if action.Type == interactiveAutomationActionEditProperty {
		changes = append(changes, action.PropertyID)
	}
	for _, change := range append(append([]interactiveAutomationPropertyChange{}, action.Properties...), action.Changes...) {
		changes = append(changes, change.PropertyID)
	}
	return changes
}

// refuseClosedDatabaseAutomation refuses to turn an automation on for someone
// it couldn't run as.
func refuseClosedDatabaseAutomation(app core.App, actorID string, row storedDatabaseAutomationDefinition) error {
	trigger, document := databaseAutomationTrigger{}, interactiveAutomationDocument{}
	if json.Unmarshal([]byte(row.TriggerJSON), &trigger) != nil || json.Unmarshal([]byte(row.ActionJSON), &document) != nil {
		return errDatabaseAutomationUnavailable
	}
	return databaseAutomationClosedRefusal(app, actorID, row.DatabaseID, row.ViewID, trigger, document)
}

// shownPropertyIDs are those of a database's properties that show the reader.
func shownPropertyIDs(app core.App, readerID, databaseID string, propertyIDs []string) ([]string, error) {
	reader, err := newDatabasePropertyAccessReader(app, readerID, []string{databaseID})
	if err != nil || reader == nil {
		return propertyIDs, err
	}
	shown := make([]string, 0, len(propertyIDs))
	for _, propertyID := range propertyIDs {
		if reader.restricted(databaseID, propertyID) {
			if is, err := reader.propertyShown(databaseID, propertyID); err != nil {
				return nil, err
			} else if !is {
				continue
			}
		}
		shown = append(shown, propertyID)
	}
	return shown, nil
}
