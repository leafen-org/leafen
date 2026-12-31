package app

import (
	"context"
	"encoding/json"
	"fmt"
	"hash"
	"hash/fnv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page rules give people items of it — the ones their name is
// in — while the database itself may be closed to them: everyone sees their
// own work of one table. A view linked to such a database on a page they open
// shows them those items alone, or none where none is theirs, with its
// properties and groups. The others are nowhere in it: not in its rows, its
// counts, its sums and rollups, nor in when it changes. The database's own
// address stays closed, and so does whatever else asks for the database
// itself. Who reads a database so, and which of its items, is decided here for
// the two reads such a view makes: the graph of the page it is on
// (linkedDatabaseReadScope) and its query (databaseQueryScope).

type databaseRowsAloneMemoKey struct{ readerID, dataSourceID string }

// databaseRowsAlone are the items of a data source closed to a reader that
// they open, with their role in each, and the page its database is on.
type databaseRowsAlone struct {
	PageID string
	Roles  map[string]pageAccessRole
}

// databaseShowsRowsAlone is whether the reader, to whom the data source's
// database is closed, reads the items of it they open in a view linked to
// it: its page rules may give them some (databasePageRuleReachesSQL).
func databaseShowsRowsAlone(app core.App, readerID, dataSourceID string) (bool, error) {
	if readerID == "" || dataSourceID == "" {
		return false, nil
	}
	app = withAccessMemo(app)
	return remembered(app, databaseRowsAloneMemoKey{readerID, dataSourceID}, func() (bool, error) {
		var workspaceID string
		found, err := queryRow(app.DB().NewQuery(`
			SELECT [[source]].[[workspace_id]] FROM {{leafen_data_sources}} AS [[source]]
			WHERE [[source]].[[id]] = {:id}
				AND EXISTS (SELECT 1 FROM {{leafen_database_page_rules}} AS [[rule]] WHERE [[rule]].[[data_source_id]] = [[source]].[[id]])
				AND `+databaseSourceNotTrashedSQL("[[source]].[[id]]")).
			Bind(dbx.Params{"id": dataSourceID}), &workspaceID)
		if err != nil || !found {
			return false, err
		}
		var reached bool
		if err := app.DB().NewQuery(`SELECT ` + databasePageRuleReachesSQL).
			Bind(dbx.Params{"workspaceId": workspaceID, "principalId": readerID}).Row(&reached); err != nil || !reached {
			return false, err
		}
		role, err := databaseSourceRoleOf(app, readerID, dataSourceID)
		return err == nil && role.Role == pageAccessRoleNone, err
	})
}

// authorizeDatabaseRowsAlone admits someone the data source's page is closed
// to, to read the items of it they open (databaseShowsRowsAlone), while the
// page's state lets anyone read it.
func authorizeDatabaseRowsAlone(app core.App, principalID, pageID, dataSourceID string) (pageAuthorization, error) {
	app = withAccessMemo(app)
	shows, err := databaseShowsRowsAlone(app, principalID, dataSourceID)
	if err != nil {
		return pageAuthorization{}, err
	}
	database, err := dataSourceOwnDatabase(app, dataSourceID)
	if err != nil {
		return pageAuthorization{}, err
	}
	if !shows || database.ContainerID == "" || database.PageID != pageID {
		return pageAuthorization{}, permissionDenied()
	}
	page, fences, err := loadAccessPage(app, pageID, pageAccessRoleView)
	if err != nil {
		return pageAuthorization{}, err
	}
	if isDatabaseRowPageRecord(page) {
		return pageAuthorization{}, permissionDenied()
	}
	return admitToDatabaseAlone(app, principalID, page, fences, database.ContainerID, pageAccessRoleView, pageAccessRoleView, false)
}

// loadDatabaseRowsAlone admits a person's query to a data source closed to
// them, with the items of it they open, all it reads: none is an empty list.
func loadDatabaseRowsAlone(app core.App, principalID, pageID, dataSourceID string) (pageAuthorization, []string, error) {
	authorization, err := authorizeDatabaseRowsAlone(app, principalID, pageID, dataSourceID)
	if err != nil {
		return authorization, nil, err
	}
	open, err := loadRowsOpenAlone(app, principalID, dataSourceID)
	return authorization, workspaceExportSortedKeys(open), err
}

type rowsOpenAloneMemoKey struct{ readerID, dataSourceID string }

// loadRowsOpenAlone is the reader's role in each item of a data source closed
// to them that they open.
func loadRowsOpenAlone(app core.App, readerID, dataSourceID string) (map[string]pageAccessRole, error) {
	app = withAccessMemo(app)
	return remembered(app, rowsOpenAloneMemoKey{readerID, dataSourceID}, func() (map[string]pageAccessRole, error) {
		return rolesInRowsOpenAlone(app, readerID, dataSourceID, nil)
	})
}

// rolesInRowsOpenAlone reads them, of rowIDs alone where given.
func rolesInRowsOpenAlone(app core.App, readerID, dataSourceID string, rowIDs []string) (map[string]pageAccessRole, error) {
	roles := map[string]pageAccessRole{}
	var workspaceID string
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &workspaceID); err != nil || !found {
		return roles, err
	}
	open, err := dataSourcePagesOpenAlone(context.Background(), app, readerID, workspaceID, dataSourceID, rowIDs)
	if err != nil {
		return nil, err
	}
	for _, id := range open {
		role, err := pageRoleDespiteHold(app, readerID, id)
		if err != nil {
			return nil, err
		}
		if role > pageAccessRoleNone {
			roles[id] = role
		}
	}
	return roles, nil
}

// withRowsAlone is the reader's role in those of the items a read shows that
// are of a data source they read by the items they open alone
// (databaseShowsRowsAlone), beside their role in the unlinked ones: none in
// an item they don't open.
func (access *databaseRowAccess) withRowsAlone(app core.App, readerID string, dataSourceIDs, rowIDs []string) (*databaseRowAccess, error) {
	if readerID == "" || len(dataSourceIDs) == 0 || len(rowIDs) == 0 {
		return access, nil
	}
	app = withAccessMemo(app)
	sources, err := json.Marshal(dataSourceIDs)
	if err != nil {
		return nil, err
	}
	ruled := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[data_source_id]] FROM {{leafen_database_page_rules}}
		WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources})) ORDER BY [[data_source_id]]
	`).Bind(dbx.Params{"sources": string(sources)}).Column(&ruled); err != nil {
		return nil, err
	}
	for _, sourceID := range ruled {
		alone, err := databaseShowsRowsAlone(app, readerID, sourceID)
		if err != nil {
			return nil, err
		}
		if !alone {
			continue
		}
		asked, err := databaseRowsAmong(app, sourceID, rowIDs)
		if err != nil {
			return nil, err
		}
		open, err := rolesInRowsOpenAlone(app, readerID, sourceID, asked)
		if err != nil {
			return nil, err
		}
		if access == nil {
			access = &databaseRowAccess{roles: map[string]pageAccessRole{}}
		}
		for _, id := range asked {
			access.roles[id] = open[id]
		}
	}
	return access, nil
}

// readsRowsAlone has the properties of the data sources the reader reads by the
// items they open alone (databaseShowsRowsAlone) shown by the widest of their
// roles in all of those items, or as to a reader where none is theirs: a view
// has the same columns, and sorts and filters by them, whichever items a window
// of it holds and with none at all. The properties themselves stay the
// database's.
func (reader *databasePropertyAccessReader) readsRowsAlone(dataSourceIDs ...string) error {
	if reader == nil || reader.readerID == "" {
		return nil
	}
	app := withAccessMemo(reader.app)
	for _, sourceID := range dataSourceIDs {
		if _, asked := reader.alone[sourceID]; asked || len(reader.restrictedProperties(sourceID)) == 0 {
			continue
		}
		role := databaseSourceRole{}
		if alone, err := databaseShowsRowsAlone(app, reader.readerID, sourceID); err != nil {
			return err
		} else if alone {
			open, err := loadRowsOpenAlone(app, reader.readerID, sourceID)
			if err != nil {
				return err
			}
			role.Role = pageAccessRoleView
			for _, onRow := range open {
				role.Role = max(role.Role, onRow)
			}
			role.ContentOnly = role.Role < pageAccessRoleFullAccess
		}
		if reader.alone == nil {
			reader.alone = map[string]databaseSourceRole{}
		}
		reader.alone[sourceID] = role
	}
	return nil
}

// notClosedSQL leaves out of a linked database's sources, named by the
// expression, those closed to the reader: the database may be read by the
// items of another source of it.
func (scope linkedDatabaseReadScope) notClosedSQL(expression string, params dbx.Params) string {
	if len(scope.closedSources) == 0 {
		return "1"
	}
	closed, _ := json.Marshal(scope.closedSources)
	params["closedSources"] = string(closed)
	return expression + " NOT IN (SELECT [[value]] FROM json_each({:closedSources}))"
}

// rowsAloneSQL keeps a read of a source's rows to those the reader opens,
// where they read it by those alone.
func (scope linkedDatabaseReadScope) rowsAloneSQL(sourceID string, params dbx.Params) string {
	open, alone := scope.rowsAlone[sourceID]
	if !alone {
		return ""
	}
	ids, _ := json.Marshal(workspaceExportSortedKeys(open.Roles))
	params["rowsAlone"] = string(ids)
	return " AND [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:rowsAlone}))"
}

// rowsAloneRevisions says, of each page whose databases the reader reads by
// the items they open alone, where those stand: a number that changes as one
// of them does, comes or goes, or as the database's own properties do. A page
// with another database they read whole is told by its own position, which
// they are told of already.
func (scope linkedDatabaseReadScope) rowsAloneRevisions(app core.App) (map[string]int64, error) {
	hashes := map[string]hash.Hash64{}
	for _, sourceID := range workspaceExportSortedKeys(scope.rowsAlone) {
		alone := scope.rowsAlone[sourceID]
		if scope.wholePages[alone.PageID] {
			continue
		}
		if hashes[alone.PageID] == nil {
			hashes[alone.PageID] = fnv.New64a()
		}
		rowIDs := workspaceExportSortedKeys(alone.Roles)
		for _, id := range rowIDs {
			fmt.Fprintf(hashes[alone.PageID], "%s\x00%d\x00", id, alone.Roles[id])
		}
		ids, err := json.Marshal(rowIDs)
		if err != nil {
			return nil, err
		}
		params := dbx.Params{"source": sourceID, "page": alone.PageID, "rows": string(ids)}
		pages, err := databasePartPagesSQL(app, params, "page")
		if err != nil {
			return nil, err
		}
		stands := []string{}
		if err := app.DB().NewQuery(`
			SELECT [[id]] || ' ' || [[updated]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source}
			UNION ALL SELECT * FROM (SELECT [[property]].[[id]] || ' ' || [[property]].[[updated]] FROM {{leafen_database_properties}} AS [[property]]
				WHERE [[property]].[[owner]] = (SELECT [[owner]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source})
					AND [[property]].[[page_id]] IN (` + pages + `) AND [[property]].[[data_source_id]] = {:source}
					AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + ` ORDER BY [[property]].[[id]])
			UNION ALL SELECT * FROM (SELECT [[row]].[[id]] || ' ' || [[row]].[[updated]] || ' ' || COALESCE([[page]].[[updated]], '') FROM {{leafen_database_rows}} AS [[row]]
				LEFT JOIN {{leafen_database_row_pages}} AS [[page]] ON [[page]].[[row_id]] = [[row]].[[id]]
				WHERE [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:rows})) AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + ` ORDER BY [[row]].[[id]])
		`).Bind(params).Column(&stands); err != nil {
			return nil, err
		}
		for _, stand := range stands {
			fmt.Fprintf(hashes[alone.PageID], "%s\x00", stand)
		}
	}
	revisions := make(map[string]int64, len(hashes))
	for pageID, sum := range hashes {
		// Small enough for a script's number.
		revisions[pageID] = int64(sum.Sum64() & (1<<52 - 1))
	}
	return revisions, nil
}

// readRowsAlone adds to a page's read a source its linked database shows,
// closed to the reader, by the items of it they open; whether it did, and the
// hold they read them under, "" for none.
func (scope *linkedDatabaseReadScope) readRowsAlone(
	app core.App, principalID string, current pageAuthorization, candidate linkedDatabaseReadCandidate,
) (bool, string, error) {
	if principalID == "" || candidate.InTrash {
		return false, "", nil
	}
	app = withAccessMemo(app)
	source, err := authorizeDatabaseRowsAlone(app, principalID, candidate.SourcePageID, candidate.DataSourceID)
	if isPermissionDenied(err) {
		return false, "", nil
	}
	if err != nil || source.Workspace.OwnerID != current.Workspace.OwnerID || source.Workspace.WorkspaceID != current.Workspace.WorkspaceID {
		return false, "", err
	}
	open, err := loadRowsOpenAlone(app, principalID, candidate.DataSourceID)
	if err != nil {
		return false, "", err
	}
	if scope.rowsAlone == nil {
		scope.rowsAlone = map[string]databaseRowsAlone{}
	}
	scope.rowsAlone[candidate.DataSourceID] = databaseRowsAlone{PageID: candidate.SourcePageID, Roles: open}
	return true, source.HeldBy, nil
}

// markRowsAlone says of each source read by the items its reader opens alone
// that it is (openRowsAlone) — its views make no items and leave its
// properties as they are —, and of those items which take the reader's edits,
// by their own shares. Its views' orders name those items alone
// (settings_row_order.go).
func (scope linkedDatabaseReadScope) markRowsAlone(app core.App, readerID, workspaceID string, items []graphReadItem) error {
	if len(scope.rowsAlone) == 0 {
		return nil
	}
	rows := []graphReadItem{}
	for _, item := range items {
		id, _ := item.Value["id"].(string)
		source, _ := item.Value["dataSourceId"].(string)
		if _, alone := scope.rowsAlone[id]; alone && item.Kind == graphReadKindDataSource {
			item.Value["openRowsAlone"] = true
		}
		if _, alone := scope.rowsAlone[source]; alone && item.Kind == graphReadKindRow {
			rows = append(rows, item)
		}
	}
	return markRowsEditedByOwnShare(app, readerID, workspaceID, rows)
}
