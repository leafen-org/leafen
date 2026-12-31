package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person property limited to one person keeps the first of several an agent
// writes (notionPeopleValueWithinLimit). An agent that heard nothing of it
// took both for there: the write's answer names who was kept, and a new row
// answers with them alone.

// mcpOnePersonCode names the warning a write gives when a property limited to
// one person was given more.
const mcpOnePersonCode = "one_person_kept"

// onePersonKept tells the answer that of several people an agent wrote to a
// property only the first was kept.
func (said *mcpMarkdownSaid) onePersonKept(name string, references []string) {
	if said == nil {
		return
	}
	said.keptOtherwise(notionMarkdownWarning{Code: mcpOnePersonCode, Message: fmt.Sprintf(
		"%q is limited to one person: %s, the first of the %d given, was kept.", name, references[0], len(references),
	)})
}

// mcpPeopleBeyondLimit is whether a property takes the first alone of the
// people given: it is limited to one, and they aren't those the row holds
// already.
func mcpPeopleBeyondLimit(
	app core.App, authorization notionDatabaseRowPageAuthorization, property storedNotionDatabaseRowPageProperty, people []map[string]any,
) (bool, error) {
	if len(people) < 2 || !notionPropertyHoldsOne(property.Config) {
		return false, nil
	}
	ids := map[string]struct{}{}
	for _, person := range people {
		id := mapString(person, "id")
		if stored, err := resolveNotionCompatibleUserID(id); err == nil {
			id = stored
		}
		ids[id] = struct{}{}
	}
	if len(ids) < 2 {
		return false, nil
	}
	held, err := notionPeopleValueHeld(app, authorization.Authority.RowID, property.ID)
	if err != nil {
		return false, err
	}
	return !peopleAllHeld(held, ids), nil
}

// mcpCreatedPeopleKept answers a new row's properties limited to one person
// with the one kept.
func mcpCreatedPeopleKept(app core.App, dataSourceID string, properties map[string]any) map[string]any {
	several := map[string]string{}
	for key, value := range properties {
		if references, err := mcpDatabasePageList(key, value, ""); err == nil && len(references) > 1 {
			several[strings.TrimPrefix(key, mcpDatabaseUserDefined)] = key
		}
	}
	if len(several) == 0 {
		return properties
	}
	people := []struct {
		Name   string `db:"name"`
		Config string `db:"config"`
	}{}
	// dropped read: the tool's answer only; unread, they are answered as given
	if queryAll(app.DB().NewQuery(`SELECT [[name]], [[config]] FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:sourceId} AND [[type]] = 'person'`).
		Bind(dbx.Params{"sourceId": dataSourceID}), &people) != nil {
		return properties
	}
	for _, property := range people {
		if key, given := several[property.Name]; given && notionPropertyHoldsOne(property.Config) {
			references, _ := mcpDatabasePageList(key, properties[key], "")
			properties[key] = references[:1]
		}
	}
	return properties
}
