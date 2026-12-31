package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change of a page's content is asked about once it is settled, just before
// it is made: what a tool or a route makes of a call's words — a row's values
// by their names, a view's settings merged with those it has — is made on the
// way there, and said of the call alone it would pass unasked.

// refuseGoingOutside is refuseGraphGoingOutside of a change by these hooks,
// with the forms it shows on and the webhooks that tell a name it gives. What
// the automations it sets off send is asked about once their events are written
// (holdAutomationsSetOff), or here, where there is something to ask already, by
// the same question.
func (hooks *contentGraphMutationHooks) refuseGoingOutside(app core.App, workspaceID, pageID string, input graphMutationInput) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings := []outsideGoing{}
	if !hooks.ClosesForm {
		shown, err := formsShown(app, input.Operations)
		if err != nil {
			return err
		}
		goings = shown
	}
	readers, err := graphReaders(app, workspaceID, pageID, input.Operations)
	if err != nil {
		return err
	}
	told, err := webhooksNaming(app, workspaceID, pageID, input.Operations)
	if err != nil {
		return err
	}
	goings = slices.Concat(goings, readers, told)
	// What is copied or put back was reached where it stood.
	if !hooks.StandsAlready && !hooks.RowsComeBack && !hooks.RowsCopied {
		reached, err := graphReaches(app, workspaceID, pageID, input)
		if err != nil {
			return err
		}
		goings = append(goings, reached...)
	}
	if len(goings) == 0 {
		return nil
	}
	if !hooks.AutomationWrite && !hooks.SetsOffNoAutomations && !hooks.SuppressAutomationEvents {
		sends, err := rowsSetOffOutside(app, input.Operations)
		if err != nil {
			return err
		}
		goings = append(goings, sends...)
	}
	return goesOutside(app, goings...)
}

// refuseGraphGoingOutside is what a content change of an agent's puts on its
// page that sends outside, and those elsewhere who read what it changes.
func refuseGraphGoingOutside(app core.App, workspaceID, pageID string, input graphMutationInput, more ...outsideGoing) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	reached, err := graphReaches(app, workspaceID, pageID, input)
	if err != nil {
		return err
	}
	readers, err := graphReaders(app, workspaceID, pageID, input.Operations)
	if err != nil {
		return err
	}
	return writingGoesOutside(app, slices.Concat(reached, readers, more)...)
}

// refuseNewPageGoingOutside is what a page not made yet would have a screen
// ask by itself for its look and, a row's, its values; its body is
// refuseGraphGoingOutside's.
func refuseNewPageGoingOutside(app core.App, look notionPagePresentationRequest, values map[string]graphRowValue) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	reached := []string{}
	for _, given := range []*string{look.Icon, look.Cover} {
		if given != nil {
			reached = append(reached, addressesReached(map[string]any{"look": *given}, "")...)
		}
	}
	for _, value := range values {
		reached = append(reached, valueReaches(value)...)
	}
	goings, err := goesToReached(app, "", reached)
	if err != nil {
		return err
	}
	return writingGoesOutside(app, goings...)
}

// graphReaches is where a content change sends: a button's steps to places the
// button didn't send to before, and an address a screen reaches by itself, a
// picture's or an embed's, as whoever opens the page would send it whatever
// stands in it.
func graphReaches(app core.App, workspaceID, pageID string, input graphMutationInput) ([]outsideGoing, error) {
	goings, reached := []outsideGoing{}, []string{}
	for index, operation := range input.Operations {
		document, _, stored := buttonSlackDocument(app, pageID, index, operation)
		added, err := stepsGoingFurther(app, workspaceID, string(document), stored)
		if err != nil {
			return nil, err
		}
		goings, reached = append(goings, added...), append(reached, operationReaches(operation)...)
	}
	for _, update := range input.TextUpdates {
		reached = append(reached, addressesReached(update.Spans, "")...)
	}
	pictures, err := goesToReached(app, pageID, reached)
	return append(goings, pictures...), err
}

// operationReaches are the addresses outside one change of a page's content
// has a screen or the server ask by themselves.
func operationReaches(operation graphOperation) []string {
	reached := []string{}
	if operation.Block != nil {
		reached = append(reached, addressesReached(operation.Block.Content, operation.Block.Type)...)
	}
	if operation.Row != nil {
		for _, value := range operation.Row.Values {
			reached = append(reached, valueReaches(value)...)
		}
	}
	if operation.Property != nil && operation.Property.Type != graphValueTypeButton {
		reached = append(reached, addressesReached(operation.Property.Config, "")...)
	}
	if operation.DataSource != nil {
		reached = append(reached, addressesReached(operation.DataSource, "")...)
	}
	if operation.View != nil {
		reached = append(reached, addressesReached(operation.View.Config, "")...)
	}
	if operation.ViewUpdate != nil {
		reached = append(reached, addressesReached(operation.ViewUpdate, "")...)
	}
	return reached
}

// valueReaches is that of a row's value: a URL's own address is pressed.
func valueReaches(value graphRowValue) []string {
	if value.Type == graphValueTypeURL {
		return nil
	}
	return addressesReached(value, "")
}

// pageDatabasesReach is pageReaches of the databases on the page: their rows'
// values, their columns' and views' settings and their looks.
func pageDatabasesReach(app core.App, pageID, address, written string) (bool, error) {
	parts := []struct {
		As    string `db:"as"`
		Type  string `db:"type"`
		Part  string `db:"part"`
		Spans string `db:"spans"`
	}{}
	if err := app.DB().NewQuery(`SELECT * FROM (
			SELECT 'value' AS [[as]], [[type]], [[value]] AS [[part]], [[spans]] FROM {{leafen_database_row_values}} WHERE [[page_id]] = {:page}
			UNION ALL SELECT 'config', [[type]], [[config]], '' FROM {{leafen_database_properties}} WHERE [[page_id]] = {:page}
			UNION ALL SELECT 'config', '', [[config]], '' FROM {{leafen_database_views}} WHERE [[page_id]] = {:page}
			UNION ALL SELECT 'look', '', json_array([[icon]], [[cover]]), '' FROM {{leafen_data_sources}} WHERE [[page_id]] = {:page}
		) WHERE instr([[part]], {:plain}) > 0 OR instr([[part]], {:written}) > 0 OR instr([[spans]], {:plain}) > 0 OR instr([[spans]], {:written}) > 0`).
		Bind(dbx.Params{"page": pageID, "plain": address, "written": written}).All(&parts); err != nil {
		return false, err
	}
	return slices.ContainsFunc(parts, func(part struct {
		As    string `db:"as"`
		Type  string `db:"type"`
		Part  string `db:"part"`
		Spans string `db:"spans"`
	}) bool {
		reached := []string{}
		switch {
		case part.As == "value" && part.Type != graphValueTypeURL:
			reached = append(addressesReached(json.RawMessage(part.Part), ""), addressesReached(json.RawMessage(part.Spans), "")...)
		case part.As == "config" && part.Type != graphValueTypeButton, part.As == "look":
			reached = addressesReached(json.RawMessage(part.Part), "")
		}
		return slices.Contains(reached, address)
	}), nil
}

// graphReaders are those elsewhere who read what a content change writes: its
// page's, and those of each row it writes whose own page is open to them.
func graphReaders(app core.App, workspaceID, pageID string, operations []graphOperation) ([]outsideGoing, error) {
	rows, sources, people, within := []string{}, []string{}, []string{}, []string{}
	for _, operation := range operations {
		if operation.Row != nil {
			rows, within = append(rows, operation.Row.ID), append(within, operation.Row.DataSourceID)
			named, err := peopleRuled(app, operation.Row)
			if err != nil {
				return nil, err
			}
			people = append(people, named...)
		}
		if operation.View != nil {
			within = append(within, operation.View.DataSourceID)
		}
		if operation.ViewUpdate != nil {
			within = append(within, operation.ViewUpdate.View.DataSourceID)
		}
		// A column's name and what it offers, and the database's own, show on every row's page.
		if operation.Property != nil {
			sources = append(sources, operation.Property.DataSourceID)
		}
		if operation.DataSource != nil {
			sources = append(sources, operation.DataSource.ID)
		}
	}
	goings, err := goesToReaders(app, workspaceID, pageID, append(within, sources...)...)
	if err != nil {
		return nil, err
	}
	readers, err := rowsReaders(app, workspaceID, rows, sources)
	if err != nil {
		return nil, err
	}
	opened, err := goesToNewReaders(app, workspaceID, people)
	return slices.Concat(goings, readers, opened), err
}

// rowsReaders are those elsewhere who read the page of one of the rows, or of
// a row of one of the databases, that is open by itself, or lies under one of
// its database that is.
func rowsReaders(app core.App, workspaceID string, rows, sources []string) ([]outsideGoing, error) {
	if len(rows)+len(sources) == 0 {
		return nil, nil
	}
	open := []struct {
		ID       string `db:"id"`
		SourceID string `db:"data_source_id"`
	}{}
	params := dbx.Params{"workspace": workspaceID, "rows": listedIDs(rows), "sources": listedIDs(sources), "now": time.Now().UnixMilli()}
	if err := app.DB().NewQuery(`SELECT [[row]].[[id]], [[row]].[[data_source_id]] FROM (
			SELECT DISTINCT [[thing]] FROM (` + doorsSQL(doorScope{workspace: "{:workspace}"}, allDoors...) + `)
		) [[open]] CROSS JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[open]].[[thing]]
		WHERE [[row]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources})
			UNION SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:rows})))
		ORDER BY [[row]].[[id]]`).Bind(params).All(&open); err != nil || len(open) == 0 {
		return nil, err
	}
	pages := slices.Clone(rows)
	for _, row := range open {
		if slices.Contains(sources, row.SourceID) {
			pages = append(pages, row.ID)
		}
	}
	goings, seen := []outsideGoing{}, map[string]bool{}
	for _, pageID := range pages {
		if seen[pageID] {
			continue
		}
		seen[pageID] = true
		readers, err := goesToReaders(app, workspaceID, pageID)
		if err != nil {
			return nil, err
		}
		goings = append(goings, readers...)
	}
	return goings, nil
}
