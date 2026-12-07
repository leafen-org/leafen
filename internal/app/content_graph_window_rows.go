package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// readRows reads the rows of each source the page shows, source by source:
// its own databases' (the sources its rows are of, found from the index a
// source at a time) and the linked and related sources on other pages, each
// from the rows of its page. A row lives on its source's page.
func (window *graphWindowRead) readRows(keys []string, externalPage func(string) string, linkedDataSources string) error {
	sources := []struct {
		SourceID string `db:"source_id"`
		PageID   string `db:"page_id"`
	}{}
	if err := window.app.DB().NewQuery(fmt.Sprintf(`
		WITH RECURSIVE [[own]]([[source_id]]) AS (
			SELECT MIN([[data_source_id]]) FROM {{leafen_database_rows}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
			UNION ALL
			SELECT (
				SELECT MIN([[data_source_id]]) FROM {{leafen_database_rows}}
				WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[data_source_id]] > [[own]].[[source_id]]
			) FROM [[own]] WHERE [[own]].[[source_id]] IS NOT NULL
		)
		SELECT [[own]].[[source_id]], {:pageId} AS [[page_id]] FROM [[own]]
		WHERE [[own]].[[source_id]] IS NOT NULL AND %s AND %s
		UNION
		SELECT [[source]].[[id]], [[source]].[[page_id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[owner]] = {:owner} AND %s AND [[source]].[[id]] IN (%s) AND %s AND %s
		ORDER BY 1, 2
	`, window.trashed.sourceShownSQL("[[own]].[[source_id]]"), window.only.sources("[[own]].[[source_id]]"),
		externalPage("[[source]]"), linkedDataSources,
		window.trashed.sourceShownSQL("[[source]].[[id]]"), window.only.sources("[[source]].[[id]]"))).Bind(window.params).All(&sources); err != nil {
		return err
	}
	for index, source := range sources {
		if window.room <= 0 {
			return nil
		}
		// A source is read once, from its own page.
		if index > 0 && sources[index-1].SourceID == source.SourceID {
			continue
		}
		var after []string
		if keys != nil {
			if source.SourceID < keys[0] {
				continue
			}
			if source.SourceID == keys[0] {
				after = keys[1:]
			}
		}
		more := dbx.Params{"sourcePageId": source.PageID, "sourceId": source.SourceID}
		if err := window.read(graphWindowRows, graphReadKindRow, `
			SELECT [[row]].[[data_source_id]] AS [[k1]], [[row]].[[position]] AS [[k2]], [[row]].[[id]] AS [[k3]],
				`+graphRowPayloadColumn+` AS [[payload]]
			`+graphRowPayloadFrom+`
			WHERE [[row]].[[owner]] = {:owner} AND [[row]].[[page_id]] = {:sourcePageId}
				AND [[row]].[[data_source_id]] = {:sourceId}`+window.onlyRowsSQL(more)+`
				AND `+databaseRowNotTrashedSQL("[[row]].[[id]]")+` AND /*after*/
			ORDER BY [[row]].[[position]], [[row]].[[id]]
			LIMIT {:limit}
		`, []string{"[[row]].[[position]]", "[[row]].[[id]]"}, after, more); err != nil {
			return err
		}
	}
	return nil
}

// A reader a page is closed to reads the databases of it shared with them
// alone (database_share_access.go): its graph carries those databases' blocks,
// containers, the sources and views they show, those sources' properties and
// rows, and nothing else of the page — no other block, and not its text.

// graphOnlyDatabases are the databases of a page a read carries alone; none
// for a read of the page whole.
type graphOnlyDatabases struct{ placeholders string }

// onlyDatabases binds the databases the read carries alone.
func (scope linkedDatabaseReadScope) onlyDatabases(params dbx.Params) graphOnlyDatabases {
	names := make([]string, 0, len(scope.only))
	for index, containerID := range scope.only {
		key := fmt.Sprintf("onlyDatabase%d", index)
		params[key] = containerID
		names = append(names, "{:"+key+"}")
	}
	return graphOnlyDatabases{placeholders: strings.Join(names, ", ")}
}

func (only graphOnlyDatabases) any() bool { return only.placeholders != "" }

// containers holds for the databases themselves: a container's ID, its
// block's.
func (only graphOnlyDatabases) containers(expression string) string {
	if !only.any() {
		return "1"
	}
	return expression + " IN (" + only.placeholders + ")"
}

// sources holds for the sources the databases show, their own and linked.
func (only graphOnlyDatabases) sources(expression string) string {
	if !only.any() {
		return "1"
	}
	return expression + ` IN (SELECT [[only_source]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[only_source]]
		WHERE [[only_source]].[[container_id]] IN (` + only.placeholders + `))`
}

// views holds for the views the databases show.
func (only graphOnlyDatabases) views(expression string) string {
	if !only.any() {
		return "1"
	}
	return expression + ` IN (SELECT [[only_view]].[[view_id]] FROM {{leafen_database_container_views}} [[only_view]]
		WHERE [[only_view]].[[container_id]] IN (` + only.placeholders + `))`
}
