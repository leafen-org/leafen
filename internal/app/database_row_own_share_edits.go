package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database item shared with someone to edit takes their edits in its
// database's views though the database is theirs to read only: each row a
// read carries whose page they edit by its own shares — of their account,
// an address of theirs or a group of theirs — says so (editableForMe), its
// values written through the item's page, by that page's authority
// (database_row_page_values.go), the database's other rows read only.

// rowsEditedByOwnShare are the rows, of those given in a workspace, whose
// own shares give the reader edit or full access and whose values they write.
func rowsEditedByOwnShare(app core.App, readerID, workspaceID string, rowIDs []string) (map[string]bool, error) {
	edited := map[string]bool{}
	if readerID == "" || workspaceID == "" || len(rowIDs) == 0 {
		return edited, nil
	}
	principals, err := loadPageSharePrincipals(app, workspaceID, readerID)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"workspaceId": workspaceID, "rows": string(encoded)}
	shared := []string{}
	// The rows' own shares are found by page, then the reader's among them.
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[share]].[[page_id]] FROM {{leafen_page_permissions}} [[share]]
		WHERE [[share]].[[page_id]] IN (SELECT [[value]] FROM json_each({:rows}))
			AND [[share]].[[role]] IN ('edit','full_access') AND [[share]].[[principal_type]]!='workspace'
			AND ` + principals.condition("[[share]]", "workspaceId", params) + `
	`).Bind(params).Column(&shared); err != nil {
		return nil, err
	}
	// Each one is theirs to write as its values' route decides (database_row_page_values.go).
	for _, rowID := range shared {
		_, _, err := databaseRowPageMutationAuthorization(app, readerID, rowID, permissionWorkspaceWrite)
		if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageReadOnly) || errors.Is(err, errDatabaseRowPageNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		edited[rowID] = true
	}
	return edited, nil
}

// rowsSharedToEdit are the rows of a data source whose own shares give the
// reader edit or full access, found by the reader's shares.
func rowsSharedToEdit(app core.App, readerID, dataSourceID string) (map[string]bool, error) {
	var workspaceID string
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &workspaceID); err != nil || !found {
		return map[string]bool{}, err
	}
	principals, err := loadPageSharePrincipals(app, workspaceID, readerID)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"workspaceId": workspaceID, "dataSourceId": dataSourceID}
	rowIDs := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[share]].[[page_id]] FROM {{leafen_page_permissions}} [[share]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[share]].[[page_id]] AND +[[page]].[[data_source_id]]={:dataSourceId}
		WHERE [[share]].[[role]] IN ('edit','full_access') AND [[share]].[[principal_type]]!='workspace'
			AND ` + principals.condition("[[share]]", "workspaceId", params) + `
	`).Bind(params).Column(&rowIDs); err != nil {
		return nil, err
	}
	return setOf(rowIDs), nil
}

// markRowsEditedByOwnShare marks the rows read that the reader edits by
// their own shares (rowsEditedByOwnShare).
func markRowsEditedByOwnShare(app core.App, readerID, workspaceID string, items []graphReadItem) error {
	rowIDs := []string{}
	for _, item := range items {
		if id, _ := item.Value["id"].(string); item.Kind == graphReadKindRow && id != "" {
			rowIDs = append(rowIDs, id)
		}
	}
	edited, err := rowsEditedByOwnShare(app, readerID, workspaceID, rowIDs)
	if err != nil || len(edited) == 0 {
		return err
	}
	for _, item := range items {
		if id, _ := item.Value["id"].(string); item.Kind == graphReadKindRow && edited[id] {
			item.Value["editableForMe"] = true
		}
	}
	return nil
}

// graphReaderEdits is graphReaderEditsDatabases, with the rows read that a
// reader the page's content takes no edits from edits by their own shares
// marked so.
func graphReaderEdits(app core.App, principalID, pageID string, only []string, items []graphReadItem) (bool, error) {
	edits, err := graphReaderEditsDatabases(app, principalID, pageID, only, items)
	if err != nil || edits {
		return edits, err
	}
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil {
		return false, err
	}
	return false, markRowsEditedByOwnShare(app, principalID, page.GetString("workspace"), items)
}

// markQueryRowsEditedByOwnShare marks a query's rows of a data source so,
// for a reader its page's content takes no edits from.
func markQueryRowsEditedByOwnShare(app core.App, readerID, dataSourceID string, rows []databaseQueryRow) error {
	if readerID == "" || len(rows) == 0 {
		return nil
	}
	var workspaceID, pageID string
	if err := app.DB().NewQuery(`SELECT [[workspace_id]], [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": dataSourceID}).Row(&workspaceID, &pageID); err != nil {
		return ignoreNoRows(err)
	}
	// Its page's editors write its rows as its views do.
	if edits, err := pageAcceptsContentEdits(app, readerID, pageID); err != nil || edits {
		return err
	}
	rowIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		rowIDs = append(rowIDs, row.ID)
	}
	edited, err := rowsEditedByOwnShare(app, readerID, workspaceID, rowIDs)
	if err != nil {
		return err
	}
	for index := range rows {
		rows[index].EditableForMe = edited[rows[index].ID]
	}
	return nil
}
