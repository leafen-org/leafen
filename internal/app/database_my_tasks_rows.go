package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What My tasks reads of a task database's rows, and what a person sees of
// each: every read of it — its list, its windows, its counts by when the
// tasks are due (database_my_tasks_due.go) — keeps the same rows and shows
// a task by the same rules.

// myTaskRow is a task database's row as My tasks lists it.
type myTaskRow struct {
	ID           string `db:"id"`
	Position     string `db:"position"`
	Icon         string `db:"icon"`
	IconType     string `db:"icon_type"`
	Created      int64  `db:"created"`
	Updated      int64  `db:"updated"`
	CreatedBy    string `db:"created_by"`
	LastEditedBy string `db:"last_edited_by"`
}

// myTaskRowsFrom is where My tasks reads a task database's rows ([[row]])
// from: those whose says, out of the archive and the trash, past after, with
// the row's page record ([[row_record]]), its own page's times ([[page]]),
// its assignee's value ([[assignee]]) and joins joined, given the pages the
// values stand on; it binds what it reads in params.
func myTaskRowsFrom(app core.App, principalID, owner string, database storedMyTaskDatabase, roles databaseTaskRoles, whose myTasksWhose,
	after myTasksCursor, joins func(pages string) string, params dbx.Params,
) (string, error) {
	params["owner"], params["pageId"], params["dataSourceId"] = owner, database.PageID, database.DataSourceID
	params["everyone"], params["assigneeId"], params["principal"] = whose != myTasksOwn, roles.AssigneePropertyID, principalID
	pages, err := databaseSourcePartPagesSQL(app, params, "pageId", database.DataSourceID)
	if err != nil {
		return "", err
	}
	return `
		FROM {{leafen_database_rows}} AS [[row]]
		LEFT JOIN {{leafen_pages}} AS [[row_record]] ON [[row_record]].[[id]] = [[row]].[[id]]
		LEFT JOIN {{leafen_database_row_pages}} AS [[page]] ON [[page]].[[row_id]] = [[row]].[[id]]
		LEFT JOIN {{leafen_database_row_values}} AS [[assignee]]
			ON [[assignee]].[[row_id]] = [[row]].[[id]] AND [[assignee]].[[property_id]] = {:assigneeId}
				AND [[assignee]].[[owner]] = {:owner} AND [[assignee]].[[page_id]] IN (` + pages + `)` + joins(pages) + `
		WHERE [[row]].[[owner]] = {:owner} AND [[row]].[[page_id]] IN (` + pages + `) AND [[row]].[[data_source_id]] = {:dataSourceId}
			AND ({:everyone} OR COALESCE(json_valid([[assignee]].[[value]])
				AND EXISTS (SELECT 1 FROM json_each([[assignee]].[[value]]) WHERE [[value]] = {:principal}), 0))
			AND COALESCE([[row_record]].[[archived_at]], '') = ''
			AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + myTasksAfterSQL(after, params), nil
}

// noMyTaskJoins joins nothing to the rows My tasks reads.
func noMyTaskJoins(string) string { return "" }

// myTaskRowsSelect is the columns of a row My tasks lists.
const myTaskRowsSelect = `
		SELECT [[row]].[[id]], [[row]].[[position]], COALESCE([[row_record]].[[icon]], '') AS [[icon]],
			COALESCE(NULLIF([[row_record]].[[icon_type]], ''), 'none') AS [[icon_type]],
			[[row]].[[created]], COALESCE([[page]].[[updated]], [[row]].[[updated]]) AS [[updated]],
			` + databaseRowKeptCreatedBySQL + ` AS [[created_by]], ` + databaseRowKeptLastEditedBySQL + ` AS [[last_edited_by]]`

// myTaskSight is how a person sees a task database's tasks: its title
// property, its status's options and groups, the rules that hide some of its
// properties from them, and its unlinked items they have no role in.
type myTaskSight struct {
	dataSourceID string
	roles        databaseTaskRoles
	titleID      string
	status       myTaskStatus
	reader       *databasePropertyAccessReader
	items        *databaseRowAccess
}

func newMyTaskSight(app core.App, principalID string, database storedMyTaskDatabase, roles databaseTaskRoles) (myTaskSight, error) {
	sight := myTaskSight{dataSourceID: database.DataSourceID, roles: roles}
	var err error
	if sight.titleID, sight.status, err = loadMyTaskProperties(app, database.DataSourceID, roles.StatusPropertyID); err != nil {
		return sight, err
	}
	// A task shows what its database's property access rules let the person
	// see: none whose assignee they may not see, and no status or due date
	// they may not see.
	if sight.reader, err = newDatabasePropertyAccessReader(app, principalID, []string{database.DataSourceID}); err != nil {
		return sight, err
	}
	// Nor an unlinked item they have no role in (database_row_unlinked_access.go).
	sight.items, err = loadDatabaseRowAccess(app, principalID, []string{database.DataSourceID})
	return sight, err
}

// seen is a task's values as the person sees them — its status's default
// while it sets none, without what the rules hide from them —, false for a
// task they don't see. raw is the row's values as kept, where the rules read
// the people a person property names.
func (sight myTaskSight) seen(rowID string, values map[string]any, raw map[string][]byte) (map[string]any, bool, error) {
	if sight.items.hides(rowID) {
		return nil, false, nil
	}
	values = sight.status.withDefault(values, sight.roles.StatusPropertyID)
	if sight.reader == nil {
		return values, true, nil
	}
	hidden := func(propertyID string) (bool, error) { return sight.hides(rowID, propertyID, raw) }
	if gone, err := hidden(sight.roles.AssigneePropertyID); err != nil || gone {
		return nil, false, err
	}
	visible := map[string]any{}
	for propertyID, value := range values {
		if hides, err := hidden(propertyID); err != nil {
			return nil, false, err
		} else if !hides {
			visible[propertyID] = value
		}
	}
	return visible, true, nil
}

// hides is whether the rules hide a task's value from the person.
func (sight myTaskSight) hides(rowID, propertyID string, raw map[string][]byte) (bool, error) {
	if sight.reader == nil || propertyID == "" || !sight.reader.restricted(sight.dataSourceID, propertyID) {
		return false, nil
	}
	level, err := sight.reader.level(sight.dataSourceID, propertyID, &databasePropertyAccessRow{
		ID: rowID, People: func(propertyID string) []string { return peopleInValue(raw[propertyID]) },
	})
	return !propertyAccessShowsValues(level), err
}

// doneAndDue are whether a task the person sees is done and its due date.
func (sight myTaskSight) doneAndDue(values map[string]any) (string, string, string, bool, *databaseMyTaskDueWire) {
	name, color, group, done := sight.status.describe(values[sight.roles.StatusPropertyID])
	var due *databaseMyTaskDueWire
	if sight.roles.DueDatePropertyID != "" {
		due = myTaskDue(values[sight.roles.DueDatePropertyID])
	}
	return name, color, group, done, due
}

// myTaskRowValues are rows' values as kept, decoded and raw, by row.
func myTaskRowValues(app core.App, owner, pageID string, rowIDs []string) (map[string]map[string]any, map[string]map[string][]byte, error) {
	values, err := loadGraphRowValuesAhead(app, owner, pageID, rowIDs)
	if err != nil {
		return nil, nil, err
	}
	byRow, rawByRow := map[string]map[string]any{}, map[string]map[string][]byte{}
	for _, value := range values {
		decoded := any(nil)
		_ = json.Unmarshal([]byte(value.Value), &decoded)
		if byRow[value.RowID] == nil {
			byRow[value.RowID], rawByRow[value.RowID] = map[string]any{}, map[string][]byte{}
		}
		byRow[value.RowID][value.PropertyID] = decoded
		rawByRow[value.RowID][value.PropertyID] = []byte(value.Value)
	}
	return byRow, rawByRow, nil
}

// myTasksOfRows are a task database's rows as My tasks shows them, those the
// person sees. Each task says when it was made, its page's time as a row's
// createdAt does: a view places the tasks it never placed newest first
// (myTasksViewOrder.ts); who made it, and who changed it last and when, as
// its database's "Created by" and "Last edited by" read them.
func myTasksOfRows(ctx context.Context, app core.App, principalID, owner string, database storedMyTaskDatabase, sight myTaskSight, rows []myTaskRow,
) ([]databaseMyTaskWire, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	rowIDs := make([]string, len(rows))
	for index, row := range rows {
		rowIDs[index] = row.ID
	}
	byRow, rawByRow, err := myTaskRowValues(app, owner, database.PageID, rowIDs)
	if err != nil {
		return nil, err
	}
	// A task without a title is called after its database's default template.
	untitled, err := databaseUntitledRowNameFor(ctx, app, principalID, database.DataSourceID)
	if err != nil {
		return nil, err
	}
	// Its page's icon while it has none of its own: an empty document, or a lined one once its body holds anything.
	contents, err := pageContentsByID(app, rowIDs)
	if err != nil {
		return nil, err
	}
	roles := sight.roles
	tasks := make([]databaseMyTaskWire, 0, len(rows))
	for _, row := range rows {
		values, shown, err := sight.seen(row.ID, byRow[row.ID], rawByRow[row.ID])
		if err != nil {
			return nil, err
		}
		if !shown {
			continue
		}
		task := databaseMyTaskWire{
			RowID: row.ID, PageID: database.PageID, DataSourceID: database.DataSourceID,
			DatabaseTitle: database.Title, Icon: row.Icon, IconType: row.IconType,
			DatabaseIcon: database.Icon, DatabaseIconType: database.IconType, TitlePropertyID: sight.titleID, DueDatePropertyID: roles.DueDatePropertyID,
			UntitledName: untitled, Created: row.Created, CreatedBy: row.CreatedBy, Updated: row.Updated, LastEditedBy: row.LastEditedBy,
			HasContent: contents[row.ID],
		}
		task.Assignees = peopleInValue(rawByRow[row.ID][roles.AssigneePropertyID])
		task.Title, _ = values[sight.titleID].(string)
		task.StatusName, task.StatusColor, task.StatusGroup, task.Done, task.Due = sight.doneAndDue(values)
		// One whose status they may not see is in no group, not even To-do: it may be done.
		if task.StatusHidden, err = sight.hides(row.ID, roles.StatusPropertyID, rawByRow[row.ID]); err != nil {
			return nil, err
		} else if task.StatusHidden {
			task.StatusGroup = ""
		}
		if task.Due != nil {
			task.DueStart, task.DueEnd = task.Due.Start, task.Due.End
		}
		tasks = append(tasks, task)
	}
	names := newListedNames()
	for index := range tasks {
		names.page(tasks[index].RowID, &tasks[index].Title)
	}
	names.asRead(app, principalID)
	return tasks, nil
}
