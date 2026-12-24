package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseRowPageClosedSources are the databases a row page's relations, and
// the rollups past them, lead to that don't open to its reader, for one who
// opens the row's own database: the page shows no value of a rollup through
// one, as that database's table shows them none. The page's read names those
// of its pages shared with them by themselves, and a rollup counted them for
// all: 1 on the page of a row whose table said there was none to give. A
// reader whose share is the row page alone is told none — no table stands
// beside it — and its rollups read the related rows open to them
// (fillDatabaseRowPageRelatedValues).
func databaseRowPageClosedSources(app core.App, principalID, ownerID string, snapshot *databaseRowPageSnapshot) ([]string, error) {
	properties, related := make([]storedDatabaseQueryProperty, 0, len(snapshot.Properties)), false
	for _, property := range snapshot.Properties {
		related = related || property.Type == graphValueTypeRelation
		properties = append(properties, storedDatabaseQueryProperty{
			ID: property.ID, DataSourceID: snapshot.Row.DataSourceID, Type: property.Type, Name: property.Name, Config: string(property.Config),
		})
	}
	if !related {
		return nil, nil
	}
	if _, err := authorizePage(app, principalID, snapshot.Row.ContainerPageID, permissionWorkspaceRead); err != nil {
		if isPermissionDenied(err) {
			return nil, nil
		}
		return nil, err
	}
	sources, err := resolveDatabaseQueryRelatedSources(app, storedDatabaseQueryJob{
		PrincipalID: principalID, WorkspaceID: snapshot.WorkspaceID, ContentOwnerID: ownerID,
		PageID: snapshot.Row.ContainerPageID, DataSourceID: snapshot.Row.DataSourceID,
	}, properties, false)
	if err != nil {
		return nil, err
	}
	var closed []string
	for propertyID := range sources.unreadRelations() {
		closed = append(closed, sources.Targets[propertyID])
	}
	slices.Sort(closed)
	return slices.Compact(closed), nil
}
