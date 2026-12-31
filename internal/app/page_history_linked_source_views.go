package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database a version holds that owned a source then and links it now —
// the source moved since to another database, which a restore leaves as it
// is (page_history_source_owners.go) — takes back the source's views of then
// as its own tabs of the linked source, shown in it as linked tabs. A view
// of then that the database owning the source shows now as its tab stays
// its tab, and the version's database takes a copy of it
// (pageHistoryLinkedViewID), so the database showing it now keeps it. The
// source's properties and rows stay as they are now, the database owning
// it keeping them. One
// restored alone (databaseId) takes back its tabs of the source the same way.

// pageHistoryCurrentView is one of a source's views on the page now.
type pageHistoryCurrentView struct {
	ID          string `db:"id"`
	ContainerID string `db:"container_id"`
	Type        string `db:"type"`
	Name        string `db:"name"`
	Position    string `db:"position"`
	Config      string `db:"config"`
}

func (view pageHistoryCurrentView) state() pageHistoryDatabaseView {
	return pageHistoryDatabaseView{
		ID: view.ID, ContainerID: view.ContainerID, Type: view.Type, Name: view.Name,
		Position: view.Position, Config: pageHistoryDatabaseJSON(view.Config),
	}
}

// scopePageHistoryLinkedSources marks the sources whose version's database
// links them now, of one database's restore or of every one.
func scopePageHistoryLinkedSources(
	app core.App, pageID string, state pageHistoryMaterializedState, databaseID string,
	scopes map[string]pageHistoryDatabaseScope,
) error {
	then, err := structuralMetadata(state.Structural)
	if err != nil {
		return err
	}
	owned := map[string]string{}
	blocks := []string{}
	for id, entry := range then {
		if entry.Type != graphBlockTypeInlineDatabase || databaseID != "" && id != databaseID {
			continue
		}
		encoded, err := json.Marshal(entry.Content)
		if err != nil {
			return err
		}
		content, err := parseDatabaseContainerBlockContent(encoded)
		if err != nil {
			continue
		}
		for _, sourceID := range content.ownDataSourceIDs() {
			owned[sourceID] = id
		}
		blocks = append(blocks, id)
	}
	if len(owned) == 0 {
		return nil
	}
	encoded, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	links := []struct {
		ContainerID  string `db:"container_id"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[container_id]], [[data_source_id]] FROM {{leafen_database_container_sources}}
		WHERE [[page_id]] = {:pageId} AND [[source_container_id]] != ''
			AND [[container_id]] IN (SELECT [[value]] FROM json_each({:blocks}))
	`).Bind(dbx.Params{"pageId": pageID, "blocks": string(encoded)}).All(&links); err != nil {
		return err
	}
	for _, link := range links {
		scope, restored := scopes[link.DataSourceID]
		if !restored || owned[link.DataSourceID] != link.ContainerID {
			continue
		}
		scope.LinkedBy, scope.ViewsOnly = link.ContainerID, true
		scopes[link.DataSourceID] = scope
	}
	return nil
}

// planPageHistoryLinkedSourceViews plans a source its version's database
// links now: the views of then as the database linking it takes them back
// (pageHistoryViewsOfLinkedSource), wherever the source is now, and those of
// its on the page the version didn't have away; the views the database
// owning it shows as its tabs stay as they are, and so do its properties and
// rows.
func planPageHistoryLinkedSourceViews(
	app core.App, owner, pageID, sourceID string, kept pageHistoryDatabaseState, scope pageHistoryDatabaseScope,
) (pageHistoryDatabaseRestore, error) {
	plan := pageHistoryDatabaseRestore{sourceID: sourceID}
	ids := make([]string, 0, len(kept.Views))
	for _, view := range kept.Views {
		ids = append(ids, view.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return plan, err
	}
	held := []struct {
		ID          string `db:"id"`
		PageID      string `db:"page_id"`
		ContainerID string `db:"container_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[page_id]], [[container_id]] FROM {{leafen_database_views}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&held); err != nil {
		return plan, err
	}
	belongs := map[string]string{}
	for _, view := range held {
		belongs[view.ID] = view.ContainerID
		if view.PageID != pageID {
			belongs[view.ID] = "\x00" + view.PageID
		}
	}
	current := []pageHistoryCurrentView{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[container_id]],[[type]],[[name]],[[position]],[[config]] FROM {{leafen_database_views}}
		WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[data_source_id]]={:sourceId} AND [[container_id]] != ''
	`).Bind(dbx.Params{"owner": owner, "pageId": pageID, "sourceId": sourceID}).All(&current); err != nil {
		return plan, err
	}
	taken := pageHistoryViewsOfLinkedSource(scope.LinkedBy, kept.Views, belongs)
	if scope.ContainerID != "" {
		taken = slices.DeleteFunc(taken, func(view pageHistoryDatabaseView) bool { return view.ContainerID != scope.ContainerID })
		current = slices.DeleteFunc(current, func(view pageHistoryCurrentView) bool { return view.ContainerID != scope.ContainerID })
	}
	listed := map[string]struct{}{}
	for _, view := range taken {
		listed[view.ID] = struct{}{}
		same := slices.ContainsFunc(current, func(now pageHistoryCurrentView) bool {
			return now.ID == view.ID && pageHistorySameView(view, now.state())
		})
		if !same {
			plan.schema = append(plan.schema, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
				ID: view.ID, DataSourceID: sourceID, ContainerID: view.ContainerID, Type: view.Type,
				Name: view.Name, Position: view.Position, Config: view.Config,
			}})
		}
	}
	for _, now := range current {
		if _, found := listed[now.ID]; !found && len(taken) > 0 {
			plan.schema = append(plan.schema, graphOperation{
				Kind: graphOperationKindDeleteView, ViewDeletion: &graphDatabaseDelete{ID: now.ID},
			})
		}
	}
	return plan, nil
}

// pageHistoryViewsOfLinkedSource are a linked source's views of then as the
// database linking it takes them back: those it showed as its source's, a
// copy in place of one that is another database's now or on another page,
// given where each of the views is now.
func pageHistoryViewsOfLinkedSource(
	holder string, views []pageHistoryDatabaseView, belongs map[string]string,
) []pageHistoryDatabaseView {
	taken := make([]pageHistoryDatabaseView, 0, len(views))
	for _, view := range slices.Clone(views) {
		if view.ContainerID == "" {
			if belongs, exists := belongs[view.ID]; exists && belongs != holder {
				view.ID = pageHistoryLinkedViewID(holder, view.ID)
			}
			view.ContainerID = holder
		}
		taken = append(taken, view)
	}
	return taken
}

// pageHistoryKeptSourceNames names the sources a restore left as they are
// now, belonging to another database since, by name, as the restore lists
// the databases it left unchanged once it is done: those the person restoring
// may read where they are now, as they read their names.
func pageHistoryKeptSourceNames(app core.App, actorID, pageID string, scopes map[string]pageHistoryDatabaseScope) ([]string, error) {
	kept := []string{}
	for sourceID, scope := range scopes {
		if scope.LinkedBy != "" {
			kept = append(kept, sourceID)
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	reader, err := newPageHistorySourceReader(app, actorID, pageID, kept)
	if err != nil {
		return nil, err
	}
	open := []string{}
	for _, sourceID := range kept {
		if closed, err := reader.closed(sourceID); err != nil {
			return nil, err
		} else if !closed {
			open = append(open, sourceID)
		}
	}
	encoded, err := json.Marshal(open)
	if err != nil {
		return nil, err
	}
	stored := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[title]] FROM {{leafen_data_sources}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[title]], [[id]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&stored); err != nil {
		return nil, err
	}
	names, read := make([]string, len(stored)), newListedNames()
	for index, source := range stored {
		names[index] = source.Title
		read.source(source.ID, &names[index])
	}
	read.asRead(app, actorID)
	return names, nil
}
