package app

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The tasks of a kind by when they are due (database_my_tasks_due.go), a
// window at a time, earliest due first: by their due date's start as their
// database keeps it, then by title, as My tasks' list puts them, then by ID.
// A briefing that shows a person's first 200 overdue tasks shows the 200
// that have waited longest, however many there are and in whichever of
// their task databases and workspaces they are (2026-12-14: the windows
// went in the databases' own order, so the first 200 of 6,000 overdue tasks
// were any 200 of them). Each kind asked has its own window of up to limit
// tasks, each task naming its kind and workspace; one cursor carries where
// each kind with more goes on, and a kind it doesn't name is done. Every
// task database a read covers is read to its end once, as its counts are,
// so the windows and the counts come of one reading.

// myTaskDueOrder is where a task stands among the tasks by when they are
// due: its due date's start, its title in lower case, its ID.
type myTaskDueOrder struct {
	Due   string `json:"d"`
	Title string `json:"t"`
	ID    string `json:"i"`
}

func (order myTaskDueOrder) compare(other myTaskDueOrder) int {
	return cmp.Or(cmp.Compare(order.Due, other.Due), cmp.Compare(order.Title, other.Title), cmp.Compare(order.ID, other.ID))
}

// myTasksDueCursor is where each kind with more goes on: past the last task
// its window gave.
type myTasksDueCursor map[string]myTaskDueOrder

func (cursor myTasksDueCursor) String() string {
	encoded, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(encoded)
}

// readMyTasksDueCursor reads a cursor a window by when tasks are due gave
// back; false for one it didn't give.
func readMyTasksDueCursor(raw string) (myTasksDueCursor, bool) {
	cursor := myTasksDueCursor{}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || json.Unmarshal(decoded, &cursor) != nil || len(cursor) == 0 {
		return nil, false
	}
	for kind, order := range cursor {
		if !slices.Contains(myTaskDueKinds, kind) || order.ID == "" {
			return nil, false
		}
	}
	return cursor, true
}

// add counts a task that falls where kind says ("" counts nothing).
func (counts *databaseMyTasksDueCountsWire) add(kind string) {
	switch kind {
	case myTaskDueOverdue:
		counts.Overdue++
	case myTaskDueToday:
		counts.Today++
	case myTaskDueSoon:
		counts.Soon++
	case myTaskDueLater:
		counts.Later++
	case myTaskDueUndated:
		counts.Undated++
	}
}

// myTasksDueTarget is a workspace a read by when tasks are due covers, and
// which of its tasks: the person's own, or with only the tasks of those task
// databases (none when it names none), everyone's with everyone.
type myTasksDueTarget struct {
	workspace workspaceAuthorization
	only      []string
	everyone  bool
	// picked are the workspace's My tasks sources, which mark its tasks.
	picked map[string]bool
}

// myTasksByDue is what a read by when tasks are due found: each kind's
// window, kind after kind, where the next windows go on ("" when no kind has
// more), and each target's counts.
type myTasksByDue struct {
	tasks  []databaseMyTaskWire
	next   string
	counts []databaseMyTasksDueCountsWire
}

// myTaskDueDatabase is a task database a read covers, as it was read.
type myTaskDueDatabase struct {
	workspaceID string
	database    storedMyTaskDatabase
	sight       myTaskSight
	reading     *myTaskReading
}

// myTaskDueFound is a task found for a window, and its database.
type myTaskDueFound struct {
	row  myTaskDueRow
	held *myTaskDueDatabase
}

// readMyTasksByDue counts the open tasks of every target by when they are
// due, and gives each kind asked.only names its window of up to limit of
// them, earliest due first, past where after says it goes on.
func readMyTasksByDue(ctx context.Context, app core.App, principalID string, targets []myTasksDueTarget, asked myTasksDue, limit int,
	after myTasksDueCursor,
) (myTasksByDue, error) {
	read := myTasksByDue{tasks: []databaseMyTaskWire{}, counts: make([]databaseMyTasksDueCountsWire, len(targets))}
	found := map[string][]myTaskDueFound{}
	for index, target := range targets {
		if target.only != nil && len(target.only) == 0 {
			continue
		}
		databases, err := readMyTaskDatabases(app, target.workspace)
		if err != nil {
			return read, err
		}
		whose := myTasksOwn
		if target.everyone {
			whose = myTasksEveryone
		}
		reading := newMyTaskReading(ctx, app, principalID, target.workspace, whose)
		for _, database := range databases {
			if target.only != nil && !slices.Contains(target.only, database.DataSourceID) {
				continue
			}
			roles, covered, err := reading.roles(database)
			if err != nil {
				return read, err
			}
			if !covered {
				continue
			}
			sight, err := newMyTaskSight(app, principalID, database, roles)
			if err != nil {
				return read, err
			}
			held := &myTaskDueDatabase{workspaceID: target.workspace.WorkspaceID, database: database, sight: sight, reading: reading}
			for from := (myTasksCursor{}); ; {
				rows, more, err := scanMyTasksDue(app, principalID, target.workspace.OwnerID, database, sight, whose, from, asked)
				if err != nil {
					return read, err
				}
				for _, row := range rows {
					read.counts[index].add(row.kind)
					if !asked.only[row.kind] {
						continue
					}
					if after != nil {
						if last, goes := after[row.kind]; !goes || row.order.compare(last) <= 0 {
							continue
						}
					}
					found[row.kind] = append(found[row.kind], myTaskDueFound{row: row, held: held})
				}
				// Only each kind's earliest limit and one more are kept.
				for kind, list := range found {
					if len(list) > 4*(limit+1) {
						found[kind] = earliestMyTasksDue(list, limit+1)
					}
				}
				if !more || len(rows) == 0 {
					break
				}
				last := rows[len(rows)-1]
				from = myTasksCursor{Page: database.PageID, Source: database.DataSourceID, Position: last.position, ID: last.id}
			}
		}
	}
	next := myTasksDueCursor{}
	for _, kind := range myTaskDueKinds {
		window := earliestMyTasksDue(found[kind], limit+1)
		if len(window) > limit {
			window = window[:limit]
			next[kind] = window[len(window)-1].row.order
		}
		tasks, err := loadMyTasksDue(ctx, app, principalID, window)
		if err != nil {
			return read, err
		}
		for position := range tasks {
			tasks[position].DueKind = kind
		}
		read.tasks = append(read.tasks, tasks...)
	}
	if len(next) > 0 {
		read.next = next.String()
	}
	return read, nil
}

// earliestMyTasksDue is the first most of the found tasks, earliest due first.
func earliestMyTasksDue(list []myTaskDueFound, most int) []myTaskDueFound {
	slices.SortFunc(list, func(left, right myTaskDueFound) int { return left.row.order.compare(right.row.order) })
	return list[:min(len(list), most)]
}

// loadMyTasksDue reads a window's tasks as My tasks shows them, in its
// order, each naming its workspace; one gone since it was found is left out.
func loadMyTasksDue(ctx context.Context, app core.App, principalID string, window []myTaskDueFound) ([]databaseMyTaskWire, error) {
	byDatabase, databases := map[*myTaskDueDatabase][]string{}, []*myTaskDueDatabase{}
	for _, each := range window {
		if byDatabase[each.held] == nil {
			databases = append(databases, each.held)
		}
		byDatabase[each.held] = append(byDatabase[each.held], each.row.id)
	}
	byRow := map[string]databaseMyTaskWire{}
	for _, held := range databases {
		encoded, err := json.Marshal(byDatabase[held])
		if err != nil {
			return nil, err
		}
		reading, owner := held.reading, held.reading.workspace.OwnerID
		params := dbx.Params{"kept": string(encoded)}
		rows := []myTaskRow{}
		from, err := myTaskRowsFrom(app, principalID, owner, held.database, held.sight.roles, reading.whose, myTasksCursor{}, noMyTaskJoins, params)
		if err != nil {
			return nil, err
		}
		if err := app.DB().NewQuery(myTaskRowsSelect + from + `
				AND [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:kept}))
		`).Bind(params).All(&rows); err != nil {
			return nil, err
		}
		tasks, err := myTasksOfRows(ctx, app, principalID, owner, held.database, held.sight, rows)
		if err != nil {
			return nil, err
		}
		if err := reading.finish(held.database, tasks); err != nil {
			return nil, err
		}
		for _, task := range tasks {
			task.WorkspaceID = held.workspaceID
			byRow[task.RowID] = task
		}
	}
	tasks := make([]databaseMyTaskWire, 0, len(window))
	for _, each := range window {
		if task, kept := byRow[each.row.id]; kept {
			tasks = append(tasks, task)
		}
	}
	return tasks, nil
}
