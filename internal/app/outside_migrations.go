package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// settleNotionMigration asks a migration's run about who elsewhere reads where
// its pages go: under the one its plan names, and in what an earlier run made.
func settleNotionMigration(app core.App, stored storedNotionMigration) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	plan := notionMigrationPlan{}
	if err := json.Unmarshal([]byte(stored.PlanJSON), &plan); err != nil {
		return err
	}
	made, err := notionMigrationRunTopPage(app, stored, stored.ImportJobID)
	if err != nil {
		return err
	}
	goings := []outsideGoing{}
	for _, pageID := range []string{strings.TrimSpace(plan.DestinationPageID), made} {
		readers, err := importReaders(app, stored.WorkspaceID, "", pageID, "")
		if err != nil {
			return err
		}
		goings = append(goings, readers...)
	}
	return settleOutside(app, goings...)
}
