package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePagesNamingSources puts on the full-page database pages listed the
// one source of their own that alone names them (namingSource,
// databaseNamingSource), while their title is that source's name: the two
// are one value (full_page_database_name.go), so the screen names that
// source, wherever a view of it shows it ("↗ 〈원본〉"), as it names the page
// — a name typed in the page's title or rename box at each key, before it is
// saved (pageNameRecords.ts) — as Notion's head of a view linked to it
// follows each letter in the same frame as the page's sidebar row (seen
// 2026-12-07 in Chrome, two tabs at two times, the source renamed from its
// sidebar row's rename box).
func databasePagesNamingSources(app core.App, pages []*pageResponse) {
	byID := map[string]*pageResponse{}
	for _, page := range pages {
		if page.Kind == pageKindDatabase {
			byID[page.ID] = page
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	encoded, err := json.Marshal(ids)
	if len(ids) == 0 || err != nil {
		return
	}
	rows := []struct {
		PageID  string `db:"page_id"`
		Content string `db:"content"`
	}{}
	// dropped read: names only; unread, a view of the source names it as its
	// own graph holds it until that is read again
	if app.DB().NewQuery(`
		SELECT [[page]].[[id]] AS [[page_id]], [[block]].[[content]]
		FROM {{leafen_pages}} [[page]]
		JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = (
			SELECT [[top]].[[id]] FROM {{leafen_blocks}} [[top]] INDEXED BY [[idx_leafen_blocks_page_order]]
			WHERE [[top]].[[owner]] = [[page]].[[owner]] AND [[top]].[[page_id]] = [[page]].[[id]]
				AND [[top]].[[parent_id]] = '' AND [[top]].[[type]] = 'inline_database'
			ORDER BY [[top]].[[position]], [[top]].[[id]] LIMIT 1)
		JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[owner]] = [[page]].[[owner]]
			AND [[container]].[[page_id]] = [[page]].[[id]] AND [[container]].[[block_id]] = [[block]].[[id]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[page]].[[kind]] = {:kind}
			AND [[container]].[[kind]] = {:own}
	`).Bind(dbx.Params{"ids": string(encoded), "kind": pageKindDatabase, "own": databaseContainerKindSource}).All(&rows) != nil {
		return
	}
	naming := map[string]string{}
	for _, row := range rows {
		if source := databaseNamingSource([]byte(row.Content)); source != "" {
			naming[source] = row.PageID
		}
	}
	if len(naming) == 0 {
		return
	}
	sourceIDs := make([]string, 0, len(naming))
	for id := range naming {
		sourceIDs = append(sourceIDs, id)
	}
	encoded, err = json.Marshal(sourceIDs)
	if err != nil {
		return
	}
	sources := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
		Title  string `db:"title"`
	}{}
	// dropped read: as above
	if app.DB().NewQuery(`
		SELECT [[id]], [[page_id]], [[title]] FROM {{leafen_data_sources}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&sources) != nil {
		return
	}
	for _, source := range sources {
		page := byID[naming[source.ID]]
		if page != nil && source.PageID == page.ID && strings.TrimSpace(source.Title) == strings.TrimSpace(page.Title) {
			page.NamingSource = source.ID
		}
	}
}
