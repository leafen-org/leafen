package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation made or changed naming a property its database doesn't have
// (or has in Deleted properties) is refused, saying which and where the
// database's property IDs are read: the screen marks such an automation
// invalid and won't save it (databaseAutomationDraftBroken,
// databaseAutomationSummary.ts), and one made through the API was answered
// 201 and "active" and never ran (2026-12-02: an agent's trigger named an ID
// taken from an option's address). The same references the screen counts:
// a trigger condition's property, a step editing one, a page this database
// adds or edits by its properties, a person property a notification goes to,
// the properties a webhook sends, and a value read from the triggering
// page's property. One whose property is deleted later stays, marked invalid
// on the screen; an archive's come back as they were.

// databaseAutomationPropertyRefusal is why an automation of the database
// names a property the database doesn't have, or nil.
func databaseAutomationPropertyRefusal(app core.App, readerID, databaseID string, normalized normalizedDatabaseAutomationDefinition) error {
	live := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[property]].[[id]] FROM {{leafen_database_properties}} AS [[property]]
		WHERE [[property]].[[data_source_id]] = {:source}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} AS [[trash]] WHERE [[trash]].[[property_id]] = [[property]].[[id]])
		ORDER BY [[property]].[[position]], [[property]].[[id]]
	`).Bind(dbx.Params{"source": databaseID}).Column(&live); err != nil {
		return err
	}
	// A property closed to whoever saves it is one the database doesn't have,
	// and none it is told of (database_automation_closed_values.go).
	live, err := shownPropertyIDs(app, readerID, databaseID, live)
	if err != nil {
		return err
	}
	has := make(map[string]bool, len(live))
	for _, id := range live {
		has[id] = true
	}
	gone := func(at, propertyID string) error {
		if propertyID == "" || has[propertyID] {
			return nil
		}
		allowed := live
		if len(allowed) > 50 {
			allowed = allowed[:50]
		}
		return refuseFields(errDatabaseAutomationInvalid, apiErrorField{Name: at, Allowed: allowed, Problem: fmt.Sprintf(
			"%s names %q, which isn't a property of this database: it takes a property's ID as "+
				"GET /workspaces/{workspaceId}/automation-targets/{dataSourceId} lists them (properties[].id)", at, propertyID)})
	}
	if normalized.TriggerType == databaseAutomationTriggerEvents {
		for index, condition := range normalized.Trigger.Conditions {
			if condition.Type != databaseAutomationTriggerPropertyEdited {
				continue
			}
			if err := gone(fmt.Sprintf("trigger.conditions[%d].propertyId", index), condition.PropertyID); err != nil {
				return err
			}
		}
	}
	for index, action := range normalized.ActionDocument.Actions {
		at := fmt.Sprintf("actionDocument.actions[%d].", index)
		if err := databaseAutomationActionPropertyRefusal(at, databaseID, action, gone); err != nil {
			return err
		}
	}
	return nil
}

// databaseAutomationActionPropertyRefusal is why a step names a property of
// the database it doesn't have, or nil.
func databaseAutomationActionPropertyRefusal(
	at, databaseID string, action interactiveAutomationAction, gone func(at, propertyID string) error,
) error {
	switch action.Type {
	case interactiveAutomationActionEditProperty:
		if err := gone(at+"propertyId", action.PropertyID); err != nil {
			return err
		}
	case interactiveAutomationActionAddPage:
		if nativeIDWithDashes(action.DatabaseID) == nativeIDWithDashes(databaseID) {
			for index, change := range action.Properties {
				if err := gone(fmt.Sprintf("%sproperties[%d].propertyId", at, index), change.PropertyID); err != nil {
					return err
				}
			}
		}
	case interactiveAutomationActionEditPages:
		target := struct {
			DatabaseID string `json:"databaseId"`
		}{}
		if json.Unmarshal(action.Target, &target) == nil && nativeIDWithDashes(target.DatabaseID) == nativeIDWithDashes(databaseID) {
			for index, change := range action.Changes {
				if err := gone(fmt.Sprintf("%schanges[%d].propertyId", at, index), change.PropertyID); err != nil {
					return err
				}
			}
		}
	case interactiveAutomationActionSendNotification:
		for index, source := range action.RecipientSources {
			if strings.TrimSpace(source.Kind) == "person_property" {
				if err := gone(fmt.Sprintf("%srecipientSources[%d].propertyId", at, index), source.PropertyID); err != nil {
					return err
				}
			}
		}
	case interactiveAutomationActionSendWebhook:
		for index, propertyID := range action.PropertyIDs {
			if err := gone(fmt.Sprintf("%spropertyIds[%d]", at, index), propertyID); err != nil {
				return err
			}
		}
	}
	// A value read from the triggering page's property, anywhere in the step.
	encoded, err := json.Marshal(action)
	if err != nil {
		return nil
	}
	var value any
	if json.Unmarshal(encoded, &value) != nil {
		return nil
	}
	return databaseAutomationTriggerPropertyRefusal(at, value, gone, 0)
}

// databaseAutomationTriggerPropertyRefusal walks a step for the triggering
// page's properties it reads ({"kind": "trigger_property", "propertyId": …}).
func databaseAutomationTriggerPropertyRefusal(at string, value any, gone func(at, propertyID string) error, depth int) error {
	if depth > 20 {
		return nil
	}
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			if err := databaseAutomationTriggerPropertyRefusal(at, item, gone, depth+1); err != nil {
				return err
			}
		}
	case map[string]any:
		if kind, _ := typed["kind"].(string); kind == "trigger_property" {
			if propertyID, _ := typed["propertyId"].(string); propertyID != "" {
				if err := gone(at+"value.propertyId", propertyID); err != nil {
					return err
				}
			}
		}
		for _, item := range typed {
			if err := databaseAutomationTriggerPropertyRefusal(at, item, gone, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
