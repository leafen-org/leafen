package app

import (
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceDeletionInventoryChecked holds the schemas whose tables the
// workspace deletion's inventory was checked against
// (validateWorkspaceDeletionDirectAuthorityInventory): a deletion checks it
// once for each version of the schema, not at every request. The check reads
// every table's columns, some 15 ms a request on a fast machine and four
// times that on NAS-class hardware, for each of a staged bundle's dozens of
// requests (2026-12-10); a table made or dropped changes the schema's
// version, which checks it again.
var workspaceDeletionInventoryChecked sync.Map

func checkWorkspaceDeletionInventory(app core.App) error {
	var version int64
	if err := app.DB().NewQuery(`PRAGMA schema_version`).Row(&version); err != nil {
		return err
	}
	type checked struct {
		dataDir string
		version int64
	}
	key := checked{dataDir: app.DataDir(), version: version}
	if _, ok := workspaceDeletionInventoryChecked.Load(key); ok {
		return nil
	}
	if err := validateWorkspaceDeletionDirectAuthorityInventory(app); err != nil {
		return err
	}
	workspaceDeletionInventoryChecked.Store(key, true)
	return nil
}
