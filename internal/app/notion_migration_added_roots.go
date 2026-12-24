package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move run again may take more of its source than it was started with: a
// page or database at the top of a Leafen file brought in again that wasn't
// chosen the first time, or that is new in it. Started as a move of its own,
// it would come under a page of its own, and its relations to what is here
// already would name nothing.

// notionMigrationAddedRoots are the roots a run takes beside those its
// migration has, checked as a start's are; none for one it has already.
func notionMigrationAddedRoots(
	app core.App, stored storedNotionMigration, roots []notionImportRoot, input notionMigrationRunInput,
) ([]notionImportRoot, error) {
	if len(input.AddRoots) == 0 {
		return nil, nil
	}
	if stored.RunState == "" {
		return nil, refuse(errNotionMigrationInvalid, "addRoots is for a run after the first: choose a first run's roots as the migration starts")
	}
	given, err := notionMigrationStartRoots(input.AddRoots)
	if err != nil {
		return nil, err
	}
	added := slices.DeleteFunc(given, func(root notionImportRoot) bool {
		return slices.ContainsFunc(roots, func(has notionImportRoot) bool { return canonicalNotionID(has.ID) == root.ID })
	})
	if len(added) == 0 || input.SecondCopy {
		return added, nil
	}
	return added, notionMigrationMovedBeforeOf(app, stored.Owner, stored.WorkspaceID, stored.ID, added, false)
}

// notionMigrationBeyondScan reports whether a migration's runs take a root
// its scan didn't read, one added since: what the scan and the plan counted
// says nothing then of what such a run moves.
func notionMigrationBeyondScan(app core.App, migrationID string, roots []notionImportRoot) (bool, error) {
	keys := make([]string, 0, len(roots))
	for _, root := range roots {
		keys = append(keys, notionMigrationSourceKey(root.ID))
	}
	encoded, err := json.Marshal(keys)
	if err != nil {
		return false, err
	}
	beyond := false
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM json_each({:keys}) AS [[root]] WHERE NOT EXISTS (
		SELECT 1 FROM {{leafen_notion_migration_scan_items}} AS [[scanned]]
		WHERE [[scanned]].[[migration_id]] = {:id} AND [[scanned]].[[kind]] IN ('page', 'database', 'seen')
			AND [[scanned]].[[item_key]] = [[root]].[[value]]))`).
		Bind(dbx.Params{"id": migrationID, "keys": string(encoded)}).Row(&beyond)
	return beyond, err
}
