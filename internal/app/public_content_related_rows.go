package app

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation in a public read names the pages its visitor may open by name,
// wherever the database holding them is, and says "No access" for the others,
// in a table, beside it and on a database page of its own alike. The page's
// windows carry the rows of its own databases and of those it links, so each
// window carries, besides, the rows its rows' relations name out of those,
// with their database and its properties, and those that its formulas and
// rollups read past them. Each is one the visitor may open: a page of the
// public address, or one a page it shows leads to (publicLinkedReach). They
// are followed from what the read shows, so a relation closed to visitors
// names none.

// publicRelatedRows reads the related rows of a window of a page's read.
type publicRelatedRows struct {
	app           core.App
	owner, pageID string
	authorization publicVisibilityAuthorization
	reach         *publicLinkedReach
	// holderShown says whether a page holding databases is shown.
	holderShown func(pageIDs []string) bool
	// decided are the rows the read has, or has asked for, already.
	decided map[string]bool
	// held are the databases whose rows, or whose properties, the read has.
	held map[string]bool
	// windowed says of a database whether the page's windows carry its rows.
	windowed map[string]bool
	// computed is what formulas and rollups read past a relation.
	computed *databaseComputedReach
}

// withPublicRelatedRows is a window of the page's read, as its visitor is
// shown it, with the rows its relations name.
func withPublicRelatedRows(
	app core.App, authorization publicVisibilityAuthorization, pageID string, items []graphReadItem, now time.Time,
	addressShows func(pageIDs []string) bool,
) ([]graphReadItem, error) {
	related := &publicRelatedRows{
		app: app, owner: authorization.Workspace.GetString("owner"), pageID: pageID, authorization: authorization,
		reach: newPublicLinkedReach(app, authorization, now, pageID), holderShown: publicReaderShown(app, authorization, addressShows),
		decided: map[string]bool{}, held: map[string]bool{}, windowed: map[string]bool{}, computed: newDatabaseComputedReach(),
	}
	rows := items
	for hop := 0; hop < databaseRollupReachLimit; hop++ {
		named, err := related.named(rows, hop == 0)
		if err != nil || len(named) == 0 {
			return items, err
		}
		if named, err = related.open(named); err != nil || len(named) == 0 {
			return items, err
		}
		if rows, err = related.read(named); err != nil || len(rows) == 0 {
			return items, err
		}
		// As the window's own are, by their database's rules.
		if rows, err = redactPublicGraphItems(app, authorization, pageID, rows); err != nil {
			return items, err
		}
		items = append(items, rows...)
	}
	return items, nil
}

// named are the rows that relations of the rows name and the read has not:
// of the window's own rows any relation's, of those past them the ones a
// formula or a rollup goes on through.
func (related *publicRelatedRows) named(rows []graphReadItem, own bool) ([]string, error) {
	for _, item := range rows {
		if id, _ := item.Value["id"].(string); item.Kind == graphReadKindRow {
			related.decided[id] = true
		} else if item.Kind == graphReadKindDataSource {
			related.held[id] = true
		}
	}
	named := []string{}
	for _, item := range rows {
		if item.Kind != graphReadKindRow {
			continue
		}
		values, _ := item.Value["values"].(map[string]any)
		for _, propertyID := range slices.Sorted(maps.Keys(values)) {
			value, _ := values[propertyID].(map[string]any)
			ids, _ := value["value"].([]any)
			if value["type"] != graphValueTypeRelation || len(ids) == 0 {
				continue
			}
			if own {
				if err := related.follow(mapString(item.Value, "dataSourceId")); err != nil {
					return nil, err
				}
			} else if related.computed.Targets[propertyID] == "" {
				continue
			}
			for _, entry := range ids {
				if id, _ := entry.(string); id != "" && !related.decided[id] {
					related.decided[id] = true
					named = append(named, id)
				}
			}
		}
	}
	return named, nil
}

// follow learns what the formulas and rollups of a database read past its
// relations, as far as a rollup of rollups is worked out.
func (related *publicRelatedRows) follow(sourceID string) error {
	reach := related.computed
	if sourceID == "" || reach.loaded(sourceID) {
		return nil
	}
	properties, err := loadRollupReachProperties(related.app, related.owner, sourceID)
	if err != nil {
		return err
	}
	reach.load(sourceID, properties)
	for _, property := range properties {
		if property.Type != graphValueTypeRelation {
			reach.read(sourceID, property.ID)
		}
	}
	for hop := 0; hop < databaseRollupReachLimit; hop++ {
		waiting := reach.waiting()
		read := false
		for _, next := range waiting {
			if !reach.asked(next) {
				continue
			}
			if properties, err = loadRollupReachProperties(related.app, related.owner, next); err != nil {
				return err
			}
			reach.load(next, properties)
			read = true
		}
		if !read {
			break
		}
	}
	return nil
}

// open are the rows among those named that the visitor may open and the
// page's windows don't carry.
func (related *publicRelatedRows) open(ids []string) ([]string, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		HolderID     string `db:"holder_id"`
		// Shown is whether the address shows it, Published whether any does.
		Shown     bool `db:"shown"`
		Published bool `db:"published"`
	}{}
	if err := related.app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[data_source_id]], [[row]].[[page_id]] AS [[holder_id]],
			EXISTS (SELECT 1 FROM {{leafen_public_share_graph_memberships}} [[member]]
				WHERE [[member]].[[share_link_id]] = {:linkId} AND [[member]].[[page_id]] = [[row]].[[id]]
					AND [[member]].[[root_page_id]] = {:rootPageId} AND [[member]].[[source_revision]] = {:sourceRevision}
					AND [[member]].[[state]] = 'complete' AND ` + publicRootShownSQL("[[member]]") + `) AS [[shown]],
			EXISTS (SELECT 1 FROM {{leafen_public_share_graph_memberships}} [[member]]
				WHERE [[member]].[[page_id]] = [[row]].[[id]]) AS [[published]]
		FROM json_each({:ids}) AS [[named]]
		CROSS JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[named]].[[value]]
		WHERE +[[row]].[[owner]] = {:owner} AND +[[row]].[[workspace_id]] = {:workspaceId}
			AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + ` AND ` + databaseSourceShownSQL("[[row]].[[data_source_id]]") + `
			AND ` + pageOutOfTrashPathSQL("[[row]].[[page_id]]") + `
		ORDER BY [[named]].[[key]]
	`).Bind(dbx.Params{
		"ids": string(encoded), "owner": related.owner, "workspaceId": related.authorization.WorkspaceID,
		"linkId": related.authorization.AuthorityID, "rootPageId": related.authorization.RootPageID,
		"rootContainerId": related.authorization.RootContainerID, "sourceRevision": related.authorization.SourceRevision,
	}).All(&rows); err != nil {
		return nil, err
	}
	viewer := related.authorization.ViewerID != ""
	opened := []string{}
	for _, row := range rows {
		carried, err := related.carried(row.DataSourceID, row.HolderID)
		if err != nil {
			return nil, err
		}
		// A database published alone is the one its page's windows carry.
		if related.authorization.databasesAlone(related.pageID) != nil && !row.Shown {
			carried = false
		}
		if carried || !viewer && !row.Shown && !row.Published {
			continue
		}
		shown := !viewer && row.Shown
		if !shown {
			if shown, err = related.reach.reachable(row.ID); err != nil {
				return nil, err
			}
		}
		if shown {
			opened = append(opened, row.ID)
		}
	}
	return opened, nil
}

// carried is whether the page's own windows carry a database's rows: one on
// the page, or one it links whose page the visitor is shown.
func (related *publicRelatedRows) carried(sourceID, holderID string) (bool, error) {
	if carried, known := related.windowed[sourceID]; known {
		return carried, nil
	}
	carried := holderID == related.pageID
	if !carried {
		if err := related.app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}}
				WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[data_source_id]] = {:sourceId})
		`).Bind(dbx.Params{"owner": related.owner, "pageId": related.pageID, "sourceId": sourceID}).Row(&carried); err != nil {
			return false, err
		}
		carried = carried && related.holderShown([]string{holderID})
	}
	related.windowed[sourceID] = carried
	return carried, nil
}

// read is the rows, with the databases they are of and their properties where
// the read hasn't those yet.
func (related *publicRelatedRows) read(ids []string) ([]graphReadItem, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	stored := []storedGraphReadItem{}
	if err := related.app.DB().NewQuery(`
		SELECT 'row' AS [[kind]], [[named]].[[key]] AS [[sort_key]], ` + graphRowPayloadColumn + ` AS [[payload]]
		` + graphRowPayloadFrom + `
		JOIN json_each({:ids}) AS [[named]] ON [[named]].[[value]] = [[row]].[[id]]
		WHERE [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND +[[row]].[[owner]] = {:owner}
		ORDER BY [[named]].[[key]]
	`).Bind(dbx.Params{"ids": string(encoded), "owner": related.owner}).All(&stored); err != nil {
		return nil, err
	}
	rows, err := graphReadItemsWithRowValues(related.app, related.owner, stored)
	if err != nil {
		return nil, err
	}
	items := []graphReadItem{}
	for _, row := range rows {
		sourceID := mapString(row.Value, "dataSourceId")
		if related.held[sourceID] {
			continue
		}
		related.held[sourceID] = true
		schema, err := loadPublicDatabaseSchemaItems(related.app, related.owner, sourceID)
		if err != nil {
			return nil, err
		}
		items = append(items, schema...)
	}
	return append(items, rows...), nil
}
