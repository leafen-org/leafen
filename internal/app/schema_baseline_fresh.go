package app

import (
	_ "embed"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A new data folder takes the schema in one step: the new data folders'
// baseline (schema_baseline_fresh.json) holds what the schema baseline and
// every migration after it leave on a fresh PocketBase database — its
// objects, collections and rows — and a new database applies it and records
// each of those migrations as applied, as data that ran them one by one
// has them. Run one by one, every ALTER TABLE has SQLite read the whole
// schema again; past a hundred of them a new folder's first start, which a
// person setting up waits through, took seconds.
//
// It changes nothing for data with a history: that runs the migrations
// after its own one by one, as before. A database it makes is the one the
// migrations make, statement for statement and row for row, which `go run
// ./cmd/leafen-schema-baseline` checks (schema_baseline_fresh_stamp.go). A
// new migration has it stamped again with `go run
// ./cmd/leafen-schema-baseline -stamp`; the web build fails until it is
// (scripts/check-schema-baseline.mjs), and meanwhile a new data folder takes
// it as far as it reaches and runs the migrations after that one by one.
// Over a PocketBase that made its own tables otherwise than the one it was
// stamped over, or under migrations it doesn't name, a new data folder runs
// them all one by one.

//go:embed schema_baseline_fresh.json
var schemaFreshBaselineJSON []byte

// readSchemaFreshBaseline is the new data folders' baseline this build
// holds, read once.
var readSchemaFreshBaseline = sync.OnceValues(func() (schemaBaseline, error) {
	baseline, err := decodeSchemaBaseline(schemaFreshBaselineJSON)
	if err != nil {
		return baseline, fmt.Errorf("new data folders' schema baseline: %w", err)
	}
	return baseline, nil
})

// schemaFreshBaselineSource is the new data folders' baseline a new database
// takes; without one it runs the migrations one by one, as the baseline's
// own stamp does.
var schemaFreshBaselineSource = readSchemaFreshBaseline

// applySchemaFreshBaseline gives a new database what the migrations the new
// data folders' baseline holds leave, records them as applied and checks
// them, and says how many of pending — every migration, from the schema
// baseline on — it took: none where it doesn't fit.
func applySchemaFreshBaseline(txApp core.App, pending []productMigration) (int, error) {
	if schemaFreshBaselineSource == nil {
		return 0, nil
	}
	baseline, err := schemaFreshBaselineSource()
	if err != nil {
		return 0, err
	}
	held := schemaFreshBaselineHeld(baseline, pending)
	if held == 0 {
		txApp.Logger().Warn("the new data folders' schema baseline doesn't name this build's migrations; a new data folder runs them one by one. " +
			"Stamp it again: go run ./cmd/leafen-schema-baseline -stamp")
		return 0, nil
	}
	var users int
	if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{users}}`).Row(&users); err != nil {
		return 0, err
	}
	if users > 0 {
		return 0, nil
	}
	if differs, err := schemaBaselineReplacedDiffers(txApp, baseline); err != nil {
		return 0, err
	} else if differs != "" {
		txApp.Logger().Warn("the new data folders' schema baseline doesn't fit this PocketBase; a new data folder runs the migrations one by one. "+
			"Stamp it again: go run ./cmd/leafen-schema-baseline -stamp", "why", differs)
		return 0, nil
	}
	if held < len(pending) {
		txApp.Logger().Warn("the new data folders' schema baseline holds the migrations to an earlier one; a new data folder runs those after it one by one. "+
			"Stamp it again: go run ./cmd/leafen-schema-baseline -stamp", "baseline", baseline.Version, "last", pending[len(pending)-1].version)
	}
	if err := writeSchemaBaseline(txApp, baseline); err != nil {
		return 0, err
	}
	appliedAt := time.Now().UTC().Format(time.RFC3339Nano)
	for _, migration := range pending[:held] {
		if _, err := txApp.DB().Insert(productMigrationsTable, dbx.Params{
			"version": migration.version, "name": migration.name,
			"checksum": migration.checksum, "applied_at": appliedAt,
		}).Execute(); err != nil {
			return 0, err
		}
	}
	if err := txApp.ReloadCachedCollections(); err != nil {
		return 0, err
	}
	if err := checkSchemaBaselineApplied(txApp, baseline); err != nil {
		return 0, fmt.Errorf("new data folders' %w", err)
	}
	// Each migration's own check holds over what they left, as it does
	// after they run one by one.
	for _, migration := range pending[:held] {
		if err := migration.validate(txApp); err != nil {
			return 0, fmt.Errorf("migration %d %s validation: %w", migration.version, migration.name, err)
		}
	}
	return held, nil
}

// schemaFreshBaselineTakes is how many of pending a new database takes in one
// step, as applySchemaFreshBaseline finds: none where it doesn't fit.
func schemaFreshBaselineTakes(app core.App, pending []productMigration) (int, error) {
	if schemaFreshBaselineSource == nil {
		return 0, nil
	}
	baseline, err := schemaFreshBaselineSource()
	if err != nil {
		return 0, err
	}
	var users int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{users}}`).Row(&users); err != nil || users > 0 {
		return 0, err
	}
	if differs, err := schemaBaselineReplacedDiffers(app, baseline); err != nil || differs != "" {
		return 0, err
	}
	return schemaFreshBaselineHeld(baseline, pending), nil
}

// schemaFreshBaselineHeld is how many of migrations, from the schema
// baseline on, the new data folders' baseline holds: none when it names
// others, or more than there are.
func schemaFreshBaselineHeld(baseline schemaBaseline, migrations []productMigration) int {
	held := baseline.Version - schemaBaselineVersion + 1
	if baseline.Format != schemaBaselineFormat || held <= 0 || held > len(migrations) ||
		migrations[0].version != schemaBaselineVersion || baseline.Migrations != productMigrationsDigest(migrations[:held]) {
		return 0
	}
	return held
}
