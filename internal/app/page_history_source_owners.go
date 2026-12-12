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
// had left.

// keepPageHistorySourceOwners writes into the version's database blocks the
// sources each owns now, as linked members of the database owning them now
// those it owned then and doesn't, given the page's database blocks now and
// those the restore takes away. It reads the page's structure and writes
// only the version's.
func keepPageHistorySourceOwners(
	app core.App, target pageHistoryMaterializedState, then map[string]structuralBlockMetadata,
	now map[string]string, away []string,
) error {
	ids := []string{}
	contents := map[string]databaseContainerBlockContent{}
	sources := []string{}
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
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	owners, err := pageHistorySourceOwnersNow(app, sources, away)
	if err != nil {
		return err
	}
	changed := map[string]map[string]any{}
	for _, id := range ids {
		content := contents[id]
		own, linked := []string{}, slices.Clone(content.LinkedMembers)
		for _, sourceID := range content.ownDataSourceIDs() {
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
		if slices.Equal(own, content.ownDataSourceIDs()) && slices.Equal(linked, content.LinkedMembers) {
			continue
		}
		next := withDatabaseContainerMembers(then[id].Content, own, linked)
		viewID, err := pageHistoryLinkedSelectedView(app, id, content, own)
		if err != nil {
			return err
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

// pageHistoryLinkedViewID names the copy a database's restore makes of one of
// its views of then that the database owning its source shows now: the same
// for the same database and view, so a restore asked again finds it made.
func pageHistoryLinkedViewID(blockID, viewID string) string {
	return derivedDatabaseEntityID("page-history-linked-view", blockID, viewID)
}
