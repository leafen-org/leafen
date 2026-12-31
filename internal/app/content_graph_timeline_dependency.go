package app

import (
	"fmt"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Timeline views follow their source's dependency setting. This read-only
// projection is shared by normal, linked and public graph reads. Its bounded
// source set comes from the already authorized graph window, including windows
// with no rows; it adds neither another settings owner nor one query per view.
// It is read by the sources' IDs (+owner): by their owner it read all of theirs.
// The source itself says it too, whatever its views are: a view a screen has
// just made or turned into a timeline has only its source to go by until the
// page is read again, and one linked on another page is not read again then.
func projectTimelineDependencies(app core.App, owner string, items []graphReadItem) error {
	sourceIDs := map[string]struct{}{}
	for _, item := range items {
		if item.Kind == graphReadKindView || item.Kind == graphReadKindDataSource {
			delete(item.Value, "timelineDependency")
		}
		if id := timelineDependencySource(item); id != "" {
			sourceIDs[id] = struct{}{}
		}
	}
	if len(sourceIDs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(sourceIDs))
	for id := range sourceIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	params := dbx.Params{"owner": owner}
	placeholders := make([]string, len(ids))
	for index, id := range ids {
		key := fmt.Sprintf("timelineSource%d", index)
		params[key] = id
		placeholders[index] = "{:" + key + "}"
	}
	rows := []struct {
		DataSourceID          string `db:"data_source_id"`
		Enabled               bool   `db:"enabled"`
		PredecessorPropertyID string `db:"predecessor_property_id"`
		Revision              int    `db:"revision"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[source]].[[id]] AS [[data_source_id]],
			CASE WHEN json_type([[features]].[[dependencies_json]], '$.enabled') IS NOT NULL
				THEN COALESCE(json_extract([[features]].[[dependencies_json]], '$.enabled'), 0) = 1
				ELSE [[binding]].[[revision]] IS NOT NULL END AS [[enabled]],
			COALESCE([[binding]].[[predecessor_property_id]], '') AS [[predecessor_property_id]],
			COALESCE([[binding]].[[revision]], 0) AS [[revision]]
		FROM {{leafen_data_sources}} AS [[source]]
		LEFT JOIN {{leafen_database_dependency_bindings}} AS [[binding]]
			ON [[binding]].[[data_source_id]] = [[source]].[[id]]
			AND [[binding]].[[owner]] = [[source]].[[owner]] AND [[binding]].[[page_id]] IN (SELECT [[source]].[[page_id]] UNION ` + heldDatabaseBothPagesSQL("[[source]].[[id]]") + `)
		LEFT JOIN {{leafen_database_task_features}} AS [[features]]
			ON [[features]].[[data_source_id]] = [[source]].[[id]]
			AND [[features]].[[owner]] = [[source]].[[owner]] AND [[features]].[[page_id]] IN (SELECT [[source]].[[page_id]] UNION ` + heldDatabaseBothPagesSQL("[[source]].[[id]]") + `)
		WHERE +[[source]].[[owner]] = {:owner} AND [[source]].[[id]] IN (` + strings.Join(placeholders, ",") + `)
			AND ([[binding]].[[revision]] IS NOT NULL OR json_type([[features]].[[dependencies_json]], '$.enabled') IS NOT NULL)
	`).Bind(params).All(&rows)
	if err != nil {
		return err
	}
	bySource := map[string]graphTimelineDependency{}
	for _, row := range rows {
		bySource[row.DataSourceID] = graphTimelineDependency{
			Enabled: row.Enabled, PredecessorPropertyID: row.PredecessorPropertyID, Revision: row.Revision,
		}
	}
	for _, item := range items {
		if dependency, exists := bySource[timelineDependencySource(item)]; exists {
			item.Value["timelineDependency"] = dependency
		}
	}
	return nil
}

// timelineDependencySource is the data source whose dependency setting an item
// read says, or none: a data source's own, and a timeline's.
func timelineDependencySource(item graphReadItem) string {
	key := "id"
	switch {
	case item.Kind == graphReadKindDataSource:
	case item.Kind == graphReadKindView && item.Value["type"] == graphViewTypeTimeline:
		key = "dataSourceId"
	default:
		return ""
	}
	id, _ := item.Value[key].(string)
	return id
}
