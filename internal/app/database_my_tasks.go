package app

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// My tasks gathers the tasks assigned to the person asking from every task
// database in the workspace they can read: the rows whose assignee property
// names them, with the task's status, whether it is done (its status sits in
// the Complete group, or its checkbox status is checked) and its due date.
// Archived rows and databases in the trash, or on a page there or under
// one, stay out. A read covers the task databases the person picked as My
// tasks' sources (database_my_task_sources.go): asked without ?scope=, the
// person's own tasks there, what My tasks shows them, so an app or an agent
// reads the same tasks as the page; the My tasks page asks for everyone's
// there (?scope=sources) with theirs first, as the page filters by assignee
// and by a task's status group; Home's My tasks the person's own there
// (?assignee=me). Until the person picks a source there is none, and so no
// task: My tasks shows "나에게 할당된 모든 작업이 여기에 표시됩니다." and
// its Home widget the card that asks for sources. ?scope=all reads the
// person's own tasks in every task database they can read, each saying
// whether it is in one of the sources (inSources), as every task does. ?limit= and
// ?cursor= read them all a window at a time (database_my_tasks_paged.go);
// ?counts=due counts them by when they are due, and ?due= keeps some of
// them so, earliest due first (database_my_tasks_due.go); GET /my-tasks
// does both across the person's workspaces (database_my_tasks_across.go).

const (
	maxMyTaskDatabases      = 200
	maxMyTasksPerDatabase   = 200
	maxMyTasks              = 500
	databaseMyTasksNotFound = "LEAFEN_DATABASE_MY_TASKS_NOT_FOUND"
)

type storedMyTaskDatabase struct {
	DataSourceID string `db:"data_source_id"`
	PageID       string `db:"page_id"`
	TasksJSON    string `db:"tasks_json"`
	Title        string `db:"title"`
	Icon         string `db:"icon"`
	IconType     string `db:"icon_type"`
	// Created is when its database was made, which orders the sources'
	// options in My tasks' status (myTaskStatus.wire), oldest first.
	Created int64 `db:"created"`
}

func registerDatabaseMyTasksRoute(event *core.ServeEvent) {
	event.Router.Route(databaseMyTasksMethod, apiRoot+databaseMyTasksPath, func(event *core.RequestEvent) error {
		user, ok, err := databaseToolbarConfigActor(event)
		if !ok {
			return err
		}
		workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
		authorization, err := authorizeWorkspaceReader(event.App, user.Id, workspaceID)
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, databaseMyTasksNotFound, "Workspace not found.")
		}
		if err != nil {
			return writeDatabaseToolbarConfigError(event, err)
		}
		ask, err := myTasksAsked(event)
		if err != nil {
			return writeDatabaseToolbarConfigError(event, err)
		}
		target, err := myTasksTargetOf(event.App, user.Id, authorization, ask.sources, ask.own)
		if err != nil {
			return writeDatabaseToolbarConfigError(event, err)
		}
		ctx, response := event.Request.Context(), databaseMyTasksResponse{}
		switch {
		// Each kind asked by when they are due, earliest due first, and their counts (database_my_tasks_by_due.go).
		case ask.due.only != nil:
			var read myTasksByDue
			if read, err = readMyTasksByDue(ctx, event.App, user.Id, []myTasksDueTarget{target}, ask.due, ask.limit, ask.dueAfter); err == nil {
				response = databaseMyTasksResponse{Tasks: read.tasks, NextCursor: read.next}
				if ask.due.counts {
					response.DueCounts = &read.counts[0]
				}
			}
		case ask.windowed:
			response, err = readDatabaseMyTasksWindow(ctx, event.App, user.Id, authorization, ask.limit, ask.after, target.only, target.everyone)
		default:
			response, err = readDatabaseMyTasks(ctx, event.App, user.Id, authorization, target.only, target.everyone)
		}
		// How many of them fall where by when they are due, every one counted (database_my_tasks_due.go).
		if err == nil && ask.due.counts && ask.due.only == nil {
			response.DueCounts, err = countMyTasksDue(ctx, event.App, user.Id, authorization, target.only, target.everyone, ask.due)
		}
		if err != nil {
			return writeDatabaseToolbarConfigError(event, err)
		}
		markMyTasksInSources(response.Tasks, target)
		return event.JSON(http.StatusOK, response)
	})
}

// myTasksTargetOf is which of a workspace's tasks a read of My tasks
// covers: with sources those of the task databases the person picked as My
// tasks' sources, none until they pick some — everyone's, as the My tasks
// page lists them (loadMyTaskSource reads the same), or with own their own
// there; without, the person's own in every task database. The sources are
// kept to mark the tasks in them (markMyTasksInSources).
func myTasksTargetOf(app core.App, principalID string, workspace workspaceAuthorization, sources, own bool) (myTasksDueTarget, error) {
	target := myTasksDueTarget{workspace: workspace, picked: map[string]bool{}}
	only, err := readMyTaskSourceIDs(app, principalID, workspace.WorkspaceID)
	if err != nil {
		return target, err
	}
	for _, id := range only {
		target.picked[id] = true
	}
	if !sources {
		return target, nil
	}
	if only == nil {
		only = []string{}
	}
	target.only, target.everyone = only, !own
	return target, nil
}

// markMyTasksInSources says of each task whether its database is one of My
// tasks' sources in its workspace, as targets read them.
func markMyTasksInSources(tasks []databaseMyTaskWire, targets ...myTasksDueTarget) {
	for index := range tasks {
		for _, target := range targets {
			if target.picked[tasks[index].DataSourceID] {
				tasks[index].InSources = true
				break
			}
		}
	}
}

// readDatabaseMyTasks reads the person's tasks in every task database they
// can read, or in those in only when it isn't nil — everyone's with everyone.
func readDatabaseMyTasks(ctx context.Context, app core.App, principalID string, workspace workspaceAuthorization, only []string, everyone bool,
) (databaseMyTasksResponse, error) {
	response := databaseMyTasksResponse{Tasks: []databaseMyTaskWire{}}
	if only != nil && len(only) == 0 {
		return response, nil
	}
	databases, err := readMyTaskDatabases(app, workspace)
	if err != nil {
		return response, err
	}
	if only != nil {
		picked := map[string]bool{}
		for _, id := range only {
			picked[id] = true
		}
		kept := databases[:0]
		for _, database := range databases {
			if picked[database.DataSourceID] {
				kept = append(kept, database)
			}
		}
		databases = kept
	}
	whose := myTasksOwn
	if everyone {
		whose = myTasksEveryoneTheirsFirst
	}
	reading := newMyTaskReading(ctx, app, principalID, workspace, whose)
	// The list holds the first maxMyTaskDatabases the person reads, and says
	// more follow past them; one they don't read takes no place.
	read := 0
	for _, database := range databases {
		listed, err := reading.listed(database)
		if err != nil {
			return response, err
		}
		if !listed {
			continue
		}
		if read == maxMyTaskDatabases {
			response.Truncated = true
			break
		}
		read++
		tasks, truncated, _, err := reading.tasks(database, myTasksCursor{}, maxMyTasksPerDatabase)
		if err != nil {
			return response, err
		}
		response.Truncated = response.Truncated || truncated
		response.Tasks = append(response.Tasks, tasks...)
	}
	sort.SliceStable(response.Tasks, func(left, right int) bool {
		a, b := response.Tasks[left], response.Tasks[right]
		if a.Done != b.Done {
			return !a.Done
		}
		if (a.DueStart == "") != (b.DueStart == "") {
			return a.DueStart != ""
		}
		if a.DueStart != b.DueStart {
			return a.DueStart < b.DueStart
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})
	if len(response.Tasks) > maxMyTasks {
		response.Tasks, response.Truncated = response.Tasks[:maxMyTasks], true
	}
	return response, nil
}

// myTaskDatabaseListed tells whether My tasks lists a task database's tasks
// and offers it as a source: the person may read its page, and the page is
// out of the trash with every page above it — a database under a trashed
// page went to the trash with it (loadPageTrashEffects).
func myTaskDatabaseListed(app core.App, principalID, pageID string) (bool, error) {
	_, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	trashed, err := pageInTrashPath(app, pageID)
	return !trashed, err
}

// myTaskDatabaseWritable tells whether a person may change a task
// database's tasks: make one in it, check one off, move one away.
func myTaskDatabaseWritable(app core.App, principalID, pageID string) (bool, error) {
	_, err := authorizePageBody(app, principalID, pageID, permissionWorkspaceWrite)
	if err != nil && !isPermissionDenied(err) {
		return false, err
	}
	return err == nil, nil
}

// readMyTaskDatabases reads every task database of the workspace whose
// source is out of the trash, without asking who may read them: each reader
// leaves out those the person doesn't read before it counts any.
func readMyTaskDatabases(app core.App, workspace workspaceAuthorization) ([]storedMyTaskDatabase, error) {
	databases := []storedMyTaskDatabase{}
	if err := app.DB().NewQuery(`
		SELECT [[feature]].[[data_source_id]], ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + ` AS [[page_id]], [[feature]].[[tasks_json]], [[source]].[[title]],
			COALESCE([[source]].[[icon]], '') AS [[icon]], COALESCE(NULLIF([[source]].[[icon_type]], ''), 'none') AS [[icon_type]],
			[[source]].[[created]]
		FROM {{leafen_database_task_features}} AS [[feature]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[feature]].[[data_source_id]]
		WHERE [[feature]].[[workspace_id]] = {:workspaceId} AND [[feature]].[[owner]] = {:owner}
			AND json_extract([[feature]].[[tasks_json]], '$.enabled') = 1
			AND ` + databaseSourceNotTrashedSQL("[[source]].[[id]]") + `
		ORDER BY [[source]].[[page_id]], [[feature]].[[data_source_id]]
	`).Bind(dbx.Params{
		"workspaceId": workspace.WorkspaceID, "owner": workspace.OwnerID,
	}).All(&databases); err != nil {
		return nil, err
	}
	names := newListedNames()
	for index := range databases {
		names.source(databases[index].DataSourceID, &databases[index].Title)
	}
	names.asRead(app, workspace.PrincipalID)
	return databases, nil
}

// loadMyTasksInDatabase reads at most limit of a task database's rows that
// are whose says past after, a row of the database's own order
// (myTasksCursor), and says whether more follow and the last row it read;
// of them the tasks the person sees (database_my_tasks_rows.go).
func loadMyTasksInDatabase(
	ctx context.Context, app core.App, principalID, owner string, database storedMyTaskDatabase, roles databaseTaskRoles, whose myTasksWhose,
	after myTasksCursor, limit int,
) ([]databaseMyTaskWire, bool, myTasksCursor, error) {
	rows := []myTaskRow{}
	// Only a list that keeps its first rows puts the person's first; a
	// window goes on in the rows' own order past its last row.
	theirsFirst := ""
	if whose == myTasksEveryoneTheirsFirst {
		theirsFirst = `COALESCE(json_valid([[assignee]].[[value]])
				AND EXISTS (SELECT 1 FROM json_each([[assignee]].[[value]]) WHERE [[value]] = {:principal}), 0) DESC,
			`
	}
	params := dbx.Params{"limit": limit + 1}
	from, err := myTaskRowsFrom(app, principalID, owner, database, roles, whose, after, noMyTaskJoins, params)
	if err != nil {
		return nil, false, after, err
	}
	if err := app.DB().NewQuery(myTaskRowsSelect + from + `
		ORDER BY ` + theirsFirst + `[[row]].[[position]], [[row]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows); err != nil {
		return nil, false, after, err
	}
	truncated := len(rows) > limit
	if truncated {
		rows = rows[:limit]
	}
	if len(rows) == 0 {
		return nil, false, after, nil
	}
	last := myTasksCursor{Page: database.PageID, Source: database.DataSourceID, Position: rows[len(rows)-1].Position, ID: rows[len(rows)-1].ID}
	sight, err := newMyTaskSight(app, principalID, database, roles)
	if err != nil {
		return nil, false, after, err
	}
	tasks, err := myTasksOfRows(ctx, app, principalID, owner, database, sight, rows)
	return tasks, truncated, last, err
}

// myTaskDue is a task's due date as its database keeps it: its days with
// the time zone it keeps its times on, its reminder and its deadline, so
// that My tasks shows and edits the whole date, as the task's own table does
// (2026-11-29: a date changed there lost its reminder, deadline and zone, and
// kept the old offset across a summer-time switch); nil for none.
func myTaskDue(value any) *databaseMyTaskDueWire {
	date, ok := canonicalGraphDateValue(value)
	if !ok {
		return nil
	}
	return &databaseMyTaskDueWire{
		Start: mapString(date, "start"), End: mapString(date, "end"),
		TimeZone: mapString(date, "timeZone"), Reminder: mapString(date, "reminder"), Deadline: mapString(date, "deadline"),
	}
}

// The status groups a task's status sits in, in order.
var myTaskStatusGroups = [3]string{"todo", "inProgress", "complete"}

// myTaskStatus names a task's status value, its group and whether it is
// done; first is each group's first option, which marking a task done or
// not done, or making one, sets, and inGroup each group's options in order.
type myTaskStatus struct {
	checkbox bool
	options  map[string][2]string
	groups   map[string]int
	first    [3]string
	inGroup  [3][]string
	// fallback is the status's default, which a task that sets none reads
	// (databaseStatusDefaultOptionID).
	fallback string
}

// withDefault gives a task's values its status's default while it sets
// none, before what the person may not see is taken out.
func (status myTaskStatus) withDefault(values map[string]any, statusPropertyID string) map[string]any {
	if status.fallback == "" || statusPropertyID == "" {
		return values
	}
	// One the status no longer has sets none (databaseStatusValueOrDefault).
	if id, _ := values[statusPropertyID].(string); id != "" {
		if _, known := status.options[id]; known {
			return values
		}
	}
	read := make(map[string]any, len(values)+1)
	for propertyID, value := range values {
		read[propertyID] = value
	}
	read[statusPropertyID] = status.fallback
	return read
}

func (status myTaskStatus) describe(value any) (string, string, string, bool) {
	if status.checkbox {
		checked, _ := value.(bool)
		if checked {
			return "", "", myTaskStatusGroups[2], true
		}
		return "", "", myTaskStatusGroups[0], false
	}
	id, _ := value.(string)
	option := status.options[id]
	group, known := status.groups[id]
	if !known {
		return option[0], option[1], "", false
	}
	return option[0], option[1], myTaskStatusGroups[group], group == 2
}

// optionIn is the option of a group a task takes: the one named so in it
// (the status a task had, put back by My tasks' ⌘Z, or one chosen there),
// else the group's first, as a group alone asks.
func (status myTaskStatus) optionIn(group int, name string) string {
	if name != "" {
		for _, id := range status.inGroup[group] {
			if status.options[id][0] == name {
				return id
			}
		}
	}
	return status.first[group]
}

func loadMyTaskProperties(app core.App, dataSourceID, statusPropertyID string) (string, myTaskStatus, error) {
	properties := []struct {
		ID     string `db:"id"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	status := myTaskStatus{options: map[string][2]string{}, groups: map[string]int{}}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[type]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:dataSourceId} AND ([[type]] = 'title' OR [[id]] = {:statusId})
	`).Bind(dbx.Params{"dataSourceId": dataSourceID, "statusId": statusPropertyID}).All(&properties); err != nil {
		return "", status, err
	}
	titleID := ""
	for _, property := range properties {
		if property.Type == graphValueTypeTitle {
			titleID = property.ID
		}
		if property.ID != statusPropertyID {
			continue
		}
		status.checkbox = property.Type == graphValueTypeCheckbox
		if property.Type == graphValueTypeStatus {
			status.fallback = databaseStatusDefaultOptionID(property.Config)
		}
		config := struct {
			Options      []map[string]any `json:"options"`
			StatusGroups []map[string]any `json:"statusGroups"`
		}{}
		_ = json.Unmarshal([]byte(property.Config), &config)
		for _, option := range config.Options {
			status.options[mapString(option, "id")] = [2]string{mapString(option, "name"), mapString(option, "color")}
		}
		for index, group := range config.StatusGroups {
			position := notionStatusGroupIndex(config.StatusGroups, index)
			if position < 0 {
				continue
			}
			for _, option := range mapStrings(group, "optionIds") {
				status.groups[option] = position
				status.inGroup[position] = append(status.inGroup[position], option)
				if status.first[position] == "" {
					status.first[position] = option
				}
			}
		}
	}
	return titleID, status, nil
}
