package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The ledger says of each row, view and name what the source gave the run that
// last took it, and a run again takes what differs from that
// (notion_migration_source_change.go). A run records all it read as it ends. One
// that stopped has read it all too and may have taken little of it: recorded the
// same way, what it hadn't come to yet stood as taken, and no run after it
// brought it or said a word (2026-12-30: a cell the source had changed kept its
// old value for good, the check finding nothing that differs). So a run again
// marks what it takes as it takes it, in the turn that does, by its job; the
// ledger says what the run before gave until the run ends, for what comes later
// in it to tell what changed (the files of a row, a column named after another).
// Of a stopped run the ledger then learns what it made new and what it marked.
// What a run left out isn't taken either, and comes when a run after it can take
// it (notion_import_left_out.go).

// notionMigrationLedgerTaken marks, by a source's ID and the kind it is in the
// ledger, what a job took of what an earlier one made.
const notionMigrationLedgerTaken = "taken_"

// notionMigrationLedgerRecording is what of a job's sources its ledger takes.
type notionMigrationLedgerRecording struct {
	// Stopped is a job that didn't go to its end.
	Stopped bool
	// LeftOut are the sources it left out.
	LeftOut []string
}

// entriesSQL keeps the ledger's entries whose state the recording writes: of a
// stopped run those it made, which have none yet, and those it marked.
func (recording notionMigrationLedgerRecording) entriesSQL() string {
	if recording.Stopped {
		return `([[state]]='' OR EXISTS(SELECT 1 FROM {{leafen_notion_migration_ledger}} AS [[taken]]
			WHERE [[taken]].[[migration_id]]={:migrationId} AND [[taken]].[[source_id]]={{leafen_notion_migration_ledger}}.[[source_id]]
				AND [[taken]].[[kind]]='` + notionMigrationLedgerTaken + `' || {{leafen_notion_migration_ledger}}.[[kind]] AND [[taken]].[[state]]={:jobId}))`
	}
	return `TRUE`
}

// notionMigrationLedgerTakenSQL keeps, of a job's sources, those it took: not
// one it left out, nor what is under one. {:leftOut} is a JSON list of source IDs.
const notionMigrationLedgerTakenSQL = `[[source]].[[source_id]] NOT IN (SELECT [[value]] FROM json_each({:leftOut}))
	AND [[source]].[[parent_source_id]] NOT IN (SELECT [[value]] FROM json_each({:leftOut}))`

func (recording notionMigrationLedgerRecording) bind(params dbx.Params) dbx.Params {
	encoded, err := json.Marshal(recording.LeftOut)
	if err != nil || len(recording.LeftOut) == 0 {
		encoded = []byte("[]")
	}
	params["leftOut"] = string(encoded)
	return params
}

// takeNotionMigrationSource marks what a run again took of a page, a database,
// a property, a row or a view an earlier run made: its name, its cells, its
// settings.
func takeNotionMigrationSource(app core.App, payload notionImportJobPayload, jobID, sourceID, kind string) error {
	if payload.MigrationID == "" || payload.MigrationRerunSince <= 0 {
		return nil
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}}
			([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]])
		SELECT [[id]], [[workspace_id]], {:sourceId}, {:kind}, '', '', {:jobId} FROM {{leafen_notion_migrations}} WHERE [[id]]={:migrationId}
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[state]]=excluded.[[state]]
	`).Bind(dbx.Params{"migrationId": payload.MigrationID, "sourceId": sourceID, "kind": notionMigrationLedgerTaken + kind, "jobId": jobID}).Execute()
	return err
}
