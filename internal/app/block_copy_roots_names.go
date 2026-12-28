package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Blocks chosen side by side and copied together are each a copy of its own:
// each database and linked view among them is named as one, "Name (1)", but
// for those that stand inside another block where they go (carriedBlockIds),
// a toggle pasted with a database in it, say, whose copies keep their names.
// What one of them carries names the copies of what it carries; a line beside
// a database goes on naming the first database, as it would copied alone. A
// button works on the copies beside it all the same
// (page_duplication_button_steps.go), and databases relate to each other's.

// blockCopyNumberedRoots are the blocks a copy was sent for that are named as
// copies: none where it keeps its names (KeepName).
func blockCopyNumberedRoots(app core.App, job storedBlockMoveJob) ([]string, error) {
	placement, err := loadBlockMovePlacement(app, job.ID)
	if err != nil || placement.KeepName {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(placement.rootsOf(job)), func(id string) bool { return slices.Contains(placement.Carried, id) }), nil
}

// blockCopyNamesWithinRoot takes out of what a copied block names the copies
// of what another of the blocks sent for carries, each by its ID in `names`,
// where the copy was sent for several.
func blockCopyNamesWithinRoot(app core.App, jobID, blockID string, names ...map[string]string) error {
	named := 0
	for _, copies := range names {
		named += len(copies)
	}
	if named == 0 {
		return nil
	}
	placement, err := loadBlockMovePlacement(app, jobID)
	if err != nil || len(placement.Roots) < 2 || placement.BodyCopy != "" {
		return err
	}
	root, err := blockCopyRootOf(app, jobID, blockID)
	if err != nil {
		return err
	}
	for _, copies := range names {
		for source := range copies {
			holder, err := blockCopyRootHolding(app, jobID, strings.TrimPrefix(source, notionMarkdownDataSourceAddress))
			if err != nil {
				return err
			}
			if holder != root {
				delete(copies, source)
			}
		}
	}
	return nil
}

// blockCopyRootOf is the one of the blocks a copy was sent for that a block it
// copies is, or is inside; none for a block it doesn't copy.
func blockCopyRootOf(app core.App, jobID, blockID string) (string, error) {
	root := ""
	err := app.DB().NewQuery(`
		WITH RECURSIVE [[up]] ([[id]],[[parent_id]],[[depth]]) AS (
			SELECT [[block_id]],[[parent_id]],[[depth]] FROM {{leafen_block_move_items}} WHERE [[job_id]]={:jobId} AND [[block_id]]={:blockId}
			UNION ALL
			SELECT [[item]].[[block_id]],[[item]].[[parent_id]],[[item]].[[depth]] FROM [[up]]
			JOIN {{leafen_block_move_items}} [[item]] ON [[item]].[[job_id]]={:jobId} AND [[item]].[[block_id]]=[[up]].[[parent_id]]
			WHERE [[up]].[[depth]]>0
		)
		SELECT [[id]] FROM [[up]] WHERE [[depth]]=0
	`).Bind(dbx.Params{"jobId": jobID, "blockId": blockID}).Row(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return root, err
}

// blockCopyRootHolding is the one of the blocks a copy was sent for that holds
// what an ID names: a block, a sub-page or a page under one, a data source, or
// a database's page.
func blockCopyRootHolding(app core.App, jobID, id string) (string, error) {
	for seen := map[string]bool{}; id != "" && !seen[id]; {
		seen[id] = true
		if root, err := blockCopyRootOf(app, jobID, id); err != nil || root != "" {
			return root, err
		}
		above := ""
		// A data source's or a database page's database, else the page above.
		err := app.DB().NewQuery(`
			SELECT [[above]] FROM (
				SELECT 0 AS [[rank]],[[container_id]] AS [[above]] FROM {{leafen_database_container_sources}} WHERE [[data_source_id]]={:id}
				UNION ALL
				SELECT 0,[[member]].[[container_id]] FROM {{leafen_database_rows}} [[row]]
				JOIN {{leafen_database_container_sources}} [[member]] ON [[member]].[[data_source_id]]=[[row]].[[data_source_id]] WHERE [[row]].[[id]]={:id}
				UNION ALL
				SELECT 1,[[page_id]] FROM {{leafen_database_containers}} WHERE [[id]]={:id}
				UNION ALL
				SELECT 2,[[parent_id]] FROM {{leafen_pages}} WHERE [[id]]={:id}
			) ORDER BY [[rank]] LIMIT 1
		`).Bind(dbx.Params{"id": id}).Row(&above)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		id = above
	}
	return "", nil
}

// nameBlockCopyDatabases names the databases a copy was sent for — ⌘D and
// paste — as copies; one carried by a copy of other blocks keeps its name, as
// a page's does — a page's whole body copied too, whose root is the page
// (admitPageBodyCopy).
func nameBlockCopyDatabases(app core.App, job storedBlockMoveJob, operations []graphOperation) error {
	roots, err := blockCopyNumberedRoots(app, job)
	if err != nil || len(roots) == 0 {
		return err
	}
	encoded, err := json.Marshal(roots)
	if err != nil {
		return err
	}
	databases := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[content]] FROM {{leafen_blocks}}
		WHERE [[owner]]={:ownerId} AND [[page_id]]={:pageId} AND [[type]]={:type} AND [[id]] IN (SELECT [[value]] FROM json_each({:roots}))
	`).Bind(dbx.Params{
		"ownerId": job.sourceOwner(), "pageId": job.SourcePageID, "type": graphBlockTypeInlineDatabase, "roots": string(encoded),
	}).Column(&databases); err != nil {
		return err
	}
	sources := []string{}
	for _, database := range databases {
		content, err := parseDatabaseContainerBlockContent(json.RawMessage(database))
		if err != nil {
			return err
		}
		sources = append(sources, content.dataSourceIDs()...)
	}
	mappings, err := pageDuplicationReferenceMappings(app, job.ID, "data_source", sources)
	if err != nil {
		return err
	}
	for _, copied := range mappings {
		for index := range operations {
			if named := operations[index].DataSource; named != nil && named.ID == copied {
				named.Title, named.TitleSpans = duplicateCopyName(named.Title, named.TitleSpans)
			}
		}
	}
	return nil
}
