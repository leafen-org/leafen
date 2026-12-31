package app

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages under a published page are published with it, a database's rows
// among them, and each of them says so wherever a page says how far it
// reaches: its share button and window, the bar over it, the page list, the
// lists of public pages and the API's answers. All of them ask here, so none
// says a page is for the people invited while anyone on the web reads it.
//
// A page is on the web by its own site, or else by that of the nearest page
// above it whose sharing still reaches it (page_access_ancestors.go): unlinked
// from the pages above, it is in none of theirs. While the organization or the
// page's teamspace keeps publishing off, or the published page is in the
// trash, no one opens what is published, and no page under it is said to be on
// the web; the page published itself keeps its bar in the trash
// (PublishedSiteBanner).
//
// Someone the published page above is closed to hears that the page they have
// is on the web, and not where: the address is that page's, made of its name
// and its ID, and opens everything else on its site (siteAddressesTold).

// pageSite is the published site a page is on the web by.
type pageSite struct {
	PageID          string `db:"page_id"`
	WorkspaceID     string `db:"workspace_id"`
	Slug            string `db:"slug"`
	RootPageID      string `db:"root_page_id"`
	RootContainerID string `db:"root_container_id"`
}

// address is a page's own address at the site: the site's for the page
// published, and for one under it the site's naming that page.
func (site pageSite) address(pageID string) string {
	if site.Slug == "" {
		return ""
	}
	path := pagesAddress("/site/" + url.PathEscape(site.Slug))
	if pageID == site.RootPageID {
		return path
	}
	return path + "?" + url.Values{"page": {pageID}}.Encode()
}

// siteAddressesTold is, of some pages on the web by these sites, by page, each
// one's address for a reader who opens the page published there.
func siteAddressesTold(app core.App, readerID string, sites map[string]pageSite) (map[string]string, error) {
	told, above := map[string]string{}, map[string]bool{}
	for pageID, site := range sites {
		if pageID != site.RootPageID {
			above[site.RootPageID] = true
		}
	}
	open := map[string]bool{}
	if len(above) > 0 {
		var err error
		if open, err = openablePageIDs(app, readerID, slices.Collect(maps.Keys(above))); err != nil {
			return nil, err
		}
	}
	for pageID, site := range sites {
		if pageID == site.RootPageID || open[site.RootPageID] {
			told[pageID] = site.address(pageID)
		}
	}
	return told, nil
}

// sitesTakingPages is, for each of some pages a published site holds, that
// site: the page's own, else the nearest above it. A page holding a database
// published alone is not on the web by it; the database's rows are.
func sitesTakingPages(ctx context.Context, app core.App, pageIDs []string) (map[string]pageSite, error) {
	sites := map[string]pageSite{}
	if len(pageIDs) == 0 {
		return sites, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	// Of two published pages one under the other, a page's place in the nearer
	// one's order is the shorter of the two (public_share_graph_order.go), and
	// the page published has none: the last read is the nearest.
	rows := []pageSite{}
	if err := app.DB().NewQuery(`
		SELECT [[held]].* FROM (
			SELECT [[member]].[[page_id]], [[site]].[[workspace_id]], [[site]].[[slug]], [[site]].[[root_page_id]], [[site]].[[root_container_id]],
				length([[member]].[[position]]) + 1 AS [[depth]]
			FROM {{leafen_public_share_graph_memberships}} [[member]]
			JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[id]] = [[member]].[[share_link_id]]
				AND [[link]].[[source_revision]] = [[member]].[[source_revision]] AND [[link]].[[enabled]] = 1
			JOIN {{leafen_public_sites}} [[site]] ON [[site]].[[root_page_id]] = [[link]].[[root_page_id]]
				AND [[site]].[[share_link_id]] = [[link]].[[id]] AND [[site]].[[root_container_id]] = [[link]].[[root_container_id]]
				AND [[site]].[[published]] = 1
			WHERE [[member]].[[page_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[member]].[[page_id]] != [[member]].[[root_page_id]]
			UNION ALL
			SELECT [[site]].[[root_page_id]], [[site]].[[workspace_id]], [[site]].[[slug]], [[site]].[[root_page_id]], '', 0
			FROM {{leafen_public_sites}} [[site]]
			WHERE [[site]].[[root_page_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[site]].[[root_container_id]] = '' AND [[site]].[[published]] = 1
		) [[held]]
		LEFT JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[held]].[[page_id]]
		LEFT JOIN {{leafen_teamspaces}} [[teamspace]] ON [[teamspace]].[[id]] = [[page]].[[teamspace_id]]
		WHERE COALESCE([[teamspace]].[[disable_publishing]], 0) = 0
		ORDER BY [[held]].[[depth]] DESC, [[held]].[[slug]] DESC
	`).WithContext(ctx).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil || len(rows) == 0 {
		return sites, err
	}
	roots, off := map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		if _, asked := off[row.WorkspaceID]; !asked {
			if off[row.WorkspaceID], err = workspacePublishingTurnedOff(app, row.WorkspaceID); err != nil {
				return nil, err
			}
		}
		if row.PageID != row.RootPageID {
			roots[row.RootPageID] = true
		}
	}
	trashed, err := loadPageTrashEffects(app, slices.Collect(maps.Keys(roots)))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if _, gone := trashed[row.RootPageID]; off[row.WorkspaceID] || gone && row.PageID != row.RootPageID {
			continue
		}
		sites[row.PageID] = row
	}
	return sites, nil
}

// workspacePublishingTurnedOff is publicSharingTurnedOff for a workspace's
// organization.
func workspacePublishingTurnedOff(app core.App, workspaceID string) (bool, error) {
	workspace, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if err != nil {
		return false, err
	}
	return publicSharingTurnedOff(app, workspace.GetString("organization"))
}

type workspaceSitesMemoKey struct{ workspaceID string }

// siteTakingPage is the site a page is on the web by, read by the pages above
// it as they stand: a page just put under a published one is said to be on the
// web at once, though the site takes it in a moment later
// (public_share_graph_upkeep.go).
func siteTakingPage(ctx context.Context, app core.App, workspaceID, pageID string) (pageSite, bool, error) {
	// Most workspaces publish nothing: asked once a read scope.
	any, err := remembered(app, workspaceSitesMemoKey{workspaceID}, func() (bool, error) {
		var any bool
		err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_public_sites}} WHERE [[workspace_id]] = {:id} AND [[published]] = 1)`).
			WithContext(ctx).Bind(dbx.Params{"id": workspaceID}).Row(&any)
		return any, err
	})
	if err != nil || !any {
		return pageSite{}, false, err
	}
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil {
		return pageSite{}, false, err
	}
	sites, err := sitesTakingPages(ctx, app, ids)
	if err != nil {
		return pageSite{}, false, err
	}
	for _, id := range ids {
		site, found := sites[id]
		if !found {
			continue
		}
		// One in the trash is read by no one, whoever published the page above.
		if pageID != site.RootPageID {
			if trashed, err := pageInTrashPath(app, pageID); err != nil || trashed {
				return pageSite{}, false, err
			}
		}
		return site, true, nil
	}
	return pageSite{}, false, nil
}

// populatePublicMutationSiteShown says, in a page's sharing, the site the page is
// on the web by and its address there, and the page above whose site it is,
// where it isn't its own.
func populatePublicMutationSiteShown(ctx context.Context, app core.App, authorization pageAuthorization, state *publicMutationState) error {
	site, found, err := siteTakingPage(ctx, app, state.WorkspaceID, state.PageID)
	if err != nil || !found {
		return err
	}
	reader := authorization.Workspace.PrincipalID
	told, err := siteAddressesTold(app, reader, map[string]pageSite{state.PageID: site})
	if err != nil {
		return err
	}
	state.Published, state.SitePath = true, told[state.PageID]
	if site.RootPageID == state.PageID {
		return nil
	}
	above := publicMutationSiteAbove{PageID: site.RootPageID, Database: site.RootContainerID != ""}
	titles, err := loadPageTitles(ctx, app, reader, state.WorkspaceID, []string{site.RootPageID})
	if err != nil {
		return err
	}
	above.PageTitle = titles[site.RootPageID]
	if above.PageTitle == closedNameAbove {
		// Nor its ID: a site opens at that too (authorizePublicSitePages).
		above.PageID = ""
	}
	if above.Database {
		// Named by the database published alone, for whoever may open its page.
		if above.PageTitle != closedNameAbove {
			names, err := databaseContainerNamesFor(app, readerCloser(app, reader), []string{site.RootContainerID})
			if err != nil {
				return err
			}
			above.PageTitle = databaseNameAsRead(readerCloser(app, reader), names[site.RootContainerID].Title, names[site.RootContainerID].Spans)
		}
	} else if _, err := authorizePublicMutationManager(app, reader, site.RootPageID); err == nil {
		above.CanManage = true
	} else if storageFailure(err) {
		return err
	}
	state.SiteAbove = &above
	return nil
}

// publicContentOfSiteAbove lists, for a page with no site of its own, its place
// on the site of the page above it that it is on the web by, for whoever may
// open them both: at its own address there, by who published that site.
func publicContentOfSiteAbove(app core.App, readerID, workspaceID, pageID string) ([]publicContentItem, error) {
	none := []publicContentItem{}
	page, err := authorizePage(app, readerID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) || err == nil && page.Workspace.WorkspaceID != workspaceID {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	site, found, err := siteTakingPage(context.Background(), app, workspaceID, pageID)
	if err != nil || !found || site.RootPageID == pageID {
		return none, err
	}
	told, err := siteAddressesTold(app, readerID, map[string]pageSite{pageID: site})
	if err != nil || told[pageID] == "" {
		return none, err
	}
	items, _, _, err := workspacePublicContentRowsOf(app, "", workspaceID, "sites", site.RootPageID+"\x00"+site.RootContainerID, textIDCursor{})
	if err != nil || len(items) == 0 {
		return none, err
	}
	items = items[:1]
	items[0].PageID, items[0].DatabaseID, items[0].Title, items[0].Path = pageID, "", page.Page.GetString("title"), told[pageID]
	publicContentItemsAsRead(app, readerID, items)
	return items, nil
}
