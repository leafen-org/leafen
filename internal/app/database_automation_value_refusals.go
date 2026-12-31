package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A value written out in a step — people, pages, a date, a choice, the run's
// own time — is known as the automation is saved, and so is the property it
// goes to: one the property can't hold would stop every run at that step. So
// an automation holding one is refused as it is made or changed, in the words
// its run would stop with, where whoever writes it can put it right at once
// (2026-12-22: a relation's {"source": "trigger_page"} given without a list
// was answered 201 and "active", and the first run stopped at it). What a
// variable, a formula or the page that sets off the run gives is known only as
// it runs, and stays the run's to refuse; an automation saved before stops
// there as it did, and an archive's come back as they were. A database the
// person can't edit says nothing of its properties here. A person no one on
// the server goes by is one of those values
// (interactive_automation_people_here.go).

// databaseAutomationValuesRefusal is every value an automation of the
// database writes out that its property can't hold, or nil.
func databaseAutomationValuesRefusal(
	app core.App, authorization pageAuthorization, databaseID string, document interactiveAutomationDocument,
) error {
	databaseIDs := []string{databaseID}
	for _, action := range document.Actions {
		target := action.DatabaseID
		if interactiveAutomationAimsAtPages(action) {
			target = automationTargetDatabaseID(action)
		}
		if target != "" && !slices.Contains(databaseIDs, target) {
			databaseIDs = append(databaseIDs, target)
		}
	}
	editable, err := databaseAutomationEditableDatabases(app, authorization, databaseIDs)
	if err != nil {
		return err
	}
	properties, err := interactiveAutomationPropertiesOf(app, authorization.Workspace.OwnerID, editable)
	if err != nil {
		return err
	}
	refusals := []error{}
	var unread error
	for index, action := range document.Actions {
		check := func(property interactiveAutomationProperty, value interactiveAutomationValueExpression, at string) {
			err := interactiveAutomationWrittenValueRefusal(property, value)
			if err == nil {
				err = interactiveAutomationWrittenPeopleRefusal(app, authorization.Workspace.WorkspaceID, property, value)
			}
			if err != nil && refusalReason(err) == "" {
				unread = err
			} else if err != nil {
				refusals = append(refusals, databaseAutomationActionRefusal(automationActionAt(automationFieldAt(err, at), index)))
			}
		}
		checkAll := func(changes []interactiveAutomationPropertyChange, target, field string) {
			for place, change := range changes {
				if property, found := properties[change.PropertyID]; found && property.DatabaseID == target {
					check(property, change.Value, fmt.Sprintf("%s[%d].value.", field, place))
				}
			}
		}
		switch action.Type {
		case interactiveAutomationActionEditProperty:
			if property, found := properties[action.PropertyID]; found && property.DatabaseID == databaseID {
				check(property, action.Value, "value.")
			}
		case interactiveAutomationActionAddPage:
			title := interactiveAutomationValueExpression{}
			if json.Unmarshal(action.Title, &title) == nil {
				check(interactiveAutomationProperty{Type: graphValueTypeTitle}, title, "title.")
			}
			checkAll(action.Properties, action.DatabaseID, "properties")
		case interactiveAutomationActionEditPages:
			checkAll(action.Changes, automationTargetDatabaseID(action), "changes")
		}
	}
	if unread != nil {
		return unread
	}
	return joinedDatabaseAutomationRefusals(refusals)
}

// interactiveAutomationWrittenValueRefusal is why a run can't set a value
// written out on the property, or nil: one it works out itself is the run's.
func interactiveAutomationWrittenValueRefusal(property interactiveAutomationProperty, expression interactiveAutomationValueExpression) error {
	if property.Trashed || property.Type == graphValueTypeButton {
		// A run leaves a deleted property as it is (automationStepProperty).
		return nil
	}
	switch expression.Kind {
	case "literal", "execution_time", "execution_date":
	default:
		return nil
	}
	value, err := evaluateInteractiveAutomationValue(interactiveAutomationValueExpression{Kind: expression.Kind, Value: expression.Value}, nil, nil, time.Now(), nil)
	if err != nil {
		return nil
	}
	if expression.Kind == "literal" {
		switch property.Type {
		case graphValueTypePerson:
			_, err := interactiveAutomationPicked(value, errAutomationPeople, func(given interactiveAutomationPickedSource) (string, error) {
				if given.Source != interactiveAutomationRecipientExecutionActor && given.Source != interactiveAutomationRecipientPageCreator {
					return "", errAutomationPeople
				}
				return "", nil
			})
			return err
		case graphValueTypeRelation:
			_, err := interactiveAutomationPicked(value, errAutomationPages, func(given interactiveAutomationPickedSource) (string, error) {
				if given.Source != interactiveAutomationValueTriggerPage && given.Source != interactiveAutomationTargetAddedPage {
					return "", errAutomationPages
				}
				return "", nil
			})
			return err
		case graphValueTypeMultiSelect:
			if expression.Mode != "" {
				// Put by its mode, what isn't a choice is none (interactiveAutomationOptionIDs).
				return nil
			}
		}
	}
	if _, holds := interactiveAutomationCellForType(property, value); !holds {
		return automationValueFitRefused(expression, property.Type)
	}
	return nil
}

// interactiveAutomationWrittenPeopleRefusal is why a run can't set a person
// property to the people a value writes out, or nil. Whom it takes out of
// the property it writes to no one's.
func interactiveAutomationWrittenPeopleRefusal(
	app core.App, workspaceID string, property interactiveAutomationProperty, expression interactiveAutomationValueExpression,
) error {
	if property.Trashed || property.Type != graphValueTypePerson || expression.Kind != "literal" || expression.Mode == interactiveAutomationPeopleRemove {
		return nil
	}
	people, err := interactiveAutomationPicked(expression.Value, errAutomationPeople, func(interactiveAutomationPickedSource) (string, error) { return "", nil })
	if err != nil {
		return nil // interactiveAutomationWrittenValueRefusal says it
	}
	return automationPeopleRefusal(app, workspaceID, expression, peopleByLeafenID(people))
}

// databaseAutomationEditableDatabases are those of the databases the person
// may edit, as a run asks of them (loadInteractiveAutomationProperties).
func databaseAutomationEditableDatabases(app core.App, authorization pageAuthorization, databaseIDs []string) ([]string, error) {
	encoded, err := json.Marshal(databaseIDs)
	if err != nil {
		return nil, err
	}
	sources := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[source]].[[id]], [[source]].[[page_id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[owner]] = {:owner} AND [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND ` + databaseSourceNotTrashedSQL("[[source]].[[id]]")).
		Bind(dbx.Params{"owner": authorization.Workspace.OwnerID, "ids": string(encoded)}).All(&sources); err != nil {
		return nil, err
	}
	editable := make([]string, 0, len(sources))
	for _, source := range sources {
		if source.PageID != authorization.Page.Id {
			if err := authorizeInteractiveAutomationTargetDatabase(app, authorization, source.PageID, source.ID, true); errors.Is(err, errInteractiveAutomationNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		editable = append(editable, source.ID)
	}
	return editable, nil
}
