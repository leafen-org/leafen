package app

import (
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A log kept for a while loses its older rows oldest first, along an index
// on their time, a window at a time: the rows are read on a read connection
// and deleted in one short write, as retire_rows_window.go does for a table
// read whole. After each write the sweep rests three times as long as it
// took, so however many rows are due — a log no one cut for a year holds
// millions — others' writes go in between, and the sweep takes at most a
// quarter of the one write's time.

// retireLogRest is how many times as long as a window's write the sweep
// rests after it.
const retireLogRest = 3

// retiredLog is the rows of one table to retire: those whose Time, an
// indexed column in milliseconds, is from From on and before Before, and
// that Picked — a condition on the row, named by its alias — picks; every one
// of them when it is nil.
type retiredLog struct {
	Table, Time  string
	From, Before int64
	// Install holds them to one app's, where the table's index starts with
	// its install_id.
	Install string
	Picked  func(alias string) string
	// Counted, when given, keeps what the rows of a window add up to, in the
	// write that deletes them: rows is their rowids as a JSON list.
	Counted func(tx core.App, rows string) error
}

// retireLogRows deletes the log's rows, until ctx ends.
func retireLogRows(ctx context.Context, app core.App, log retiredLog) error {
	const alias = "[[listed]]"
	at, within, picked := alias+".[["+log.Time+"]]", "", "1"
	if log.Install != "" {
		within = alias + ".[[install_id]] = {:install} AND "
	}
	if log.Picked != nil {
		picked = log.Picked(alias)
	}
	afterAt, afterRow := log.From, int64(-1)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		rows := []struct {
			Row    int64 `db:"row"`
			At     int64 `db:"at"`
			Picked bool  `db:"picked"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT ` + alias + `.rowid AS [[row]], ` + at + ` AS [[at]], ` + picked + ` AS [[picked]]
			FROM {{` + log.Table + `}} AS ` + alias + `
			WHERE ` + within + at + ` >= {:at} AND ` + at + ` < {:before} AND (` + at + ` > {:at} OR ` + alias + `.rowid > {:row})
			ORDER BY ` + at + `, ` + alias + `.rowid LIMIT {:window}
		`).WithContext(ctx).Bind(dbx.Params{"install": log.Install, "at": afterAt, "row": afterRow, "before": log.Before,
			"window": retireWindowRows}).All(&rows); err != nil {
			return err
		}
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			if row.Picked {
				ids = append(ids, row.Row)
			}
		}
		if len(ids) > 0 {
			began := time.Now()
			if err := retireLogWindow(app, log, alias, picked, ids); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retireLogRest * time.Since(began)):
			}
		}
		if len(rows) < retireWindowRows {
			return nil
		}
		afterAt, afterRow = rows[len(rows)-1].At, rows[len(rows)-1].Row
	}
}

// retireLogWindow deletes the rows a window picked, counted first when the
// log counts them, in one write: a server that stops in the middle has done
// both or neither.
func retireLogWindow(app core.App, log retiredLog, alias, picked string, ids []int64) error {
	rows, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	remove := func(app core.App) error {
		_, err := app.DB().NewQuery(`DELETE FROM {{` + log.Table + `}} AS ` + alias + `
			WHERE ` + alias + `.rowid IN (SELECT [[value]] FROM json_each({:rows})) AND ` + picked).
			Bind(dbx.Params{"rows": string(rows)}).Execute()
		return err
	}
	if log.Counted == nil {
		return remove(app)
	}
	return app.RunInTransaction(func(tx core.App) error {
		if err := log.Counted(tx, string(rows)); err != nil {
			return err
		}
		return remove(tx)
	})
}
