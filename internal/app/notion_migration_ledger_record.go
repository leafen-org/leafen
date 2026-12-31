package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// recordNotionMigrationLedger keeps what a run's job made, and what it took of
// its sources (notion_migration_ledger_taken.go). A block keeps what the ledger
// knew of it; one new to it waits for the run's end to say how the run left it.
func recordNotionMigrationLedger(app core.App, migrationID, jobID string, recording notionMigrationLedgerRecording) error {
	// A window of mappings at a time (notion_migration_ledger_window.go).
	if err := recordNotionMigrationLedgerMappings(app, migrationID, jobID); err != nil {
		return err
	}
	// Each data source and view it made by its own Notion ID, for links and
	// mentions of it (notion_address_moved_ledger.go).
	if err := recordNotionMigrationLedgerDataSources(app, migrationID, jobID); err != nil {
		return err
	}
	// What the bodies of the templates it read hold, for a run again that
	// leaves them as they are (notion_import_counted.go).
	if err := recordNotionImportTemplateBodies(app, migrationID, jobID); err != nil {
		return err
	}
	// The names the plan gives, among the entries it takes, found before those
	// hold what they are found by.
	planned, err := notionMigrationPlanNamed(app, migrationID, jobID, recording)
	if err != nil {
		return err
	}
	// A page, a database and a property keep the name Notion gave them, to tell
	// later whether Notion's changed. Each of these goes a window of the
	// ledger's entries at a time too.
	err = eachNotionMigrationLedgerEntries(app, migrationID, []string{"page", "data_source", "property"}, func(entries string) error {
		_, err := app.DB().NewQuery(`
			UPDATE {{leafen_notion_migration_ledger}} SET [[state]]=COALESCE((
				SELECT [[source]].[[title]] FROM {{leafen_notion_import_sources}} AS [[source]]
				WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]={{leafen_notion_migration_ledger}}.[[source_id]]
					AND [[source]].[[kind]]=CASE {{leafen_notion_migration_ledger}}.[[kind]] WHEN 'data_source' THEN 'database' ELSE {{leafen_notion_migration_ledger}}.[[kind]] END
					AND ` + notionMigrationLedgerTakenSQL + `
			), [[state]])
			WHERE [[migration_id]]={:migrationId} AND ` + recording.entriesSQL() + ` AND ` + notionMigrationLedgerEntriesSQL + `
		`).Bind(recording.bind(dbx.Params{"migrationId": migrationID, "jobId": jobID, "entries": entries})).Execute()
		return err
	})
	if err != nil {
		return err
	}
	// A view and a row keep what the run staged of them, to tell later
	// whether the source changed them (notion_import_view_links.go,
	// notion_migration_source_change.go).
	err = eachNotionMigrationLedgerEntries(app, migrationID, []string{"view", "row"}, func(entries string) error {
		_, err := app.DB().NewQuery(`
			UPDATE {{leafen_notion_migration_ledger}} SET [[state]]=COALESCE((
				SELECT [[source]].[[text]] FROM {{leafen_notion_import_sources}} AS [[source]]
				WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]={{leafen_notion_migration_ledger}}.[[source_id]]
					AND [[source]].[[kind]]={{leafen_notion_migration_ledger}}.[[kind]] AND ` + notionMigrationLedgerTakenSQL + `
			), [[state]])
			WHERE [[migration_id]]={:migrationId} AND ` + recording.entriesSQL() + ` AND ` + notionMigrationLedgerEntriesSQL + `
		`).Bind(recording.bind(dbx.Params{"migrationId": migrationID, "jobId": jobID, "entries": entries})).Execute()
		return err
	})
	if err != nil {
		return err
	}
	for _, entry := range planned {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_notion_migration_ledger}} SET [[state]]={:state}
			WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]={:kind}
		`).Bind(dbx.Params{"state": entry.Name, "migrationId": migrationID, "sourceId": entry.SourceID, "kind": entry.Kind}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// notionMigrationPlannedEntry is an entry of the ledger the plan names.
type notionMigrationPlannedEntry struct {
	SourceID string `db:"source_id"`
	Kind     string `db:"kind"`
	Name     string `db:"-"`
}

// notionMigrationPlanNamed are, of the entries a recording takes, the pages and
// databases the plan names: the plan's name is the one the run gave it, so a
// later plan's new name is told from one a person gave in Leafen (2026-11-06: an
// agent's second rename of a database was taken for the person's and left out).
func notionMigrationPlanNamed(app core.App, migrationID, jobID string, recording notionMigrationLedgerRecording) ([]notionMigrationPlannedEntry, error) {
	raw := ""
	if err := app.DB().NewQuery(`SELECT [[plan_json]] FROM {{leafen_notion_migrations}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": migrationID}).Row(&raw); err != nil || strings.TrimSpace(raw) == "" {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	plan := notionMigrationPlan{}
	if json.Unmarshal([]byte(raw), &plan) != nil {
		return nil, nil
	}
	titles := map[string]string{}
	for _, page := range plan.Pages {
		if title := strings.TrimSpace(page.Title); title != "" {
			titles[notionMigrationSourceKey(page.SourceID)] = title
		}
	}
	for _, database := range plan.Databases {
		if title := strings.TrimSpace(database.Title); title != "" {
			titles[notionMigrationSourceKey(database.SourceID)] = title
		}
	}
	if len(titles) == 0 {
		return nil, nil
	}
	entries, planned := []notionMigrationPlannedEntry{}, []notionMigrationPlannedEntry{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]],[[kind]] FROM {{leafen_notion_migration_ledger}}
		WHERE [[migration_id]]={:migrationId} AND [[kind]] IN ('page','data_source') AND ` + recording.entriesSQL() + `
	`).Bind(dbx.Params{"migrationId": migrationID, "jobId": jobID}).All(&entries); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		var named bool
		if entry.Name, named = titles[notionMigrationSourceKey(strings.TrimPrefix(entry.SourceID, notionDatabaseRootPageSourceID("")))]; named {
			planned = append(planned, entry)
		}
	}
	return planned, nil
}
