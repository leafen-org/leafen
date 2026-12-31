package app

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// My tasks by when they are due, for an app that tells a person what is
// overdue, due today and due soon — the Daily Briefing — without reading
// every task to count them. On the person's own calendar day (?today=, the
// app knows their clock) and up to a last day called soon (?soonUntil=), an
// open task — one not done — falls in one of overdue, today, soon, later or
// undated by the day of its due date's start. ?counts=due answers how many
// of the tasks the read covers fall in each (dueCounts), however many there
// are, and ?due= gives each of the ones named a window at a time, earliest
// due first (database_my_tasks_by_due.go). Both keep to what the person sees
// of each task as My tasks shows it (database_my_tasks_rows.go), and read of
// a task only its status, due date and title where no rule of its database
// hides a property. GET /my-tasks reads them so across the person's
// workspaces in one answer (database_my_tasks_across.go).

const (
	myTaskDueOverdue = "overdue"
	myTaskDueToday   = "today"
	myTaskDueSoon    = "soon"
	myTaskDueLater   = "later"
	myTaskDueUndated = "undated"
	// myTasksDueScan is how many rows one read takes while counting or
	// keeping tasks by when they are due.
	myTasksDueScan = 2000
)

var myTaskDueKinds = []string{myTaskDueOverdue, myTaskDueToday, myTaskDueSoon, myTaskDueLater, myTaskDueUndated}

// myTasksDue is what a read asks of tasks by when they are due: its days,
// whether to count them, and which to keep (nil keeps every task).
type myTasksDue struct {
	today, soonUntil string
	counts           bool
	only             map[string]bool
}

// readMyTasksDue reads ?counts=, ?due=, ?today= and ?soonUntil=.
func readMyTasksDue(query url.Values) (myTasksDue, error) {
	asked := myTasksDue{today: strings.TrimSpace(query.Get("today")), soonUntil: strings.TrimSpace(query.Get("soonUntil"))}
	switch counts := strings.TrimSpace(query.Get("counts")); counts {
	case "":
	case "due":
		asked.counts = true
	default:
		return asked, refuse(errDatabaseToolbarConfigInvalid, "counts is due or left out, not %q", counts)
	}
	if raw := strings.TrimSpace(query.Get("due")); raw != "" {
		asked.only = map[string]bool{}
		for _, kind := range strings.Split(raw, ",") {
			kind = strings.TrimSpace(kind)
			if !slices.Contains(myTaskDueKinds, kind) {
				return asked, refuse(errDatabaseToolbarConfigInvalid, "due is one or more of %s, comma-separated, not %q",
					strings.Join(myTaskDueKinds, ", "), raw)
			}
			asked.only[kind] = true
		}
	}
	if !asked.counts && asked.only == nil {
		if asked.today != "" || asked.soonUntil != "" {
			return asked, refuse(errDatabaseToolbarConfigInvalid, "today and soonUntil go with counts=due or due=")
		}
		return asked, nil
	}
	day := func(name, value string) error {
		if _, err := time.Parse(time.DateOnly, value); err != nil {
			return refuse(errDatabaseToolbarConfigInvalid, "%s is the person's day as YYYY-MM-DD, not %q", name, value)
		}
		return nil
	}
	if err := day("today", asked.today); err != nil {
		return asked, err
	}
	if asked.soonUntil != "" {
		if err := day("soonUntil", asked.soonUntil); err != nil {
			return asked, err
		}
		if asked.soonUntil < asked.today {
			return asked, refuse(errDatabaseToolbarConfigInvalid, "soonUntil is today or a later day, not %q", asked.soonUntil)
		}
	}
	return asked, nil
}

// kind is where a task falls by when it is due, "" for one that is done.
func (asked myTasksDue) kind(done bool, due *databaseMyTaskDueWire) string {
	if done {
		return ""
	}
	day := ""
	if due != nil {
		day = due.Start[:min(len(due.Start), len(time.DateOnly))]
	}
	switch {
	case day == "":
		return myTaskDueUndated
	case day < asked.today:
		return myTaskDueOverdue
	case day == asked.today:
		return myTaskDueToday
	case day <= asked.soonUntil:
		return myTaskDueSoon
	}
	return myTaskDueLater
}

// myTaskDueRow is a row read for when it is due: its place, where it
// falls, and where it stands among the tasks by when they are due.
type myTaskDueRow struct {
	id, position, kind string
	order              myTaskDueOrder
}

// scanMyTasksDue reads at most myTasksDueScan rows of a task database past
// after, each with where it falls by when it is due ("" for one done, or one
// the person doesn't see) and where it stands by it, and says whether more
// follow. Where no rule of the database hides a property, it reads of each
// row only its status, its due date and its title; else every value, as the
// rules read them.
func scanMyTasksDue(app core.App, principalID, owner string, database storedMyTaskDatabase, sight myTaskSight, whose myTasksWhose,
	after myTasksCursor, asked myTasksDue,
) ([]myTaskDueRow, bool, error) {
	roles := sight.roles
	params := dbx.Params{"limit": myTasksDueScan + 1, "statusId": roles.StatusPropertyID, "dueId": roles.DueDatePropertyID, "titleId": sight.titleID}
	from, err := myTaskRowsFrom(app, principalID, owner, database, roles, whose, after, func(pages string) string {
		joins := ""
		for _, kept := range []struct{ alias, property string }{{"task_status", "statusId"}, {"task_due", "dueId"}, {"task_title", "titleId"}} {
			joins += `
		LEFT JOIN {{leafen_database_row_values}} AS [[` + kept.alias + `]]
			ON [[` + kept.alias + `]].[[row_id]] = [[row]].[[id]] AND [[` + kept.alias + `]].[[property_id]] = {:` + kept.property + `}
				AND [[` + kept.alias + `]].[[owner]] = {:owner} AND [[` + kept.alias + `]].[[page_id]] IN (` + pages + `)`
		}
		return joins
	}, params)
	if err != nil {
		return nil, false, err
	}
	rows := []struct {
		ID       string  `db:"id"`
		Position string  `db:"position"`
		Status   *string `db:"status_value"`
		Due      *string `db:"due_value"`
		Title    *string `db:"title_value"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[position]], [[task_status]].[[value]] AS [[status_value]], [[task_due]].[[value]] AS [[due_value]],
			[[task_title]].[[value]] AS [[title_value]]
		` + from + `
		ORDER BY [[row]].[[position]], [[row]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows); err != nil {
		return nil, false, err
	}
	more := len(rows) > myTasksDueScan
	if more {
		rows = rows[:myTasksDueScan]
	}
	// A rule may read any of a row's values: those rows' values are read whole.
	var byRow map[string]map[string]any
	var rawByRow map[string]map[string][]byte
	if sight.reader != nil && len(rows) > 0 {
		ids := make([]string, len(rows))
		for index, row := range rows {
			ids[index] = row.ID
		}
		var err error
		if byRow, rawByRow, err = myTaskRowValuesInParts(app, owner, database.PageID, ids); err != nil {
			return nil, false, err
		}
	}
	scanned := make([]myTaskDueRow, 0, len(rows))
	for _, row := range rows {
		values := byRow[row.ID]
		if sight.reader == nil {
			values = map[string]any{}
			for propertyID, kept := range map[string]*string{roles.StatusPropertyID: row.Status, roles.DueDatePropertyID: row.Due, sight.titleID: row.Title} {
				if propertyID != "" && kept != nil {
					decoded := any(nil)
					_ = json.Unmarshal([]byte(*kept), &decoded)
					values[propertyID] = decoded
				}
			}
		}
		seen, shown, err := sight.seen(row.ID, values, rawByRow[row.ID])
		if err != nil {
			return nil, false, err
		}
		read := myTaskDueRow{id: row.ID, position: row.Position}
		if shown {
			_, _, _, done, due := sight.doneAndDue(seen)
			read.kind = asked.kind(done, due)
			title, _ := seen[sight.titleID].(string)
			read.order = myTaskDueOrder{Title: strings.ToLower(title), ID: row.ID}
			if due != nil {
				read.order.Due = due.Start
			}
		}
		scanned = append(scanned, read)
	}
	return scanned, more, nil
}

// myTaskRowValuesInParts is myTaskRowValues a part of the rows at a time.
func myTaskRowValuesInParts(app core.App, owner, pageID string, rowIDs []string) (map[string]map[string]any, map[string]map[string][]byte, error) {
	byRow, rawByRow := map[string]map[string]any{}, map[string]map[string][]byte{}
	for part := range slices.Chunk(rowIDs, 500) {
		values, raw, err := myTaskRowValues(app, owner, pageID, part)
		if err != nil {
			return nil, nil, err
		}
		for id, kept := range values {
			byRow[id], rawByRow[id] = kept, raw[id]
		}
	}
	return byRow, rawByRow, nil
}

// countMyTasksDue counts the open tasks a read of My tasks covers — the
// person's own, or with only the tasks of those task databases, everyone's
// with everyone — by when they are due, every one of them.
func countMyTasksDue(ctx context.Context, app core.App, principalID string, workspace workspaceAuthorization, only []string, everyone bool,
	asked myTasksDue,
) (*databaseMyTasksDueCountsWire, error) {
	asked.only = nil
	read, err := readMyTasksByDue(ctx, app, principalID, []myTasksDueTarget{{workspace: workspace, only: only, everyone: everyone}}, asked, 0, nil)
	if err != nil {
		return nil, err
	}
	return &read.counts[0], nil
}
