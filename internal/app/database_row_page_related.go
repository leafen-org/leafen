package app

import (
	"context"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// giveDatabaseRowPageRelated puts in a row page's read the rows its
// relations name that its reader may read, for a page opened at its own
// address, away from its database: each with its values and its database's
// properties (database_row_page_related_values.go), so a relation shows each
// by name and its rollups and the formulas reading through it work out over
// all of them, as its database's view does.
func giveDatabaseRowPageRelated(ctx context.Context, app core.App, principalID, ownerID string, snapshot *databaseRowPageSnapshot) error {
	var err error
	if snapshot.RelatedPages, err = databaseRowPageRelatedPages(ctx, app, principalID, databaseRowPageRelatedIDs(snapshot.Row.Values)); err != nil {
		return err
	}
	if err := fillDatabaseRowPageRelatedValues(app, principalID, snapshot); err != nil {
		return err
	}
	snapshot.ClosedDataSources, err = databaseRowPageClosedSources(app, principalID, ownerID, snapshot)
	return err
}

// databaseRowPageRelatedIDs are the rows a row's relations hold, in their
// properties' order and each relation's own, each once.
func databaseRowPageRelatedIDs(encoded json.RawMessage) []string {
	values := map[string]graphRowValue{}
	if err := json.Unmarshal(encoded, &values); err != nil {
		return nil
	}
	seen := map[string]struct{}{}
	ids := []string{}
	for _, propertyID := range workspaceExportSortedKeys(values) {
		cell := values[propertyID]
		if cell.Type != graphValueTypeRelation {
			continue
		}
		held := []string{}
		if json.Unmarshal(cell.Value, &held) != nil {
			continue
		}
		for _, id := range held {
			if _, done := seen[id]; !done {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// databaseRowPageRelatedPages names those of the rows this reader may read.
// The first 200 rows held, those closed to the reader among them, once
// stood for them all: past them a relation named none, and the rows given
// were summed as though they were the relation whole. What judging them
// asks, the rows themselves and their titles as the reader reads them are
// read for all of them at once: a title read for each of 3,000 rows took
// some 0.3 s of the page's read.
func databaseRowPageRelatedPages(ctx context.Context, app core.App, principalID string, ids []string) ([]databaseRowPageRelatedPageWire, error) {
	if err := primeRelationRowsRemembered(app, ids); err != nil {
		return nil, err
	}
	// And the paths above them and the role each one's shares give the
	// reader: a reader whose share is the row pages alone had each read for
	// itself, two reads a row.
	if err := primePageShareRoles(app, principalID, ids); err != nil {
		return nil, err
	}
	open := []databaseRowPageAuthority{}
	openIDs := []string{}
	for _, id := range ids {
		authority, err := authorizeDatabaseRowPage(app, principalID, id, permissionWorkspaceRead)
		if errors.Is(err, errDatabaseRowPageNotFound) || isPermissionDenied(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		open = append(open, authority)
		openIDs = append(openIDs, authority.RowID)
	}
	titles := databaseRowPageTitles(app, openIDs)
	asRead := make(map[string]*string, len(titles))
	for id := range titles {
		title := titles[id]
		asRead[id] = &title
	}
	pageTitlesAsRead(app, principalID, asRead, true)
	// Drawn as they are: an empty document while its body holds nothing.
	contents, err := pageContentsByID(app, openIDs)
	if err != nil {
		return nil, err
	}
	untitled := newDatabaseUntitledRowNames(ctx, app, principalID)
	related := make([]databaseRowPageRelatedPageWire, 0, len(open))
	for _, authority := range open {
		// Named with its database, as its database's read names its rows.
		page := databaseRowPageRelatedPageWire{
			ID: authority.RowID, DataSourceID: authority.DataSourceID, Title: *asRead[authority.RowID],
			Icon: authority.Icon, IconType: authority.IconType, HasContent: contents[authority.RowID],
		}
		// A related row is called after its database's default template, as the row is.
		if !authority.Template {
			if page.UntitledName, err = untitled.of(authority.DataSourceID); err != nil {
				return nil, err
			}
		}
		related = append(related, page)
	}
	return related, nil
}
