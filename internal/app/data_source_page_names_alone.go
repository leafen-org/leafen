package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page of a database may be shared with someone the database is closed to:
// one client's project of all the projects. A relation naming that page names
// it to them, in a cell, a card, a group and a filter alike, as it opens for
// them, and says "사용 권한 없음" for each other page of the database. So a
// read of the database's pages by name gives them those shared with them, and
// no more: none of the others is counted or told apart from one that isn't
// there, and where nothing of it is shared with them the database isn't found
// (data_source_page_names.go).

// dataSourcePagesOpenAlone are the pages of a database closed to the reader
// that open for them all the same, each judged as its own page is; with ids,
// those among them.
func dataSourcePagesOpenAlone(
	ctx context.Context, app core.App, readerID, workspaceID, dataSourceID string, ids []string,
) ([]string, error) {
	if readerID == "" {
		return nil, nil
	}
	if ids == nil {
		var err error
		if ids, err = dataSourcePagesGivenAlone(app, readerID, dataSourceID); err != nil {
			return nil, err
		}
	}
	// What judging them asks is read for all of them at once.
	if err := primeRelationRowsRemembered(app, ids); err != nil {
		return nil, err
	}
	if err := primePageShareRoles(app, readerID, ids); err != nil {
		return nil, err
	}
	opens := relationRowOpenerOf(ctx, app, readerID, workspaceID)
	open := []string{}
	for _, id := range ids {
		opened, err := opens(id)
		if err != nil {
			return nil, err
		}
		if !opened {
			continue
		}
		// One of another database says nothing of this one.
		authority, err := loadDatabaseRowPageAuthority(app, id)
		if err != nil {
			return nil, err
		}
		if authority.DataSourceID == dataSourceID {
			open = append(open, id)
		}
	}
	return open, nil
}

// dataSourcePagesGivenAlone are the pages of a database that may open for the
// reader without it: those shared with them, by a rule of the database's, a
// group, their email or a web link they came in through too
// (bootstrapShareRootsSQL); a wiki's pages under one of those; and those
// unlinked from the database's sharing that they have a role in.
func dataSourcePagesGivenAlone(app core.App, readerID, dataSourceID string) ([]string, error) {
	wiki := false
	if err := app.DB().NewQuery(`SELECT [[wiki]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source}`).
		Bind(dbx.Params{"source": dataSourceID}).Row(&wiki); err != nil {
		return nil, err
	}
	given, from := `WITH`+bootstrapShareRootsSQL, "[[shared_roots]]"
	if wiki {
		given, from = bootstrapSharedWalkSQL, "[[shared_pages]]"
	}
	ids := []string{}
	if err := app.DB().NewQuery(given + `
		SELECT DISTINCT [[row_page]].[[id]] FROM ` + from + ` [[given]]
		CROSS JOIN {{leafen_pages}} [[row_page]]
		WHERE [[row_page]].[[id]] = [[given]].[[id]] AND [[row_page]].[[data_source_id]] = {:source}
		ORDER BY [[row_page]].[[id]]
	`).Bind(bootstrapSharedParams(dbx.Params{"source": dataSourceID, "principalId": readerID})).Column(&ids); err != nil {
		return nil, err
	}
	named := make(map[string]bool, len(ids))
	for _, id := range ids {
		named[id] = true
	}
	unlinked, err := loadDatabaseRowAccess(app, readerID, []string{dataSourceID})
	if err != nil || unlinked == nil {
		return ids, err
	}
	for id, role := range unlinked.roles {
		if role > pageAccessRoleNone && !named[id] {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
