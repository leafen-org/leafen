package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An inline database's page-level and property rules are the database's own:
// the share window of the database opened on its own ("전체 페이지로 열기")
// lists them and adds them, while the share window of the page holding it
// lists none and counts none in its "고급", which holds only who may give
// agents access. Leafen keeps a database's rules by the page holding it, so a
// page's rules and the properties that take one — GET /pages/{pageId}/page-rules
// and /property-access — are read narrowed to one of its databases with
// ?database=, the database's block as its address names it, and a page counts
// in its "고급" only its own database's rules: a full-page database's, or its
// wiki's (pageOwnDatabaseRuleCount). A rule is given or changed as before,
// naming its data source.

// pageRulesDatabaseQuery names the database a page's rules are read for.
const pageRulesDatabaseQuery = "database"

// pageRulesDatabaseOf is the database block a request's rules are read for,
// none when it names none.
func pageRulesDatabaseOf(event *core.RequestEvent) string {
	return strings.TrimSpace(event.Request.URL.Query().Get(pageRulesDatabaseQuery))
}

// databaseBlockSourceIDsSQL selects the data sources the database block
// {:blockId} on page {:pageId} has of its own — none of a linked database's.
const databaseBlockSourceIDsSQL = `SELECT [[member]].[[data_source_id]] FROM {{leafen_database_containers}} [[container]]
		JOIN {{leafen_database_container_sources}} [[member]] ON [[member]].[[container_id]] = [[container]].[[id]]
			AND [[member]].[[source_container_id]] = ''
		WHERE [[container]].[[id]] = {:blockId} AND [[container]].[[page_id]] = {:pageId} AND [[container]].[[kind]] = 'source'`

// pageRulesOfDatabase narrows a page's rules and the properties a rule may
// name to those of the database block given, when one is.
func pageRulesOfDatabase(app core.App, pageID, blockID string, rules publicMutationPageRules) (publicMutationPageRules, error) {
	if blockID == "" {
		return rules, nil
	}
	ids := []string{}
	if err := app.DB().NewQuery(databaseBlockSourceIDsSQL).Bind(dbx.Params{"blockId": blockID, "pageId": pageID}).Column(&ids); err != nil {
		return rules, err
	}
	rules.Rules = slices.DeleteFunc(rules.Rules, func(rule publicMutationPageRule) bool {
		return !slices.Contains(ids, rule.DataSourceID)
	})
	rules.Properties = slices.DeleteFunc(rules.Properties, func(property publicMutationRuleProperty) bool {
		return !slices.Contains(ids, property.DataSourceID)
	})
	return rules, nil
}

// pageOwnDatabaseRuleCount counts, for a page's "고급", its own database's
// page-level rules and its properties' access rules: every one a full-page
// database's page holds, a wiki's own rules on any other page.
func pageOwnDatabaseRuleCount(app core.App, workspaceID string, page *core.Record) (int, error) {
	count := 0
	err := app.DB().NewQuery(`
		SELECT (SELECT COUNT(*) FROM {{leafen_database_page_rules}} [[rule]]
				WHERE [[rule]].[[workspace_id]]={:workspaceId} AND [[rule]].[[page_id]]={:pageId}
					AND ({:own} OR EXISTS (SELECT 1 FROM {{leafen_data_sources}} [[wiki]]
						WHERE [[wiki]].[[id]]=[[rule]].[[data_source_id]] AND [[wiki]].[[wiki]]=1)))
			+ (SELECT COUNT(*) FROM {{leafen_database_property_access}} [[access]]
				JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[access]].[[data_source_id]]
					AND [[source]].[[page_id]]={:pageId} AND [[source]].[[wiki]]=0
				WHERE {:own} AND ` + databasePropertyNotTrashedSQL("[[access]].[[property_id]]") + `)
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pageId": page.Id, "own": pageRecordKind(page) == pageKindDatabase}).Row(&count)
	return count, err
}
