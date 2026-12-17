package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// markPagesSitePath gives each page of a page list the address of the site
// it is published as, while its workspace keeps the published bar on
// (connection policies' siteBanner, on until turned off), and "" for a page
// published as none or with the bar turned off. The page list is a page's
// first read, the one its title comes by: the bar over a page opened for
// the first time on a browser then comes with the page, never after it
// (PublishedSiteBanner — a NAS-class server once in six first opens drew
// the page, then its bar a third of a second later, the page moving down).
// A database published alone is the database's site, not its page's.
func markPagesSitePath(app core.App, pages []*pageResponse) error {
	if len(pages) == 0 {
		return nil
	}
	ids := make([]string, 0, len(pages))
	for _, page := range pages {
		ids = append(ids, page.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows := []struct {
		PageID string `db:"page_id"`
		Slug   string `db:"slug"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[site]].[[root_page_id]] AS [[page_id]], [[site]].[[slug]]
		FROM {{leafen_public_sites}} [[site]]
		LEFT JOIN {{leafen_workspace_connection_policies}} [[policy]] ON [[policy]].[[workspace_id]] = [[site]].[[workspace_id]]
		WHERE [[site]].[[root_page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[site]].[[published]] = 1 AND [[site]].[[root_container_id]] = '' AND [[site]].[[slug]] != ''
			AND COALESCE([[policy]].[[site_banner]], 1) = 1
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return err
	}
	paths := make(map[string]string, len(rows))
	for _, row := range rows {
		paths[row.PageID] = pagesAddress("/site/" + row.Slug)
	}
	for _, page := range pages {
		path := paths[page.ID]
		page.SitePath = &path
	}
	return nil
}
