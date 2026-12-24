package app

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which rows a version of a page had. A row keeps when it was made and when
// it went to the trash or came back, and a version when it was recorded, but
// the two clocks aren't one: the rows one change makes take a time each, a
// millisecond apart (nextDatabaseRowMadeOrder), so the last of a thousand pasted
// ones say they were made after the version that made them, as does a row
// made anywhere on the server right after them; and every version of one
// call carries the time of the call's first (pageHistoryMoment), before what
// its later steps did. Read by the times alone, such a version lacked rows
// its own change made, and restoring it with its databases sent them to the
// trash.
//
// So a row whose time is after the version's, by its page's too
// (database_row_made_order.go), is asked of the page's changes, which name each
// row they make: it was made after the version if
// a change after it says it made the row, and else the version had it. A
// copy and an import from Notion write rows no change names: a copy's come
// with their database, which a version has or hasn't whole, and the import
// keeps when it brought each. A row no record tells of stays: one kept that
// came later is seen, one taken away isn't.

// pageHistoryRowsAhead is how far after a version a row's time is still
// asked about; later than that, the row was made later. A longer lead takes
// an hour of rows made faster than one a millisecond.
const pageHistoryRowsAhead = time.Hour

// pageHistoryRowsWriting is how long after a row's time the change that made
// it may be recorded: the row is written before its change's version.
const pageHistoryRowsWriting = 10 * time.Minute

// pageHistoryRowsWindow is how many changes are read at once.
const pageHistoryRowsWindow = 100

// pageHistoryThen is a page as it stood at a time, its version at Cursor
// standing then: what its databases' rows are read at. What its changes say
// of rows is read once, and those after the version only as far as a row
// asks.
type pageHistoryThen struct {
	PageID string
	Cursor int
	At     int64

	read  bool
	by    map[string]string
	since map[string]*pageHistoryRowsTold
	until int64
}

// pageHistoryRowsTold is the first thing said of each row by a page's changes
// after a version, those up to a cursor read.
type pageHistoryRowsTold struct {
	cursor int
	named  map[string]string
}

// pageHistoryRowsNow reads the rows as they are.
func pageHistoryRowsNow() *pageHistoryThen { return &pageHistoryThen{At: math.MaxInt64} }

// pageHistoryRowsThen are the rows of a data source of which the times alone
// say otherwise: Made those the version had though their time is later, Back
// those out of the trash by then and Gone those in it though the time they
// came or went is later, each named as its change names it.
type pageHistoryRowsThen struct {
	At               int64
	Made, Back, Gone []string
}

// params binds what pageHistoryRowMadeThenSQL, pageHistoryRowInTrashThenSQL
// and databaseRowAwayAtSQL read.
func (rows pageHistoryRowsThen) params(params dbx.Params) dbx.Params {
	params["at"] = rows.At
	for name, ids := range map[string][]string{"madeThen": rows.Made, "backThen": rows.Back, "goneThen": rows.Gone} {
		encoded, _ := json.Marshal(append([]string{}, ids...))
		params[name] = string(encoded)
	}
	return params
}

// pageHistoryRowMadeThenSQL holds for a row, by its alias, made by then. The
// time is read after (+), as pageHistoryPreviewRows tells.
func pageHistoryRowMadeThenSQL(row string) string {
	return `(+` + row + `.[[created]] <= {:at} OR ` + row + `.[[id]] IN (SELECT [[value]] FROM json_each({:madeThen})))`
}

// pageHistoryRowInTrashThenSQL holds for a row in the trash now that was there
// then, by the alias of its trash record.
func pageHistoryRowInTrashThenSQL(trash string) string {
	return `(` + trash + `.[[row_id]] IS NOT NULL AND (` + trash + `.[[trashed_at]] <= {:at}
		OR ` + trash + `.[[root_row_id]] IN (SELECT [[value]] FROM json_each({:goneThen}))))`
}

// rowsOf reads which rows of a data source the version had against their times.
func (then *pageHistoryThen) rowsOf(app core.App, sourceID string) (pageHistoryRowsThen, error) {
	rows := pageHistoryRowsThen{At: then.At}
	if then.At == math.MaxInt64 {
		return rows, nil
	}
	if err := then.begin(app); err != nil {
		return rows, err
	}
	for id, change := range then.by {
		switch change {
		case pageHistoryChangeRowRestored:
			rows.Back = append(rows.Back, id)
		case pageHistoryChangeRowTrashed:
			rows.Gone = append(rows.Gone, id)
		}
	}
	ahead := []struct {
		ID      string `db:"id"`
		Created int64  `db:"created"`
		Made    int64  `db:"made"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[created]], COALESCE([[page]].[[created]], [[row]].[[created]]) AS [[made]]
		FROM {{leafen_database_rows}} AS [[row]]
		LEFT JOIN {{leafen_database_row_pages}} AS [[page]] ON [[page]].[[row_id]] = [[row]].[[id]]
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:sourceId}") + ` AND [[row]].[[created]] > {:at} AND [[row]].[[created]] <= {:until}
	`).Bind(dbx.Params{"sourceId": sourceID, "at": then.At, "until": then.until}).All(&ahead); err != nil {
		return rows, err
	}
	asked, latest := []string{}, int64(0)
	for _, row := range ahead {
		if row.Made <= then.At {
			rows.Made = append(rows.Made, row.ID)
			continue
		}
		asked, latest = append(asked, row.ID), max(latest, row.Created)
	}
	if len(asked) == 0 {
		return rows, nil
	}
	since, err := then.sinceOn(app, sourceID, asked, latest)
	if err != nil {
		return rows, err
	}
	brought, err := pageHistoryRowsBroughtSince(app, asked, then.At)
	if err != nil {
		return rows, err
	}
	for _, id := range asked {
		if since(id) != pageHistoryChangeRowAdded && !brought[id] {
			rows.Made = append(rows.Made, id)
		}
	}
	return rows, nil
}

// begin reads by, the last the versions of the version's moment up to it say
// of each row, and until, the latest time a row is asked about: any time, of
// a page's latest version, nothing having been recorded after it; for the
// version a history begins with, up to its first change too, as what was
// made before that is recorded nowhere.
func (then *pageHistoryThen) begin(app core.App) error {
	if then.read {
		return nil
	}
	version := struct {
		CreatedAt int64  `db:"created_at"`
		Source    string `db:"source"`
	}{}
	params := dbx.Params{"pageId": then.PageID, "cursor": then.Cursor}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[created_at]], [[source]] FROM {{leafen_page_history_versions}}
		WHERE [[page_id]] = {:pageId} AND [[version_cursor]] = {:cursor}
	`).Bind(params), &version)
	if err != nil {
		return err
	}
	var next int64
	later, err := queryRow(app.DB().NewQuery(`
		SELECT [[created_at]] FROM {{leafen_page_history_versions}}
		WHERE [[page_id]] = {:pageId} AND [[version_cursor]] > {:cursor} ORDER BY [[version_cursor]] LIMIT 1
	`).Bind(params), &next)
	if err != nil {
		return err
	}
	by := map[string]string{}
	then.until = math.MaxInt64
	if later {
		then.until = then.At + pageHistoryRowsAhead.Milliseconds()
		if found && version.Source == pageHistoryVersionBaseline {
			then.until = max(then.until, next)
		}
	}
	if found {
		cursors := []int{}
		if err := app.DB().NewQuery(`
			SELECT [[version_cursor]] FROM {{leafen_page_history_versions}}
			WHERE [[page_id]] = {:pageId} AND [[version_cursor]] <= {:cursor} AND [[version_cursor]] > {:cursor} - {:most}
				AND [[created_at]] = {:moment}
			ORDER BY [[version_cursor]]
		`).Bind(dbx.Params{
			"pageId": then.PageID, "cursor": then.Cursor, "most": pageHistoryRowsWindow, "moment": version.CreatedAt,
		}).Column(&cursors); err != nil {
			return err
		}
		if err := eachPageHistoryRowNamed(app, then.PageID, cursors, func(id, change string) { by[id] = change }); err != nil {
			return err
		}
	}
	then.read, then.by, then.since = true, by, map[string]*pageHistoryRowsTold{}
	return nil
}

// sinceOn reads what the changes after the version say first of a source's
// rows asked about, made by latest: the page's, and else those of the page
// the source is on now, when it moved there.
func (then *pageHistoryThen) sinceOn(app core.App, sourceID string, asked []string, latest int64) (func(id string) string, error) {
	here, err := then.told(app, then.PageID, then.Cursor, asked, latest)
	if err != nil {
		return nil, err
	}
	pageID := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": sourceID}), &pageID); err != nil {
		return nil, err
	}
	there := map[string]string{}
	if pageID != "" && pageID != then.PageID {
		cursor, found, err := pageHistoryCursorAt(app, pageID, then.At)
		if err != nil {
			return nil, err
		}
		if found {
			if there, err = then.told(app, pageID, cursor, asked, latest); err != nil {
				return nil, err
			}
		}
	}
	return func(id string) string { return cmp.Or(here[id], there[id]) }, nil
}

// told reads on through a page's changes after a cursor until each row asked
// about is told of, or past where one made by latest may be named.
func (then *pageHistoryThen) told(
	app core.App, pageID string, cursor int, asked []string, latest int64,
) (map[string]string, error) {
	told := then.since[pageID]
	if told == nil {
		told = &pageHistoryRowsTold{cursor: cursor, named: map[string]string{}}
		then.since[pageID] = told
	}
	end := latest + pageHistoryRowsWriting.Milliseconds()
	for slices.ContainsFunc(asked, func(id string) bool { return told.named[id] == "" }) {
		versions := []struct {
			Cursor    int   `db:"version_cursor"`
			CreatedAt int64 `db:"created_at"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[version_cursor]], [[created_at]] FROM {{leafen_page_history_versions}}
			WHERE [[page_id]] = {:pageId} AND [[version_cursor]] > {:cursor} ORDER BY [[version_cursor]] LIMIT {:limit}
		`).Bind(dbx.Params{"pageId": pageID, "cursor": told.cursor, "limit": pageHistoryRowsWindow}).All(&versions); err != nil {
			return nil, err
		}
		if len(versions) == 0 || versions[0].CreatedAt > end {
			break
		}
		cursors := make([]int, 0, len(versions))
		for _, version := range versions {
			cursors = append(cursors, version.Cursor)
		}
		if err := eachPageHistoryRowNamed(app, pageID, cursors, func(id, change string) {
			if told.named[id] == "" {
				told.named[id] = change
			}
		}); err != nil {
			return nil, err
		}
		told.cursor = cursors[len(cursors)-1]
	}
	return told.named, nil
}

// eachPageHistoryRowNamed hands on each row the page's changes at the cursors
// name, in their order, and what they say of it.
func eachPageHistoryRowNamed(app core.App, pageID string, cursors []int, each func(id, change string)) error {
	if len(cursors) == 0 {
		return nil
	}
	encoded, err := json.Marshal(cursors)
	if err != nil {
		return err
	}
	changes := []struct {
		Payload []byte `db:"payload"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[payload]] FROM {{leafen_page_history_events}}
		WHERE [[page_id]] = {:pageId} AND [[version_cursor]] IN (SELECT [[value]] FROM json_each({:cursors})) AND [[kind]] = {:kind}
		ORDER BY [[version_cursor]]
	`).Bind(dbx.Params{"pageId": pageID, "cursors": string(encoded), "kind": pageHistoryEventGraph}).All(&changes); err != nil {
		return err
	}
	for _, change := range changes {
		raw, err := unpackPageHistory(change.Payload)
		if err != nil {
			return err
		}
		named := struct {
			Rows []struct {
				ID     string `json:"id"`
				Change string `json:"change"`
			} `json:"rows"`
		}{}
		if err := json.Unmarshal(raw, &named); err != nil {
			return err
		}
		for _, row := range named.Rows {
			each(row.ID, row.Change)
		}
	}
	return nil
}

// pageHistoryRowsBroughtSince are those of the rows an import from Notion
// brought after a time, which no change of the page names.
func pageHistoryRowsBroughtSince(app core.App, rowIDs []string, at int64) (map[string]bool, error) {
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	found := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[mapping]].[[native_id]] FROM json_each({:rows}) AS [[named]]
		CROSS JOIN {{leafen_notion_import_mappings}} AS [[mapping]]
			ON [[mapping]].[[native_id]] = [[named]].[[value]] AND [[mapping]].[[kind]] = 'row'
		WHERE [[mapping]].[[created]] > {:at}
	`).Bind(dbx.Params{"rows": string(encoded), "at": at}).Column(&found); err != nil {
		return nil, err
	}
	brought := make(map[string]bool, len(found))
	for _, id := range found {
		brought[id] = true
	}
	return brought, nil
}
