package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// readRows reads the rows of each source the page shows, source by source:
// its own databases' (the sources its rows are of, found from the index a
// source at a time) and the linked and related sources on other pages, each
// from the rows of its page. A row lives on its source's page, or for one held
// apart on either of the two its parts stand on (undo_hold_apart.go).
func (window *graphWindowRead) readRows(keys []string, held heldDatabasesRead, externalSource, linkedDataSources string) error {
	sources := []struct {
		SourceID string `db:"source_id"`
		PageID   string `db:"page_id"`
	}{}
	pageID, _ := window.params["pageId"].(string)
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
		WHERE [[own]].[[source_id]] IS NOT NULL AND NOT %s AND %s AND %s
		UNION
		SELECT [[source]].[[id]], %s FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[owner]] = {:owner} AND (%s AND [[source]].[[id]] IN (%s) OR %s) AND %s AND %s
		ORDER BY 1, 2
	`, held.awaySQL("[[own]].[[source_id]]", pageID), window.trashed.sourceShownSQL("[[own]].[[source_id]]"), window.only.sources("[[own]].[[source_id]]"),
		held.pageSQL("[[source]]", "[[id]]", ""), externalSource, linkedDataSources, held.hereSQL("[[source]].[[id]]", pageID),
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
		more := dbx.Params{"sourceId": source.SourceID}
		only := window.onlyRowsSQL(more) + window.rowsAloneSQL(source.SourceID, more)
		// Each page's rows are read in order from the index, two pages' merged.
		pages := []string{}
		for index, pageID := range held.partPages(source.SourceID, source.PageID) {
			page := fmt.Sprintf("sourcePageId%d", index)
			more[page] = pageID
			pages = append(pages, `
			SELECT [[row]].[[data_source_id]] AS [[k1]], [[row]].[[position]] AS [[k2]], [[row]].[[id]] AS [[k3]],
				`+graphRowPayloadColumn+` AS [[payload]]
			`+graphRowPayloadFrom+`
			WHERE [[row]].[[owner]] = {:owner} AND [[row]].[[page_id]] = {:`+page+`}
				AND [[row]].[[data_source_id]] = {:sourceId}`+only+`
				AND `+databaseRowNotTrashedSQL("[[row]].[[id]]")+` AND /*after*/`)
		}
		if err := window.read(graphWindowRows, graphReadKindRow, strings.Join(pages, `
			UNION ALL`)+`
			ORDER BY [[k2]], [[k3]]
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
