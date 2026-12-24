package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database template comes in as a row, so all a row's work is its, and
// becomes its database's template once a migration's run has made its
// content: past the plan's changes, the people and what the reader read
// (notion_migration_formats_apply.go), and before the comments, the ledger,
// the check and the report. Asking for every block's comments can take
// hours, and until then the template's row stood among its database's rows
// and the database had no templates (2026-12-22: 27 templates of a large
// template workspace stood as rows while its comments were asked). An
// import that is no migration's has no such steps and makes them where its
// rows take their history (notion_import_row_stamps.go), as one a stopped
// run left does.

// notionImportTemplatesDue reports whether the run's templates are made next:
// its content is done — the matching of what the reader read is behind it —
// and a window of them may still stand as rows.
func notionImportTemplatesDue(steps []notionMigrationStep, payload notionImportJobPayload) bool {
	if payload.TemplatesMade {
		return false
	}
	for index, step := range steps {
		if step.Kind == notionMigrationStepFormats {
			return payload.RestructureIndex > index
		}
	}
	return false
}

// makeNotionImportTemplatesTurn makes a window of the run's templates of the
// rows that stand for them, in order of the rows; one a person took away
// meanwhile is passed by and counted so, as where rows take their history.
func (r *durableJobRunner) makeNotionImportTemplatesTurn(job storedJob, payload notionImportJobPayload) error {
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, "")
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		if _, err := authorizeNotionImportTurn(txApp, current, payload); err != nil {
			return err
		}
		rows := make([]notionImportRowStampSource, 0, notionImportApplyItems+1)
		if err := txApp.DB().NewQuery(`
			SELECT [[mapping]].[[source_id]], [[mapping]].[[native_id]], [[source]].[[text]]
			FROM {{leafen_notion_import_mappings}} [[mapping]]
			JOIN {{leafen_notion_import_sources}} [[source]]
				ON [[source]].[[job_id]] = [[mapping]].[[job_id]] AND [[source]].[[source_id]] = [[mapping]].[[source_id]]
				AND [[source]].[[kind]] = 'row'
			WHERE [[mapping]].[[job_id]] = {:jobId} AND [[mapping]].[[kind]] = 'row' AND [[mapping]].[[native_id]] > {:cursor}
				AND instr([[source]].[[text]], {:template}) > 0
			ORDER BY [[mapping]].[[native_id]]
			LIMIT {:limit}
		`).Bind(dbx.Params{
			"jobId": current.ID, "cursor": payload.TemplateCursor, "template": `"` + notionImportRowTemplateKey + `"`,
			"limit": notionImportApplyItems + 1,
		}).All(&rows); err != nil {
			return err
		}
		hasMore := len(rows) > notionImportApplyItems
		if hasMore {
			rows = rows[:notionImportApplyItems]
		}
		passed := 0
		for _, row := range rows {
			template, standsFor := notionImportRowTemplateOf(row.Text)
			if !standsFor {
				continue
			}
			// The report is written after, so it names the template already.
			if _, err := makeNotionImportTemplate(txApp, current, payload, row.SourceID, row.RowID, template); errors.Is(err, errNotionImportPassedBy) {
				passed++
			} else if err != nil {
				return notionImportAt("row", row.RowID, err)
			}
		}
		if err := countNotionMigrationChangedMeanwhile(txApp, payload.MigrationID, passed); err != nil {
			return err
		}
		if len(rows) > 0 {
			payload.TemplateCursor = rows[len(rows)-1].RowID
		}
		payload.TemplatesMade = !hasMore
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		chunkIndex := current.ChunkCount + 1
		turn := sha256.Sum256([]byte("notion-import-templates:" + payload.TemplateCursor))
		if err := recordNotionImportChunk(txApp, current.ID, chunkIndex, len(rows), current.Cursor, hex.EncodeToString(turn[:]), now); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}}
			SET [[status]] = 'queued', [[payload_json]] = {:payload}, [[chunk_count]] = {:chunkCount},
				[[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": current.ID, "payload": string(encoded), "chunkCount": chunkIndex,
			"notBefore": now.Add(durableJobReadyDelay).UnixMilli(), "updated": now.UnixMilli(),
		}).Execute()
		return err
	})
}
