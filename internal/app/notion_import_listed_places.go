package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import holds each Notion page and database once, by its Notion ID, and
// Notion can name one in two places. A wiki's pages are its database's, read
// with its rows, and each also stands as a sub-page (a child_page block) in
// the body it sits under: the wiki's Home, a page of the wiki, or a column
// in either. A page or database chosen to move stands at the top, and in the
// body of the page above it when that one was chosen too. Only the first of
// the two was kept, and the other went without a word: a wiki's Home came
// over with its headings and none of the pages under them, and the report
// didn't say so (2026-12-22, a wiki whose Home listed 15 pages).
//
// What is staged goes through one place (storeNotionDiscoverySources), so
// the second is turned there into what stands for a page elsewhere: a link to
// it where it was listed, in the body's order. A wiki's page is so listed in
// Leafen too (wikiPageLinkMark, child_page_block_moves.go). Pressed, it opens
// the page the import made of the first, and one the import made nothing of
// is a link to it in Notion the report counts (notion_import_link_outside.go).
//
//	first held as            listed again as   stands as
//	a wiki's page (row)      sub-page          the wiki's link to its page
//	another database's row   sub-page          a link to the page
//	a page                   sub-page          a link to the page
//	a database               database          a link to the database
//	the same, same place     either            nothing more: it was read twice
//
// Anything else read twice — a block, a row, a view, a file, a problem — has
// one place in Notion: read again, or moved while the import read, it stands
// where it was read first.

// notionImportListedSuffix names the link a page or database listed again
// comes as, by the Notion ID it links to: a part the import made, with no
// comments of its own (notionMigrationCommentSourcesSQL).
const notionImportListedSuffix = "#listed"

// notionImportListed reports whether a staged source is such a link.
func notionImportListed(sourceID string) bool {
	return strings.HasSuffix(sourceID, notionImportListedSuffix)
}

// notionImportHeldPlace is where the job already holds a page or database.
type notionImportHeldPlace struct {
	SourceID       string `db:"source_id"`
	Kind           string `db:"kind"`
	ParentSourceID string `db:"parent_source_id"`
	ParentKind     string `db:"parent_kind"`
	// Wiki is whether it is a wiki's page.
	Wiki bool `db:"wiki"`
}

// notionImportListsPage reports whether a staged source is a body's listing
// of a sub-page or a database, rather than one its mention found, or a
// database's own place in the page holding it.
func notionImportListsPage(source stagedNotionSource) bool {
	return (source.Kind == "page" || source.Kind == "database") && source.Text == "" && source.ParentSourceID != "" &&
		source.ParentSourceID != notionDatabaseRootPageSourceID(source.SourceID)
}

// placeNotionImportListings turns each sub-page and database the staged
// sources list that the job already holds in another place into a link to it.
func placeNotionImportListings(app core.App, jobID string, sources []stagedNotionSource) ([]stagedNotionSource, error) {
	listed := []string{}
	for _, source := range sources {
		if notionImportListsPage(source) {
			listed = append(listed, source.SourceID)
		}
	}
	if len(listed) == 0 {
		return sources, nil
	}
	encoded, err := json.Marshal(listed)
	if err != nil {
		return nil, err
	}
	// A full-page database stands where the page holding it does.
	places := []notionImportHeldPlace{}
	if err := app.DB().NewQuery(`
		SELECT [[held]].[[source_id]], [[held]].[[kind]],
			COALESCE([[holder]].[[parent_source_id]], [[held]].[[parent_source_id]]) AS [[parent_source_id]],
			COALESCE([[holder]].[[parent_kind]], [[held]].[[parent_kind]]) AS [[parent_kind]],
			[[held]].[[kind]] = 'row' AND EXISTS (
				SELECT 1 FROM {{leafen_notion_import_sources}} AS [[wiki]]
				WHERE [[wiki]].[[job_id]] = {:jobId} AND [[wiki]].[[source_id]] = [[held]].[[parent_source_id]]
					AND [[wiki]].[[kind]] = 'database' AND ` + notionImportWikiMarkedSQL("[[wiki]].[[text]]") + `) AS [[wiki]]
		FROM {{leafen_notion_import_sources}} AS [[held]]
		LEFT JOIN {{leafen_notion_import_sources}} AS [[holder]]
			ON [[holder]].[[job_id]] = {:jobId} AND [[holder]].[[source_id]] = [[held]].[[parent_source_id]]
			AND [[holder]].[[source_id]] = {:holder} || [[held]].[[source_id]]
		WHERE [[held]].[[job_id]] = {:jobId} AND [[held]].[[source_id]] IN (SELECT [[value]] FROM json_each({:listed}))
	`).Bind(dbx.Params{
		"jobId": jobID, "holder": notionDatabaseRootPageSourceID(""), "listed": string(encoded),
	}).All(&places); err != nil || len(places) == 0 {
		return sources, err
	}
	held := make(map[string]notionImportHeldPlace, len(places))
	for _, place := range places {
		held[place.SourceID] = place
	}
	placed := append([]stagedNotionSource(nil), sources...)
	for index, source := range placed {
		place, found := held[source.SourceID]
		if !found || !notionImportListsPage(source) || place.Kind == source.Kind &&
			place.ParentSourceID == source.ParentSourceID && place.ParentKind == source.ParentKind {
			continue
		}
		if placed[index], err = notionImportListedLink(source, place); err != nil {
			return nil, err
		}
	}
	return placed, nil
}

// notionImportListedLink is the link standing where a body lists a page or
// database the job holds elsewhere: pointed at what the import made of it as
// the body's page is published, as any link the source had is
// (resolveNotionImportLinkedBlock).
func notionImportListedLink(source stagedNotionSource, held notionImportHeldPlace) (stagedNotionSource, error) {
	sourceID := source.SourceID + notionImportListedSuffix
	content := map[string]any{notionImportSourceContentKey: sourceID}
	if held.Kind == "database" {
		content["databaseContainerId"] = notionImportPendingDatabasePrefix + source.SourceID
	} else {
		content["childPageId"] = notionImportPendingPagePrefix + source.SourceID
	}
	if held.Wiki {
		content[wikiPageLinkMark] = true
	}
	text, err := encodeNotionParagraphSourcePlan(notionParagraphSourcePlan{
		Spans: []notionParagraphSpan{}, BlockType: graphBlockTypeLinkToPage, Content: content,
	})
	if err != nil {
		return stagedNotionSource{}, err
	}
	return stagedNotionSource{
		SourceID: sourceID, Kind: "block", ParentSourceID: source.ParentSourceID, ParentKind: source.ParentKind,
		Position: source.Position, Title: source.Title, Text: text, History: source.History,
	}, nil
}
