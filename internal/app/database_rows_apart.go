package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The items of a database that don't open as the database does: those whose
// sharing is unlinked from it and, in a wiki, the pages under one of those,
// however far down. A wiki's page opens by the page it sits under
// (decideRowPageRole), so closing that page closes the ones under it with
// it. The wiki's views, its rows as read and written, its exports and its
// published table go by each one's own page, as they do for the unlinked
// item itself (database_row_unlinked_access.go); another database's
// sub-items open by the database.

// databaseRowApartSQL holds when the row whose id the SQL expression gives is
// one of those: the climb goes above a row in a wiki alone.
func databaseRowApartSQL(rowID string) string {
	return `EXISTS (
		WITH RECURSIVE [[apart_above]]([[id]]) AS (
			SELECT ` + rowID + `
			UNION
			SELECT [[apart_row]].[[subitem_parent_id]] FROM [[apart_above]]
			CROSS JOIN {{leafen_database_rows}} [[apart_row]] ON [[apart_row]].[[id]] = [[apart_above]].[[id]]
				AND COALESCE([[apart_row]].[[subitem_parent_id]], '') != ''
			CROSS JOIN {{leafen_data_sources}} [[apart_source]] ON [[apart_source]].[[id]] = [[apart_row]].[[data_source_id]]
				AND [[apart_source]].[[wiki]] = 1
		)
		SELECT 1 FROM [[apart_above]]
		CROSS JOIN {{leafen_page_share_unlinks}} [[apart_unlink]] ON [[apart_unlink]].[[page_id]] = [[apart_above]].[[id]])`
}

// databaseRowsApart are those of the rows given that don't open as their
// databases do.
func databaseRowsApart(app core.App, rowIDs []string) ([]string, error) {
	apart := []string{}
	if len(rowIDs) == 0 {
		return apart, nil
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`
		SELECT DISTINCT [[asked]].[[value]] FROM json_each({:rows}) [[asked]]
		WHERE ` + databaseRowApartSQL("[[asked]].[[value]]") + ` ORDER BY 1
	`).Bind(dbx.Params{"rows": string(encoded)}).Column(&apart)
	return apart, err
}

// databaseRowApartRoles are the reader's roles in rows that open apart from
// their databases: an unlinked one's by its own sharing, one under it in its
// wiki by the page it sits under and by its own shares. One with no shares of
// its own takes the role of the page above it as it is, which is asked once
// for all under it: a closed page may have thousands under it.
func databaseRowApartRoles(app core.App, readerID string, rowIDs []string) (map[string]pageAccessRole, error) {
	// Judged in one read: what they ask alike is asked once, and their
	// records and shares are read for all of them together.
	app = withAccessMemo(app)
	parents, err := databaseRowWikiParents(app, rowIDs)
	if err != nil {
		return nil, err
	}
	own, err := databaseRowsWithOwnSharing(app, rowIDs)
	if err != nil {
		return nil, err
	}
	judged := []string{}
	for _, rowID := range rowIDs {
		if own[rowID] || parents[rowID] == "" {
			judged = append(judged, rowID)
		}
	}
	if err := primeRelationRowsRemembered(app, judged); err != nil {
		return nil, err
	}
	if err := primePageShareRoles(app, readerID, judged); err != nil {
		return nil, err
	}
	roles := make(map[string]pageAccessRole, len(rowIDs))
	for _, rowID := range rowIDs {
		// Up to the page whose role it takes, and down again with it.
		path, at := []string{}, rowID
		role, known := roles[at]
		for !known {
			path = append(path, at)
			// A row the caller didn't name is asked about by itself.
			if parent := parents[at]; parent != "" && !own[at] && len(path) <= len(rowIDs) {
				at = parent
				role, known = roles[at]
				continue
			}
			if role, err = databaseRowApartRole(app, readerID, at); err != nil {
				return nil, err
			}
			break
		}
		for _, id := range path {
			roles[id] = role
		}
	}
	return roles, nil
}

// databaseRowsWithOwnSharing are those of the rows whose sharing is unlinked
// from what is above them, or that are shared themselves: with someone, or by
// a web link of their own.
func databaseRowsWithOwnSharing(app core.App, rowIDs []string) (map[string]bool, error) {
	own := map[string]bool{}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	found := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_page_share_unlinks}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:rows}))
		UNION
		SELECT [[page_id]] FROM {{leafen_page_permissions}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:rows}))
		UNION
		SELECT [[root_page_id]] FROM {{leafen_public_share_links}} WHERE [[root_page_id]] IN (SELECT [[value]] FROM json_each({:rows}))
	`).Bind(dbx.Params{"rows": string(encoded)}).Column(&found); err != nil {
		return nil, err
	}
	for _, id := range found {
		own[id] = true
	}
	return own, nil
}

// databaseRowApartRole is the reader's role in one row's page, whatever
// operation holds a page above it a while; none for a row gone since.
func databaseRowApartRole(app core.App, readerID, rowID string) (pageAccessRole, error) {
	page, err := findRecordRemembered(app, pagesCollection, rowID)
	if errors.Is(err, sql.ErrNoRows) {
		return pageAccessRoleNone, nil
	}
	if err != nil {
		return pageAccessRoleNone, err
	}
	unlinked, err := pageShareUnlinked(app, rowID)
	if err != nil {
		return pageAccessRoleNone, err
	}
	var authorization pageAuthorization
	if unlinked {
		authorization, err = authorizeUnlinkedRowPage(app, readerID, page, pageAccessRoleView)
	} else {
		authorization, err = pageAccessDespiteHold(authorizeRowPageRole(app, readerID, page, pageAccessRoleView))
	}
	if isPermissionDenied(err) {
		return pageAccessRoleNone, nil
	}
	return authorization.AccessRole, err
}
