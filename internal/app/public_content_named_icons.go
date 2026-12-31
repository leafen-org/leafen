package app

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view link's page names the pages and databases it links or mentions that
// its maker may read, and draws their icons
// (public_content_page_link_projection.go, public_content_mentions.go): those
// icons' files are read through the link too, and nothing else of theirs.

// publicViewIconKinds are the references a named icon's file may be held by:
// a block's only as the icon an inline database of several sources keeps of
// its own (database_own_icon.go).
var publicViewIconKinds = []string{
	productFileReferenceOwnerPageIcon, productFileReferenceOwnerDatabaseRowPageIcon,
	productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerBlock,
}

// publicViewNamedIconVisible reports whether the file is the icon of a page
// or database the view link's page names.
func publicViewNamedIconVisible(
	app core.App, authorization publicVisibilityAuthorization, fileID string, now time.Time,
) (bool, error) {
	reach := newPublicLinkedReach(app, authorization, now)
	var names *publicViewNames
	return eachPublicFileReference(app, authorization, fileID, publicViewIconKinds, func(reference publicFileReference) (bool, error) {
		holder := reference.PageID
		if reference.Kind == productFileReferenceOwnerDatabaseRowPageIcon {
			holder = reference.OwnerID
		}
		// Whether its maker reads it comes first: what the page names is read
		// only for an icon they may.
		if readable, err := reach.reachable(holder); err != nil || !readable {
			return false, err
		}
		database := ""
		if reference.Kind == productFileReferenceOwnerBlock {
			drawn, err := databaseBlockDrawingIcon(app, reference.PageID, reference.OwnerID, fileID)
			if err != nil || drawn == "" {
				return false, err
			}
			database = drawn
		}
		if names == nil {
			read, err := readPublicViewNames(app, authorization)
			if err != nil {
				return false, err
			}
			names = &read
		}
		if database != "" {
			return names.databaseHolding(`SELECT {:id}`, database)
		}
		if reference.Kind == productFileReferenceOwnerDataSourceIcon {
			return names.databaseHolding(`SELECT [[container_id]] FROM {{leafen_database_container_sources}}
				WHERE [[data_source_id]] = {:id}`, reference.OwnerID)
		}
		if named, err := names.page(holder); err != nil || named || reference.Kind != productFileReferenceOwnerPageIcon {
			return named, err
		}
		// A full-page database's mention draws its page's icon
		// (database_mention_icon.go).
		return names.databaseHolding(`SELECT [[container]].[[id]] FROM {{leafen_database_containers}} [[container]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[container]].[[page_id]]
			WHERE [[container]].[[page_id]] = {:id} AND [[container]].[[parent_block_id]] = ''
				AND [[page]].[[kind]] = '`+pageKindDatabase+`'`, holder)
	})
}

// databaseBlockDrawingIcon is the database whose mention draws the file as
// the icon its block keeps (database_mention_icon.go), "" when the block is
// no database's or its mention draws another.
func databaseBlockDrawingIcon(app core.App, pageID, blockID, fileID string) (string, error) {
	containers := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_containers}}
		WHERE [[id]] = {:block} AND [[page_id]] = {:page}`).
		Bind(dbx.Params{"block": blockID, "page": pageID}).Column(&containers); err != nil || len(containers) == 0 {
		return "", err
	}
	icons, err := readDatabaseMentionIcons(app, containers)
	if err != nil {
		return "", err
	}
	for _, containerID := range containers {
		icon := icons[containerID]
		if shown, managed := productFilePresentationID(icon.Icon); managed && shown == fileID && icon.IconType == graphDataSourceIconImage {
			return containerID, nil
		}
	}
	return "", nil
}

// publicViewNames is what a view link's page names: the pages and databases
// in its blocks and, when it is a database page, in its own text values, as
// its read shows them. Its databases' text values are asked about one target
// at a time.
type publicViewNames struct {
	app           core.App
	authorization publicVisibilityAuthorization
	pages         map[string]bool
	databases     map[string]bool
	links         *pageLinkReads
}

func readPublicViewNames(app core.App, authorization publicVisibilityAuthorization) (publicViewNames, error) {
	names := publicViewNames{
		app: app, authorization: authorization, pages: map[string]bool{}, databases: map[string]bool{}, links: newPageLinkReads(app),
	}
	owner, rootID := authorization.Workspace.GetString("owner"), authorization.RootPageID
	cursor := ""
	for {
		window, err := loadContentGraphWindowParts(app, owner, rootID, linkedDatabaseReadScope{}, cursor, maxPublicContentGraphItems, false)
		if err != nil {
			return names, err
		}
		items, err := projectPublicBlockText(app, rootID, graphItemsAsTheyStand(window.Items))
		if err != nil {
			return names, err
		}
		for _, item := range items {
			names.collect(item)
		}
		if names.links.err != nil {
			return names, names.links.err
		}
		if !window.HasMore || window.NextCursor == nil {
			return names, nil
		}
		if cursor, err = decodeGraphCursor(*window.NextCursor); err != nil {
			return names, err
		}
	}
}

// collect takes in what a block names: its mentions and links, and the page
// or database a link block opens.
func (names publicViewNames) collect(item graphReadItem) {
	if item.Kind != graphReadKindBlock {
		return
	}
	mapPublicItemSpans(item, func(span map[string]any) (map[string]any, bool) {
		page, database := publicSpanTarget(names.links, span)
		names.pages[page], names.databases[database] = true, true
		return nil, false
	})
	blockType, _ := item.Value["type"].(string)
	if _, linking := publicPageLinkBlockTypes[blockType]; !linking {
		return
	}
	content, _ := item.Value["content"].(map[string]any)
	switch kind, id := publicLinkBlockTarget(content); kind {
	case "page":
		names.pages[id] = true
	case publicLinkKindDB:
		names.databases[id] = true
	}
}

// page reports whether the view link's page names the page: in its blocks,
// or in a text value one of its databases' pages, or its own, shows.
func (names publicViewNames) page(pageID string) (bool, error) {
	if names.pages[pageID] {
		return true, nil
	}
	cells := []struct {
		RowID string `db:"source_page_id"`
		Key   string `db:"block_id"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[reference]].[[source_page_id]], [[reference]].[[block_id]]
		FROM {{leafen_block_page_references}} [[reference]]
		JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[reference]].[[source_page_id]]
		WHERE [[reference]].[[workspace_id]] = {:workspaceId} AND [[reference]].[[target_page_id]] = {:targetId}
			AND (` + databaseReadPageSQL("[[row]].[[data_source_id]]", "[[row]].[[page_id]]") + ` = {:rootId} OR [[row]].[[id]] = {:rootId})
			AND substr([[reference]].[[block_id]], 1, length({:prefix})) = {:prefix}
	`).Bind(dbx.Params{
		"workspaceId": names.authorization.WorkspaceID, "targetId": pageID,
		"rootId": names.authorization.RootPageID, "prefix": pageFieldReferenceCellPrefix,
	}).All(&cells); err != nil {
		return false, err
	}
	for _, cell := range cells {
		propertyID := strings.TrimPrefix(cell.Key, pageFieldReferenceCellPrefix+cell.RowID+":")
		if shown, err := names.cellShown(cell.RowID, propertyID); err != nil || shown {
			return shown, err
		}
	}
	return false, nil
}

// databaseHolding reports whether the view link's page names a database the
// query finds by the ID.
func (names publicViewNames) databaseHolding(query, id string) (bool, error) {
	containers := []string{}
	if err := names.app.DB().NewQuery(query).Bind(dbx.Params{"id": id}).Column(&containers); err != nil {
		return false, err
	}
	for _, containerID := range containers {
		if names.databases[containerID] {
			return true, nil
		}
		cells := []struct {
			RowID      string `db:"row_id"`
			PropertyID string `db:"property_id"`
		}{}
		params := dbx.Params{
			"owner": names.authorization.Workspace.GetString("owner"), "rootId": names.authorization.RootPageID,
			"containerId": containerID,
		}
		pages, err := databasePartPagesSQL(names.app, params, "rootId")
		if err != nil {
			return false, err
		}
		page, err := databaseRowReadPageSQL(names.app, databaseValueSourceSQL, "[[page_id]]")
		if err != nil {
			return false, err
		}
		// Its databases' pages' values by the page, its own by its key.
		if err := names.app.DB().NewQuery(`
			SELECT [[row_id]], [[property_id]] FROM {{leafen_database_row_values}}
			WHERE [[owner]] = {:owner} AND [[page_id]] IN (` + pages + `) AND ` + page + ` = {:rootId} AND instr([[spans]], {:containerId}) > 0
			UNION ALL
			SELECT [[row_id]], [[property_id]] FROM {{leafen_database_row_values}}
			WHERE [[row_id]] = {:rootId} AND +[[owner]] = {:owner} AND instr([[spans]], {:containerId}) > 0
		`).Bind(params).All(&cells); err != nil {
			return false, err
		}
		for _, cell := range cells {
			if shown, err := names.cellShown(cell.RowID, cell.PropertyID); err != nil || shown {
				return shown, err
			}
		}
	}
	return false, nil
}

// cellShown reports whether the view link's page shows a database page's
// value: the page listed there, or the link's own, and the value shown.
func (names publicViewNames) cellShown(rowID, propertyID string) (bool, error) {
	row, found, err := loadPublicFileRow(names.app, names.authorization, rowID)
	if err != nil || !found || row.Apart && rowID != names.authorization.RootPageID {
		return false, err
	}
	return publicPropertyShown(names.app, names.authorization, row.SourceID, rowID, propertyID)
}
