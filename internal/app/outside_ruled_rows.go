package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page rule opens a row's page to whom a column of it names
// (database_page_rules.go), a guest too: a guest's name in that cell sends
// what the row says out of the organization, and an agent that read what came
// from outside asks its person before it writes one. Asked twice over: of the
// values a change writes, or has a button or an automation write, by its one
// question, and where the rule gives the share, for whatever else comes to it —
// a template's values, a column that turns into people's, a rule.

// peopleRuled are those a row's new values name in a column by which a rule of
// its database opens the row.
func peopleRuled(app core.App, row *graphDatabaseRow) ([]string, error) {
	if len(row.Values) == 0 {
		return nil, nil
	}
	rules, err := loadDatabasePageRulesOfSource(app, row.DataSourceID)
	if err != nil {
		return nil, err
	}
	people := []string{}
	for _, rule := range rules {
		value, written := row.Values[rule.PropertyID]
		if !written || value.Type != graphValueTypePerson {
			continue
		}
		// Whom the cell names already reads the row, and is asked about as its reader.
		stands := ""
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
			Bind(dbx.Params{"row": row.ID, "property": rule.PropertyID}), &stands); err != nil {
			return nil, err
		}
		already := storedPersonIDs(stands)
		people = append(people, slices.DeleteFunc(storedPersonIDs(string(value.Value)), func(id string) bool { return slices.Contains(already, id) })...)
	}
	return people, nil
}

// planOpensTo are the guests a run's plan names in such a column, whatever
// gave it their names: a formula may read them off another column, one that
// opens nothing.
func planOpensTo(app core.App, workspaceID string, plan interactiveAutomationPlan) ([]outsideGoing, error) {
	people := []string{}
	for _, planned := range plan.Rows {
		row := graphDatabaseRow{ID: planned.ID, DataSourceID: planned.DatabaseID, Values: map[string]graphRowValue{}}
		for propertyID, value := range planned.Values {
			row.Values[propertyID] = graphRowValue{Type: value.Type, Value: json.RawMessage(value.Value)}
		}
		named, err := peopleRuled(app, &row)
		if err != nil {
			return nil, err
		}
		people = append(people, named...)
	}
	return goesToNewReaders(app, workspaceID, people)
}

// stepChanges are the values a button's or an automation's step writes in rows.
func stepChanges(action interactiveAutomationAction) []interactiveAutomationPropertyChange {
	changes := slices.Concat(action.Properties, action.Changes)
	if action.Type == interactiveAutomationActionEditProperty {
		changes = append(changes, interactiveAutomationPropertyChange{PropertyID: action.PropertyID, Value: action.Value})
	}
	return changes
}

// peopleStepNames are those a button's or an automation's step writes in a
// row by name, by the column it writes them in.
func peopleStepNames(action interactiveAutomationAction) map[string][]string {
	named := map[string][]string{}
	for _, change := range stepChanges(action) {
		if people := peopleByLeafenID(storedPersonIDs(string(change.Value.Value))); len(people) > 0 && change.Value.Mode != interactiveAutomationPeopleRemove {
			named[change.PropertyID] = append(named[change.PropertyID], people...)
		}
	}
	return named
}

// peopleStepsOpenTo are the guests steps name in such a column, or a template
// they add a page from does: what set the steps off is on the row they come
// to read.
func peopleStepsOpenTo(app core.App, workspaceID string, actions []interactiveAutomationAction) ([]outsideGoing, error) {
	people := []string{}
	for _, action := range actions {
		for propertyID, named := range peopleStepNames(action) {
			if ruled, err := columnOpensRows(app, workspaceID, propertyID); err != nil {
				return nil, err
			} else if ruled {
				people = append(people, named...)
			}
		}
		if action.TemplateID == "" {
			continue
		}
		named := []string{}
		if err := app.DB().NewQuery(`SELECT [[cell]].[[value]] FROM {{leafen_database_templates}} [[template]]
			JOIN {{leafen_database_page_rules}} [[rule]] ON [[rule]].[[data_source_id]] = [[template]].[[data_source_id]]
			JOIN json_each([[template]].[[properties_json]]) [[cell]] ON [[cell]].[[key]] = [[rule]].[[property_id]]
			WHERE [[template]].[[id]] = {:template} AND [[cell]].[[type]] = 'array'`).
			Bind(dbx.Params{"template": action.TemplateID}).Column(&named); err != nil {
			return nil, err
		}
		for _, value := range named {
			people = append(people, storedPersonIDs(value)...)
		}
	}
	return goesToNewReaders(app, workspaceID, people)
}

// columnOpensRows says whether a page rule opens rows to whom a column names.
func columnOpensRows(app core.App, workspaceID, propertyID string) (bool, error) {
	rules := 0
	err := app.DB().Select("COUNT(*)").From("leafen_database_page_rules").
		Where(dbx.HashExp{"workspace_id": workspaceID, "property_id": propertyID}).Row(&rules)
	return rules > 0, err
}

// stepsNameByFormula says whether steps write such a column by a formula: whom
// it names is told of the run's plan alone.
func stepsNameByFormula(app core.App, workspaceID string, actions []interactiveAutomationAction) (bool, error) {
	for _, action := range actions {
		for _, change := range stepChanges(action) {
			if change.Value.Kind == "literal" {
				continue
			}
			if ruled, err := columnOpensRows(app, workspaceID, change.PropertyID); err != nil || ruled {
				return ruled, err
			}
		}
	}
	return false, nil
}

// goesToNewReaders are those of the people who are guests, each asked about
// alone as one who reads what is written, as goesToReaders asks of a page
// that one guest reads.
func goesToNewReaders(app core.App, workspaceID string, people []string) ([]outsideGoing, error) {
	guests, err := toldGuests(app, workspaceID, people)
	goings := make([]outsideGoing, 0, len(guests))
	for _, guest := range guests {
		if guest.Name+guest.Email == "" {
			// No account any more: a rule shares with none.
			continue
		}
		who := saidWhole(cmp0(guest.Name, cmp0(guest.Email, guest.ID)))
		goings = append(goings, outsideGoing{Kind: outsideTalk, Tool: goingToPage, Places: []string{cmp0(guest.Email, guest.ID)},
			Says: mcpWords{fmt.Sprintf(outsideSaysReaders[0], who), fmt.Sprintf(outsideSaysReaders[1], who)}})
	}
	return goings, err
}

// refuseRuleOpeningOutside is a rule about to share rows with people as an
// agent's call has it.
func refuseRuleOpeningOutside(app core.App, workspaceID string, people []string) error {
	if len(people) == 0 {
		return nil
	}
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings, err := goesToNewReaders(app, workspaceID, people)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}
