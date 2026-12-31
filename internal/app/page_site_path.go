package app

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// markPagesSitePath gives each page of a page list its address on the site it
// is on the web by, its own or that of a page above it (page_site_shown.go),
// while its workspace keeps the published bar on (connection policies'
// siteBanner, on until turned off), and "" for a page on none or with the bar
// turned off. The page list is a page's first read, the one its title comes
// by: the bar over a page opened for the first time on a browser then comes
// with the page, never after it (PublishedSiteBanner — a NAS-class server once
// in six first opens drew the page, then its bar a third of a second later,
// the page moving down). A page on the web by one above it that is closed to the
// reader has none either (siteAddressesTold).
func markPagesSitePath(app core.App, readerID string, pages []*pageResponse) error {
	if len(pages) == 0 {
		return nil
	}
	ids := make([]string, 0, len(pages))
	for _, page := range pages {
		ids = append(ids, page.ID)
	}
	sites, err := sitesTakingPages(context.Background(), app, ids)
	if err != nil {
		return err
	}
	told, err := siteAddressesTold(app, readerID, sites)
	if err != nil {
		return err
	}
	bars := map[string]bool{}
	if len(sites) > 0 {
		workspaces := map[string]bool{}
		for _, site := range sites {
			workspaces[site.WorkspaceID] = true
		}
		if bars, err = workspacesWithoutSiteBar(app, workspaces); err != nil {
			return err
		}
	}
	for _, page := range pages {
		path := ""
		if site, on := sites[page.ID]; on && !bars[site.WorkspaceID] {
			path = told[page.ID]
		}
		page.SitePath = &path
	}
	return nil
}

// workspacesWithoutSiteBar are, of some workspaces, those that keep the
// published bar off.
func workspacesWithoutSiteBar(app core.App, workspaces map[string]bool) (map[string]bool, error) {
	encoded, err := json.Marshal(slices.Collect(maps.Keys(workspaces)))
	if err != nil {
		return nil, err
	}
	off := []string{}
	if err := app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_workspace_connection_policies}}
		WHERE [[site_banner]] = 0 AND [[workspace_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).Column(&off); err != nil {
		return nil, err
	}
	without := make(map[string]bool, len(off))
	for _, id := range off {
		without[id] = true
	}
	return without, nil
}
