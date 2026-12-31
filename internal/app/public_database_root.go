package app

import (
	"database/sql"
	"errors"
	"html"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in a page published alone from its own share window: its
// visitor reads the database — its
// name, icon, views and rows, each row's page beneath it — and nothing of the
// page holding it. Its address naming that page finds nothing, a mention of
// that page in a row says "no access", and nothing it shows names the page.
//
// Its site and the link that serves it keep the page as their root
// (root_page_id), the page they are deleted, moved and counted with, and
// name the database (root_container_id). The page is in their graph only as
// the place its rows hang from (an anchor): the graph's upkeep takes in the
// database's rows under it and nothing else of it, and every read of the
// graph's pages leaves the anchor out (publicGraphMemberShownSQL), the page
// read at its root standing for the database alone (DatabasesAlone).

// publicGraphMemberShownSQL holds for a graph member a visitor may read as
// itself: any but the page holding a database published alone, given the
// member's and its link's aliases.
func publicGraphMemberShownSQL(member, link string) string {
	return `NOT (` + link + `.[[root_container_id]] <> '' AND ` + member + `.[[page_id]] = ` + link + `.[[root_page_id]])`
}

// publicRootShownSQL is publicGraphMemberShownSQL for a read whose link is
// bound as {:rootPageId} and {:rootContainerId}.
func publicRootShownSQL(member string) string {
	return `NOT ({:rootContainerId} <> '' AND ` + member + `.[[page_id]] = {:rootPageId})`
}

// databasesAlone names the database a read of the page stands for: the
// database published alone, read at its page; none for any other read.
func (authorization publicVisibilityAuthorization) databasesAlone(pageID string) []string {
	if authorization.RootContainerID == "" || pageID != authorization.RootPageID {
		return nil
	}
	return []string{authorization.RootContainerID}
}

// publicDatabaseRootLive reports whether a database published alone is still
// one its page holds, out of the trash, on a page that isn't a database's
// page (whose databases are shared with it, as the page's own are).
func publicDatabaseRootLive(app core.App, pageID, containerID string) (bool, error) {
	var live bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[container]]
		JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[container]].[[page_id]]
			AND [[holder]].[[kind]] != 'database' AND [[holder]].[[data_source_id]] = ''
		WHERE [[container]].[[id]] = {:containerId} AND [[container]].[[page_id]] = {:pageId} AND [[container]].[[kind]] = 'source'
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} [[trash]] WHERE [[trash]].[[container_id]] = [[container]].[[id]]))`).
		Bind(dbx.Params{"containerId": containerID, "pageId": pageID}).Row(&live)
	return live, err
}

// publicDatabaseRootRowSQL holds for a page that is one of the rows of the
// database {:rootContainerId}: a page of one of its own sources.
func publicDatabaseRootRowSQL(page string) string {
	return page + `.[[data_source_id]] IN (SELECT [[root_place]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[root_place]]
		WHERE [[root_place]].[[container_id]] = {:rootContainerId} AND [[root_place]].[[source_container_id]] = '')`
}

// publicDatabaseRootChildrenSQL lists the pages under the page {:parentId}
// holding the database {:rootContainerId} published alone: the database's
// rows, a wiki's at its top, and none of the page's other pages.
func publicDatabaseRootChildrenSQL() string {
	return `SELECT [[root_row]].[[id]] FROM {{leafen_database_container_sources}} [[root_place]]
		JOIN {{leafen_data_sources}} [[root_source]] ON [[root_source]].[[id]] = [[root_place]].[[data_source_id]]
		JOIN {{leafen_database_rows}} [[root_row]] ON [[root_row]].[[owner]] = [[root_source]].[[owner]]
			AND [[root_row]].[[page_id]] = [[root_source]].[[page_id]] AND [[root_row]].[[data_source_id]] = [[root_source]].[[id]]
			AND ([[root_source]].[[wiki]] = 0 OR [[root_row]].[[subitem_parent_id]] = '')
		WHERE [[root_place]].[[container_id]] = {:rootContainerId} AND [[root_place]].[[source_container_id]] = ''
			AND [[root_source]].[[page_id]] = {:parentId} AND [[root_source]].[[id]] NOT IN (` + heldDatabaseSourcesSQL + `)
		UNION ALL ` + heldDatabaseTopRowsSQL("{:parentId}") + ` AND [[stand]].[[source_id]] IN (
			SELECT [[held_place]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[held_place]]
			WHERE [[held_place]].[[container_id]] = {:rootContainerId} AND [[held_place]].[[source_container_id]] = '')`
}

// publicDatabaseRootStandIn is how a database published alone is listed in
// place of its page at its root: its name and its first source's icon, with
// no place above it.
func publicDatabaseRootStandIn(app core.App, closer func() searchMentionCloser, pageID, containerID string) (storedPublicContentPage, error) {
	stand := storedPublicContentPage{ID: pageID, Kind: pageKindDatabase, SortKey: "0:" + pageID}
	names, err := databaseContainerNamesFor(app, closer, []string{containerID})
	if err != nil {
		return stand, err
	}
	stand.Title = names[containerID].Title
	if closer != nil {
		stand.Title = databaseNameAsRead(closer, stand.Title, names[containerID].Spans)
	}
	err = app.DB().NewQuery(`
		SELECT [[source]].[[icon]], [[source]].[[icon_type]]
		FROM {{leafen_database_container_sources}} [[place]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[place]].[[data_source_id]]
		WHERE [[place]].[[container_id]] = {:containerId}
		ORDER BY [[place]].[[position]], [[place]].[[data_source_id]] LIMIT 1
	`).Bind(dbx.Params{"containerId": containerID}).Row(&stand.Icon, &stand.IconType)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return stand, err
}

// publicHeadDescription is the words a public document's head describes the
// page it opens with (publicPageDescription): a database published alone has
// none of its own, as a database's page hasn't.
func publicHeadDescription(app core.App, authorization publicVisibilityAuthorization, pageID string) string {
	if authorization.databasesAlone(pageID) != nil {
		return publicHeadDefaultDescription
	}
	return publicPageDescription(app, authorization.WorkspaceID, pageID)
}

// publicHeadOpeningShape is the opening shape a public document's head says
// (publicOpeningShapeHead): a database published alone opens as a database,
// headed by its icon.
func publicHeadOpeningShape(app core.App, authorization publicVisibilityAuthorization, pageID string) []string {
	alone := authorization.databasesAlone(pageID)
	if alone == nil {
		return publicOpeningShapeHead(app, pageID)
	}
	stand, err := publicDatabaseRootStandIn(app, nil, pageID, alone[0])
	// dropped read: a preview's shape only; unread, the plain one is used
	if err != nil {
		return nil
	}
	shape := publicOpeningWords(pageKindDatabase, false, stand.Icon, stand.IconType, false, false)
	return []string{`<meta name="` + publicOpeningShapeMetaName + `" content="` + html.EscapeString(shape) + `" />`}
}

// publicListedAsRead names the pages a public read lists as their visitor
// reads them (publicSummariesAsRead), but for a database published alone,
// which its stand-in at its root names by the database's own name, nothing
// of its page's.
func publicListedAsRead(
	app core.App, closer func() searchMentionCloser, authorization publicVisibilityAuthorization, summaries []publicContentPageSummary,
) {
	if authorization.RootContainerID == "" {
		publicSummariesAsRead(app, closer, summaries)
		return
	}
	at := slices.IndexFunc(summaries, func(summary publicContentPageSummary) bool { return summary.ID == authorization.RootPageID })
	if at < 0 {
		publicSummariesAsRead(app, closer, summaries)
		return
	}
	rest := slices.Concat(summaries[:at], summaries[at+1:])
	publicSummariesAsRead(app, closer, rest)
	copy(summaries[:at], rest[:at])
	copy(summaries[at+1:], rest[at:])
}

// publicDatabaseRootShowsFile reports whether a database published alone
// shows a file its page holds: its own block's, an icon or cover of a source
// it shows while that source stands, or a value's or icon of one of its own
// rows — which then shows as far as its views show that row
// (publicShownFiles.displays). Nothing else of the page's, nor of the other
// databases on it, shows.
func publicDatabaseRootShowsFile(app core.App, authorization publicVisibilityAuthorization, reference publicFileReference) (bool, error) {
	var shown bool
	switch reference.Kind {
	case productFileReferenceOwnerBlock:
		return reference.OwnerID == authorization.RootContainerID, nil
	case productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover:
		err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} [[place]]
			WHERE [[place]].[[container_id]] = {:containerId} AND [[place]].[[data_source_id]] = {:sourceId})
			AND EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[id]] = {:sourceId} AND ` + databaseSourceShownSQL("{:sourceId}") + `)`).
			Bind(dbx.Params{"containerId": authorization.RootContainerID, "sourceId": reference.OwnerID}).Row(&shown)
		return shown, err
	case productFileReferenceOwnerDatabaseView:
		return databaseShowsView(app, authorization.RootContainerID, reference.OwnerID)
	case productFileReferenceOwnerRow, productFileReferenceOwnerDatabaseRowPageIcon:
		err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_rows}} [[root_row]]
			WHERE [[root_row]].[[id]] = {:rowId} AND ` + publicDatabaseRootRowSQL("[[root_row]]") + `)`).
			Bind(dbx.Params{"rootContainerId": authorization.RootContainerID, "rowId": reference.OwnerID}).Row(&shown)
		return shown, err
	}
	return false, nil
}

// publicDatabaseRootRowFile holds for a reference kind a database published
// alone shows as its views show the row holding it.
func publicDatabaseRootRowFile(kind string) bool {
	return kind == productFileReferenceOwnerRow || kind == productFileReferenceOwnerDatabaseRowPageIcon
}

// publicDatabaseRootTakesSQL holds for a page joining a graph under a member,
// given their and the graph's link's aliases: under the page holding a
// database published alone, only that database's rows join.
func publicDatabaseRootTakesSQL(page, member, link string) string {
	return `(` + link + `.[[root_container_id]] = '' OR ` + member + `.[[page_id]] != ` + link + `.[[root_page_id]]
		OR ` + page + `.[[data_source_id]] IN (SELECT [[taken_place]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[taken_place]]
			WHERE [[taken_place]].[[container_id]] = ` + link + `.[[root_container_id]] AND [[taken_place]].[[source_container_id]] = ''))`
}

// authorizePublicDatabaseRootRead admits a public read naming a page outside
// what its address shows by name: the page holding a database published
// alone, read as the database alone at its root (a visitor's next window of
// it, or its open tab asking whether it still shows), or else a page a chain
// of published page links reaches (authorizePublicLinkedContentPage).
func authorizePublicDatabaseRootRead(app core.App, input publicContentSnapshotRequest, now time.Time) (publicVisibilityAuthorization, error) {
	var root publicVisibilityAuthorization
	var err error
	if input.SourceKind == publicContentSourceShare {
		root, err = authorizePublicSharePages(app, input.Token, nil, now)
	} else {
		root, err = authorizePublicSitePages(app, input.SiteSlug, nil, now)
	}
	if err == nil && root.databasesAlone(input.PageID) != nil {
		return root, nil
	}
	if err != nil && !errors.Is(err, errPublicVisibilityNotFound) {
		return publicVisibilityAuthorization{}, err
	}
	return authorizePublicLinkedContentPage(app, input, now)
}
