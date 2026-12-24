package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Notion wiki is a database (database_type "wiki") whose Home shows the page
// it was made from: its blocks are the wiki's own children, listed by the
// wiki's ID, while its views list the Home first and Notion refuses to give
// that one ("Unsupported view type: page"; seen 2026-12-22, Notion-Version
// 2026-03-11, on a page turned into a wiki under a test page). It comes over
// as a Leafen wiki (wiki_database.go): the page that holds it is an ordinary
// page whose body is the Home's blocks, the database's block after them, and
// its data source is the wiki's, so the page shows its Home and its pages
// are the wiki's. Before, it came over as a database's own page with its
// table views alone, the Home gone.

// notionImportWikiMark marks the staged page and database of a wiki in their
// presentation.
type notionImportWikiMark struct {
	Wiki bool `json:"wiki,omitempty"`
}

// notionImportWikiDatabasePosition is the place a wiki's database takes in
// its page: after every block of the Home, as a wiki's database block stands
// after the page's blocks.
const notionImportWikiDatabasePosition = 1 << 30

// notionProviderIsWiki reports whether a Notion database is a wiki.
func notionProviderIsWiki(object notionProviderObject) bool {
	return object.Object == "database" && object.DatabaseType == "wiki"
}

// notionImportWikiHomeDiscovery is how the page holding a database is staged:
// a wiki's waits for its Home's blocks to be read, any other's holds nothing
// more.
func notionImportWikiHomeDiscovery(database notionProviderObject) string {
	if notionProviderIsWiki(database) {
		return notionImportPageDiscoveryPending
	}
	return ""
}

// notionImportHeldDatabasePosition is a database's place in the page holding
// it (notionImportWikiDatabasePosition for a wiki's).
func notionImportHeldDatabasePosition(database notionProviderObject) int {
	if notionProviderIsWiki(database) {
		return notionImportWikiDatabasePosition
	}
	return 0
}

// notionImportSourceIsWiki reports whether a staged page or database is a
// wiki's, by its presentation.
func notionImportSourceIsWiki(text string) bool {
	encoded, presented := strings.CutPrefix(text, notionPresentationSourcePrefix)
	mark := notionImportWikiMark{}
	return presented && json.Unmarshal([]byte(encoded), &mark) == nil && mark.Wiki
}

// notionImportWikiMarkedSQL is whether a staged source's text says it is a
// wiki's, as notionImportSourceIsWiki reads it.
func notionImportWikiMarkedSQL(text string) string {
	return `(instr(` + text + `, '"wiki":true') > 0)`
}

// notionImportWikiHome is the Notion wiki whose Home a staged page's blocks
// are, by the page holding it; false for any other page.
func notionImportWikiHome(sourceID string) (string, bool) {
	return strings.CutPrefix(sourceID, notionDatabaseRootPageSourceID(""))
}

// openNotionMigrationWikiHome makes the page an earlier run made to hold a
// wiki's database, when it brought wikis as full-page databases, the ordinary
// page a wiki's is, before the run again writes the wiki's Home in it: a
// full-page database's page holds nothing but its database, and the run ended
// there (2026-12-22, a wiki moved by a build from before run again). True
// when it was one.
func openNotionMigrationWikiHome(app core.App, payload notionImportJobPayload, source storedNotionSource, pageID string) (bool, error) {
	if payload.MigrationID == "" || !notionImportSourceIsWiki(source.Text) {
		return false, nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	if !isFullPageDatabase(page) {
		return false, nil
	}
	return true, savePageKind(app, pageAuthorization{
		Workspace: workspaceAuthorization{OwnerID: payload.AuthorityOwnerID}, Page: page,
	}, pageKindPage)
}

// notionImportWikiHomeView reports whether a view Notion refused is a wiki's
// Home, which comes over as the wiki's page.
func notionImportWikiHomeView(payload notionImportJobPayload, err error) bool {
	status := &notionProviderStatusError{}
	return payload.DatabaseWiki && errors.As(err, &status) && status.status == http.StatusBadRequest
}

// markNotionImportWikis makes each wiki the job made a wiki: its data source
// the wiki's. It runs as the job's pages are published, so a wiki shows as
// one once it shows at all.
func markNotionImportWikis(app core.App, jobID string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}} SET [[wiki]] = 1
		WHERE [[wiki]] = 0 AND [[id]] IN (
			SELECT [[mapping]].[[native_id]] FROM {{leafen_notion_import_mappings}} AS [[mapping]]
			JOIN {{leafen_notion_import_sources}} AS [[source]]
				ON [[source]].[[job_id]] = [[mapping]].[[job_id]] AND [[source]].[[source_id]] = [[mapping]].[[source_id]]
				AND [[source]].[[kind]] = 'database'
			WHERE [[mapping]].[[job_id]] = {:jobId} AND [[mapping]].[[kind]] = 'data_source'
				AND [[source]].[[parent_source_id]] = {:holder} || [[source]].[[source_id]]
				AND ` + notionImportWikiMarkedSQL("[[source]].[[text]]") + `)
	`).Bind(dbx.Params{"jobId": jobID, "holder": notionDatabaseRootPageSourceID("")}).Execute()
	return err
}
