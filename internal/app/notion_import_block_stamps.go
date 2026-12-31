package app

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block the import makes keeps when Notion made it and last changed it, as
// its pages, rows and databases do (notion_import_page_stamps.go,
// notion_import_row_stamps.go, notion_import_database_stamps.go): Notion
// gives every block its own times, and Leafen's Notion API and a block's menu
// read a block's from its record, which the import made at the run's time
// (2026-12-02: every line, heading, table and linked database of a move read
// as made and changed then, a Leafen file's going into a workspace with pages
// too, which moves through the migration). It keeps who made it and last
// changed it too where the migration's plan gives those Notion people a
// member, as its pages and rows do (stampNotionImportPage,
// notion_import_row_stamps.go): its menu and Leafen's Notion API named the
// person moving it (2026-12-02); a person or integration the plan keeps by
// name leaves the person moving it, and stands beside them as on a page
// (keepNotionImportBlockAuthors). A block is staged with its history
// (withNotionImportBlockHistory, kept beside the staged block since its text
// is the block's own content for some kinds) and takes them last, a window a
// turn after the databases: the import writes to a block until then — its
// text, what it holds, the comments the migration brings, a linked database
// taking its place. A linked database, which Notion gives only as its block,
// keeps its block's times on its record too, as an inline database's record
// and block share theirs. A sub-page's block is its page in Notion, and takes
// the page's times with it (stampNotionImportPage); a database's block takes
// its database's. A run again keeps what happened here since to a block
// Notion didn't change.

// notionImportBlocksStamped is the block stamp walk's cursor once it is done:
// it sorts after every cursor.
const notionImportBlocksStamped = "~"

// notionImportBlockStampSource is a staged block with the block it became.
type notionImportBlockStampSource struct {
	SourceID string `db:"source_id"`
	BlockID  string `db:"native_id"`
	History  string `db:"history"`
}

// withNotionImportBlockHistory gives the staged sources that stand for a
// Notion block — the block itself, and a callout's words staged as its first
// line — the block's Notion times and people.
func withNotionImportBlockHistory(block notionProviderObject, staged []stagedNotionSource) []stagedNotionSource {
	history := notionImportBlockHistory(block)
	if history == nil {
		return staged
	}
	for index := range staged {
		if id := staged[index].SourceID; id == block.ID || id == block.ID+notionImportCalloutFirstLineSuffix {
			staged[index].History = history
		}
	}
	return staged
}

// notionImportBlockHistory is when Notion made and last changed a block, and
// by whom; nil for neither time.
func notionImportBlockHistory(block notionProviderObject) *notionImportPageHistory {
	history := notionImportObjectHistory(block)
	if history == nil || history.Created == "" && history.Edited == "" {
		return nil
	}
	return history
}

// notionImportBlockHistoryOf reads the history kept beside a staged block:
// its times, and who made and last changed it.
func notionImportBlockHistoryOf(text string) (time.Time, time.Time, notionImportPageHistory) {
	history := notionImportPageHistory{}
	if text == "" || json.Unmarshal([]byte(text), &history) != nil {
		return time.Time{}, time.Time{}, notionImportPageHistory{}
	}
	created, _ := time.Parse(time.RFC3339Nano, history.Created)
	edited, _ := time.Parse(time.RFC3339Nano, history.Edited)
	return created, edited, history
}

// stampNotionImportBlocksWindow gives a window of the blocks the import made
// their Notion history and says whether every one has it.
func stampNotionImportBlocksWindow(
	app core.App, job storedJob, payload *notionImportJobPayload, run *notionMigrationRunPlan,
) (bool, error) {
	if payload.BlockStampCursor == notionImportBlocksStamped {
		return true, nil
	}
	afterBlock, afterSource, _ := strings.Cut(payload.BlockStampCursor, "\x00")
	items := make([]notionImportBlockStampSource, 0, notionImportApplyItems+1)
	if err := app.DB().NewQuery(`
		SELECT [[mapping]].[[source_id]], [[mapping]].[[native_id]], [[source]].[[history]]
		FROM {{leafen_notion_import_mappings}} [[mapping]]
		JOIN {{leafen_notion_import_sources}} [[source]]
			ON [[source]].[[job_id]] = [[mapping]].[[job_id]] AND [[source]].[[source_id]] = [[mapping]].[[source_id]]
			AND [[source]].[[history]] <> ''
		WHERE [[mapping]].[[job_id]] = {:jobId} AND [[mapping]].[[kind]] = 'block'
			AND ([[mapping]].[[native_id]] > {:afterBlock}
				OR [[mapping]].[[native_id]] = {:afterBlock} AND [[mapping]].[[source_id]] > {:afterSource})
		ORDER BY [[mapping]].[[native_id]], [[mapping]].[[source_id]]
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": job.ID, "afterBlock": afterBlock, "afterSource": afterSource, "limit": notionImportApplyItems + 1,
	}).All(&items); err != nil {
		return false, err
	}
	hasMore := len(items) > notionImportApplyItems
	if hasMore {
		items = items[:notionImportApplyItems]
	}
	for _, item := range items {
		if err := stampNotionImportBlock(app, job, *payload, item, run); err != nil {
			return false, notionImportAt("block", item.BlockID, err)
		}
	}
	if !hasMore {
		payload.BlockStampCursor = notionImportBlocksStamped
		return true, nil
	}
	last := items[len(items)-1]
	payload.BlockStampCursor = last.BlockID + "\x00" + last.SourceID
	return false, nil
}

// stampNotionImportBlock gives one block, and the linked database it holds,
// its Notion times (its last change never before it was made,
// notionImportEditedAt), and the block the members the plan gives its Notion
// people.
func stampNotionImportBlock(
	app core.App, job storedJob, payload notionImportJobPayload, item notionImportBlockStampSource, run *notionMigrationRunPlan,
) error {
	created, edited, history := notionImportBlockHistoryOf(item.History)
	if created.IsZero() && edited.IsZero() {
		return nil
	}
	// A run again keeps what happened here since to one the source left.
	created, give, err := notionMigrationHistoryToGive(app, job, payload, notionMigrationBlockHistory, item.BlockID, created, edited)
	if err != nil || !give {
		return err
	}
	set, params := []string{}, dbx.Params{"id": item.BlockID, "workspaceId": job.WorkspaceID}
	if !created.IsZero() {
		set, params["created"] = append(set, "[[created]] = {:created}"), created.UnixMilli()
	}
	if !edited.IsZero() {
		set, params["updated"] = append(set, "[[updated]] = {:updated}"), notionImportEditedAt(created, edited).UnixMilli()
	}
	people := notionImportBlockPeopleSet(run, history.CreatedBy, history.LastEditedBy, params)
	for table, columns := range map[string][]string{"leafen_blocks": append(slices.Clip(set), people...), "leafen_database_containers": set} {
		if _, err := app.DB().NewQuery(`UPDATE {{` + table + `}} SET ` + strings.Join(columns, ", ") + `
			WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return keepNotionImportBlockAuthors(app, job.WorkspaceID, item.BlockID, run, history.CreatedBy, history.LastEditedBy)
}

// notionImportBlockPeopleSet is what of a block's record names the members the
// plan gives the Notion people who made and last changed it, with their
// values in params; none for a person the plan maps to no one.
func notionImportBlockPeopleSet(run *notionMigrationRunPlan, createdBy, lastEditedBy string, params dbx.Params) []string {
	set := []string{}
	if member := run.member(createdBy); member != "" {
		set, params["createdBy"] = append(set, "[[created_by]] = {:createdBy}"), member
	}
	if member := run.member(lastEditedBy); member != "" {
		set, params["lastEditedBy"] = append(set, "[[last_edited_by]] = {:lastEditedBy}"), member
	}
	return set
}

// keepNotionImportBlockAuthors keeps beside a block, once it has its times,
// the Notion people or integrations the plan keeps by name who made and last
// changed it (notion_imported_block_authors.go).
func keepNotionImportBlockAuthors(app core.App, workspaceID, blockID string, run *notionMigrationRunPlan, createdBy, lastEditedBy string) error {
	return keepImportedBlockAuthors(app, workspaceID, blockID, run.plate(createdBy), run.plate(lastEditedBy), true)
}

// stampNotionImportPageBlock gives a sub-page's block, which is the page
// itself in Notion, the page's made and last changed times and people.
func stampNotionImportPageBlock(
	app core.App, workspaceID, pageID string, created time.Time, stamp notionImportRowStamp, run *notionMigrationRunPlan,
) error {
	set, params := []string{}, dbx.Params{"id": pageID, "workspaceId": workspaceID, "type": graphBlockTypeChildPage}
	if !created.IsZero() {
		set, params["created"] = append(set, "[[created]] = {:created}"), created.UnixMilli()
	}
	if !stamp.Edited.IsZero() {
		set, params["updated"] = append(set, "[[updated]] = {:updated}"), notionImportEditedAt(created, stamp.Edited).UnixMilli()
	}
	set = append(set, notionImportBlockPeopleSet(run, stamp.CreatedBy, stamp.LastEditedBy, params)...)
	if len(set) > 0 {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_blocks}} SET ` + strings.Join(set, ", ") + `
			WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId} AND [[type]] = {:type}`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return keepNotionImportBlockAuthors(app, workspaceID, pageID, run, stamp.CreatedBy, stamp.LastEditedBy)
}
