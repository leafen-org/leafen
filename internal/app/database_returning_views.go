package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A database's views of other databases' sources, tabs and dashboard
// widgets, leave with its block, and the trash keeps them as they stood
// (deleted_database_linked_views.go, recoverableLinkedDatabaseViews). They
// come back with the block, whatever brings it back — the trash's restore,
// the public API's and an agent's, a person's undo — and whether or not
// what brings it back knows of them: under the ID it has on the page, as
// they were, but for a property of their source gone for good since, which
// they leave as its other views did.

// returnViews is a change's operations with the views the trash kept of the
// databases it brings back, but for those it writes itself. The views of a
// member out of sight wait aside with it, and go with one gone for good; a
// dashboard's widgets go where it goes.
func (aside *goneDatabaseLinksAside) returnViews(
	links *goneDatabaseLinks, kept keptDatabaseLinks, operations []graphOperation,
) ([]graphOperation, error) {
	returning := func(blockID string) bool { return kept[blockID].returning }
	if !slices.ContainsFunc(operations, func(operation graphOperation) bool {
		return operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && returning(operation.Block.ID)
	}) {
		return operations, nil
	}
	next, written := make([]graphOperation, 0, len(operations)), map[string]struct{}{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertView && operation.View != nil {
			view := operation.View
			if back := kept[view.ContainerID]; back.returning {
				if links.gone(view.DataSourceID) && !back.emptyLink(links) {
					continue
				}
				config, err := databaseViewConfigOffGoneProperties(links.app, *view)
				if err != nil {
					return nil, err
				}
				view.Config = config
			}
			written[view.ID] = struct{}{}
		}
		next = append(next, operation)
	}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil || !returning(operation.Block.ID) {
			continue
		}
		back, err := aside.keptViews(links, operation.Block, kept[operation.Block.ID], written)
		if err != nil {
			return nil, err
		}
		next = append(next, back...)
	}
	return next, nil
}

// keptViews are the views the trash kept of a database coming back as this
// block, of the sources it shows again, that the change doesn't write and no
// page holds, those of members out of sight set aside.
func (aside *goneDatabaseLinksAside) keptViews(
	links *goneDatabaseLinks, block *graphBlock, back keptDatabaseBlock, written map[string]struct{},
) ([]graphOperation, error) {
	content, err := parseDatabaseContainerBlockContent(block.Content)
	if err != nil {
		return nil, nil
	}
	blockID, shown, empty := block.ID, content.memberDataSourceIDs(), back.emptyLink(links)
	for _, member := range aside.held[blockID] {
		shown = append(shown, member.DataSourceID)
	}
	waiting, gone := map[string]struct{}{}, map[string]struct{}{}
	operations := []graphOperation{}
	// A dashboard before its widgets, which go where it goes.
	tabs, widgets := []graphDatabaseView{}, []graphDatabaseView{}
	for _, view := range back.views {
		if dashboardWidgetOwner(view.Config) == "" {
			tabs = append(tabs, view)
		} else {
			widgets = append(widgets, view)
		}
	}
	for _, view := range append(tabs, widgets...) {
		if _, stands := written[view.ID]; stands {
			continue
		}
		if !slices.Contains(shown, view.DataSourceID) {
			gone[view.ID] = struct{}{}
			continue
		}
		held, err := queryRow(links.app.DB().NewQuery(`SELECT 1 FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": view.ID}), new(int))
		if err != nil {
			return nil, err
		}
		if held {
			continue
		}
		if view.ContainerID != "" {
			view.ContainerID = blockID
		}
		if view.Config, err = databaseViewConfigOffGoneProperties(links.app, view); err != nil {
			return nil, err
		}
		operation, dashboard := graphOperation{Kind: graphOperationKindUpsertView, View: &view}, dashboardWidgetOwner(view.Config)
		_, dashboardGone := gone[dashboard]
		_, dashboardWaits := waiting[dashboard]
		switch {
		case dashboardGone:
			gone[view.ID] = struct{}{}
		case dashboardWaits || !empty && links.gone(view.DataSourceID):
			waiting[view.ID] = struct{}{}
			aside.views = append(aside.views, operation)
		default:
			operations = append(operations, operation)
		}
	}
	return operations, nil
}

// emptyLink says whether a linked database has nothing left to show, every
// database it links out of sight.
func (back keptDatabaseBlock) emptyLink(links *goneDatabaseLinks) bool {
	return len(back.content.ownDataSourceIDs()) == 0 &&
		!slices.ContainsFunc(back.content.memberDataSourceIDs(), func(id string) bool { return !links.gone(id) })
}
