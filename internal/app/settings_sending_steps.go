package app

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A step of a button or an automation that sends something holds what isn't
// its page's to tell: the address a webhook goes to and the headers it goes
// with, often a key to another service; whom a mail, a message or a
// notification reaches and what it says; what an app's action is given. Those
// are for whoever may change the step. Everyone else — someone who views or
// comments on the page, a visitor of a page on the web, who answered a form
// and reads their answer, a key or a page plugin with a narrower scope than
// makes the step — reads that the step is there and its kind
// (settingClosedWithoutEditKey), and presses the button as before: a run takes
// its steps as they are kept, never as its presser reads them.
//
// It is a step closed to them, as one that uses a property closed to them is
// (settings_as_shown.go): written back it stays as it is kept
// (settings_as_written.go), and a copy of theirs has a step of its kind with
// nothing set, which the button's settings ask to be set again
// (copy_closed_settings.go).

// settingClosedWithoutEditKey marks, beside settingClosedKey, a step closed to
// its reader because they may not change it.
const settingClosedWithoutEditKey = "closedWithoutEdit"

// sendingSteps are the kinds of step that send something.
var sendingSteps = map[string]bool{
	interactiveAutomationActionSendWebhook: true, interactiveAutomationActionSendEmail: true,
	interactiveAutomationActionSendSlack: true, interactiveAutomationActionSendNotification: true,
	interactiveAutomationActionRunAppAction: true,
}

// stepsPlace is where a button's or an automation's steps stand: the page of
// a button block, or the data source of a button property or an automation.
// Steps whose place isn't known are changed by no one.
type stepsPlace struct {
	pageID       string
	dataSourceID string
	automation   bool
}

// stepSends is whether a step sends something, or puts in a button that does.
func stepSends(step any) bool {
	switch typed := step.(type) {
	case []any:
		for _, item := range typed {
			if stepSends(item) {
				return true
			}
		}
	case map[string]any:
		if sendingSteps[mapString(typed, "type")] {
			return true
		}
		for _, item := range typed {
			if stepSends(item) {
				return true
			}
		}
	}
	return false
}

// stepWithoutEdit is a step as it is told to someone who may not change it.
func stepWithoutEdit(step map[string]any) map[string]any {
	return map[string]any{"id": step["id"], "type": step["type"], settingClosedKey: true, settingClosedWithoutEditKey: true}
}

// closeSendingSteps puts the steps of a document as they are told to someone
// who may change none of them.
func closeSendingSteps(steps any) {
	document, _ := steps.(map[string]any)
	actions, _ := document["actions"].([]any)
	for index, raw := range actions {
		if step, ok := raw.(map[string]any); ok && step[settingClosedKey] != true && stepSends(step) {
			actions[index] = stepWithoutEdit(step)
		}
	}
}

// stepsUnsetWithoutEdit puts, for each step closed to someone because they may
// not change it, one of its kind with nothing set, which a copy of theirs
// holds: the button's settings ask for it to be set again.
func stepsUnsetWithoutEdit(document map[string]any) {
	actions, _ := document["actions"].([]any)
	for index, raw := range actions {
		if step, _ := raw.(map[string]any); step[settingClosedWithoutEditKey] == true {
			actions[index] = map[string]any{"id": step["id"], "type": step["type"]}
		}
	}
}

// automationClosedStepsAsStored puts back, in an automation's steps as written,
// each step read by its kind alone — with a key that couldn't change it, say —
// as the automation automationID keeps it.
func automationClosedStepsAsStored(app core.App, automationID string, steps json.RawMessage) (json.RawMessage, error) {
	document := map[string]any{}
	if !bytes.Contains(steps, []byte(settingClosedWithoutEditKey)) || json.Unmarshal(steps, &document) != nil {
		return steps, nil
	}
	stored, err := newSettingsSight(app, "").storedSettings(
		`SELECT [[action_json]] FROM {{leafen_database_automation_definitions}} WHERE [[id]] = {:id}`, automationID)
	if err != nil {
		return steps, err
	}
	actions, _ := document["actions"].([]any)
	kept, _ := stored["actions"].([]any)
	for index, raw := range actions {
		step, _ := raw.(map[string]any)
		if step[settingClosedWithoutEditKey] != true {
			continue
		}
		place := slices.IndexFunc(kept, func(one any) bool {
			keptStep, _ := one.(map[string]any)
			return step["id"] != nil && keptStep["id"] == step["id"]
		})
		if place < 0 {
			return steps, databaseAutomationRefused("actionDocument.actions[%d] is a step read without its settings that this automation doesn't have: "+
				"give its settings, or leave it out", index)
		}
		actions[index] = kept[place]
	}
	return json.Marshal(document)
}

// changesSteps is whether the reader may change the steps standing at place:
// by their own rights there, and, through a key, by a scope that does — a
// button on a page is content, a database's button and automation its
// structure.
func (sight *settingsSight) changesSteps(place stepsPlace) (bool, error) {
	if changes, asked := sight.changes[place]; asked {
		return changes, nil
	}
	changes, err := sight.asksChangesSteps(place)
	if err == nil {
		sight.changes[place] = changes
	}
	return changes, err
}

func (sight *settingsSight) asksChangesSteps(place stepsPlace) (bool, error) {
	app, readerID := sight.values.app, sight.values.readerID
	scope := userKeyScopeContent
	if place.dataSourceID != "" {
		scope = userKeyScopeStructure
	}
	if sight.whole {
		return true, nil
	}
	if held, keyed := keyScopeOfApp(app); readerID == "" || sight.scope < scope || keyed && held < scope {
		return false, nil
	}
	if place.dataSourceID == "" {
		return pageBodyEditedBy(app, readerID, place.pageID)
	}
	role, err := databaseSourceRoleOf(app, readerID, place.dataSourceID)
	// Shared with them alone, a database's buttons are theirs to change, its automations its page's.
	return err == nil && role.Role >= pageAccessRoleEdit && !role.ContentOnly && (!place.automation || role.OwnShares.ContainerID == ""), err
}

// pageBodyEditedBy is whether someone may change a page's body: a database
// page's and a template's as its database lets them. What holds a page for a
// while — a copy being made of it, a way back — says nothing of whose it is to
// change.
func pageBodyEditedBy(app core.App, personID, pageID string) (bool, error) {
	if pageID == "" {
		return false, nil
	}
	app = withAccessMemo(app)
	if role, err := pageRoleDespiteHold(app, personID, pageID); err != nil || role >= pageAccessRoleEdit {
		return err == nil, err
	}
	authorization, err := pageAccessDespiteHold(authorizePageHolding(app, personID, pageID, pageAccessRoleEdit))
	if storageFailure(err) {
		return false, err
	}
	return err == nil && authorization.AccessRole >= pageAccessRoleEdit, nil
}

// keyScopeOfApp is the scope of the key a call runs under, held to what its
// organizations allow keys, wherever in the call app stands: the call's own
// app, a transaction it opened or a snapshot it reads in; keyed is false for
// a person's own call.
func keyScopeOfApp(app core.App) (scope userKeyScope, keyed bool) {
	switch typed := app.(type) {
	case userKeyApp:
		return keyScopeOf(typed.ctx)
	case *readSnapshotApp:
		return keyScopeOfApp(typed.App)
	case *accessMemoApp:
		return keyScopeOfApp(typed.App)
	case *besideHeldDatabaseApp:
		return keyScopeOfApp(typed.App)
	case notionImportReadApp:
		return keyScopeOfApp(typed.App)
	case requestWriteApp:
		return keyScopeOfApp(typed.App)
	}
	return keyScopeOf(transactionCall(app))
}

// keyScopeNameOfApp is keyScopeOfApp by the scope's name, "" for a person's own
// call.
func keyScopeNameOfApp(app core.App) string {
	scope, keyed := keyScopeOfApp(app)
	if !keyed {
		return ""
	}
	return userKeyScopeNames[scope]
}

func keyScopeOf(ctx context.Context) (userKeyScope, bool) {
	if ctx == nil {
		return userKeyScopeClosed, false
	}
	if key, keyed := ctx.Value(userKeyContextKey{}).(userKeyAuthority); keyed {
		return key.grade, true
	}
	if authority, keyed := ctx.Value(mcpAuthorityContextKey{}).(mcpAuthority); keyed {
		return authority.Scope, true
	}
	return userKeyScopeClosed, false
}
