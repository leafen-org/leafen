package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionMigrationWire is a migration as an answer gives it to the person whose
// it is: what its run keeps for its report, told as they may hear it
// (notion_migration_told.go).
func notionMigrationWire(app core.App, stored storedNotionMigration) (notionMigration, error) {
	migration := notionMigration{
		ID: stored.ID, WorkspaceID: stored.WorkspaceID, ConnectionID: stored.ConnectionID, Status: stored.Status,
		ErrorCode: stored.ErrorCode, RunState: stored.RunState, RunPlanRevision: stored.RunRevision,
		ImportJobID: stored.ImportJobID, AgentHandoff: stored.AgentHandoff, EverDone: stored.LastDoneStarted > 0, SourceTool: stored.SourceTool,
		CreatedAt: stored.CreatedAt, UpdatedAt: stored.UpdatedAt, Roots: []notionImportRoot{}, FormatsLeft: []notionMigrationFormatsLeftKind{},
	}
	if err := json.Unmarshal([]byte(stored.RootsJSON), &migration.Roots); err != nil {
		return notionMigration{}, err
	}
	if source := stored.from(app); source.label != "" {
		language, _ := serverTextLanguage(app, stored.Owner, nil) // dropped read: words only; unread, the name takes the default language
		migration.Source, migration.SourceNames = source.in(language), source.names
	}
	migration.RunReport = emptyNotionMigrationRunReport()
	if stored.RunReport != "" {
		if err := json.Unmarshal([]byte(stored.RunReport), &migration.RunReport); err != nil {
			return notionMigration{}, err
		}
	}
	if err := tellNotionMigrationRunReport(newNotionMigrationPersonHearing(app, stored.Owner, stored.WorkspaceID), stored, &migration.RunReport); err != nil {
		return notionMigration{}, err
	}
	migration.RunEndedAt = notionMigrationRunEnd(stored, &migration.RunReport)
	// How a done run ended, for a screen or an agent to say (import_ending.go).
	if said := notionMigrationEnding(migration.RunReport).said(); stored.RunState == notionMigrationRunDone && !said.nothing() {
		migration.Ended = &said
	}
	counts, err := notionMigrationCountsOf(stored)
	if err != nil {
		return notionMigration{}, err
	}
	migration.Counts = counts
	return migration, nil
}
