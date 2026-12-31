package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// The pages and rows a run again changed. Its make step counts a page as
// changed by its own title and looks and a row by its cells, before it goes
// over what is in them, so a page whose line the source changed was told as
// left as it was (2026-12-29: of two notes changed, the report said 0 pages
// changed and 8 left). Each step that changes something on a page an earlier
// run made notes the page in the ledger, by the run's job, and as the run ends
// those it had counted as left are counted as changed, and named in the
// report.

// notionMigrationLedgerPageChanged marks, by its source's ID, a page or a row
// a run changed: its native ID, the run's job as its state, and as its place
// whether the run counted it as changed.
const notionMigrationLedgerPageChanged = "page_changed"

const notionMigrationPageChangedCounted = "counted"

// noteNotionMigrationPagesChanged notes pages a run again changed; those an
// earlier run made alone, as a new page's blocks are the page.
func noteNotionMigrationPagesChanged(app core.App, migrationID, jobID string, pageIDs []string, counted bool) error {
	if migrationID == "" || len(pageIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}}
			([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]],[[place]])
		SELECT DISTINCT [[page]].[[migration_id]], [[page]].[[workspace_id]], [[page]].[[source_id]], {:changed}, [[page]].[[native_id]], '', {:jobId}, {:counted}
		FROM json_each({:pages}) AS [[asked]]
		CROSS JOIN {{leafen_notion_migration_ledger}} AS [[page]] ON [[page]].[[migration_id]]={:migrationId}
			AND [[page]].[[native_id]]=[[asked]].[[value]] AND [[page]].[[kind]] IN ('page','row')
		WHERE TRUE
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[native_id]]=excluded.[[native_id]], [[state]]=excluded.[[state]],
			[[place]]=CASE WHEN [[state]]=excluded.[[state]] AND [[place]]!='' THEN [[place]] ELSE excluded.[[place]] END
	`).Bind(dbx.Params{
		"pages": string(encoded), "migrationId": migrationID, "changed": notionMigrationLedgerPageChanged, "jobId": jobID,
		"counted": map[bool]string{true: notionMigrationPageChangedCounted}[counted],
	}).Execute()
	return err
}

// editNotionMigrationPagesChanged gives the pages, or the rows, a run again
// changed something on its own time as their last edit, and who runs it, as
// the same change made in Leafen does, of those their source gave no new time
// (keptTimes). Notion says when a page last changed, whatever changed on it; a
// tool's bundle says it of the page's title and looks alone
// (notion_bundle_versions.go), and a note with a line changed or a new one
// stood at the time it first came. What was edited here since the run began
// stays as it is.
func editNotionMigrationPagesChanged(
	app core.App, job storedJob, payload notionImportJobPayload, record notionMigrationHistoryRecord, keptTimes []string,
) error {
	if payload.MigrationID == "" || payload.MigrationRerunSince <= 0 || len(keptTimes) == 0 {
		return nil
	}
	if _, err := loadBundleSource(app, job.Owner, job.WorkspaceID, payload.ConnectionID); err != nil {
		if errors.Is(err, errBundleSourceNotFound) {
			return nil
		}
		return err
	}
	encoded, err := json.Marshal(keptTimes)
	if err != nil {
		return err
	}
	now, began := time.Now().UTC(), time.UnixMilli(job.Created).UTC()
	params := dbx.Params{
		"ids": string(encoded), "migrationId": payload.MigrationID, "changed": notionMigrationLedgerPageChanged, "jobId": job.ID,
		"now": now.UnixMilli(), "began": began.UnixMilli(),
	}
	set := `[[updated]]={:now}`
	if record.dates {
		params["now"], params["began"] = now.Format(types.DefaultDateLayout), began.Format(types.DefaultDateLayout)
		params["owner"] = job.Owner
		set += `, [[last_edited_by]]={:owner}`
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{` + record.table + `}} SET ` + set + `
		WHERE [[` + record.key + `]] IN (SELECT [[ledger]].[[native_id]] FROM json_each({:ids}) AS [[asked]]
			JOIN {{leafen_notion_migration_ledger}} AS [[ledger]] ON [[ledger]].[[migration_id]]={:migrationId}
				AND [[ledger]].[[native_id]]=[[asked]].[[value]] AND [[ledger]].[[kind]]={:changed} AND [[ledger]].[[state]]={:jobId})
			AND [[updated]]<{:began}
	`).Bind(params).Execute()
	return err
}

// countNotionMigrationPagesChanged counts, as a run again ends, the pages and
// rows it changed something on among those it changed, no longer among those
// it left, and keeps the first of them for its report. Counted once, a page
// isn't counted again by the step going over itself.
func countNotionMigrationPagesChanged(app core.App, job storedJob, payload *notionImportJobPayload) error {
	if payload.MigrationID == "" || payload.MigrationRerunSince <= 0 {
		return nil
	}
	params := func() dbx.Params {
		return dbx.Params{
			"migrationId": payload.MigrationID, "jobId": job.ID, "changed": notionMigrationLedgerPageChanged,
			"counted": notionMigrationPageChangedCounted, "limit": notionMigrationTouchesKept,
		}
	}
	return app.RunInTransaction(func(tx core.App) error {
		uncounted := notionMigrationTallyCounts{}
		if err := tx.DB().NewQuery(`
			SELECT COALESCE(SUM([[kind]]={:authoredPage}), 0), COALESCE(SUM([[kind]]={:authoredRow}), 0)
			FROM (SELECT `+notionImportCountedKindSQL+` AS [[kind]] FROM {{leafen_notion_import_sources}}
				WHERE [[job_id]]={:jobId} AND [[source_id]] IN (SELECT [[source_id]] FROM {{leafen_notion_migration_ledger}}
					WHERE [[migration_id]]={:migrationId} AND [[kind]]={:changed} AND [[state]]={:jobId} AND [[place]]!={:counted})
					AND [[kind]] IN ('page','row'))
		`).Bind(notionImportCountedParams(params())).Row(&uncounted.Pages, &uncounted.Rows); err != nil {
			return err
		}
		if uncounted != (notionMigrationTallyCounts{}) {
			if err := updateNotionMigrationRunReport(tx, payload.MigrationID, func(report *notionMigrationRunReport) {
				if report.Tally != nil {
					report.Tally.changedOfKept(uncounted)
				}
			}); err != nil {
				return err
			}
		}
		if _, err := tx.DB().NewQuery(`
			UPDATE {{leafen_notion_migration_ledger}} SET [[place]]={:counted}
			WHERE [[migration_id]]={:migrationId} AND [[kind]]={:changed} AND [[state]]={:jobId} AND [[place]]!={:counted}
		`).Bind(params()).Execute(); err != nil {
			return err
		}
		changed := []string{}
		standing := `FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[ledger]].[[native_id]] AND [[page]].[[in_trash]]=0
			WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[kind]]={:changed} AND [[ledger]].[[state]]={:jobId}`
		payload.Touched.ChangedPages = notionMigrationTouches{}
		if err := tx.DB().NewQuery(`SELECT COUNT(*) ` + standing).Bind(params()).Row(&payload.Touched.ChangedPages.Count); err != nil {
			return err
		}
		if err := tx.DB().NewQuery(`SELECT [[page]].[[id]] ` + standing + ` ORDER BY [[page]].[[created]], [[page]].[[id]] LIMIT {:limit}`).
			Bind(params()).Column(&changed); err != nil {
			return err
		}
		for _, id := range changed {
			payload.Touched.ChangedPages.Places = append(payload.Touched.ChangedPages.Places, notionMigrationTouch{PageID: id})
		}
		return nil
	})
}

// changedOfKept moves pages and rows from those left as they were to those
// changed, no more than were left.
func (tally *notionMigrationRunTally) changedOfKept(more notionMigrationTallyCounts) {
	pages, rows := min(more.Pages, tally.Kept.Pages), min(more.Rows, tally.Kept.Rows)
	tally.Kept.Pages, tally.Changed.Pages = tally.Kept.Pages-pages, tally.Changed.Pages+pages
	tally.Kept.Rows, tally.Changed.Rows = tally.Kept.Rows-rows, tally.Changed.Rows+rows
}
