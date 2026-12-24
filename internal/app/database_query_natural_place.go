package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A query without sorts gives its rows in its natural order
// (databaseNaturalOrder), page by page, and one page may be read straight
// from its source's rows and the next from the results of its job: a page
// whose rows read too many related rows takes the job
// (database_query_direct.go). A row's place in the order is one value here,
// and all that orders rows by it or goes on after one is written from it:
// the key a job's results and an evaluation sort by, what a page's cursor
// keeps of its last row, and the rows SQL reads after that one. Its time is
// the row's own created time, which an index keeps in order, not its page's:
// the two of a row brought in with the times it had could differ, and with
// the pages ordered by one and the results by the other, going on in the
// results left rows out and gave others twice, with nothing said.

// databaseNaturalOrderPlace is where a row stands in a natural order.
type databaseNaturalOrderPlace struct {
	mode string
	// index is the row's place among those its view has placed, -1 for a
	// row it has not.
	index    int
	created  int64
	position string
	id       string
}

func (order databaseNaturalOrder) placeOf(row storedDatabaseQueryRow) databaseNaturalOrderPlace {
	place := databaseNaturalOrderPlace{
		mode: order.Mode, index: -1, created: row.RowCreated, position: row.Position, id: row.ID,
	}
	if index, ok := order.Placed[row.ID]; ok {
		place.index = index
	}
	return place
}

// sortKey is the place as a job's results and an evaluation sort by it, last
// in a query's sort key.
func (place databaseNaturalOrderPlace) sortKey() string {
	if place.mode == databaseNaturalOrderPosition {
		return databaseStableSourceOrderKey(place.position, place.id)
	}
	if place.index >= 0 {
		return fmt.Sprintf("0%08d", place.index)
	}
	newestFirst := reverseDatabaseSortKey(databaseQueryRowTime(place.created)) + databaseCodePointOrderKey(place.id)
	if place.mode == databaseNaturalOrderPlaced {
		return "1" + newestFirst
	}
	return newestFirst
}

// keptIn is a query's cursor (databaseQueryPageCursor) keeping the place, to
// go on after it.
func (place databaseNaturalOrderPlace) keptIn(cursor databaseQueryCursorState) databaseQueryCursorState {
	cursor.RowID = place.id
	switch {
	case place.mode == databaseNaturalOrderPosition:
		cursor.SortKey = place.position
	case place.index >= 0:
		cursor.SortKey = "p" + strconv.Itoa(place.index)
	case place.mode == databaseNaturalOrderPlaced:
		cursor.SortKey = "r" + strconv.FormatInt(place.created, 10)
	default:
		cursor.SortKey = "n" + strconv.FormatInt(place.created, 10)
	}
	return cursor
}

// databaseNaturalOrderPlaceKept reads the place a directly answered page's
// cursor keeps, the beginning for a cursor with no row. False for one that
// keeps none of the order it names: a row with no time stands nowhere among
// the newest first, and going on after it gave none.
func databaseNaturalOrderPlaceKept(cursor databaseQueryCursorState) (databaseNaturalOrderPlace, bool) {
	mode, _, _ := strings.Cut(cursor.Order, ":")
	place := databaseNaturalOrderPlace{mode: mode, index: -1, id: cursor.RowID}
	if place.id == "" {
		return place, true
	}
	number := func(prefix string) (int64, bool) {
		digits, ok := strings.CutPrefix(cursor.SortKey, prefix)
		if !ok {
			return 0, false
		}
		value, err := strconv.ParseInt(digits, 10, 64)
		return value, err == nil
	}
	ok := false
	switch mode {
	case databaseNaturalOrderPositionName:
		place.mode, place.position, ok = databaseNaturalOrderPosition, cursor.SortKey, true
	case databaseNaturalOrderNewest:
		place.created, ok = number("n")
		ok = ok && place.created > 0
	case databaseNaturalOrderPlaced:
		if index, among := number("p"); among && index >= 0 {
			place.index, ok = int(index), true
		} else {
			place.created, ok = number("r")
			ok = ok && place.created > 0
		}
	}
	return place, ok
}

// loadDatabaseQueryDirectRows reads a page of a query answered in its
// natural order straight from its source's rows, after the place given: by
// position, which scope reads after; newest first by the rows' created times,
// which an index keeps in order (2026-11-06 on 100,000 rows: 0.03-0.06 s, as
// by position, where evaluating the whole source took 4-17 s after a change),
// those of one time by their IDs; or the placed rows in their order, then the
// rest newest first.
func loadDatabaseQueryDirectRows(
	app core.App, scope string, params dbx.Params, order databaseNaturalOrder, after databaseNaturalOrderPlace, limit int,
) ([]storedDatabaseQueryRow, error) {
	readFrom := func(scope, clause, orderBy string, extra dbx.Params, max int) ([]storedDatabaseQueryRow, error) {
		bound := dbx.Params{}
		for key, value := range params {
			bound[key] = value
		}
		for key, value := range extra {
			bound[key] = value
		}
		bound["limit"] = max
		rows := []storedDatabaseQueryRow{}
		err := app.DB().NewQuery(databaseQuerySourceHeadersSQL + scope + clause + orderBy + ` LIMIT {:limit}`).Bind(bound).All(&rows)
		return rows, err
	}
	const newestFirst = ` ORDER BY [[row]].[[created]] DESC, [[row]].[[id]]`
	newestAfter := func(extra dbx.Params) string {
		if after.id == "" || after.index >= 0 {
			// From the first of them, told as a time too: without one SQLite
			// may walk the source by position and sort every row of it
			// (100,000 rows, the page past the last placed one: 1 s, and
			// 0.01 s so).
			extra["afterCreated"] = int64(math.MaxInt64)
			return ` AND [[row]].[[created]] <= {:afterCreated}`
		}
		extra["afterCreated"], extra["afterId"] = after.created, after.id
		return ` AND ([[row]].[[created]] < {:afterCreated} OR ([[row]].[[created]] = {:afterCreated} AND [[row]].[[id]] > {:afterId}))`
	}
	switch order.Mode {
	case databaseNaturalOrderNewest:
		extra := dbx.Params{}
		return readFrom(scope, newestAfter(extra), newestFirst, extra, limit)
	case databaseNaturalOrderPlaced:
		encoded, err := json.Marshal(order.Order)
		if err != nil {
			return nil, err
		}
		rows := []storedDatabaseQueryRow{}
		if after.id == "" || after.index >= 0 {
			// The placed ids lead the join, so only their rows are read and
			// checked: with the source's rows first, SQLite took its index on
			// the source and checked every row of it (2026-11-06, 100,000
			// rows, 10 placed: 0.3 s a page).
			const rowsFrom = `FROM {{leafen_database_rows}} AS [[row]]`
			if !strings.Contains(scope, rowsFrom) {
				return nil, errors.New("database query scope does not start from its rows")
			}
			placedScope := strings.Replace(scope, rowsFrom,
				`FROM json_each({:placed}) AS [[place]] CROSS JOIN {{leafen_database_rows}} AS [[row]]`, 1)
			placed, err := readFrom(placedScope, ` AND [[row]].[[id]] = [[place]].[[value]] AND [[place]].[[key]] > {:afterIndex}`,
				` ORDER BY [[place]].[[key]]`, dbx.Params{"placed": string(encoded), "afterIndex": after.index}, limit)
			if err != nil || len(placed) >= limit {
				return placed, err
			}
			rows = placed
		}
		extra := dbx.Params{"placed": string(encoded)}
		clause := ` AND [[row]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:placed}))` + newestAfter(extra)
		rest, err := readFrom(scope, clause, newestFirst, extra, limit-len(rows))
		return append(rows, rest...), err
	}
	return readFrom(scope, "", ` ORDER BY [[row]].[[position]], [[row]].[[id]]`, nil, limit)
}
