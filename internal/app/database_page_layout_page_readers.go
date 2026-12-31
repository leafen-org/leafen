package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's pages are laid out alike whoever reads them, as its
// "레이아웃 사용자 지정" lays out each of them: someone reading one of its pages
// alone — a row shared with a guest who can't open the database — reads the
// layout too, as its readers do. Without it the page showed every property,
// those its owner tucked into the details as well.

// readsDatabasePageLaidOut is whether a person refused the database itself
// reads a page of the data source held by the page given; refusals other
// than a denial stand.
func readsDatabasePageLaidOut(app core.App, principalID, pageID, dataSourceID string, refused error) (bool, error) {
	if !isPermissionDenied(refused) || pageID == "" || dataSourceID == "" {
		return false, nil
	}
	var source string
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[id]] = {:source} AND ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + ` = {:page}`).
		Bind(dbx.Params{"source": dataSourceID, "page": pageID}).Row(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// The source's pages shared with them as their shared pages are
	// (bootstrapShareRootsSQL): a share with the whole workspace only where
	// they are its member, so shares that can't reach them aren't asked. Each
	// is asked until one they read, however many come before it.
	ids := []string{}
	if err := app.DB().NewQuery(`
		WITH` + bootstrapShareRootsSQL + `
		SELECT [[row_page]].[[id]]
		FROM [[shared_roots]]
		CROSS JOIN {{leafen_pages}} [[row_page]]
		WHERE [[row_page]].[[id]] = [[shared_roots]].[[id]]
			AND [[row_page]].[[data_source_id]] = {:source} AND [[row_page]].[[in_trash]] = FALSE
		ORDER BY [[row_page]].[[id]]
	`).Bind(bootstrapSharedParams(dbx.Params{"source": dataSourceID, "principalId": principalID})).Column(&ids); err != nil {
		return false, err
	}
	// One read scope for them all: the database's page is read once.
	app = withAccessMemo(app)
	for _, id := range ids {
		_, err := pageAccessDespiteHold(authorizePageAccessRole(app, principalID, id, pageAccessRoleView))
		if err == nil {
			return true, nil
		}
		if !isPermissionDenied(err) {
			return false, err
		}
	}
	return false, nil
}
