package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's favorite database pages — a database's rows and templates,
// which the sidebar's page list doesn't carry — come with the first batch's
// favorites, listed among the sidebar's and the library's favorites; what
// each shows is read as the library reads
// rows it doesn't hold. So does People's own database page, which is in no
// one's page list (people_database.go) and which the library lists among
// the favorites of whoever stars it. Only pages the
// person can still read are listed, every one of them: one they no longer
// read is left out before any is counted, so it takes no place of another.

type storedDatabasePageFavorite struct {
	PageID   string `db:"page_id"`
	Revision int    `db:"revision"`
}

func bootstrapDatabasePageFavorites(app core.App, principalID string) ([]pageFavoriteProjection, error) {
	return databasePageFavoritesWhere(app, principalID, "1", dbx.Params{})
}

// changedDatabasePageFavorites are those of pages changed since a list
// (bootstrap_page_changes.go): a row's page the person made a favorite, or
// one renamed elsewhere, comes with its favorite as the first batch has it,
// not among the pages the person may no longer see, which would take it out
// of the favorites until the list was read whole again (as it did in
// a workspace whose pages kept changing).
func changedDatabasePageFavorites(app core.App, principalID string, ids []string) ([]pageFavoriteProjection, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return databasePageFavoritesWhere(app, principalID, `[[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`,
		dbx.Params{"ids": string(encoded)})
}

// databasePageFavoritesWhere are the person's favorite database pages where
// an SQL condition on [[page]] holds.
func databasePageFavoritesWhere(app core.App, principalID, where string, params dbx.Params) ([]pageFavoriteProjection, error) {
	params["principalId"] = principalID
	rows := []storedDatabasePageFavorite{}
	if err := app.DB().NewQuery(`
		SELECT [[favorite_state]].[[page_id]], [[favorite_state]].[[revision]]
		FROM {{leafen_page_favorites}} [[favorite_state]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[favorite_state]].[[page_id]]
		WHERE [[favorite_state]].[[principal_id]] = {:principalId} AND [[favorite_state]].[[favorite]] = 1
			AND [[page]].[[in_trash]] = FALSE AND (NOT ` + bootstrapSidebarKindSQL("[[page]]") + `
				OR [[page]].[[id]] IN (SELECT [[page_id]] FROM {{leafen_workspace_people_databases}})) AND (` + where + `)
		ORDER BY [[favorite_state]].[[updated]], [[favorite_state]].[[page_id]]
	`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	// One read scope for them all: a database's page is read once.
	app = withAccessMemo(app)
	favorites := []pageFavoriteProjection{}
	for _, row := range rows {
		reads, err := databasePageFavoriteReads(app, principalID, row.PageID)
		if err != nil {
			return nil, err
		}
		if reads {
			favorites = append(favorites, pageFavoriteProjection{PageID: row.PageID, Favorite: true, Revision: row.Revision})
		}
	}
	return favorites, nil
}

// bootstrapDatabasePageDatabaseFavorites are the person's favorites among the
// databases in the bodies of such pages, a row's or a template's, which no
// batch's pages hold either, those taken out with them as
// bootstrapDatabaseFavorites lists them: of the changed ids alone, or of every
// one with ids nil. Listed on the batch's pages alone, a database in a row's
// page made a favorite left the sidebar at the next read of the list, and its
// star, off again, answered a press with an error, its revision unknown.
func bootstrapDatabasePageDatabaseFavorites(app core.App, principalID string, ids []string) ([]databaseFavoriteProjection, error) {
	params, within := dbx.Params{"principalId": principalID}, "1"
	if ids != nil {
		if len(ids) == 0 {
			return nil, nil
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		params["ids"], within = string(encoded), `[[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`
	}
	holders := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[page]].[[id]] FROM {{leafen_database_favorites}} [[favorite_state]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[favorite_state]].[[page_id]]
		WHERE [[favorite_state]].[[principal_id]] = {:principalId} AND [[page]].[[in_trash]] = FALSE
			AND [[page]].[[data_source_id]] != '' AND NOT ` + bootstrapSidebarKindSQL("[[page]]") + ` AND (` + within + `)
	`).Bind(params).Column(&holders); err != nil {
		return nil, err
	}
	if len(holders) == 0 {
		return nil, nil
	}
	app = withAccessMemo(app)
	read := make(map[string]bool, len(holders))
	for _, holder := range holders {
		reads, err := databasePageFavoriteReads(app, principalID, holder)
		if err != nil {
			return nil, err
		}
		if reads {
			read[holder] = true
		}
	}
	return bootstrapDatabaseFavorites(app, principalID, read)
}

// databasePageFavoriteReads is whether the person still reads a favorite
// database page: People's own by People's rule (a restricted member reads
// none of it), a row or template by its database's.
func databasePageFavoriteReads(app core.App, principalID, pageID string) (bool, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if storageFailure(err) {
		return false, err
	}
	if err == nil && !isDatabaseRowPageRecord(page) {
		if _, _, people, err := peopleDatabasePageOf(app, page); err != nil || people {
			if err != nil {
				return false, err
			}
			_, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
			if isPermissionDenied(err) {
				return false, nil
			}
			return err == nil, err
		}
	}
	// One in the trash, a template's included, is out of favorites, as the
	// library reads it (pageVisitWorkspace): there itself, with its database,
	// or with the page holding that. Listed while the page holding it was
	// there, it stayed in the lists of an open screen, which had read it, and
	// not in those of one opened then. The page holding it is read once for
	// all its favorites; only one there has its rows read as from the trash,
	// which leaves a row the person reads without that page theirs.
	authority, err := authorizeDatabaseRowOrTemplatePage(app, principalID, pageID, permissionWorkspaceRead)
	if err == nil && authority.TrashedAt == 0 {
		trashed, trashErr := pageInTrashPath(app, authority.ContainerPageID)
		if trashErr != nil {
			return false, trashErr
		}
		if trashed {
			authority, _, err = readTrashedSourceRowPage(app, principalID, pageID, authority, nil)
		}
	}
	if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil
	}
	return err == nil && authority.TrashedAt == 0, err
}
