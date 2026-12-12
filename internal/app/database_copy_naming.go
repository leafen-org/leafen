package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a full-page database's copy is named, read from its database's block
// (page_duplication_database_name.go): numbered as any page, or keeping its
// name — its own sources all in the trash, which the copy takes none of, or
// two or more of them its page names it apart from, which take the numbers.
// The page list says which of the two a database page is (copyNaming), so
// the copy the list shows at the press is named as the server names it.
const (
	databaseCopyNamingKept    = "kept"
	databaseCopyNamingSources = "sources"
)

// databaseCopyNaming is how the copy of the full-page database whose block
// content is raw is named: "" numbered, databaseCopyNamingKept keeping its
// name, databaseCopyNamingSources keeping its name and numbering its sources.
func databaseCopyNaming(raw []byte) string {
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(raw))
	switch {
	case err != nil:
		return ""
	case len(content.ownDataSourceIDs()) > 0 && len(content.liveOwnDataSourceIDs()) == 0:
		return databaseCopyNamingKept
	case len(databaseSeveralOwnSources(raw)) > 0:
		return databaseCopyNamingSources
	}
	return ""
}

// databaseSeveralOwnSources is a database block's own sources when two or
// more of them, all out of the trash and none shown from another database
// beside them, leave its page naming it; none otherwise. A database with a
// source in the trash or one shown from another database keeps the naming
// its copy had before.
func databaseSeveralOwnSources(raw []byte) []string {
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(raw))
	if err != nil {
		return nil
	}
	own := content.ownDataSourceIDs()
	_, named := databaseOwnSources(raw)
	if len(own) < 2 || len(content.liveOwnDataSourceIDs()) != len(own) || len(named) != len(own) ||
		databaseShowsLinkedSources(raw) {
		return nil
	}
	return own
}

// markDatabaseCopyNaming says, of the full-page database pages listed, how
// their copies are named. A source added or put away lists the page again
// (page_list_changes_schema.go).
func markDatabaseCopyNaming(app core.App, pages []*pageResponse) error {
	byID := map[string]*pageResponse{}
	ids := []string{}
	for _, page := range pages {
		if page.Kind == pageKindDatabase && !page.ViewBlock {
			byID[page.ID] = page
			ids = append(ids, page.ID)
		}
	}
	encoded, err := json.Marshal(ids)
	if len(ids) == 0 || err != nil {
		return err
	}
	rows := []struct {
		PageID  string `db:"page_id"`
		Content string `db:"content"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]] AS [[page_id]], [[block]].[[content]]
		FROM {{leafen_pages}} [[page]]
		JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = ` + fullPageDatabaseContainerSQL + `
		JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[container]].[[block_id]] AND [[block]].[[page_id]] = [[container]].[[page_id]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		byID[row.PageID].CopyNaming = databaseCopyNaming([]byte(row.Content))
	}
	return nil
}
