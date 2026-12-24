package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A visitor copies a database published alone (public_database_root.go) as
// its site offers ("템플릿으로 복제" on its own "게시" tab, on by default, and
// the duplicate button over the visitor's screen): the
// copy is the database alone, a full-page database in their private pages
// holding the rows its site lists, as any visitor's copy takes what its site
// shows (public_page_duplicate.go), and a mention of the page holding it
// names that page still, closed as on the site (leaveDatabaseAloneHolder). The
// page holding it never comes along, nor anything else of that page: the
// copy's top is that page's copy made a full-page database — named as the
// database is named, with none of the page's icon, cover, lock, words or
// page settings — its body the database's block alone at its top level, its
// databases the one published, its files those of that block and of the
// database's own sources and rows, and no sub-page of the page under it. Its
// icon is the database's own, taken from what the copy made of it.

// publicLinkDatabaseAlone names the database a link publishes alone at the
// page pageID, none for any other link or page.
func publicLinkDatabaseAlone(app core.App, linkID, pageID string) (string, error) {
	if linkID == "" {
		return "", nil
	}
	container := ""
	err := app.DB().NewQuery(`SELECT [[root_container_id]] FROM {{leafen_public_share_links}}
		WHERE [[id]] = {:link} AND [[root_page_id]] = {:page}`).
		Bind(dbx.Params{"link": linkID, "page": pageID}).Row(&container)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return container, err
}

// databaseAlone names the database a visitor's copy takes alone at the page
// pageID: the database published alone its site's link names there, at the
// copy's top; none for any other copy or page.
func (job storedPageDuplicationJob) databaseAlone(app core.App, pageID string) (string, error) {
	if job.SourcePublicLinkID == "" || pageID != job.SourceRootPageID {
		return "", nil
	}
	return publicLinkDatabaseAlone(app, job.SourcePublicLinkID, pageID)
}

// authorizePublicSiteDuplicate admits a visitor's copy of a page their site
// shows: the page holding a database published alone, named at the site's
// root, stands for the database, as a read of it does
// (authorizePublicDatabaseRootRead).
func authorizePublicSiteDuplicate(app core.App, slug, pageID string, now time.Time) (publicVisibilityAuthorization, error) {
	root, err := authorizePublicSitePages(app, slug, nil, now)
	if err == nil && root.databasesAlone(pageID) != nil {
		return root, nil
	}
	if err != nil && !errors.Is(err, errPublicVisibilityNotFound) {
		return publicVisibilityAuthorization{}, err
	}
	return authorizePublicSitePages(app, slug, []string{pageID}, now)
}

// publicDatabaseAloneCopyOpen fails a copy at the page holding a database
// its link publishes alone once the page no longer holds it, out of the
// trash, as its site then shows nothing (publicDatabaseRootLive).
func publicDatabaseAloneCopyOpen(app core.App, linkID, pageID string) error {
	container, err := publicLinkDatabaseAlone(app, linkID, pageID)
	if err != nil || container == "" {
		return err
	}
	live, err := publicDatabaseRootLive(app, pageID, container)
	if err == nil && !live {
		return errPageDuplicationNotFound
	}
	return err
}

// leaveDatabaseAloneHolder takes out of a copy's page mappings the page
// holding a database the copy takes alone: the copy's top stands for the
// database, not for that page, so a mention of or a link to the page in what
// the copy carries goes on naming the page itself, closed to whoever may not
// read it, as on its site.
func leaveDatabaseAloneHolder(app core.App, jobID string, pages map[string]string) error {
	if len(pages) == 0 {
		return nil
	}
	holders := []string{}
	err := app.DB().NewQuery(`SELECT [[job]].[[source_root_page_id]] FROM {{leafen_page_duplication_jobs}} [[job]]
		JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[id]] = [[job]].[[source_public_link_id]]
			AND [[link]].[[root_page_id]] = [[job]].[[source_root_page_id]] AND [[link]].[[root_container_id]] <> ''
		WHERE [[job]].[[job_id]] = {:job}`).Bind(dbx.Params{"job": jobID}).Column(&holders)
	for _, holder := range holders {
		delete(pages, holder)
	}
	return err
}

// pageDuplicationTopTitle is the name a copy's top takes: a database copied
// alone the database's, as its site lists it (publicDatabaseRootStandIn),
// unnumbered, as its source's copy keeps its own; any other page's copy as
// pageDuplicationCopyTitle names it, numbered in its own workspace when numbered
// says (admitPageDuplicationWith).
func pageDuplicationTopTitle(app core.App, page *core.Record, publicLinkID string, numbered, ownWorkspace bool) (string, error) {
	numbered = numbered && ownWorkspace
	container, err := publicLinkDatabaseAlone(app, publicLinkID, page.Id)
	if err != nil || container == "" {
		if err != nil {
			return "", err
		}
		// A page a site's visitor reads without a name is copied without one (page_duplication_site_names.go).
		if unnamed, err := siteCopyUnnamed(app, publicLinkID, []string{page.Id}); err != nil || unnamed[page.Id] {
			return "", err
		}
		return pageDuplicationCopyTitle(app, page, numbered)
	}
	names, err := databaseContainerNamesFor(app, namedForEveryone, []string{container})
	return names[container].Title, err
}

// pageDuplicationMapsBlocks keeps, of a window of a page's blocks, those its
// copy takes: at a database copied alone, its block alone.
func pageDuplicationMapsBlocks(app core.App, job storedPageDuplicationJob, item storedPageDuplicationItem, blocks []pageDuplicationSourceBlock) ([]pageDuplicationSourceBlock, error) {
	container, err := job.databaseAlone(app, item.SourcePageID)
	if err != nil || container == "" {
		return blocks, err
	}
	kept := []pageDuplicationSourceBlock{}
	for _, block := range blocks {
		if block.ID == container {
			kept = append(kept, block)
		}
	}
	return kept, nil
}

// liftDatabaseAloneBlock stands a database copied alone at the top of its
// copy's body, wherever its block stood on its page: a full-page database's
// body is its database's block alone (keepFullPageDatabaseBody).
func liftDatabaseAloneBlock(app core.App, job storedPageDuplicationJob, item storedPageDuplicationItem, blocks []pageDuplicationSourceBlock) error {
	container, err := job.databaseAlone(app, item.SourcePageID)
	for index := range blocks {
		if container != "" && blocks[index].ID == container {
			blocks[index].ParentID, blocks[index].TargetParentID = "", ""
		}
	}
	return err
}

// pageDuplicationDatabaseAloneSQL holds, at a database copied alone
// ({:aloneContainerId}), for the entities of one kind of its page's
// databases a copy takes: its own sources, their views, properties, items
// and dependencies, and its own views; nothing for any other copy.
func pageDuplicationDatabaseAloneSQL(kind, container string) string {
	if container == "" {
		return ""
	}
	own := ` IN (SELECT [[alone_place]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[alone_place]]
		WHERE [[alone_place]].[[container_id]] = {:aloneContainerId} AND [[alone_place]].[[source_container_id]] = '')`
	switch kind {
	case "data_source":
		return " AND [[item]].[[id]]" + own
	case "view":
		return " AND ([[item]].[[container_id]] = {:aloneContainerId} OR [[item]].[[container_id]] = '' AND [[item]].[[data_source_id]]" + own + ")"
	}
	return " AND [[item]].[[data_source_id]]" + own
}

// databaseAloneCopyFiles keeps, of the file references a copy reads, those
// a copy of a database alone carries from the page holding it
// (databaseAloneCarriesFile); any other copy's, and those of other pages, all.
func databaseAloneCopyFiles(app core.App, job storedPageDuplicationJob, references []pageDuplicationFileReference) ([]pageDuplicationFileReference, error) {
	container, err := job.databaseAlone(app, job.SourceRootPageID)
	if err != nil || container == "" {
		return references, err
	}
	kept := make([]pageDuplicationFileReference, 0, len(references))
	for _, reference := range references {
		carried := reference.SourcePageID != job.SourceRootPageID
		if !carried {
			if carried, err = databaseAloneCarriesFile(app, container, reference); err != nil {
				return nil, err
			}
		}
		if carried {
			kept = append(kept, reference)
		}
	}
	return kept, nil
}

// databaseAloneCarriesFile reports whether a copy of a database alone
// carries a file its page holds: its block's own, its own sources' icons and
// covers and its items' — none of the page's own or its other blocks' and
// databases'.
func databaseAloneCarriesFile(app core.App, container string, reference pageDuplicationFileReference) (bool, error) {
	owner := ""
	switch reference.OwnerKind {
	case productFileReferenceOwnerBlock:
		return reference.OwnerID == container, nil
	case productFileReferenceOwnerDatabaseView:
		return databaseShowsView(app, container, reference.OwnerID)
	case productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover:
		owner = `{:owner}`
	case productFileReferenceOwnerRow, productFileReferenceOwnerDatabaseRowPageIcon:
		owner = `(SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:owner})`
	default:
		return false, nil
	}
	carried := false
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}}
		WHERE [[container_id]] = {:container} AND [[source_container_id]] = '' AND [[data_source_id]] = ` + owner + `)`).
		Bind(dbx.Params{"container": container, "owner": reference.OwnerID}).Row(&carried)
	return carried, err
}

// pageCopyPresentation is how a copy's page presents itself: its icon and
// cover, and whether it is a database copied alone.
type pageCopyPresentation struct {
	Icon, IconType, Cover string
	CoverPosition         int
	DatabaseAlone         bool
}

// pageDuplicationTopPresentation is the presentation a copy's page takes:
// its original's icon and cover, their files named by their copies
// (remapPageDuplicationPageFiles); at a database copied alone, the icon the
// copied database shows (databaseAloneCopyIcon) and no cover.
func pageDuplicationTopPresentation(app core.App, job storedPageDuplicationJob, item storedPageDuplicationItem, source *core.Record) (pageCopyPresentation, error) {
	container, err := job.databaseAlone(app, item.SourcePageID)
	if err != nil {
		return pageCopyPresentation{}, err
	}
	if container != "" {
		icon, iconType, err := databaseAloneCopyIcon(app, item.TargetPageID)
		return pageCopyPresentation{Icon: icon, IconType: iconType, DatabaseAlone: true}, err
	}
	icon, cover, err := remapPageDuplicationPageFiles(app, job.ID, source)
	return pageCopyPresentation{Icon: icon, IconType: source.GetString("icon_type"), Cover: cover, CoverPosition: source.GetInt("cover_position")}, err
}

// set gives the copy's page its presentation; a database copied alone also
// the full-page database's kind, with no words, lock or page settings of the
// page it held (a new full-page database's, initializePageStyleMetadata),
// its name's formatting on its block and sources as a full-page database's.
func (shown pageCopyPresentation) set(target *core.Record) {
	target.Set("icon", shown.Icon)
	target.Set("icon_type", shown.IconType)
	target.Set("cover", shown.Cover)
	target.Set("cover_position", shown.CoverPosition)
	if !shown.DatabaseAlone {
		return
	}
	target.Set("kind", pageKindDatabase)
	target.Set("title_spans", "")
	target.Set("content", "")
	target.Set("is_locked", false)
	target.Set("locked_by", "")
	initializePageStyleMetadata(target)
	initializePageCustomizationMetadata(target)
}

// databaseAloneCopyIcon is the icon a database copied alone shows on its
// copy's page once copied: its first own source's, or, for one of several,
// the icon its block keeps (databaseOfSeveralIcon); none while the copy has
// not made them yet.
func databaseAloneCopyIcon(app core.App, pageID string) (string, string, error) {
	top := struct {
		ID      string `db:"id"`
		Content string `db:"content"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[id]], [[content]] FROM {{leafen_blocks}}
		WHERE [[page_id]] = {:page} AND [[parent_id]] = '' AND [[type]] = 'inline_database' ORDER BY [[id]] LIMIT 1`).
		Bind(dbx.Params{"page": pageID}), &top)
	if err != nil || !found {
		return "", graphDataSourceIconNone, err
	}
	first := struct {
		Icon     string `db:"icon"`
		IconType string `db:"icon_type"`
		Own      int    `db:"own"`
	}{}
	found, err = queryOne(app.DB().NewQuery(`SELECT [[source]].[[icon]], [[source]].[[icon_type]],
			(SELECT COUNT(*) FROM {{leafen_database_container_sources}} WHERE [[container_id]] = {:container} AND [[source_container_id]] = '') AS [[own]]
		FROM {{leafen_database_container_sources}} [[place]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[place]].[[data_source_id]]
		WHERE [[place]].[[container_id]] = {:container} AND [[place]].[[source_container_id]] = ''
		ORDER BY [[place]].[[position]], [[place]].[[data_source_id]] LIMIT 1`).
		Bind(dbx.Params{"container": top.ID}), &first)
	if err != nil || !found {
		return "", graphDataSourceIconNone, err
	}
	icon, iconType := first.Icon, first.IconType
	if first.Own > 1 {
		icon, iconType = databaseOfSeveralIcon(false, "", "", []byte(top.Content), icon, iconType)
	}
	if icon == "" || iconType == "" {
		return "", graphDataSourceIconNone, nil
	}
	return icon, iconType, nil
}

// settleDatabaseAloneCopyIcon gives the top of a copy of a database alone,
// as it is placed, the icon its copied database shows: its sources and their
// files are copied by then.
func settleDatabaseAloneCopyIcon(app core.App, job storedPageDuplicationJob, item storedPageDuplicationItem) error {
	container, err := job.databaseAlone(app, item.SourcePageID)
	if err != nil || container == "" {
		return err
	}
	return refreshPageDuplicationCopyTop(app, job, item)
}
