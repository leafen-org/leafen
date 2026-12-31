package app

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom a step writes into a person property is someone this server knows. An
// ID no one goes by was kept in the cell as it was written, a person no one
// can read or take out by name (2026-12-23), so a step naming one is refused:
// as its automation is saved, and at the step as it runs, by a button's press
// and an automation alike, by one rule (automationPeopleRefusal).
//
// Only an ID the server has nothing of is refused. Someone who left or whose
// account was deleted, an app's own account, an address invited and never
// come in, a person kept by name since a move or an import, paired with no
// one, and a connection's or a token's bot, stopped too, are set as they
// were. So is whoever the property holds already, and whoever a value reads
// from a page rather than the step's own words.
//
// A person is named by the ID the workspace's members list gives, or by the
// one the agents' tools give the same person, which was kept beside the
// first as another person.
//
// Words a run works out, as a formula's, aren't the step's own: those that
// are the ID of no one here are left out, and a value of such words alone
// leaves the property as it is, as an option's name no property has does
// (workedOutPeople).

// automationPeopleRefusal is why a step can't write these people it names, or
// nil: the first no one here goes by.
func automationPeopleRefusal(app core.App, workspaceID string, expression interactiveAutomationValueExpression, ids []string) error {
	unknown, err := peopleNotHere(app, workspaceID, ids)
	if err != nil || len(unknown) == 0 {
		return err
	}
	return automationRefused("%s names %q, who is no one on this server: name a person by the id the workspace's members or notion-get-users list",
		automationValueField(expression), unknown[0])
}

// peopleNotHere are those of ids this server has nothing of, in their order:
// no account, no person a copy brought by name, and no ID of the kinds made
// for someone without an account here, which outlive what they were made for.
func peopleNotHere(app core.App, workspaceID string, ids []string) ([]string, error) {
	asked := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == leafenSystemAuthorID || validImportedPeopleSourceID(id) || notionBotUserIDShape(id) || peopleValueInviteeIDShape(id) {
			continue
		}
		asked = append(asked, id)
	}
	if len(asked) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	unknown := []string{}
	err = app.DB().NewQuery(`
		SELECT [[named]].[[value]] FROM json_each({:ids}) AS [[named]]
		WHERE NOT EXISTS (SELECT 1 FROM {{users}} AS [[account]] WHERE [[account]].[[id]] = [[named]].[[value]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_carried_people}} AS [[carried]]
				WHERE [[carried]].[[workspace_id]] = {:workspaceId} AND [[carried]].[[person_id]] = [[named]].[[value]])
		ORDER BY [[named]].[[key]]
	`).Bind(dbx.Params{"ids": string(encoded), "workspaceId": workspaceID}).Column(&unknown)
	return unknown, err
}

// peopleByLeafenID are the people by the one ID each goes by here, once each
// in their order (nativePersonID).
func peopleByLeafenID(ids []string) []string {
	people, seen := make([]string, 0, len(ids)), map[string]bool{}
	for _, id := range ids {
		if id = nativePersonID(id); !seen[id] {
			seen[id] = true
			people = append(people, id)
		}
	}
	return people
}

// peopleValueByLeafenID is a value of people, as a variable or a page's own
// property gives it, naming each by that ID; one that isn't a list of IDs
// alone as it is.
func peopleValueByLeafenID(value json.RawMessage) json.RawMessage {
	ids := []string{}
	if json.Unmarshal(value, &ids) != nil || len(ids) == 0 {
		return value
	}
	named, err := json.Marshal(peopleByLeafenID(ids))
	if err != nil {
		return value
	}
	return named
}

// writtenPeopleRefusal is why a run can't set the row's person property to
// the people the cell names, or nil: of those its steps write out, one no one
// here goes by whom the property doesn't hold.
func (plan *interactiveAutomationPlan) writtenPeopleRefusal(
	property interactiveAutomationProperty, expression interactiveAutomationValueExpression,
	row *plannedInteractiveAutomationRow, cell interactiveAutomationRowValue,
) error {
	if property.Type != graphValueTypePerson || plan.formulas == nil {
		return nil
	}
	app, workspaceID := plan.formulas.app, plan.formulas.authorization.Workspace.WorkspaceID
	unknown, err := peopleNotHere(app, workspaceID, storedItemIDs(cell.Value))
	if err != nil || len(unknown) == 0 {
		return err
	}
	held, err := plan.heldItems(row, property.ID)
	if err != nil {
		return err
	}
	stays := map[string]bool{}
	for _, id := range peopleByLeafenID(held) {
		stays[id] = true
	}
	written := make([]string, 0, len(unknown))
	for _, id := range unknown {
		if !stays[id] && automationWritesPerson(plan.formulas.source.Document, id) {
			written = append(written, id)
		}
	}
	return automationPeopleRefusal(app, workspaceID, expression, written)
}

// workedOutPeople is a value a run works out for a person property without
// the words in it that are the ID of no one here; any other value, and one
// for any other property, as it is. A formula and a variable name a person as
// one, not by words, and so does nothing here for those the row holds, nor
// for those the page that set off the run has in a person property. names is
// false where the value has words and none is a person: then the property
// stays as it is. Before, the words took the place of whoever stood there,
// people no one could see (2026-12-28).
func (plan *interactiveAutomationPlan) workedOutPeople(
	property interactiveAutomationProperty, expression interactiveAutomationValueExpression,
	row *plannedInteractiveAutomationRow, triggerValues map[string]json.RawMessage, value json.RawMessage,
) (people json.RawMessage, names bool, err error) {
	var items []any
	if property.Type != graphValueTypePerson || expression.Kind == "literal" || plan.formulas == nil || json.Unmarshal(value, &items) != nil {
		return value, true, nil
	}
	words := []string{}
	for _, item := range items {
		if text, plain := item.(string); plain && text != "" {
			words = append(words, nativePersonID(text))
		}
	}
	unknown, err := peopleNotHere(plan.formulas.app, plan.formulas.authorization.Workspace.WorkspaceID, words)
	if err != nil || len(unknown) == 0 {
		return value, err == nil, err
	}
	stay, err := plan.heldItems(row, property.ID)
	if err != nil {
		return nil, false, err
	}
	for id, given := range triggerValues {
		if plan.options.properties[id].Type == graphValueTypePerson {
			stay = append(stay, storedItemIDs(string(given))...)
		}
	}
	stay = peopleByLeafenID(stay)
	left, said := make([]any, 0, len(items)), false
	for _, item := range items {
		text, plain := item.(string)
		if item == nil || plain && text == "" {
			continue // what a formula gives for none, as a list's place past its end
		}
		said = true
		if id := nativePersonID(text); !plain || !slices.Contains(unknown, id) || slices.Contains(stay, id) {
			left = append(left, item)
		}
	}
	if said && len(left) == 0 {
		return nil, false, nil
	}
	people, err = json.Marshal(left)
	return people, true, err
}

// automationWritesPerson says whether a button's or an automation's steps
// name the person themselves, by either ID: whom no step names came from a
// page's own value.
func automationWritesPerson(document json.RawMessage, id string) bool {
	if bytes.Contains(document, []byte(id)) {
		return true
	}
	given, err := notionCompatibleUserID(id)
	if err != nil {
		return false
	}
	lowered := bytes.ToLower(document)
	return bytes.Contains(lowered, []byte(given)) || bytes.Contains(lowered, []byte(strings.ReplaceAll(given, "-", "")))
}

// storedItemIDs are what a person, relation or multi-select cell holds, by the
// IDs it keeps them by.
func storedItemIDs(value string) []string {
	ids := []string{}
	for _, item := range databaseFormulaItems(databaseQueryRawValue(json.RawMessage(value))) {
		id := databaseQueryValueText(item)
		if object, ok := item.(map[string]any); ok {
			id, _ = object["id"].(string)
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}
