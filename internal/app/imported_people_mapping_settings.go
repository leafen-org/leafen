package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a page's databases and buttons keep of people beside their rows'
// values: their properties' settings, their views', their names and
// descriptions; what is kept apart from the page's body is read by
// people_named_apart.go. A person paired after the move is theirs in all of
// them, as one paired before it is (workspace_import_archive_named.go).

// namedPeopleSettingOperations point what a page's databases keep of people
// at who they are here.
func namedPeopleSettingOperations(app core.App, pageID string, people peopleNamedHere, waiting peopleRuleWaiting) ([]graphOperation, error) {
	operations := []graphOperation{}
	for _, read := range []func(core.App, string, peopleNamedHere, peopleRuleWaiting) ([]graphOperation, error){
		namedPeopleDataSourceOperations, namedPeoplePropertyOperations, namedPeopleViewOperations,
	} {
		read, err := read(app, pageID, people, waiting)
		if err != nil {
			return nil, err
		}
		operations = append(operations, read...)
	}
	return operations, nil
}

func namedPeopleDataSourceOperations(app core.App, pageID string, people peopleNamedHere, _ peopleRuleWaiting) ([]graphOperation, error) {
	sources := []struct {
		ID               string `db:"id"`
		Title            string `db:"title"`
		TitleSpans       string `db:"title_spans"`
		Description      string `db:"description"`
		DescriptionSpans string `db:"description_spans"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[title]], [[title_spans]], [[description]], [[description_spans]] FROM {{leafen_data_sources}}
		WHERE [[page_id]] = {:pageId} AND (` + people.markedSQL("[[title_spans]]") + ` OR ` + people.markedSQL("[[description_spans]]") + `) ORDER BY [[id]]
	`).Bind(dbx.Params{"pageId": pageID}).All(&sources); err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, source := range sources {
		change := &graphDataSource{ID: source.ID, PageID: pageID, Title: source.Title, TitleOmitted: true}
		titled, err := people.spans(source.TitleSpans)
		if err != nil {
			return nil, err
		}
		if titled != nil {
			change.TitleOmitted, change.TitleSpans = false, titled
		}
		described, err := people.spans(source.DescriptionSpans)
		if err != nil {
			return nil, err
		}
		if described != nil {
			change.Description, change.DescriptionSpans = &source.Description, described
		}
		if titled != nil || described != nil {
			operations = append(operations, graphOperation{Kind: graphOperationKindUpsertDataSource, DataSource: change})
		}
	}
	return operations, nil
}

// spans are stored rich text with the people it mentions the ones here, or
// nil when it mentions none of them.
func (people peopleNamedHere) spans(raw string) ([]graphTextSpan, error) {
	if raw == "" {
		return nil, nil
	}
	written, err := people.stored("", raw, true)
	if err != nil || written == "" {
		return nil, err
	}
	spans := []graphTextSpan{}
	return spans, json.Unmarshal([]byte(written), &spans)
}

func namedPeoplePropertyOperations(app core.App, pageID string, people peopleNamedHere, waiting peopleRuleWaiting) ([]graphOperation, error) {
	properties := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Type         string `db:"type"`
		Name         string `db:"name"`
		Position     string `db:"position"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[data_source_id]], [[property]].[[type]], [[property]].[[name]],
			[[property]].[[position]], [[property]].[[config]]
		FROM {{leafen_database_properties}} [[property]]
		WHERE [[property]].[[owner]] = (SELECT [[page]].[[owner]] FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:pageId})
			AND [[property]].[[page_id]] = {:pageId} AND ` + people.markedSQL("[[property]].[[config]]") + `
		ORDER BY [[property]].[[id]]
	`).Bind(dbx.Params{"pageId": pageID}).All(&properties); err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, property := range properties {
		config, err := waiting.inText(people, property.DataSourceID+property.Config).stored("", property.Config, false)
		if err != nil {
			return nil, err
		}
		if config == "" {
			continue
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: property.ID, DataSourceID: property.DataSourceID, Type: property.Type, Name: property.Name,
			Position: property.Position, Config: json.RawMessage(config),
		}})
	}
	return operations, nil
}

// namedPeopleViewOperations point the people the views on a page filter on,
// or group, order and hide their rows by, at who they are here, so a view
// keeps finding the rows whose values were given them.
func namedPeopleViewOperations(app core.App, pageID string, people peopleNamedHere, waiting peopleRuleWaiting) ([]graphOperation, error) {
	views := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		ContainerID  string `db:"container_id"`
		Type         string `db:"type"`
		Name         string `db:"name"`
		Position     string `db:"position"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[data_source_id]],[[container_id]],[[type]],[[name]],[[position]],[[config]]
		FROM {{leafen_database_views}}
		WHERE [[page_id]]={:pageId} AND ` + people.markedSQL("[[config]]") + ` ORDER BY [[id]]
	`).Bind(dbx.Params{"pageId": pageID}).All(&views); err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, view := range views {
		config, err := waiting.inText(people, view.DataSourceID+view.Config).stored("", view.Config, false)
		if err != nil {
			return nil, err
		}
		if config == "" {
			continue
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: view.ID, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type,
			Name: view.Name, Position: view.Position, Config: json.RawMessage(config),
		}})
	}
	return operations, nil
}

// namedPeopleBlockOperations point the people each block of a page names in
// what it keeps — a caption's or a table cell's mentions, a button's steps, a
// to-do's assignees — at who they are here, and name those blocks; those
// among the IDs given alone, unless they are nil.
func namedPeopleBlockOperations(
	app core.App, pageID string, people peopleNamedHere, waiting peopleRuleWaiting, among []string,
) ([]graphOperation, []string, error) {
	blocks, params := []storedNotionBlock{}, dbx.Params{"pageId": pageID}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[parent_id]],[[position]],[[type]],[[content]] FROM {{leafen_blocks}}
		WHERE [[page_id]]={:pageId} AND ` + people.markedSQL("[[content]]") + amongSQL("[[id]]", among, params) + ` ORDER BY [[id]]
	`).Bind(params).All(&blocks); err != nil {
		return nil, nil, err
	}
	operations := []graphOperation{}
	blockIDs := []string{}
	for _, block := range blocks {
		content, err := waiting.inText(people, block.Content).stored("", block.Content, false)
		if err != nil {
			return nil, nil, err
		}
		if content == "" {
			continue
		}
		var parentID *string
		if block.ParentID != "" {
			parent := block.ParentID
			parentID = &parent
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: block.ID, ParentID: parentID, Position: block.Position, Type: block.Type, Content: json.RawMessage(content),
		}})
		blockIDs = append(blockIDs, block.ID)
	}
	return operations, blockIDs, nil
}
