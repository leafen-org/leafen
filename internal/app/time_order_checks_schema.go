package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1063: tables checked that a row was changed no earlier than it was made. The
// server's clock gives both times, and a clock is put right: what was made while
// it ran ahead could not be changed once it was — an access token not revoked,
// an account that had one not turned off, a group and a share not changed, a
// page's copy not gone on with — until the time it was made came, hours or days
// on; and nothing made lately could be on a computer whose clock starts behind
// (2026-12-29). Each of those checks holds the time to the least the other could
// be, 0, instead; what else a table checks stays as it is. A new table compares
// no two times the clock gives: when something ends against when it began, given
// together, is another matter.
//
// SQLite keeps a table's checks in its CREATE TABLE alone, so that text is
// changed, by the way SQLite names for a change that touches no row
// (https://www.sqlite.org/lang_altertable.html, "Making Other Kinds Of Table
// Schema Changes"): some of the tables are large, and none is made again. A
// text wrongly changed would leave a file that doesn't open. So each table's
// whole text is one known here, before and after, or nothing is changed; and
// before it is committed SQLite reads the schema again, finds in each table the
// columns, keys and indexes it had, and nothing wrong that wasn't before.

const (
	nativeTimeOrderChecksVersion = 1063
	nativeTimeOrderChecksName    = "native_time_order_checks_let_go"
)

// timeOrderChecksOf is a table whose checks held one time to another.
type timeOrderChecksOf struct {
	table string
	// checks are each such check as it was, and as it is.
	checks [][2]string
	// was and is are the SHA-256 of the table's whole CREATE TABLE before and after.
	was, is string
}

// updatedSinceMade is the check most of them had.
var updatedSinceMade = [][2]string{{"CHECK (`updated_at` >= `created_at`)", "CHECK (`updated_at` >= 0)"}}

func ensureNativeTimeOrderChecksSchema(app core.App) error {
	held, err := tableTexts(app)
	if err != nil {
		return err
	}
	type change struct{ table, was, is string }
	changes, tables := []change{}, []string{}
	for _, known := range timeOrderChecksKnown {
		was, there := held[known.table]
		if !there {
			return fmt.Errorf("table %s is missing; nothing was changed", known.table)
		}
		if textSum(was) == known.is {
			continue // let go of already
		}
		is := was
		for _, check := range known.checks {
			if strings.Count(is, check[0]) != 1 {
				return fmt.Errorf("table %s isn't as this version knows it: it hasn't one %s; nothing was changed", known.table, check[0])
			}
			is = strings.Replace(is, check[0], check[1], 1)
		}
		if textSum(was) != known.was || textSum(is) != known.is {
			return fmt.Errorf("table %s isn't as this version knows it; nothing was changed", known.table)
		}
		changes, tables = append(changes, change{known.table, was, is}), append(tables, known.table)
	}
	if len(changes) == 0 {
		return validateNativeTimeOrderChecksSchema(app)
	}
	shape, wrong, err := tablesStand(app, tables)
	if err != nil {
		return err
	}
	var version int64
	if err := app.DB().NewQuery("PRAGMA schema_version").Row(&version); err != nil {
		return err
	}
	if err := func() (err error) {
		if _, err = app.DB().NewQuery("PRAGMA writable_schema = ON").Execute(); err != nil {
			return err
		}
		// The switch is the connection's, which goes on to serve; RESET has it read the schema again too.
		defer func() {
			if _, reset := app.DB().NewQuery("PRAGMA writable_schema = RESET").Execute(); err == nil {
				err = reset
			}
		}()
		for _, each := range changes {
			result, err := app.DB().NewQuery("UPDATE sqlite_master SET sql = {:is} WHERE type = 'table' AND name = {:table} AND sql = {:was}").
				Bind(dbx.Params{"is": each.is, "table": each.table, "was": each.was}).Execute()
			if err != nil {
				return err
			}
			if count, err := result.RowsAffected(); err != nil {
				return err
			} else if count != 1 {
				return fmt.Errorf("table %s's text wasn't changed", each.table)
			}
		}
		// Other connections read the schema again by its number.
		_, err = app.DB().NewQuery("PRAGMA schema_version = " + strconv.FormatInt(version+1, 10)).Execute()
		return err
	}(); err != nil {
		return err
	}
	shapeSince, wrongSince, err := tablesStand(app, tables)
	if err != nil {
		return err
	}
	if shapeSince != shape {
		return errors.New("the tables' columns, keys or indexes aren't as they were")
	}
	for _, line := range wrongSince {
		if !slices.Contains(wrong, line) {
			return fmt.Errorf("SQLite finds something wrong that wasn't before: %s", line)
		}
	}
	return validateNativeTimeOrderChecksSchema(app)
}

// tableTexts are the database's tables' CREATE TABLE by their names.
func tableTexts(app core.App) (map[string]string, error) {
	rows := []struct {
		Name string `db:"name"`
		SQL  string `db:"sql"`
	}{}
	if err := app.DB().NewQuery("SELECT name, COALESCE(sql, '') AS sql FROM sqlite_master WHERE type = 'table'").All(&rows); err != nil {
		return nil, err
	}
	texts := make(map[string]string, len(rows))
	for _, row := range rows {
		texts[row.Name] = row.SQL
	}
	return texts, nil
}

func textSum(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// tableShapeQueries say how SQLite reads a table: its columns, foreign keys and indexes.
var tableShapeQueries = []string{
	`SELECT name || ' ' || type || ' ' || "notnull" || ' ' || COALESCE(dflt_value, '-') || ' ' || pk || ' ' || hidden
		FROM pragma_table_xinfo({:table}) ORDER BY cid`,
	`SELECT id || ' ' || seq || ' ' || "table" || ' ' || "from" || ' ' || COALESCE("to", '-') || ' ' || on_update || ' ' || on_delete
		FROM pragma_foreign_key_list({:table}) ORDER BY id, seq`,
	`SELECT name || ' ' || "unique" || ' ' || origin || ' ' || partial FROM pragma_index_list({:table}) ORDER BY name`,
}

// tableWrongQueries say what SQLite's own checks of a table and its rows find
// wrong: the quick one, which reads each row by the table's checks as they are
// now. The other holds each index to its rows besides, which are both as they
// were, and takes ten times as long: a minute on a million and a half rows.
var tableWrongQueries = []string{
	`SELECT quick_check FROM pragma_quick_check({:table}) WHERE quick_check != 'ok'`,
	`SELECT 'rows without theirs in ' || parent || ', key ' || fkid || ': ' || COUNT(*) FROM pragma_foreign_key_check({:table}) GROUP BY parent, fkid`,
}

// tablesStand is how SQLite reads some tables, and what it finds wrong in them.
func tablesStand(app core.App, tables []string) (shape string, wrong []string, err error) {
	said := strings.Builder{}
	ask := func(table, query string) ([]string, error) {
		lines := []string{}
		if err := app.DB().NewQuery(query).Bind(dbx.Params{"table": table}).Column(&lines); err != nil {
			return nil, fmt.Errorf("table %s: %w", table, err)
		}
		return lines, nil
	}
	for _, table := range tables {
		for _, query := range tableShapeQueries {
			lines, err := ask(table, query)
			if err != nil {
				return "", nil, err
			}
			said.WriteString(table + "\n" + strings.Join(lines, "\n") + "\n")
		}
		for _, query := range tableWrongQueries {
			lines, err := ask(table, query)
			if err != nil {
				return "", nil, err
			}
			for _, line := range lines {
				wrong = append(wrong, table+": "+line)
			}
		}
	}
	return said.String(), wrong, nil
}

// validateNativeTimeOrderChecksSchema holds the tables to checking no time against another.
func validateNativeTimeOrderChecksSchema(app core.App) error {
	held, err := tableTexts(app)
	if err != nil {
		return err
	}
	for _, known := range timeOrderChecksKnown {
		for _, check := range known.checks {
			if strings.Contains(held[known.table], strings.TrimSpace(check[0])) {
				return fmt.Errorf("table %s still checks one time against another", known.table)
			}
		}
	}
	return nil
}
