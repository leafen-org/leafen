package app

import (
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// When a database's row was made is kept twice, on the row
// (leafen_database_rows) and on its page (leafen_database_row_pages): the
// trigger that makes the page with its row copies it, and every place that
// sets one sets both. Restoring a Leafen file, and moving a workspace here, set
// the page's alone, so the row said it was made when it came: an earlier
// version of the page holding the database showed none of those rows, and
// restoring it sent them to the trash as made after it, and a database read
// newest first gave them in another order than their created time. Migration
// 1022 gives such a row its page's time, once: a row whose page was made
// before it is one that came so.
//
// Only the row's created time changes. A change of a row has two triggers copy
// its own last change onto its page and page record, which for a row that came
// is the import's, not its last edit: they stand aside meanwhile, made again
// from their own SQL.

// databaseRowMadeTimesTriggers copy a changed row onto its page and its page
// record.
var databaseRowMadeTimesTriggers = []string{"leafen_database_row_page_update", "leafen_database_row_page_record_update"}

const databaseRowsMadeAfterTheirPageSQL = `SELECT [[row]].[[id]] FROM {{leafen_database_rows}} AS [[row]]
	JOIN {{leafen_database_row_pages}} AS [[page]] ON [[page]].[[row_id]] = [[row]].[[id]]
	WHERE [[page]].[[created]] > 0 AND [[page]].[[created]] < [[row]].[[created]]`

// mendDatabaseRowMadeTimes is migration 1022, and runs once, on rows from
// before it. It is not to be run on rows made since a row's time became its
// place among the rows made (database_row_made_order.go): the pages of rows
// made many at once say an earlier time on purpose, and this would write that
// one time over their places, leaving them in the order of their IDs.
func mendDatabaseRowMadeTimes(app core.App) error {
	var waiting bool
	if err := app.DB().NewQuery(`SELECT EXISTS(` + databaseRowsMadeAfterTheirPageSQL + `)`).Row(&waiting); err != nil || !waiting {
		return err
	}
	triggers := []struct {
		Name string `db:"name"`
		SQL  string `db:"sql"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[name]], [[sql]] FROM [[sqlite_master]]
		WHERE [[type]] = 'trigger' AND [[name]] IN ({:pages}, {:records})`).
		Bind(dbx.Params{"pages": databaseRowMadeTimesTriggers[0], "records": databaseRowMadeTimesTriggers[1]}).All(&triggers); err != nil {
		return err
	}
	if len(triggers) != len(databaseRowMadeTimesTriggers) {
		return errors.New("database row made times: a trigger that copies a row onto its page is missing")
	}
	for _, trigger := range triggers {
		if _, err := app.DB().NewQuery(`DROP TRIGGER [[` + trigger.Name + `]]`).Execute(); err != nil {
			return err
		}
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_database_rows}} SET [[created]] = (
			SELECT [[page]].[[created]] FROM {{leafen_database_row_pages}} AS [[page]] WHERE [[page]].[[row_id]] = {{leafen_database_rows}}.[[id]])
		WHERE [[id]] IN (` + databaseRowsMadeAfterTheirPageSQL + `)`).Execute()
	if err != nil {
		return err
	}
	for _, trigger := range triggers {
		if _, err := app.DB().NewQuery(trigger.SQL).Execute(); err != nil {
			return err
		}
	}
	if rows, err := result.RowsAffected(); err == nil {
		app.Logger().Info("leafen: database rows given when they were made", "rows", rows)
	}
	return nil
}

// validateDatabaseRowMadeTimesMended is its check: the tables it read and
// wrote are there; that the triggers stand is the schema baseline's.
func validateDatabaseRowMadeTimesMended(app core.App) error {
	for _, table := range []string{"leafen_database_rows", "leafen_database_row_pages"} {
		if !app.HasTable(table) {
			return fmt.Errorf("database row made times: the table %s is missing", table)
		}
	}
	return nil
}
