package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A task's sub-items don't show on My tasks, and go to the trash with it
// (database_row_trash.go): each task says whether it holds any, and which
// task it is itself under, so that the question asked before they go counts
// none twice where both are chosen. How many would go is counted as it is
// asked of, as a database item's page has it counted
// (database_row_trash_along.go): counting walks all that is under a task,
// and a read of the list did so for every task holding sub-items it gave.

// markMyTaskSubitems sets a task database's tasks' SubitemParentID and
// HoldsSubitems, from the tasks' own rows alone.
func markMyTaskSubitems(app core.App, tasks []databaseMyTaskWire) error {
	if len(tasks) == 0 {
		return nil
	}
	ids, byID := make([]string, len(tasks)), make(map[string]int, len(tasks))
	for index, task := range tasks {
		ids[index], byID[task.RowID] = task.RowID, index
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows := []struct {
		ID       string `db:"id"`
		ParentID string `db:"parent_id"`
		Children int    `db:"children"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], COALESCE([[row]].[[subitem_parent_id]], '') AS [[parent_id]], [[row]].[[subitem_child_count]] AS [[children]]
		FROM json_each({:ids}) AS [[task]] JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[task]].[[value]]
		WHERE [[row]].[[subitem_child_count]] > 0 OR COALESCE([[row]].[[subitem_parent_id]], '') != ''
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		tasks[byID[row.ID]].SubitemParentID = row.ParentID
		tasks[byID[row.ID]].HoldsSubitems = row.Children > 0
	}
	return nil
}
