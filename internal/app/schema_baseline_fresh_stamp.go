package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The new data folders' baseline (schema_baseline_fresh.go) is stamped by
// running the schema baseline and every migration after it one by one on a
// fresh database and recording what they left against what PocketBase
// started with. It is checked by giving another fresh database the stamp,
// as a new data folder's start does, and comparing the two: every row of
// sqlite_master and every row of every table.

type schemaBaselineObjectRow struct {
	Type  string `db:"type"`
	Name  string `db:"name"`
	Table string `db:"tbl_name"`
	SQL   string `db:"sql"`
}

// The tables SQLite keeps for a virtual table, made with it.
var schemaBaselineShadowSuffixes = []string{
	"_data", "_idx", "_content", "_docsize", "_config", "_segments", "_segdir", "_stat", "_node", "_rowid", "_parent",
}

// What the query builder would rewrite in a statement it runs.
var schemaBaselineBuilderSyntax = regexp.MustCompile(`\{:\w+\}|\{\{[\w\-. ]+\}\}|\[\[[\w\-. ]+\]\]`)

// schemaFreshBaselineStampAgain is how to stamp the new data folders'
// baseline again, for every check that finds it behind.
const schemaFreshBaselineStampAgain = "stamp it again from the product's root — go run ./cmd/leafen-schema-baseline -stamp " +
	"(it builds the server, so after a web build) — and commit internal/app/schema_baseline_fresh.json; " +
	"where two branches stamped it, stamp it again after merging them"

// StampSchemaFreshBaseline records what the schema baseline and every
// migration after it leave on a fresh database, in a scratch folder, as
// schema_baseline_fresh.json holds it, and checks that a new data folder
// given it comes out the same.
func StampSchemaFreshBaseline(scratchDir string) ([]byte, error) {
	source := schemaFreshBaselineSource
	schemaFreshBaselineSource = nil
	defer func() { schemaFreshBaselineSource = source }()

	stepped, err := schemaBaselineLedgerApp(filepath.Join(scratchDir, "stepped"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = stepped.ClearBootstrap() }()
	before, err := readSchemaBaselineObjectRows(stepped)
	if err != nil {
		return nil, err
	}
	beforeCollections, err := readSchemaBaselineTable(stepped, "_collections")
	if err != nil {
		return nil, err
	}
	started := time.Now()
	if err := runProductMigrations(stepped); err != nil {
		return nil, err
	}
	finished := time.Now()
	if err := checkSchemaBaselineRules(stepped); err != nil {
		return nil, err
	}
	after, err := readSchemaBaselineObjectRows(stepped)
	if err != nil {
		return nil, err
	}

	stamp := schemaBaseline{
		Format: schemaBaselineFormat, Version: productMigrations[len(productMigrations)-1].version,
		Migrations: productMigrationsDigest(productMigrations), Replaced: []schemaBaselineReplaced{},
		Drop: []string{}, Create: []string{}, Collections: []map[string]any{}, Rows: []schemaBaselineRow{},
	}
	beforeByKey := map[string]schemaBaselineObjectRow{}
	for _, object := range before {
		beforeByKey[object.Type+" "+object.Name] = object
	}
	afterByKey := map[string]schemaBaselineObjectRow{}
	for _, object := range after {
		afterByKey[object.Type+" "+object.Name] = object
	}
	// What of PocketBase's own the migrations took away or changed goes,
	// a changed table with everything on it, and is made as they left it.
	changedTables := map[string]bool{}
	for _, object := range before {
		next, kept := afterByKey[object.Type+" "+object.Name]
		if kept && next.SQL == object.SQL || strings.HasPrefix(object.Name, "sqlite_") {
			continue
		}
		if object.Type == "table" && kept {
			changedTables[object.Name] = true
		}
		stamp.Drop = append(stamp.Drop, fmt.Sprintf("DROP %s IF EXISTS %s", strings.ToUpper(object.Type), quoteSchemaBaselineName(object.Name)))
	}
	// Indexes and triggers go before the tables they are on.
	slices.SortStableFunc(stamp.Drop, func(a, b string) int {
		return boolOrder(strings.HasPrefix(a, "DROP TABLE")) - boolOrder(strings.HasPrefix(b, "DROP TABLE"))
	})
	// Made in the order the migrations made them, as sqlite_master lists
	// them; SQLite makes its own tables and a virtual table's itself.
	shadow := schemaBaselineShadowTables(after)
	for _, object := range after {
		previous, existed := beforeByKey[object.Type+" "+object.Name]
		if object.SQL == "" || shadow[object.Name] || strings.HasPrefix(object.Name, "sqlite_") ||
			existed && previous.SQL == object.SQL && !changedTables[object.Table] {
			continue
		}
		if schemaBaselineBuilderSyntax.MatchString(object.SQL) {
			return nil, fmt.Errorf("%s %s holds text the query builder would rewrite", object.Type, object.Name)
		}
		stamp.Create = append(stamp.Create, object.SQL)
	}

	// Collections the migrations made or changed; a changed one keeps its
	// options, an installation's own auth secrets.
	afterCollections, err := readSchemaBaselineTable(stepped, "_collections")
	if err != nil {
		return nil, err
	}
	previousCollections := map[string]map[string]any{}
	for _, row := range beforeCollections {
		previousCollections[fmt.Sprint(row["id"])] = row
	}
	for _, row := range afterCollections {
		previous, existed := previousCollections[fmt.Sprint(row["id"])]
		if existed && schemaBaselineSameRow(previous, row, "created", "updated") {
			continue
		}
		if existed && fmt.Sprint(previous["options"]) != fmt.Sprint(row["options"]) {
			return nil, fmt.Errorf("the migrations changed the options of collection %v", row["name"])
		}
		if !existed && row["type"] == core.CollectionTypeAuth {
			return nil, fmt.Errorf("the migrations made the auth collection %v, whose secrets would be every new server's", row["name"])
		}
		delete(row, "created")
		delete(row, "updated")
		if existed {
			delete(row, "options")
		}
		stamp.Collections = append(stamp.Collections, row)
	}

	// The rows the migrations left in their own tables, and where SQLite
	// counts the keys of those that count them, so a new one goes on from
	// the same number.
	for _, object := range after {
		if object.Type != "table" || strings.HasPrefix(object.Name, "_") || shadow[object.Name] ||
			strings.HasPrefix(object.Name, "sqlite_") && object.Name != "sqlite_sequence" ||
			object.Name == productMigrationsTable || object.Name == productMigrationChecksTable ||
			strings.HasPrefix(strings.ToUpper(object.SQL), "CREATE VIRTUAL TABLE") {
			continue
		}
		rows, err := readSchemaBaselineTable(stepped, object.Name)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			seed := schemaBaselineRow{Table: object.Name}
			for _, column := range sortedSchemaBaselineColumns(row) {
				value := row[column]
				switch value.(type) {
				case []byte:
					return nil, fmt.Errorf("table %s holds bytes the baseline doesn't write", object.Name)
				case time.Time:
					return nil, fmt.Errorf("table %s column %s reads as a time, which the baseline doesn't write as it was", object.Name, column)
				}
				if schemaBaselineTimeBetween(value, started, finished) {
					seed.Now = append(seed.Now, column)
					value = schemaBaselineTimeMark(value)
				}
				seed.Columns = append(seed.Columns, column)
				seed.Values = append(seed.Values, value)
			}
			stamp.Rows = append(stamp.Rows, seed)
		}
	}

	// What each installation makes its own goes in as the schema baseline
	// holds it, so a stamp changes only where the migrations do; a new
	// server makes its own (schemaBaselineInstallationOwn).
	first, err := readSchemaBaseline()
	if err != nil {
		return nil, err
	}
	for _, own := range schemaBaselineInstallationOwn {
		recorded := slices.IndexFunc(first.Rows, func(row schemaBaselineRow) bool { return row.Table == own.table })
		for _, row := range stamp.Rows {
			if row.Table != own.table || recorded < 0 {
				continue
			}
			for at, column := range row.Columns {
				if from := slices.Index(first.Rows[recorded].Columns, column); from >= 0 && slices.Contains(own.columns, column) && !slices.Contains(row.Now, column) {
					row.Values[at] = first.Rows[recorded].Values[from]
				}
			}
		}
	}

	// What of PocketBase's own the stamp replaces, as a fresh database has
	// it; then the migrations run there again, to find what they make at random.
	again, err := schemaBaselineLedgerApp(filepath.Join(scratchDir, "again"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = again.ClearBootstrap() }()
	if stamp.Replaced, err = schemaBaselineReplacedNow(again, stamp); err != nil {
		return nil, err
	}
	if err := checkSchemaFreshBaselineRandomRows(stamp, again, time.Now()); err != nil {
		return nil, err
	}

	encoded, err := json.MarshalIndent(stamp, "", "  ")
	if err != nil {
		return nil, err
	}
	encoded = append(encoded, '\n')
	decoded, err := decodeSchemaBaseline(encoded)
	if err != nil {
		return nil, err
	}
	if err := checkSchemaFreshBaselineMakes(decoded, stepped, filepath.Join(scratchDir, "stamped")); err != nil {
		return nil, fmt.Errorf("the stamp doesn't make the database the migrations make: %w", err)
	}
	return encoded, nil
}

// checkSchemaFreshBaselineRandomRows runs the migrations again and refuses a
// value that came out otherwise, but for a time or what is listed as each
// installation's own: a value made at random would otherwise be the same on
// every server made from the stamp.
func checkSchemaFreshBaselineRandomRows(stamp schemaBaseline, again *pocketbase.PocketBase, started time.Time) error {
	if err := runProductMigrations(again); err != nil {
		return err
	}
	finished := time.Now()
	own := map[string][]string{}
	for _, entry := range schemaBaselineInstallationOwn {
		own[entry.table] = entry.columns
	}
	seen := map[string]int{}
	for _, row := range stamp.Rows {
		rows, err := readSchemaBaselineTable(again, row.Table)
		if err != nil {
			return err
		}
		index := seen[row.Table]
		seen[row.Table]++
		if index >= len(rows) {
			return fmt.Errorf("table %s has fewer rows when the migrations run again", row.Table)
		}
		for at, column := range row.Columns {
			value := rows[index][column]
			if fmt.Sprint(value) == fmt.Sprint(row.Values[at]) || slices.Contains(own[row.Table], column) ||
				slices.Contains(row.Now, column) && schemaBaselineTimeBetween(value, started, finished) {
				continue
			}
			return fmt.Errorf("table %s column %s comes out otherwise each time the migrations run: "+
				"list it in schemaBaselineInstallationOwn (schema_baseline.go) so a new server makes its own", row.Table, column)
		}
	}
	collections, err := readSchemaBaselineTable(again, "_collections")
	if err != nil {
		return err
	}
	// One of PocketBase's own the migrations changed keeps its options.
	kept := map[string]bool{}
	for _, replaced := range stamp.Replaced {
		if id, ok := strings.CutPrefix(replaced.Key, "collection "); ok {
			kept[id] = true
		}
	}
	for _, made := range stamp.Collections {
		if kept[fmt.Sprint(made["id"])] {
			continue
		}
		for _, row := range collections {
			if fmt.Sprint(row["id"]) == fmt.Sprint(made["id"]) && fmt.Sprint(row["options"]) != fmt.Sprint(made["options"]) {
				return fmt.Errorf("collection %v's options come out otherwise each time the migrations run", made["name"])
			}
		}
	}
	return nil
}

// schemaBaselineTimeBetween reports whether a value is a time from start to
// end, as milliseconds or seconds since 1970 or as text.
func schemaBaselineTimeBetween(value any, start, end time.Time) bool {
	var at time.Time
	switch value := value.(type) {
	case int64:
		if value >= schemaBaselineMillisecondsFrom {
			at = time.UnixMilli(value)
		} else {
			at = time.Unix(value, 0)
		}
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			parsed, err = time.Parse("2006-01-02 15:04:05.000Z", value)
		}
		if err != nil {
			return false
		}
		at = parsed
	default:
		return false
	}
	return !at.Before(start.Truncate(time.Second)) && !at.After(end)
}

// schemaBaselineTimeMark stands for a time the migrations wrote as they ran,
// as the stamp holds it: written the same way, but always the same, so a
// stamp changes only where the migrations do. A new database takes the time
// it applies (schemaBaselineNow).
func schemaBaselineTimeMark(value any) any {
	switch value := value.(type) {
	case int64:
		if value >= schemaBaselineMillisecondsFrom {
			return schemaBaselineMillisecondsFrom
		}
		return int64(0)
	case string:
		if strings.Contains(value, "T") {
			return time.Unix(0, 0).UTC().Format(time.RFC3339Nano)
		}
		return "1970-01-01 00:00:00.000Z"
	}
	return value
}

func schemaBaselineShadowTables(objects []schemaBaselineObjectRow) map[string]bool {
	shadow := map[string]bool{}
	for _, object := range objects {
		if object.Type != "table" || !strings.HasPrefix(strings.ToUpper(object.SQL), "CREATE VIRTUAL TABLE") {
			continue
		}
		for _, suffix := range schemaBaselineShadowSuffixes {
			shadow[object.Name+suffix] = true
		}
	}
	return shadow
}

func sortedSchemaBaselineColumns(row map[string]any) []string {
	columns := make([]string, 0, len(row))
	for column := range row {
		columns = append(columns, column)
	}
	slices.Sort(columns)
	return columns
}

func boolOrder(value bool) int {
	if value {
		return 1
	}
	return 0
}
