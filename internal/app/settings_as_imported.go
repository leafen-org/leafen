package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import of a Leafen file writes its buttons as whoever imports it, and
// their steps are looked through as any they write (settings_as_written.go),
// with two differences.
//
// The pages it brings in stand out of everyone's sight until the last of them
// is in, its importer's too, so a database on one read as closed to them: a
// step whose formula read it was refused, and the whole file with that step,
// though it held every database it named. Those databases open to them here,
// those of another's import under way don't.
//
// And a step that does read what is closed to them, a database of this server
// that isn't in the file, say, refuses nothing beside it: it is left as a copy
// of the button leaves it (copiedStepsWithoutClosed), to be chosen again, and
// the import names the button. An automation, which runs as whoever imports it,
// comes in stopped.
type importedSettings struct {
	jobID string
	// stepsLeft notes the button, a block or a property by its ID, some steps of
	// which, counted from 1, were left so.
	stepsLeft func(id string, steps []int)
}

// Why a button or an automation of a file isn't as it was there.
const (
	importedStepsLeft         = "A step uses a property this account can't see, or one that isn't here: the step is to be chosen again"
	importedAutomationStopped = "It uses a property this account can't see, or one that isn't here: it came in stopped"
)

// tablesOpenToImport are the databases someone importing a Leafen file opens:
// those on the pages their import has made so far, on a database page or a
// template of theirs too, and any other they open by themselves.
func tablesOpenToImport(app core.App, importerID, jobID string) tablesOpening {
	theirs := tablesOpenTo(app, importerID)
	return func(tables []formulaTable) (map[string]bool, error) {
		pages := make([]string, 0, len(tables))
		for _, table := range tables {
			pages = append(pages, table.PageID)
		}
		made, err := pagesMadeByArchiveImport(app, jobID, pages)
		if err != nil {
			return nil, err
		}
		others := []formulaTable{}
		for _, table := range tables {
			if !made[table.PageID] {
				others = append(others, table)
			}
		}
		open, err := theirs(others)
		if err != nil {
			return nil, err
		}
		for _, table := range tables {
			open[table.ID] = open[table.ID] || made[table.PageID]
		}
		return open, nil
	}
}

// pagesMadeByArchiveImport are those of pages an import made, or that stand,
// however deep, in a database of a page it made: a database page, a template.
func pagesMadeByArchiveImport(app core.App, jobID string, pageIDs []string) (map[string]bool, error) {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	made := []string{}
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[hosts]] ([[page_id]], [[host_id]]) AS (
			SELECT [[value]], [[value]] FROM json_each({:pages})
			UNION
			SELECT [[hosts]].[[page_id]], [[row]].[[page_id]] FROM [[hosts]]
			JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[hosts]].[[host_id]]
			UNION
			SELECT [[hosts]].[[page_id]], [[template]].[[page_id]] FROM [[hosts]]
			JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[id]] = [[hosts]].[[host_id]]
		)
		SELECT DISTINCT [[hosts]].[[page_id]] FROM [[hosts]]
		CROSS JOIN {{leafen_workspace_archive_import_pages}} AS [[owned]] ON [[owned]].[[page_id]] = [[hosts]].[[host_id]]
		WHERE [[owned]].[[job_id]] = {:jobId}
	`).Bind(dbx.Params{"pages": string(encoded), "jobId": jobID}).Column(&made); err != nil {
		return nil, err
	}
	are := make(map[string]bool, len(made))
	for _, pageID := range made {
		are[pageID] = true
	}
	return are, nil
}

// refuseClosedImportedAutomation refuses a running automation of a file to an
// importer it couldn't run as, as saving it would (databaseAutomationClosedTo).
func refuseClosedImportedAutomation(
	app core.App, job storedJob, automation workspaceImportStagedAutomation, rule normalizedDatabaseAutomationDefinition,
) error {
	sight := newSettingsSight(app, job.Owner)
	sight.opens = tablesOpenToImport(app, job.Owner, job.ID)
	places, err := databaseAutomationClosedPlaces(app, sight, job.Owner, automation.DataSourceID, automation.ViewID, rule.Trigger, rule.ActionDocument)
	if err != nil || len(places) == 0 {
		return err
	}
	return &importedAutomationClosed{places: places, refusal: workspaceImportInvalid(importedAutomationStopped)}
}
