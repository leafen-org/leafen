package app

import (
	"encoding/json"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A restored version leaves which database owns each data source as it is
// now, with the page's databases or without them: a source moved since to
// another database on the page stays there, the restore saying that
// database is left unchanged. A database the version holds that owned a source another
// database owns now shows it as a linked tab, its views of then becoming its
// own (page_history_linked_source_views.go), and the source's properties and
// rows stay as they are; a database that owns a source now that it didn't
// then keeps it, with its tabs, so it never names a source its own that it
// shows in no tab. A source no live
// database owns now — its database in the trash, or taken away by the
// restore itself — comes back to the version's database as before. Before,
// a restore with the databases gave a moved source back to the database it
// had left. A source of another database gone for good since leaves the
// version's database that also showed it, its tabs with it, as it leaves one
// that stayed on its page (database_gone_links_live.go): kept in it, the
// database couldn't stand, and came back as a block that shows none of its
// own rows. So does a source of its own deleted for good since, in its 30 days
// or after, while another of its own is left: the database came back as such
// a block, its other rows in the trash (database_half_back.go).

// keepPageHistorySourceOwners writes into the version's database blocks the
// sources each owns now, as linked members of the database owning them now
// those it owned then and doesn't, and without those gone for good, given the
// page's database blocks now and those the restore takes away. It reads the
// page's structure and writes only the version's.
func keepPageHistorySourceOwners(
	app core.App, workspaceID string, target pageHistoryMaterializedState, then map[string]structuralBlockMetadata,
	now map[string]string, away []string,
) error {
	ids := []string{}
	contents := map[string]databaseContainerBlockContent{}
	sources, links := []string{}, []string{}
	for id, entry := range then {
		if entry.Type != graphBlockTypeInlineDatabase {
			continue
		}
		encoded, err := json.Marshal(entry.Content)
		if err != nil {
			return err
		}
		content, err := parseDatabaseContainerBlockContent(encoded)
		if err != nil || content.LinkedDatabaseSource {
			continue
		}
		ids, contents[id] = append(ids, id), content
		sources = append(sources, content.ownDataSourceIDs()...)
		for _, member := range content.LinkedMembers {
			links = append(links, member.DataSourceID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	owners, err := pageHistorySourceOwnersNow(app, sources, away)
	if err != nil {
		return err
	}
	goneLinks, err := dataSourcesGoneForGood(app, workspaceID, links)
	if err != nil {
		return err
	}
	goneOwn, err := pageHistoryOwnSourcesGone(app, workspaceID, ids, sources)
	if err != nil {
		return err
	}
	changed := map[string]map[string]any{}
	for _, id := range ids {
		content := contents[id]
		own, linked := []string{}, slices.DeleteFunc(slices.Clone(content.LinkedMembers), func(member databaseContainerLinkedMember) bool {
			return goneLinks[member.DataSourceID]
		})
		for _, sourceID := range content.ownDataSourceIDs() {
			if goneOwn[sourceID] {
				continue
			}
			if holder := owners[sourceID]; holder != "" && holder != id {
				linked = append(linked, databaseContainerLinkedMember{DataSourceID: sourceID, SourceContainerID: holder})
				continue
			}
			own = append(own, sourceID)
		}
		if current, found := now[id]; found {
			if held, err := parseDatabaseContainerBlockContent(json.RawMessage(current)); err == nil && !held.LinkedDatabaseSource {
				for _, sourceID := range held.ownDataSourceIDs() {
					if !slices.Contains(own, sourceID) {
						own = append(own, sourceID)
					}
				}
			}
		}
		linked = slices.DeleteFunc(linked, func(member databaseContainerLinkedMember) bool {
			return slices.Contains(own, member.DataSourceID)
		})
		if len(own) == 0 && slices.ContainsFunc(content.ownDataSourceIDs(), func(sourceID string) bool { return goneOwn[sourceID] }) {
			// Nothing of its own is left to come back with.
			continue
		}
		if slices.Equal(own, content.ownDataSourceIDs()) && slices.Equal(linked, content.LinkedMembers) {
			continue
		}
		next := withDatabaseContainerMembers(then[id].Content, own, linked)
		viewID, err := pageHistoryLinkedSelectedView(app, id, content, own)
		if err != nil {
			return err
		}
		if pageHistoryViewOfGoneSource(target, content.ViewID, goneLinks) || pageHistoryViewOfGoneSource(target, content.ViewID, goneOwn) {
			viewID = pageHistoryFirstOwnView(target, own)
		}
		if viewID != "" {
			next["viewId"] = viewID
		}
		changed[id] = next
	}
	if len(changed) == 0 {
		return nil
	}
	target.Structural.Transact(func(transaction *crdt.Transaction) {
		metadata := transaction.GetMap(ygoBlockMetadataRoot)
		for _, id := range ids {
			if content, rewritten := changed[id]; rewritten {
				metadata.Set(transaction, id, map[string]any{
					"parentId": then[id].ParentID, "type": then[id].Type, "content": content,
				})
			}
		}
	})
	return nil
}

// pageHistoryOwnSourcesGone are those of the sources the version's databases,
// by ID, owned then that a deletion for good took from them since: gone with
// their rows, or in the 30 days it keeps them. A database itself in those 30
// days comes back with its own.
func pageHistoryOwnSourcesGone(app core.App, workspaceID string, databaseIDs, sources []string) (map[string]bool, error) {
	gone, err := dataSourcesGoneForGood(app, workspaceID, sources)
	if err != nil || len(sources) == 0 {
		return gone, err
	}
	named, err := json.Marshal(sources)
	if err != nil {
		return nil, err
	}
	databases, err := json.Marshal(databaseIDs)
	if err != nil {
		return nil, err
	}
	held := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[named]].[[value]] FROM json_each({:sources}) AS [[named]]
		WHERE ` + dataSourceHeldSQL("[[named]].[[value]]") + ` AND NOT EXISTS (
			SELECT 1 FROM {{leafen_deleted_databases}} AS [[itself]], json_each([[itself]].[[data_source_ids]]) AS [[own]]
			WHERE [[itself]].[[block_id]] IN (SELECT [[value]] FROM json_each({:databases})) AND [[own]].[[value]] = [[named]].[[value]])
	`).Bind(dbx.Params{"sources": string(named), "databases": string(databases)}).Column(&held); err != nil {
		return nil, err
	}
	for _, id := range held {
		gone[id] = true
	}
	return gone, nil
}

// pageHistorySourceOwnersNow is the database out of the trash owning each of
// the sources now, but for those the restore takes away.
func pageHistorySourceOwnersNow(app core.App, sources, away []string) (map[string]string, error) {
	owners := map[string]string{}
	if len(sources) == 0 {
		return owners, nil
	}
	listed, err := json.Marshal(sources)
	if err != nil {
		return nil, err
	}
	leaving, err := json.Marshal(append([]string{}, away...))
	if err != nil {
		return nil, err
	}
	rows := []struct {
		DataSourceID string `db:"data_source_id"`
		ContainerID  string `db:"container_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[membership]].[[data_source_id]], [[membership]].[[container_id]]
		FROM {{leafen_database_container_sources}} AS [[membership]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[membership]].[[container_id]]
		WHERE [[membership]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
			AND [[membership]].[[source_container_id]] = '' AND [[container]].[[kind]] = 'source'
			AND [[container]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:away}))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
				WHERE [[trash]].[[container_id]] = [[container]].[[id]])
		ORDER BY [[membership]].[[data_source_id]], [[membership]].[[container_id]]
	`).Bind(dbx.Params{"sources": string(listed), "away": string(leaving)}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if owners[row.DataSourceID] == "" {
			owners[row.DataSourceID] = row.ContainerID
		}
	}
	return owners, nil
}

// pageHistoryLinkedSelectedView is the view a version's database selects
// once a source it selected a view of is a linked tab of it: the copy of that
// view its restore makes when the database owning the source shows the view
// now as its own tab (pageHistoryLinkedViewID), or "" to keep the one it
// selected.
func pageHistoryLinkedSelectedView(
	app core.App, blockID string, content databaseContainerBlockContent, own []string,
) (string, error) {
	if content.ViewID == "" {
		return "", nil
	}
	view := struct {
		DataSourceID string `db:"data_source_id"`
		ContainerID  string `db:"container_id"`
	}{}
	err := app.DB().NewQuery(`SELECT [[data_source_id]], [[container_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": content.ViewID}).One(&view)
	if err != nil {
		return "", refusedUnlessStorage(nil, err)
	}
	if view.ContainerID == blockID || slices.Contains(own, view.DataSourceID) ||
		!slices.Contains(content.ownDataSourceIDs(), view.DataSourceID) {
		return "", nil
	}
	return pageHistoryLinkedViewID(blockID, content.ViewID), nil
}

// pageHistoryViewOfGoneSource is whether a view of the version is one of a
// source gone for good since.
func pageHistoryViewOfGoneSource(target pageHistoryMaterializedState, viewID string, gone map[string]bool) bool {
	for sourceID := range gone {
		if slices.ContainsFunc(target.Databases[sourceID].Views, func(view pageHistoryDatabaseView) bool { return view.ID == viewID }) {
			return true
		}
	}
	return false
}

// pageHistoryFirstOwnView is the first tab the version has of a database's
// own sources, as its tabs order them; "" for none.
func pageHistoryFirstOwnView(target pageHistoryMaterializedState, own []string) string {
	first := pageHistoryDatabaseView{}
	for _, sourceID := range own {
		for _, view := range target.Databases[sourceID].Views {
			if view.ContainerID != "" || dashboardWidgetOwner(view.Config) != "" ||
				first.ID != "" && (first.Position < view.Position || first.Position == view.Position && first.ID < view.ID) {
				continue
			}
			first = view
		}
	}
	return first.ID
}

// pageHistoryLinkedViewID names the copy a database's restore makes of one of
// its views of then that the database owning its source shows now: the same
// for the same database and view, so a restore asked again finds it made.
func pageHistoryLinkedViewID(blockID, viewID string) string {
	return derivedDatabaseEntityID("page-history-linked-view", blockID, viewID)
}
