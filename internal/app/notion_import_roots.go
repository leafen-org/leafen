package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages and databases chosen to move are the import's roots, read in
// their order. One chosen together with a page above it, or with the wiki or
// database it is a page of, comes with that one, in its place there: read on
// its own first it stood at the top and was missing from its database, and
// read after it, a wiki's page's body was staged as an ordinary page's, which
// ended the import (2026-12-22, a wiki moved with one of its pages, in either
// order). So it is passed by, by the scan and the run alike.

// notionImportRootClimb is how far up a root's parents are read.
const notionImportRootClimb = 64

func notionImportRootKind(payload notionImportJobPayload, index int) string {
	if index >= 0 && index < len(payload.RootKinds) {
		return payload.RootKinds[index]
	}
	return "page"
}

func notionDatabaseRootPageSourceID(databaseID string) string {
	return "notion-database-root-page:" + databaseID
}

// notionImportPassesRoot reports whether the root the job stands at is passed
// by: the plan leaves it out, with all under it, or it comes with another
// root. A root already begun goes on.
func notionImportPassesRoot(
	ctx context.Context, app core.App, client notionProviderClient, jobID string, payload notionImportJobPayload,
	runPlan *notionMigrationRunPlan,
) (bool, error) {
	rootID := payload.RootIDs[payload.RootIndex]
	if runPlan.skips(rootID) {
		return true, nil
	}
	if payload.RootStaged || len(payload.RootIDs) < 2 {
		return false, nil
	}
	var held int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_notion_import_sources}} WHERE [[job_id]] = {:jobId} AND [[source_id]] = {:sourceId}
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": rootID}).Row(&held); err != nil || held > 0 {
		return held > 0, err
	}
	under, err := client.rootUnderAnother(ctx, rootID, payload.RootIDs, runPlan.skips)
	return under.found, err
}

// notionRootUnder is whether a root is under another, its title as Notion
// lists it, and how many reads telling so took.
type notionRootUnder struct {
	found bool
	title string
	reads int
}

// rootUnderAnother climbs from a root through what holds it to another of the
// roots. Notion gives a page's, a database's and a block's parent alike by
// its block; above one it doesn't let the connection read nothing is known,
// and one left out (skips) brings nothing under it.
func (client notionProviderClient) rootUnderAnother(
	ctx context.Context, rootID string, rootIDs []string, skips func(string) bool,
) (notionRootUnder, error) {
	others := make(map[string]bool, len(rootIDs))
	for _, id := range rootIDs {
		others[notionScopeID(id)] = notionScopeID(id) != notionScopeID(rootID)
	}
	under := notionRootUnder{}
	for id := rootID; under.reads < notionImportRootClimb; {
		block, err := client.block(ctx, id)
		if notionProviderRefused(err) {
			return under, nil
		}
		if err != nil {
			return under, err
		}
		if under.reads++; id == rootID {
			under.title = block.ChildPage.Title + block.ChildDatabase.Title
		}
		id = block.Parent.PageID + block.Parent.DatabaseID + block.Parent.BlockID
		if id == "" || skips(id) {
			return under, nil
		}
		if others[notionScopeID(id)] {
			under.found = true
			return under, nil
		}
	}
	return under, nil
}

// scanNotionMigrationRoot passes a chosen root by that comes with another, as
// the run does, so what the scan counts is what comes; it keeps its title
// (titleRoot). False for any other item of the scan.
func scanNotionMigrationRoot(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange,
	item notionMigrationScanItem,
) (bool, error) {
	if item.ParentID != "" || item.Kind != "page" && item.Kind != "database" {
		return false, nil
	}
	rootIDs := []string{}
	if err := store.app.DB().NewQuery(`
		SELECT json_extract([[root]].[[value]], '$.id') FROM {{leafen_notion_migrations}} AS [[migration]], json_each([[migration]].[[roots_json]]) AS [[root]]
		WHERE [[migration]].[[id]] = {:id}
	`).Bind(dbx.Params{"id": store.migrationID}).Column(&rootIDs); err != nil || len(rootIDs) < 2 {
		return false, err
	}
	under, err := client.rootUnderAnother(ctx, item.ID, rootIDs, func(string) bool { return false })
	if err != nil || !under.found {
		change.extra += under.reads
		return false, err
	}
	change.extra += under.reads - 1
	return true, store.titleRoot(item.ID, "", under.title)
}
