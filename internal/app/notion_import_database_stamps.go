package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An imported database and its data sources keep when Notion made them and
// last changed them, as its pages and rows do (notion_import_page_stamps.go,
// notion_import_row_stamps.go): Leafen's Notion API reads a database's
// created_time and last_edited_time from its record and a data source's from
// its own, which the import made at the run's time (2026-12-02: every
// database of a move read as made then, a Leafen file's going into a
// workspace with pages too, which moves through the migration). The database's
// staged source keeps the times Notion gave the database, which Notion gives
// its first data source too (seen 2026-12-02: the older version's database
// and its data source both read made and changed at the same minutes, the
// change a column's); a data source after the first keeps its own, and the
// first of several its own beside its mark. Writes to a database go on until
// the run's end — its columns, views, rows and the templates its rows become
// — so the import sets these last, a window a turn, once every row has its
// history: the data source; and for the database itself its record and the
// block placing it, whose last change Leafen gives the database where it
// places it (refreshDatabaseContainerPlacements). A database the plan merges
// into another is that one's, and keeps that one's times; a run again keeps
// what happened here since to one Notion didn't change.

// notionImportDatabasesStamped is the database stamp walk's cursor once it is
// done: it sorts after every cursor.
const notionImportDatabasesStamped = "~"

// notionImportDatabaseStampSource is a staged database or data source with
// the data source it became.
type notionImportDatabaseStampSource struct {
	SourceID     string `db:"source_id"`
	DataSourceID string `db:"native_id"`
	Text         string `db:"text"`
	// History is its Notion block's, a database a page holds
	// (withNotionImportBlockHistory).
	History string `db:"history"`
}

// notionImportDatabaseSourceText is a database source's text: its
// presentation, with its cover when asked, and its Notion times.
func notionImportDatabaseSourceText(database notionProviderObject, withCover bool) string {
	presentation := notionImportObjectPresentation(database, withCover)
	presentation.History = notionImportObjectHistory(database)
	presentation.Wiki = notionProviderIsWiki(database)
	return encodeNotionImportPresentation(presentation)
}

// notionImportDatabaseHistoryOf reads the times a staged database or data
// source carries: in its presentation, or beside a first data source's mark.
func notionImportDatabaseHistoryOf(text string) (time.Time, time.Time) {
	var history *notionImportPageHistory
	if encoded, presented := strings.CutPrefix(text, notionPresentationSourcePrefix); presented {
		stored := notionImportPresentation{}
		if json.Unmarshal([]byte(encoded), &stored) == nil {
			history = stored.History
		}
	} else if mark, first := decodeNotionImportFirstDataSource(text); first {
		history = mark.History
	}
	if history == nil {
		return time.Time{}, time.Time{}
	}
	created, _ := time.Parse(time.RFC3339Nano, history.Created)
	edited, _ := time.Parse(time.RFC3339Nano, history.Edited)
	return created, edited
}

// stampNotionImportDatabasesWindow gives a window of the import's databases
// and data sources their Notion times and says whether every one has them.
// The walk goes by the data source each became and then by staged source, so
// the first of several, staged under its key after its database, gives the
// data source its own times after the database gave it the database's.
func stampNotionImportDatabasesWindow(
	app core.App, job storedJob, payload *notionImportJobPayload, run *notionMigrationRunPlan,
) (bool, error) {
	if payload.DatabaseStampCursor == notionImportDatabasesStamped {
		return true, nil
	}
	afterDataSource, afterSource, _ := strings.Cut(payload.DatabaseStampCursor, "\x00")
	items := make([]notionImportDatabaseStampSource, 0, notionImportApplyItems+1)
	if err := app.DB().NewQuery(`
		SELECT [[mapping]].[[source_id]], [[mapping]].[[native_id]], [[source]].[[text]], [[source]].[[history]]
		FROM {{leafen_notion_import_mappings}} [[mapping]]
		JOIN {{leafen_notion_import_sources}} [[source]]
			ON [[source]].[[job_id]] = [[mapping]].[[job_id]] AND [[source]].[[source_id]] = [[mapping]].[[source_id]]
			AND [[source]].[[kind]] = 'database'
		WHERE [[mapping]].[[job_id]] = {:jobId} AND [[mapping]].[[kind]] = 'data_source'
			AND ([[mapping]].[[native_id]] > {:afterDataSource}
				OR [[mapping]].[[native_id]] = {:afterDataSource} AND [[mapping]].[[source_id]] > {:afterSource})
		ORDER BY [[mapping]].[[native_id]], [[mapping]].[[source_id]]
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": job.ID, "afterDataSource": afterDataSource, "afterSource": afterSource, "limit": notionImportApplyItems + 1,
	}).All(&items); err != nil {
		return false, err
	}
	hasMore := len(items) > notionImportApplyItems
	if hasMore {
		items = items[:notionImportApplyItems]
	}
	for _, item := range items {
		if err := stampNotionImportDatabaseSource(app, job, *payload, run, item); err != nil {
			return false, notionImportAt("database", item.DataSourceID, err)
		}
	}
	if !hasMore {
		payload.DatabaseStampCursor = notionImportDatabasesStamped
		return true, nil
	}
	last := items[len(items)-1]
	payload.DatabaseStampCursor = last.DataSourceID + "\x00" + last.SourceID
	return false, nil
}

// stampNotionImportDatabaseSource gives one staged database its times, on
// its data source, record and block, or one data source after the first
// its own.
func stampNotionImportDatabaseSource(
	app core.App, job storedJob, payload notionImportJobPayload, run *notionMigrationRunPlan, item notionImportDatabaseStampSource,
) error {
	databaseID, dataSourceKey := notionImportKeyedIDs(item.SourceID)
	for _, merged := range []string{databaseID, item.SourceID} {
		if _, into := run.mergeTarget(merged); into {
			return nil
		}
	}
	created, edited := notionImportDatabaseHistoryOf(item.Text)
	if created.IsZero() && edited.IsZero() {
		return nil
	}
	if kept, err := notionMigrationKeepsDatabaseStamp(app, payload, item.DataSourceID, edited); err != nil || kept {
		return err
	}
	targets := []struct{ table, id string }{{"leafen_data_sources", item.DataSourceID}}
	if dataSourceKey == "" {
		blockID, err := notionImportMappedID(app, job.ID, item.SourceID+":block", "block")
		if err != nil {
			return err
		}
		if blockID != "" {
			targets = append(targets, struct{ table, id string }{"leafen_database_containers", blockID},
				struct{ table, id string }{"leafen_blocks", blockID})
		}
	}
	set, params := []string{}, dbx.Params{"workspaceId": job.WorkspaceID}
	if !created.IsZero() {
		set, params["created"] = append(set, "[[created]] = {:created}"), created.UnixMilli()
	}
	if !edited.IsZero() {
		set, params["updated"] = append(set, "[[updated]] = {:updated}"), notionImportEditedAt(created, edited).UnixMilli()
	}
	// Its block takes the members the plan gives the Notion people who made
	// and last changed it, and keeps those it keeps by name, as a block the
	// import makes does.
	_, _, block := notionImportBlockHistoryOf(item.History)
	people := notionImportBlockPeopleSet(run, block.CreatedBy, block.LastEditedBy, params)
	for _, target := range targets {
		params["id"] = target.id
		columns := set
		if target.table == "leafen_blocks" {
			columns = append(slices.Clip(set), people...)
		}
		if _, err := app.DB().NewQuery(`UPDATE {{` + target.table + `}} SET ` + strings.Join(columns, ", ") + `
			WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}`).Bind(params).Execute(); err != nil {
			return err
		}
		if target.table == "leafen_blocks" {
			if err := keepNotionImportBlockAuthors(app, job.WorkspaceID, target.id, run, block.CreatedBy, block.LastEditedBy); err != nil {
				return err
			}
		}
	}
	return nil
}

// notionMigrationKeepsDatabaseStamp says whether a run again leaves a data
// source's times as they are, as notionMigrationKeepsStamp does a page's: an
// earlier run gave them, and Notion didn't change it since that run began.
func notionMigrationKeepsDatabaseStamp(app core.App, payload notionImportJobPayload, dataSourceID string, edited time.Time) (bool, error) {
	before := payload.lastDone()
	if payload.MigrationRerunSince <= 0 || before <= 0 || notionMigrationEditedSince(edited, before) {
		return false, nil
	}
	var made int64
	err := app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}).Row(&made)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return err == nil && made < before, err
}
