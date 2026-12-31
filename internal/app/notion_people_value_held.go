package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person value written back keeps whom it holds already, whoever writes
// it: a personal access token's bot, which only that token may name new,
// a connection or a token since stopped, someone who left the
// workspace, an invitation since lapsed. Each was refused as naming no one,
// so a value read by one road and written back by another failed whole
// (2026-11-26: a row a token made with its own bot, as Notion's API takes
// an integration's bot (measured again that day), read by notion-fetch and
// written back by update_properties: "The person value user://… names no
// one"). Whoever the value doesn't hold yet is checked as before
// (notionDatabaseRowPageRequestValue).

// notionPeopleValueHeld is whom the row's value of the person property
// holds now, by the IDs it keeps them by, each as the value holds it: an ID,
// or a Notion person an import kept by name as their imported record, which
// written back stays that record (2026-12-01: such a person read as an empty
// user://, and written back named no one); none for a row not made yet.
func notionPeopleValueHeld(app core.App, rowID, propertyID string) (map[string]any, error) {
	held := map[string]any{}
	raw, found, err := rowValueHeld(app, rowID, propertyID)
	if err != nil || !found {
		return held, err
	}
	items := []any{}
	if json.Unmarshal([]byte(raw), &items) != nil {
		return held, nil
	}
	for _, item := range items {
		switch typed := item.(type) {
		case string:
			held[typed] = typed
		case map[string]any:
			if id, _ := typed["id"].(string); id != "" {
				held[id] = typed
			}
		}
	}
	return held, nil
}

// addNotionPeopleValueKept adds to held those of the named a move kept by name
// in the workspace, so a value read from one row is written to another as it
// read: they have no account, and the ID a value names them by is the only
// one there is (2026-12-22: a lead read from one row was refused in the next
// as "an invalid user"). Each is held as a move writes them, but for their
// email, which the workspace keeps with their name.
func addNotionPeopleValueKept(app core.App, workspaceID string, named []string, held map[string]any) error {
	ids := []string{}
	for _, id := range named {
		if held[id] == nil && validImportedPeopleSourceID(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	people, err := keptImportedPeople(app, workspaceID, ids)
	if err != nil {
		return err
	}
	for _, person := range people {
		held[person.ID] = map[string]any{"id": person.ID, "userId": person.ID, "displayName": person.Name, "email": nil}
	}
	return nil
}

// notionPeopleValueItem is a person a value is written with: the record the
// value holds them by, or their ID.
func notionPeopleValueItem(held map[string]any, id string) any {
	if record, kept := held[id].(map[string]any); kept {
		return record
	}
	return id
}

// rowValueHeld is the value the row holds now for the property, as stored;
// found is false for none, or for a row not made yet ("").
func rowValueHeld(app core.App, rowID, propertyID string) (raw string, found bool, err error) {
	if rowID == "" {
		return "", false, nil
	}
	var value sql.NullString
	err = app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
		Bind(dbx.Params{"row": rowID, "property": propertyID}).Row(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value.String, err == nil && value.Valid, err
}

// notionPeopleValueWithinLimit is the people a value names (by their IDs,
// ids) as a property limited to one person takes them: the newest version is
// refused more than one, naming the property, and an older version and an
// agent (mcp_people_limit.go) have the first of them. Those the row holds
// from before the limit, written back, stay as they are.
func notionPeopleValueWithinLimit(
	app core.App, authorization notionDatabaseRowPageAuthorization, property storedNotionDatabaseRowPageProperty, values []any, ids map[string]struct{},
) ([]any, error) {
	if len(values) < 2 || !notionPropertyHoldsOne(property.Config) {
		return values, nil
	}
	if authorization.Identity.OnePersonHeld {
		return nil, notionDatabaseRowPageRequestInvalid(
			"Property %q is limited to one person, and this names %d: name one.", property.Name, len(values),
		)
	}
	held, err := notionPeopleValueHeld(app, authorization.Authority.RowID, property.ID)
	if err != nil {
		return nil, err
	}
	if peopleAllHeld(held, ids) {
		return values, nil
	}
	return values[:1], nil
}

func peopleAllHeld(held map[string]any, ids map[string]struct{}) bool {
	for id := range ids {
		if held[id] == nil {
			return false
		}
	}
	return true
}
