package app

import (
	"encoding/json"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The databases of a bundle's staged workspace, in the 2022-06-28 shapes the
// migration engine asks in (notion_bundle_transport.go): a database of one
// data source is that source with the database's own ID and place, one of
// several is refused, as that version does, so the engine reads it through
// its sources (databaseOfSources), and the search's top results are the
// workspace's top pages and its top databases, a wiki among them.

// notionBundleDatabase reads a database and its data sources' IDs in the
// version Leafen serves, or gives the answer that says why it can't.
func notionBundleDatabase(request *http.Request, databaseID string) (
	database map[string]any, sources []string, status int, header http.Header, answer []byte, err error,
) {
	status, header, answer, err = notionBundleCall(request, http.MethodGet, "/v1/databases/"+databaseID, "", nil)
	if err != nil || status >= 300 {
		return nil, nil, status, header, answer, err
	}
	database = map[string]any{}
	if err := json.Unmarshal(answer, &database); err != nil {
		return nil, nil, 0, nil, nil, err
	}
	listed, _ := database["data_sources"].([]any)
	for _, entry := range listed {
		source, _ := entry.(map[string]any)
		if id, _ := source["id"].(string); id != "" {
			sources = append(sources, id)
		}
	}
	return database, sources, status, nil, nil, nil
}

// notionBundleFirstSource is a database's first data source, or the answer
// that says why there is none.
func notionBundleFirstSource(request *http.Request, databaseID string) (string, int, http.Header, []byte, error) {
	_, sources, status, header, answer, err := notionBundleDatabase(request, databaseID)
	if err != nil || status >= 300 {
		return "", status, header, answer, err
	}
	if len(sources) == 0 {
		return "", http.StatusNotFound, nil,
			[]byte(`{"object":"error","status":404,"code":"object_not_found","message":"The database has no data source."}`), nil
	}
	return sources[0], 0, nil, nil, nil
}

// notionBundleLegacyDatabase is a database as Notion gave it in 2022: the
// database with its data source's properties. One of several data sources is
// refused, as that version refuses it: given with its first source's
// properties, the engine took it for a database of one and left the others'
// properties and pages in the bundle. So is a linked one, which has none of
// its own: the engine then reads whether it stands on a page of its own
// (notion_import_linked_full_page.go).
func notionBundleLegacyDatabase(request *http.Request, databaseID string) (int, http.Header, []byte, error) {
	database, sources, status, header, answer, err := notionBundleDatabase(request, databaseID)
	if err != nil || status >= 300 {
		return status, header, answer, err
	}
	if len(sources) != 1 {
		refusal, err := json.Marshal(map[string]any{
			"object": "error", "status": http.StatusBadRequest, "code": notionErrorValidation, "message": notionSeveralSourcesWords,
		})
		return http.StatusBadRequest, nil, refusal, err
	}
	status, header, sourceAnswer, err := notionBundleCall(request, http.MethodGet, "/v1/data_sources/"+sources[0], "", nil)
	if err != nil || status >= 300 {
		return status, header, sourceAnswer, err
	}
	dataSource := map[string]any{}
	if err := json.Unmarshal(sourceAnswer, &dataSource); err != nil {
		return 0, nil, nil, err
	}
	database["object"] = "database"
	database["properties"] = dataSource["properties"]
	delete(database, "data_sources")
	encoded, err := json.Marshal(notionBundleLegacyValue(database))
	if err != nil {
		return 0, nil, nil, err
	}
	return http.StatusOK, nil, encoded, nil
}

// notionBundleTopResults keeps the search results at a workspace's top: its
// pages, and its databases, each under its own ID and name, which the search
// gives as their data sources. The staged workspace's People, which every
// workspace has from its making (people_database.go), is none of the bundle's.
func (ids notionBundleIDs) topResults(request *http.Request, asked, answer []byte) ([]byte, error) {
	page := map[string]any{}
	if json.Unmarshal(answer, &page) != nil {
		return answer, nil
	}
	people, hasPeople, err := loadPeopleDatabase(ids.app, ids.stagingID)
	if err != nil {
		return nil, err
	}
	results, _ := page["results"].([]any)
	kept, given := []any{}, map[string]bool{}
	for _, result := range results {
		object, _ := result.(map[string]any)
		switch object["object"] {
		case "page":
			if notionBundleAtTop(object["parent"]) {
				kept = append(kept, object)
			}
		case "data_source":
			parent, _ := object["parent"].(map[string]any)
			databaseID := mapString(parent, "database_id")
			if databaseID == "" || given[databaseID] || !notionBundleAtTop(object["database_parent"]) {
				continue
			}
			given[databaseID] = true
			if hasPeople {
				source, err := resolveNotionObjectIdentity(ids.app, notionObjectIdentityDataSource, mapString(object, "id"))
				if storageFailure(err) {
					return nil, err
				}
				if err == nil && source.InternalID == people.DataSourceID {
					continue
				}
			}
			database, _, status, _, _, err := notionBundleDatabase(request, databaseID)
			if err != nil {
				return nil, err
			}
			// One gone since the search is no root.
			if status >= 300 {
				continue
			}
			delete(database, "data_sources")
			// The results go by when each was last changed, the data source's here.
			database["last_edited_time"] = object["last_edited_time"]
			kept = append(kept, database)
		}
	}
	search := struct {
		Query       string `json:"query"`
		StartCursor string `json:"start_cursor"`
	}{}
	if json.Unmarshal(asked, &search) == nil && search.Query == "" && search.StartCursor == "" {
		linked, err := ids.topLinkedDatabases(request)
		if err != nil {
			return nil, err
		}
		kept = append(linked, kept...)
	}
	page["results"] = kept
	return json.Marshal(page)
}

// topLinkedDatabases are the workspace's top pages that show another
// database's pages through views of their own, a Sprint board among them.
// They have no data source for the search to give and are no plain page, so
// the search's first results take them along.
func (ids notionBundleIDs) topLinkedDatabases(request *http.Request) ([]any, error) {
	given, linked := []any{}, []string{}
	if err := ids.app.DB().NewQuery(`
		SELECT [[container]].[[id]] FROM {{leafen_pages}} AS [[page]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[page_id]] = [[page]].[[id]] AND [[container]].[[kind]] = 'linked'
		WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[parent_id]] = '' AND [[page]].[[data_source_id]] = ''
			AND [[page]].[[kind]] = 'database' AND [[page]].[[in_trash]] = FALSE AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_containers}} AS [[own]] WHERE [[own]].[[page_id]] = [[page]].[[id]] AND [[own]].[[kind]] = 'source')
		ORDER BY [[page]].[[position]], [[page]].[[id]]
	`).Bind(dbx.Params{"workspace": ids.stagingID}).Column(&linked); err != nil {
		return nil, err
	}
	for _, containerID := range linked {
		public, err := ensureNotionObjectIdentity(ids.app, notionObjectIdentityDatabase, ids.stagingID, containerID)
		if err != nil {
			return nil, err
		}
		database, _, status, _, _, err := notionBundleDatabase(request, public)
		if err != nil {
			return nil, err
		}
		if status < 300 && notionBundleAtTop(database["parent"]) {
			delete(database, "data_sources")
			given = append(given, database)
		}
	}
	return given, nil
}

// notionBundleAtTop is whether a parent is the workspace itself.
func notionBundleAtTop(parent any) bool {
	place, _ := parent.(map[string]any)
	return place["type"] == "workspace"
}
