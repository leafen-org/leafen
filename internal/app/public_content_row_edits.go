package app

import (
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// When a database page was last edited, and by whom, is told of every value
// written in it, those kept from the visitor too: they learned when one had
// changed, though never what it says. In a database that keeps a property
// from them (public_content_property_access.go) neither goes out — in the
// page's row, its own page or a site's search — but where a property they
// are shown says it: "Last edited time", "Last edited by". A database that
// keeps nothing from them tells its edits as it always did.

// publicRowEdits is what a visitor is told of the last edit of the pages of
// a database that keeps a property from them.
type publicRowEdits struct{ Time, Editor bool }

// loadPublicRowEdits is, for each of the data sources that keeps a property
// from the visitor, what they are told of its pages' last edits. rowIDs are
// the read's own pages, which a view link's maker may have by themselves.
func loadPublicRowEdits(
	app core.App, authorization publicVisibilityAuthorization, sources, rowIDs []string,
) (map[string]publicRowEdits, error) {
	kept, closed := map[string]publicRowEdits{}, map[string]bool{}
	if len(sources) == 0 {
		return kept, nil
	}
	readers := []string{""}
	if authorization.ViewerID != "" {
		readers = append(readers, authorization.ViewerID)
	}
	for _, readerID := range readers {
		reader, err := newDatabasePropertyAccessReaderOfRows(app, readerID, sources, rowIDs)
		if err != nil || reader == nil {
			return kept, err
		}
		for _, source := range sources {
			for property := range reader.rules[source] {
				level, err := reader.level(source, property, nil)
				if err != nil {
					return nil, err
				}
				if !propertyAccessShowsValues(level) {
					kept[source], closed[property] = publicRowEdits{}, true
				}
			}
		}
	}
	if len(kept) == 0 {
		return kept, nil
	}
	keeping := make([]any, 0, len(kept))
	for source := range kept {
		keeping = append(keeping, source)
	}
	telling := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Type         string `db:"type"`
	}{}
	if err := app.DB().Select("id", "data_source_id", "type").From("leafen_database_properties").
		Where(dbx.In("data_source_id", keeping...)).
		AndWhere(dbx.In("type", "last_edited_time", "last_edited_by")).
		AndWhere(dbx.NewExp(databasePropertyNotTrashedSQL("{{leafen_database_properties}}.[[id]]"))).
		All(&telling); err != nil {
		return nil, err
	}
	for _, property := range telling {
		if closed[property.ID] {
			continue
		}
		told := kept[property.DataSourceID]
		told.Time = told.Time || property.Type == "last_edited_time"
		told.Editor = told.Editor || property.Type == "last_edited_by"
		kept[property.DataSourceID] = told
	}
	return kept, nil
}

// withoutKeptRowEdits takes the last edits the visitor isn't told of out of
// a public read's rows, and says them for the page read itself, a database's.
func withoutKeptRowEdits(
	app core.App, authorization publicVisibilityAuthorization, page *core.Record, items []graphReadItem,
) (told func(*pageResponse), err error) {
	sources, seen, rowIDs := []string{}, map[string]bool{"": true}, []string{}
	add := func(source string) {
		if !seen[source] {
			seen[source] = true
			sources = append(sources, source)
		}
	}
	own := page.GetString("data_source_id")
	add(own)
	for _, item := range items {
		if item.Kind != graphReadKindRow {
			continue
		}
		source, _ := item.Value["dataSourceId"].(string)
		add(source)
		if id, _ := item.Value["id"].(string); id != "" {
			rowIDs = append(rowIDs, id)
		}
	}
	kept, err := loadPublicRowEdits(app, authorization, sources, rowIDs)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		source, _ := item.Value["dataSourceId"].(string)
		edits, keeps := kept[source]
		if item.Kind != graphReadKindRow || !keeps {
			continue
		}
		if !edits.Time {
			delete(item.Value, "updatedAt")
		}
		if !edits.Editor {
			delete(item.Value, "lastEditedBy")
		}
	}
	return func(response *pageResponse) {
		edits, keeps := kept[own]
		if !keeps {
			return
		}
		if !edits.Time {
			// How many changes it has had counts them too.
			response.UpdatedAt, response.AuthorityRevision = "", 0
		}
		if !edits.Editor {
			response.LastEditedBy, response.ImportedLastEditedBy = "", ""
		}
	}, nil
}

// loadPublicSiteRowEdits is loadPublicRowEdits for every database of the
// site's workspace that has a property rule, for its search.
func loadPublicSiteRowEdits(app core.App, authorization publicVisibilityAuthorization) (map[string]publicRowEdits, error) {
	sources := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[data_source_id]] FROM {{leafen_database_property_access}}
		WHERE [[workspace_id]] = {:workspaceId} ORDER BY [[data_source_id]]`).
		Bind(dbx.Params{"workspaceId": authorization.WorkspaceID}).Column(&sources); err != nil {
		return nil, err
	}
	return loadPublicRowEdits(app, authorization, sources, nil)
}

// publicSiteSearchEditedSQL is when a page the search sorts by its last edit
// was last edited, as the visitor is told: one whose database keeps that
// stands by when it was made. It binds the databases that do to params.
func publicSiteSearchEditedSQL(kept map[string]publicRowEdits, params dbx.Params) string {
	names := []string{}
	for source, edits := range kept {
		if !edits.Time {
			name := "keepingSource" + strconv.Itoa(len(names))
			params[name] = source
			names = append(names, "{:"+name+"}")
		}
	}
	if len(names) == 0 {
		return "[[page]].[[updated]]"
	}
	return "CASE WHEN [[page]].[[data_source_id]] IN (" + strings.Join(names, ", ") + ") THEN [[page]].[[created]] ELSE [[page]].[[updated]] END"
}
