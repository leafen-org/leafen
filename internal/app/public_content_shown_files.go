package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A public address gives a file only while what it shows displays it: a
// page's blocks (a suggested one and what a button puts in aside), icon and
// cover, its databases' icons and covers and their forms' pictures, the files, icons and covers of their pages as their
// views list them — never a trashed or unlinked page's, nor a property's
// that visitors (or a view link's maker) aren't shown — and a database
// page's own on its page. A share link or site shows its graph and the published pages its page links
// reach (public_content_page_links.go), a database page's body under its
// database too. A view link shows its one page alone, whatever else its
// maker may read, beside the icons of what that page names
// (public_content_named_icons.go).

// publicContentFileVisible reports whether what the authority shows displays
// the file.
func publicContentFileVisible(
	app core.App, authorization publicVisibilityAuthorization, fileID string, now time.Time,
) (bool, error) {
	visible, err := publicContentLinkedFileVisible(app, authorization, fileID, publicContentFileOwnerKinds, now)
	if err != nil || visible || authorization.ViewerID == "" {
		return visible, err
	}
	return publicViewNamedIconVisible(app, authorization, fileID, now)
}

// publicContentLinkedFileVisible reports whether a page the authority shows,
// or one published page links lead to from it, displays the file by a
// reference of the kinds.
func publicContentLinkedFileVisible(
	app core.App, authorization publicVisibilityAuthorization, fileID string, kinds []string, now time.Time,
) (bool, error) {
	shown := publicShownFiles{app: app, authorization: authorization, reach: newPublicLinkedReach(app, authorization, now)}
	return eachPublicFileReference(app, authorization, fileID, kinds, shown.displays)
}

// publicFileReference is one record of where a file is displayed.
type publicFileReference struct {
	Kind         string `db:"owner_kind"`
	OwnerID      string `db:"owner_id"`
	PageID       string `db:"page_id"`
	PropertyID   string `db:"property_id"`
	DatabasePage bool   `db:"database_page"`
}

// eachPublicFileReference gives the file's references of the kinds on the
// workspace's pages to taken, a window at a time, until one is taken.
func eachPublicFileReference(
	app core.App, authorization publicVisibilityAuthorization, fileID string, kinds []string,
	taken func(publicFileReference) (bool, error),
) (bool, error) {
	params := dbx.Params{
		"fileId": fileID, "workspaceId": authorization.WorkspaceID,
		"ownerId": authorization.Workspace.GetString("owner"), "limit": publicLinkedPageWindow,
		"afterKind": "", "afterOwner": "", "afterPage": "", "afterProperty": "",
	}
	placeholders := make([]string, 0, len(kinds))
	for index, kind := range kinds {
		key := fmt.Sprintf("fileKind%d", index)
		params[key] = kind
		placeholders = append(placeholders, "{:"+key+"}")
	}
	for {
		references := []publicFileReference{}
		// The file's references are found by the file and each one's page by
		// its id; workspace, owner and flags are read after (+), or SQLite
		// reads the workspace's every page and reference. Whether a page is in
		// the trash is asked of a reference that would show, not of each.
		if err := app.DB().NewQuery(`
			SELECT [[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]],
				[[reference]].[[property_id]], [[page]].[[data_source_id]] != '' AS [[database_page]]
			FROM {{leafen_file_references}} [[reference]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[reference]].[[page_id]]
			WHERE [[reference]].[[file_id]] = {:fileId} AND +[[reference]].[[workspace_id]] = {:workspaceId}
				AND [[reference]].[[owner_kind]] IN (` + joinSQL(placeholders) + `)
				AND +[[page]].[[workspace]] = {:workspaceId} AND +[[page]].[[owner]] = {:ownerId}
				AND +[[page]].[[notion_import_staging]] = 0
				AND ([[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]], [[reference]].[[property_id]])
					> ({:afterKind}, {:afterOwner}, {:afterPage}, {:afterProperty})
			ORDER BY [[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]], [[reference]].[[property_id]]
			LIMIT {:limit}
		`).Bind(params).All(&references); err != nil {
			return false, err
		}
		for _, reference := range references {
			if found, err := taken(reference); err != nil || found {
				return found, err
			}
		}
		if len(references) < publicLinkedPageWindow {
			return false, nil
		}
		last := references[len(references)-1]
		params["afterKind"], params["afterOwner"] = last.Kind, last.OwnerID
		params["afterPage"], params["afterProperty"] = last.PageID, last.PropertyID
	}
}

// publicShownFiles decides, for one file request, which references the
// authority shows.
type publicShownFiles struct {
	app           core.App
	authorization publicVisibilityAuthorization
	reach         *publicLinkedReach
}

func (shown publicShownFiles) displays(reference publicFileReference) (bool, error) {
	// A database published alone shows its own block's, sources' and rows'
	// files on its page, and nothing else of that page's
	// (public_database_root.go); its rows' as far as its views show them, as
	// a published page's database shows its rows'.
	alone := shown.authorization.databasesAlone(reference.PageID) != nil
	if alone {
		own, err := publicDatabaseRootShowsFile(shown.app, shown.authorization, reference)
		if err != nil || !own || !publicDatabaseRootRowFile(reference.Kind) {
			return own, err
		}
	}
	pages, err := shown.pagesDisplaying(reference)
	if err != nil {
		return false, err
	}
	for _, pageID := range pages {
		// The page holding a database published alone opens as that
		// database, whose views list its rows.
		opens := alone && pageID == reference.PageID
		if !opens {
			if opens, err = shown.opens(pageID); err != nil {
				return false, err
			}
		}
		if !opens {
			continue
		}
		// Nothing in the trash, or under it, shows.
		trashed, err := pageInTrashPath(shown.app, reference.PageID)
		return err == nil && !trashed, err
	}
	return false, nil
}

// opens reports whether the authority opens the page. A view link opens its
// own page and no other; what its maker may read besides decides nothing
// about files.
func (shown publicShownFiles) opens(pageID string) (bool, error) {
	if shown.authorization.ViewerID != "" {
		return pageID == shown.authorization.RootPageID, nil
	}
	return shown.reach.reachable(pageID)
}

// pagesDisplaying names the pages on which a reference's file shows to a
// visitor.
func (shown publicShownFiles) pagesDisplaying(reference publicFileReference) ([]string, error) {
	switch reference.Kind {
	case productFileReferenceOwnerBlock:
		suggested := 0
		if err := shown.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND (NOT ` + blockStandsSQL("") + ` OR [[type]] = {:button})`).
			Bind(dbx.Params{"id": reference.OwnerID, "button": graphBlockTypeButton}).Row(&suggested); err != nil || suggested > 0 {
			return nil, err
		}
		// A database page's body opens under its database on a share link or
		// site. A view link opens no page under its own.
		if reference.DatabasePage && shown.authorization.ViewerID == "" {
			return shown.withDatabaseOf(reference.PageID)
		}
	case productFileReferenceOwnerPageIcon, productFileReferenceOwnerPageCover:
		// A database's views show its pages' covers.
		if reference.DatabasePage {
			return shown.withDatabaseOf(reference.PageID)
		}
	case productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover:
		live := 0
		if err := shown.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_data_sources}}
			WHERE [[id]] = {:id} AND ` + databaseSourceShownSQL("{:id}")).
			Bind(dbx.Params{"id": reference.OwnerID}).Row(&live); err != nil || live == 0 {
			return nil, err
		}
	case productFileReferenceOwnerDatabaseView:
		if seen, err := shown.viewShown(reference); err != nil || !seen {
			return nil, err
		}
		if reference.DatabasePage && shown.authorization.ViewerID == "" {
			return shown.withDatabaseOf(reference.PageID)
		}
	case productFileReferenceOwnerRow, productFileReferenceOwnerDatabaseRowPageIcon:
		row, found, err := loadPublicFileRow(shown.app, shown.authorization, reference.OwnerID)
		if err != nil || !found {
			return nil, err
		}
		if reference.Kind == productFileReferenceOwnerRow {
			if visible, err := publicPropertyShown(shown.app, shown.authorization, row.SourceID, reference.OwnerID, reference.PropertyID); err != nil || !visible {
				return nil, err
			}
		}
		return row.pages(reference.OwnerID), nil
	default:
		return nil, nil
	}
	return []string{reference.PageID}, nil
}

// viewShown reports whether a visitor of the page a view is on sees it: its
// source is out of the trash and, on another page, in what the address opens
// (publicLinkedDatabaseReadScope).
func (shown publicShownFiles) viewShown(reference publicFileReference) (bool, error) {
	live, err := databaseViewSourceShown(shown.app, reference.OwnerID)
	if err != nil || !live {
		return false, err
	}
	sourcePageID := ""
	if err := shown.app.DB().NewQuery(`SELECT ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + ` FROM {{leafen_database_views}} [[view]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[view]].[[data_source_id]] WHERE [[view]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": reference.OwnerID}).Row(&sourcePageID); err != nil {
		return false, err
	}
	if sourcePageID == reference.PageID {
		return true, nil
	}
	return shown.opens(sourcePageID)
}

// withDatabaseOf is a database page and, while its database lists it, the
// database's page.
func (shown publicShownFiles) withDatabaseOf(pageID string) ([]string, error) {
	row, found, err := loadPublicFileRow(shown.app, shown.authorization, pageID)
	if err != nil || !found {
		return []string{pageID}, err
	}
	return row.pages(pageID), nil
}

// publicFileRow is a live database page as its database holds it.
type publicFileRow struct {
	DatabasePageID string `db:"page_id"`
	SourceID       string `db:"data_source_id"`
	// Apart is one that doesn't open as its database does (database_rows_apart.go).
	Apart bool `db:"apart"`
}

// pages are where the database page shows: its own page, and its database's
// page unless it opens apart from it, which leaves it out of a visitor's
// views (database_row_unlinked_access.go).
func (row publicFileRow) pages(rowID string) []string {
	if row.Apart {
		return []string{rowID}
	}
	return []string{rowID, row.DatabasePageID}
}

// loadPublicFileRow reads a database page out of the trash whose data source
// shows.
func loadPublicFileRow(app core.App, authorization publicVisibilityAuthorization, rowID string) (publicFileRow, bool, error) {
	row := publicFileRow{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[row]].[[page_id]], [[row]].[[data_source_id]],
			`+databaseRowApartSQL("[[row]].[[id]]")+` AS [[apart]]
		FROM {{leafen_database_rows}} [[row]]
		WHERE [[row]].[[id]] = {:rowId} AND +[[row]].[[workspace_id]] = {:workspaceId} AND +[[row]].[[owner]] = {:ownerId}
			AND `+databaseRowNotTrashedSQL("[[row]].[[id]]")+` AND `+databaseSourceShownSQL("[[row]].[[data_source_id]]")+`
	`).Bind(dbx.Params{
		"rowId": rowID, "workspaceId": authorization.WorkspaceID, "ownerId": authorization.Workspace.GetString("owner"),
	}), &row)
	return row, found, err
}

// propertyShownAnyone reports whether anyone reads the property's values
// (database_property_access.go): one out of the trash that its rules show to
// everyone.
func propertyShownAnyone(app core.App, sourceID, rowID, propertyID string) (bool, error) {
	live := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_properties}}
		WHERE [[id]] = {:id} AND [[data_source_id]] = {:sourceId} AND ` + databasePropertyNotTrashedSQL("{:id}")).
		Bind(dbx.Params{"id": propertyID, "sourceId": sourceID}).Row(&live); err != nil || live == 0 {
		return false, err
	}
	reader, err := newDatabasePropertyAccessReaderOfRows(app, "", []string{sourceID}, []string{rowID})
	if err != nil || reader == nil {
		return err == nil, err
	}
	level, err := reader.level(sourceID, propertyID, nil)
	return err == nil && propertyAccessShowsValues(level), err
}
