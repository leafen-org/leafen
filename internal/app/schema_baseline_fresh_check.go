package app

import (
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// checkSchemaFreshBaselineMakes gives a fresh database in dir a new data
// folders' baseline the way a new data folder's start does, and compares it
// with one the migrations made one by one.
func checkSchemaFreshBaselineMakes(baseline schemaBaseline, stepped core.App, dir string) error {
	if held := schemaFreshBaselineHeld(baseline, productMigrations); held != len(productMigrations) {
		return fmt.Errorf("the new data folders' schema baseline holds migrations to %d, and they end at %d: %s",
			baseline.Version, productMigrations[len(productMigrations)-1].version, schemaFreshBaselineStampAgain)
	}
	source := schemaFreshBaselineSource
	schemaFreshBaselineSource = func() (schemaBaseline, error) { return baseline, nil }
	defer func() { schemaFreshBaselineSource = source }()
	stamped, err := schemaBaselineScratchApp(dir)
	if err != nil {
		return err
	}
	defer func() { _ = stamped.ClearBootstrap() }()
	if err := runProductMigrations(stamped); err != nil {
		return err
	}
	// Taken in one step, every migration has the same time in the ledger.
	var steps int
	if err := stamped.DB().NewQuery(`SELECT COUNT(DISTINCT [[applied_at]]) FROM {{leafen_schema_migrations}}`).Row(&steps); err != nil {
		return err
	}
	if steps != 1 {
		return fmt.Errorf("a new data folder didn't take the new data folders' schema baseline, as this PocketBase made its own tables "+
			"or collections otherwise than the one it was stamped over: %s", schemaFreshBaselineStampAgain)
	}
	if err := checkSchemaBaselineRules(stamped); err != nil {
		return err
	}
	return compareSchemaBaselineDatabases(stepped, stamped, baseline)
}

// compareSchemaBaselineDatabases says the first difference between a
// database the migrations made one by one and one a new data folders'
// baseline made: in sqlite_master, every row but for where a table's pages
// begin — in any order, as the order is only when each was made (SQLite
// makes its sequence table with the first table that counts its keys,
// which a later migration made again) — and in every table, row for row,
// but for what is each installation's own: times, the auth secrets of
// PocketBase's own collections, and what is made at random for each server.
func compareSchemaBaselineDatabases(stepped, stamped core.App, baseline schemaBaseline) error {
	objectsStepped, err := readSchemaBaselineObjectRows(stepped)
	if err != nil {
		return err
	}
	objectsStamped, err := readSchemaBaselineObjectRows(stamped)
	if err != nil {
		return err
	}
	order := func(a, b schemaBaselineObjectRow) int {
		return strings.Compare(a.Type+"\x00"+a.Name+"\x00"+a.Table+"\x00"+a.SQL, b.Type+"\x00"+b.Name+"\x00"+b.Table+"\x00"+b.SQL)
	}
	slices.SortFunc(objectsStepped, order)
	slices.SortFunc(objectsStamped, order)
	line := func(object schemaBaselineObjectRow) string {
		return object.Type + " " + object.Name + " on " + object.Table + ": " + strings.SplitN(object.SQL, "\n", 2)[0]
	}
	for index := range max(len(objectsStepped), len(objectsStamped)) {
		switch {
		case index >= len(objectsStamped):
			return fmt.Errorf("sqlite_master: %s is missing", line(objectsStepped[index]))
		case index >= len(objectsStepped):
			return fmt.Errorf("sqlite_master: %s is extra", line(objectsStamped[index]))
		case objectsStepped[index] != objectsStamped[index]:
			return fmt.Errorf("sqlite_master: %s, not %s", line(objectsStamped[index]), line(objectsStepped[index]))
		}
	}

	ignored := map[string][]string{
		"_collections": {"created", "updated"}, "_migrations": {"applied"}, "_params": {"created", "updated"},
		productMigrationsTable: {"applied_at"}, productMigrationChecksTable: {"checked_at"},
	}
	for _, own := range schemaBaselineInstallationOwn {
		ignored[own.table] = append(ignored[own.table], own.columns...)
	}
	for _, row := range baseline.Rows {
		ignored[row.Table] = append(ignored[row.Table], row.Now...)
	}
	// A collection the migrations made holds the options they gave it; one
	// of PocketBase's own keeps the installation's.
	madeCollections := map[string]bool{}
	for _, row := range baseline.Collections {
		madeCollections[fmt.Sprint(row["id"])] = true
	}
	for _, replaced := range baseline.Replaced {
		if id, ok := strings.CutPrefix(replaced.Key, "collection "); ok {
			delete(madeCollections, id)
		}
	}
	for _, object := range objectsStepped {
		if object.Type != "table" {
			continue
		}
		rowsStepped, err := readSchemaBaselineTable(stepped, object.Name)
		if err != nil {
			return err
		}
		rowsStamped, err := readSchemaBaselineTable(stamped, object.Name)
		if err != nil {
			return err
		}
		if len(rowsStepped) != len(rowsStamped) {
			return fmt.Errorf("table %s holds %d rows, not %d", object.Name, len(rowsStamped), len(rowsStepped))
		}
		for index := range rowsStepped {
			skip := ignored[object.Name]
			if object.Name == "_collections" && !madeCollections[fmt.Sprint(rowsStepped[index]["id"])] {
				skip = append(skip, "options")
			}
			if column, same := schemaBaselineRowsDiffer(rowsStepped[index], rowsStamped[index], skip...); !same {
				return fmt.Errorf("table %s row %d differs in %s", object.Name, index+1, column)
			}
		}
	}
	return nil
}

// checkSchemaBaselineRules holds a database the migrations made to the
// schema's rules: every table has its class in the instance product export
// policy and its place in the deletion inventories, and every foreign key
// an index that serves it, as a development build's start holds them.
func checkSchemaBaselineRules(app core.App) error {
	tables, err := schemaTableNames(app)
	if err != nil {
		return err
	}
	if missing := instanceProductExportUnclassified(instanceProductExportPolicyDefinitions(), tables); len(missing) > 0 {
		return fmt.Errorf("tables without a class in instance_product_export_policy.go: %v", missing)
	}
	for _, inventory := range deletionInventories {
		if err := inventory.check(app); err != nil {
			return fmt.Errorf("%s: %w", inventory.message, err)
		}
	}
	return validateForeignKeyChildIndexes(app)
}

// schemaBaselineLedgerApp is a fresh PocketBase database with the migration
// ledger, as a new data folder's start has it before the migrations.
func schemaBaselineLedgerApp(dir string) (*pocketbase.PocketBase, error) {
	pb, err := schemaBaselineScratchApp(dir)
	if err != nil {
		return nil, err
	}
	if err := ensureProductMigrationsTable(pb); err != nil {
		_ = pb.ClearBootstrap()
		return nil, err
	}
	return pb, nil
}

func readSchemaBaselineObjectRows(app core.App) ([]schemaBaselineObjectRow, error) {
	objects := []schemaBaselineObjectRow{}
	err := app.DB().NewQuery(`
		SELECT [[type]], [[name]], [[tbl_name]], COALESCE([[sql]], '') AS [[sql]] FROM [[sqlite_master]] ORDER BY [[rowid]]
	`).All(&objects)
	return objects, err
}

// readSchemaBaselineTable reads a table's rows in a steady order.
func readSchemaBaselineTable(app core.App, table string) ([]map[string]any, error) {
	rows, err := app.DB().NewQuery("SELECT * FROM " + quoteSchemaBaselineName(table) + " ORDER BY 1").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for index := range values {
			pointers[index] = &values[index]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for index, column := range columns {
			row[column] = values[index]
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func schemaBaselineSameRow(a, b map[string]any, ignored ...string) bool {
	_, same := schemaBaselineRowsDiffer(a, b, ignored...)
	return same
}

// schemaBaselineRowsDiffer names a column two rows differ in, value and kind.
func schemaBaselineRowsDiffer(a, b map[string]any, ignored ...string) (string, bool) {
	if len(a) != len(b) {
		return "their columns", false
	}
	for column, value := range a {
		if slices.Contains(ignored, column) {
			continue
		}
		other, ok := b[column]
		if !ok || fmt.Sprintf("%T:%v", value, value) != fmt.Sprintf("%T:%v", other, other) {
			return column, false
		}
	}
	return "", true
}
