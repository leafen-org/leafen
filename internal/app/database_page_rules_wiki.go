package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A wiki takes no new page-level rule (its share window's advanced part
// has no page-level section): a rule naming
// a wiki's own data source is refused, through the API and an agent's
// leafen_call alike, with the way that does give the wiki's pages to people.
// A rule given before this was refused stays — taking it away would change who
// opens the wiki's pages — and the wiki's share window lists it under "고급",
// where a person sees it and changes or deletes it; the rules list names only
// the wiki's properties such a rule names (loadDatabasePageRules), so nothing
// there offers a new one.

// errDatabasePageRuleOnWiki refuses a new rule on a wiki's data source.
var errDatabasePageRuleOnWiki = publicMutationRefused("dataSourceId is a wiki's, and a wiki takes no new page-level rule: " +
	"share the wiki, or the pages in it, with the people instead (POST /pages/{pageId}/public-mutations, action grant_permission); " +
	"a rule it has from before is listed by GET /pages/{pageId}/page-rules, to change or delete")

// pageWikiSource tells whether a data source is the wiki's own on the page.
func pageWikiSource(app core.App, workspaceID, pageID, sourceID string) (bool, error) {
	wiki := false
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_data_sources}}
			WHERE [[id]]={:sourceId} AND [[page_id]]={:pageId} AND [[workspace_id]]={:workspaceId} AND [[wiki]]=1)
	`).Bind(dbx.Params{"sourceId": sourceID, "pageId": pageID, "workspaceId": workspaceID}).Row(&wiki)
	return wiki, err
}
