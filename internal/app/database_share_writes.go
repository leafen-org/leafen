package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone a database in a page is shared with to edit
// (database_share_access.go), edits it alone: its rows and their values, its
// properties and its own sources, its views, the links its timeline draws
// and its lock. A change of theirs that touches anything else of the page — a
// block, its title or words, another database — is the page's, which isn't
// theirs to make, and is refused whole.

// authorizeGraphWriter authorizes a change of a page's content: the page's
// writers, or, for a change within databases of it shared with the writer
// to edit, the first such database's decision; or, for one that only adds
// items, a database whose share lets the writer make pages in it
// (authorizeGraphPageMaking).
func authorizeGraphWriter(app core.App, principalID, pageID string, input graphMutationInput) (pageAuthorization, error) {
	authorization, err := authorizePageBody(app, principalID, pageID, permissionWorkspaceWrite)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, err
	}
	editable, structural, sharedErr := databasesEditedAlone(app, principalID, pageID)
	if sharedErr != nil {
		return pageAuthorization{}, sharedErr
	}
	if within, scopeErr := graphMutationWithinDatabases(app, pageID, editable, structural, input); scopeErr != nil {
		return pageAuthorization{}, scopeErr
	} else if within {
		return authorizeInlineDatabase(app, principalID, pageID, editable[0], pageAccessRoleEdit)
	}
	return authorizeGraphPageMaking(app, principalID, pageID, input, err)
}

// graphMutationOfOperationsAlone reports whether a change of a page is of
// operations and nothing of the page itself: not its title, words or kind.
func graphMutationOfOperationsAlone(input graphMutationInput) bool {
	return input.PageTitle == nil && len(input.TextUpdates) == 0 && input.Words == "" && input.Typing == "" &&
		input.PageKind == nil && input.ReplacesPage == nil && len(input.InTurn) == 0 && len(input.Operations) > 0
}

// databasesEditableAlone are the databases of a page the writer edits by
// their own shares, or by the page's content edit, in order: those where the
// database's decision gives them at least edit.
func databasesEditableAlone(app core.App, principalID, pageID string) ([]string, error) {
	editable, _, err := databasesEditedAlone(app, principalID, pageID)
	return editable, err
}

// databasesEditedAlone is databasesEditableAlone with those of them whose
// structure — views, properties, name — the writer edits too: all but the
// ones content edit gives (ContentOnly).
func databasesEditedAlone(app core.App, principalID, pageID string) ([]string, []string, error) {
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, permissionDenied()
	}
	if err != nil {
		return nil, nil, err
	}
	shared, err := databasesSharedOnPage(app, page.GetString("workspace"), pageID, principalID)
	if err != nil {
		return nil, nil, err
	}
	onPage, err := pageRoleDespiteHold(app, principalID, pageID)
	if err != nil {
		return nil, nil, err
	}
	// The page's own content edit is of every database standing on it.
	if onPage == pageAccessRoleContentEdit {
		standing, err := databasesStandingOnPage(app, pageID)
		if err != nil {
			return nil, nil, err
		}
		for _, containerID := range standing {
			shared[containerID] = max(shared[containerID], pageAccessRoleEdit)
		}
	}
	editable, structural := []string{}, []string{}
	for containerID, role := range shared {
		if role < pageAccessRoleEdit {
			continue
		}
		authorization, err := authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleEdit)
		if isPermissionDenied(err) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if authorization.AccessRole >= pageAccessRoleEdit {
			editable = append(editable, containerID)
			if !authorization.ContentOnly {
				structural = append(structural, containerID)
			}
		}
	}
	slices.Sort(editable)
	slices.Sort(structural)
	return editable, structural, nil
}

// graphMutationWithinDatabases reports whether a change of a page touches
// only the given databases of it: no block but the lock and the open view of
// one whose structure is the writer's (databaseOwnBlockChange), no page title,
// words or page kind, every row one of theirs, and every property, source,
// view and timeline link one of those whose structure is the writer's too
// (structural).
func graphMutationWithinDatabases(app core.App, pageID string, containers, structural []string, input graphMutationInput) (bool, error) {
	if len(containers) == 0 || !graphMutationOfOperationsAlone(input) {
		return false, nil
	}
	sources, _, err := databasesSourcesAndViews(app, pageID, containers)
	if err != nil {
		return false, err
	}
	shapedSources, shapedViews, err := databasesSourcesAndViews(app, pageID, structural)
	if err != nil {
		return false, err
	}
	// Where a row, property or view already is: a change keeps it there.
	storedIn := func(table, id string) (string, bool, error) {
		found := []string{}
		err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{` + table + `}} WHERE [[id]] = {:id} LIMIT 1`).
			Bind(dbx.Params{"id": id}).Column(&found)
		if err != nil || len(found) == 0 {
			return "", false, err
		}
		return found[0], true, nil
	}
	ours := func(table, id, sourceID string, sources map[string]bool) (bool, error) {
		if strings.TrimSpace(id) == "" {
			return false, nil
		}
		stored, exists, err := storedIn(table, id)
		if err != nil || exists && !sources[stored] {
			return false, err
		}
		return sourceID == "" && exists || sources[sourceID], nil
	}
	// A view of theirs shows an own source of one of the databases, or one the
	// database it names links already: a new one, one deleted that comes back
	// (⌘Z) and one turned to another source alike. Any other source is another
	// database's, whose views it would join or whose link the page would take.
	linked, err := databasesLinkedSources(app, pageID, structural)
	if err != nil {
		return false, err
	}
	shown := func(sourceID, containerID string) bool {
		if containerID == "" {
			return shapedSources[sourceID]
		}
		return slices.Contains(structural, containerID) && (shapedSources[sourceID] || linked[containerID][sourceID])
	}
	// Whether a view of theirs stays where it stands or goes where it may.
	stands := func(view *graphDatabaseView) (bool, error) {
		if shown(view.DataSourceID, view.ContainerID) {
			return true, nil
		}
		stored, exists, err := storedViewPlace(app, view.ID)
		return exists && stored.DataSourceID == view.DataSourceID && stored.ContainerID == view.ContainerID, err
	}
	// A database may open on a view the change makes in it.
	opens := shapedViews
	for _, operation := range input.Operations {
		view := operation.View
		if operation.Kind != graphOperationKindUpsertView || view == nil || shapedViews[view.ID] || !shown(view.DataSourceID, view.ContainerID) {
			continue
		}
		if _, exists, err := storedViewPlace(app, view.ID); err != nil {
			return false, err
		} else if !exists {
			opens = maps.Clone(opens)
			opens[view.ID] = true
		}
	}
	for _, operation := range input.Operations {
		ok, err := false, error(nil)
		switch operation.Kind {
		case graphOperationKindUpsertRow:
			if operation.Row != nil {
				ok, err = ours("leafen_database_rows", operation.Row.ID, operation.Row.DataSourceID, sources)
			}
		case graphOperationKindDeleteRow:
			if operation.RowDeletion != nil {
				ok, err = ours("leafen_database_rows", operation.RowDeletion.ID, "", sources)
			}
		case graphOperationKindUpsertProperty:
			if operation.Property != nil {
				ok, err = ours("leafen_database_properties", operation.Property.ID, operation.Property.DataSourceID, shapedSources)
			}
		case graphOperationKindDeleteProperty:
			if operation.PropertyDeletion != nil {
				ok, err = ours("leafen_database_properties", operation.PropertyDeletion.ID, "", shapedSources)
			}
		case graphOperationKindUpsertDataSource:
			ok = operation.DataSource != nil && shapedSources[operation.DataSource.ID]
		case graphOperationKindUpsertView:
			if operation.View != nil && opens[operation.View.ID] {
				ok, err = stands(operation.View)
			}
		case graphOperationKindUpdateView:
			// What an update leaves as its base had it stays as it is stored.
			if update := operation.ViewUpdate; update != nil && shapedViews[update.View.ID] && shapedViews[update.Base.ID] {
				ok = update.View.DataSourceID == update.Base.DataSourceID && update.View.ContainerID == update.Base.ContainerID ||
					shown(update.View.DataSourceID, update.View.ContainerID)
			}
		case graphOperationKindDeleteView:
			ok = operation.ViewDeletion != nil && shapedViews[operation.ViewDeletion.ID]
		case graphOperationKindConfigureDependency:
			ok = operation.DependencyBinding != nil && shapedSources[operation.DependencyBinding.DataSourceID]
		case graphOperationKindUpsertDependencyEdge:
			ok = operation.DependencyEdge != nil && shapedSources[operation.DependencyEdge.DataSourceID]
		case graphOperationKindDeleteDependencyEdge:
			ok = operation.DependencyEdgeDeletion != nil && shapedSources[operation.DependencyEdgeDeletion.DataSourceID]
		case graphOperationKindUpsertBlock:
			// Its lock ("데이터베이스 잠금") and the view it opens on are the
			// database's own for one it is shared with to edit: its block takes
			// these and nothing else of theirs.
			if block := operation.Block; block != nil && slices.Contains(structural, block.ID) {
				ok, err = databaseOwnBlockChange(app, pageID, *block, opens)
			}
		}
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// databasesSourcesAndViews are the own sources and the views of databases
// of a page.
func databasesSourcesAndViews(app core.App, pageID string, containers []string) (map[string]bool, map[string]bool, error) {
	if len(containers) == 0 {
		return map[string]bool{}, map[string]bool{}, nil
	}
	params := dbx.Params{"pageId": pageID}
	names := make([]string, 0, len(containers))
	for index, containerID := range containers {
		key := fmt.Sprintf("container%d", index)
		params[key] = containerID
		names = append(names, "{:"+key+"}")
	}
	in := strings.Join(names, ",")
	sourceList, viewList := []string{}, []string{}
	if err := app.DB().NewQuery(`SELECT [[member]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[member]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[member]].[[data_source_id]] AND [[source]].[[page_id]] = {:pageId}
		WHERE [[member]].[[container_id]] IN (` + in + `) AND [[member]].[[source_container_id]] = ''`).Bind(params).Column(&sourceList); err != nil {
		return nil, nil, err
	}
	if err := app.DB().NewQuery(`SELECT [[view_id]] FROM {{leafen_database_container_views}}
		WHERE [[container_id]] IN (` + in + `) AND [[page_id]] = {:pageId}`).Bind(params).Column(&viewList); err != nil {
		return nil, nil, err
	}
	return setOf(sourceList), setOf(viewList), nil
}

// databasesLinkedSources are the sources other databases own that each of the
// given databases of a page links.
func databasesLinkedSources(app core.App, pageID string, containers []string) (map[string]map[string]bool, error) {
	linked := map[string]map[string]bool{}
	for _, containerID := range containers {
		sources := []string{}
		if err := app.DB().NewQuery(`SELECT [[member]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[member]]
			JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[member]].[[container_id]] AND [[container]].[[page_id]] = {:pageId}
			WHERE [[member]].[[container_id]] = {:containerId} AND [[member]].[[source_container_id]] != ''`).
			Bind(dbx.Params{"containerId": containerID, "pageId": pageID}).Column(&sources); err != nil {
			return nil, err
		}
		linked[containerID] = setOf(sources)
	}
	return linked, nil
}

// storedViewPlace is where a view stands: the source it shows and, where
// that is one a database links, the database holding it.
func storedViewPlace(app core.App, viewID string) (graphDatabaseView, bool, error) {
	found := []struct {
		DataSourceID string `db:"data_source_id"`
		ContainerID  string `db:"container_id"`
	}{}
	err := app.DB().NewQuery(`SELECT [[data_source_id]], [[container_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id} LIMIT 1`).
		Bind(dbx.Params{"id": viewID}).All(&found)
	if err != nil || len(found) == 0 {
		return graphDatabaseView{}, false, err
	}
	return graphDatabaseView{ID: viewID, DataSourceID: found[0].DataSourceID, ContainerID: found[0].ContainerID}, true, nil
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

// What a database of a page takes from someone the page's content isn't open
// to: every change, its rows and their values alone, or new pages of theirs.
const (
	databaseOpenEdit       = "edit"
	databaseOpenContent    = "content"
	databaseOpenMakesPages = "make_pages"
)

// databasesOpenToReader says, of the databases of a page given, what each
// takes from someone the page's content isn't open to — by its own shares,
// or by the page's content edit; one that only reads for them isn't said.
func databasesOpenToReader(app core.App, principalID, pageID string, containerIDs []string) (map[string]string, error) {
	theirs := map[string]string{}
	editable, structural, err := databasesEditedAlone(app, principalID, pageID)
	if isPermissionDenied(err) {
		return theirs, nil
	} else if err != nil {
		return nil, err
	}
	// One shared to edit its content alone is said so: its rows take edits, its structure doesn't.
	edited, shaped := setOf(editable), setOf(structural)
	for _, id := range containerIDs {
		if shaped[id] {
			theirs[id] = databaseOpenEdit
		} else if edited[id] {
			theirs[id] = databaseOpenContent
		} else if _, err := authorizePageMaking(app, principalID, pageID, id); err == nil {
			// One whose share lets its readers make pages takes new items of theirs.
			theirs[id] = databaseOpenMakesPages
		} else if !isPermissionDenied(err) {
			return nil, err
		}
	}
	return theirs, nil
}

// graphReaderEditsDatabases tells a reader whether the page's content would take
// their edits now (pageAcceptsContentEdits), and marks, among the items read,
// each database of the page they edit by its own shares where its content
// isn't theirs to edit (editableAlone): someone the page is shared with to
// read, or closed to, edits that database, the page around it
// read only. One reading databases of a page alone edits its content where
// each of them is shared with them to edit.
func graphReaderEditsDatabases(app core.App, principalID, pageID string, only []string, items []graphReadItem) (bool, error) {
	if len(only) == 0 {
		if edits, err := pageAcceptsContentEdits(app, principalID, pageID); err != nil || edits {
			return edits, err
		}
	}
	if trashed, err := pageInTrashPath(app, pageID); err != nil || trashed {
		return false, err
	}
	containerIDs := []string{}
	for _, item := range items {
		if id, _ := item.Value["id"].(string); item.Kind == graphReadKindDatabaseContainer && id != "" {
			containerIDs = append(containerIDs, id)
		}
	}
	theirs, err := databasesOpenToReader(app, principalID, pageID, append(containerIDs, only...))
	if err != nil {
		return false, err
	}
	for _, item := range items {
		id, _ := item.Value["id"].(string)
		if item.Kind != graphReadKindDatabaseContainer {
			continue
		}
		switch theirs[id] {
		case databaseOpenEdit:
			item.Value["editableAlone"] = true
		case databaseOpenContent:
			item.Value["editableAlone"], item.Value["editableContentOnly"] = true, true
		case databaseOpenMakesPages:
			item.Value["makesPages"] = true
		}
	}
	// A page read for its databases alone is its reader's to edit where each is theirs whole.
	for _, containerID := range only {
		if theirs[containerID] != databaseOpenEdit {
			return false, nil
		}
	}
	return len(only) > 0, nil
}

// authorizeRowDatabase authorizes a change of a row on its database's page:
// that page's role, or its own database's where it is shared with them.
func authorizeRowDatabase(
	app core.App, principalID string, authority databaseRowPageAuthority, requirement permissionRequirement,
) (pageAuthorization, error) {
	page, err := decidedBesideHeldDatabase(app, authority.ContainerPageID, func(app core.App) (pageAuthorization, error) {
		return authorizePageBody(app, principalID, authority.ContainerPageID, requirement)
	})
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return page, err
	}
	database, lookupErr := dataSourceOwnDatabase(app, authority.DataSourceID)
	if lookupErr != nil || database.ContainerID == "" || database.PageID != authority.ContainerPageID {
		return pageAuthorization{}, cmp.Or(lookupErr, err)
	}
	return authorizeInlineDatabase(app, principalID, authority.ContainerPageID, database.ContainerID,
		pageAccessRoleForWorkspaceRequirement(requirement))
}

// databaseOwnBlockChange reports whether a block written by someone editing
// its database alone is that database's block as it stands, its lock and the
// view it opens on aside: the same page, place, kind and content but for
// "locked", a "viewId" among the views theirs to open it on, as the next one
// is once the one it showed is deleted, and what the database held
// (databaseSourceHistoryField).
func databaseOwnBlockChange(app core.App, pageID string, block graphBlock, opens map[string]bool) (bool, error) {
	stored := struct {
		ParentID string `db:"parent_id"`
		Position string `db:"position"`
		Type     string `db:"type"`
		Content  string `db:"content"`
	}{}
	err := app.DB().NewQuery(`SELECT [[parent_id]], [[position]], [[type]], [[content]] FROM {{leafen_blocks}}
		WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}`).Bind(dbx.Params{"id": block.ID, "pageId": pageID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if block.ParentID != nil && *block.ParentID != stored.ParentID || block.AfterID != nil ||
		block.Position != "" && block.Position != stored.Position || block.Type != stored.Type {
		return false, nil
	}
	before, after := map[string]any{}, map[string]any{}
	if json.Unmarshal([]byte(stored.Content), &before) != nil || json.Unmarshal(block.Content, &after) != nil {
		return false, nil
	}
	delete(before, "locked")
	delete(after, "locked")
	if viewID, _ := after["viewId"].(string); opens[viewID] {
		delete(before, "viewId")
		delete(after, "viewId")
	}
	// What it held is the server's own to say, whatever a screen read before it was kept.
	delete(before, databaseSourceHistoryField)
	delete(after, databaseSourceHistoryField)
	return reflect.DeepEqual(before, after), nil
}
