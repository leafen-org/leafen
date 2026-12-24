package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// GET /my-tasks: My tasks by when they are due across the person's
// workspaces (person_read_across_workspaces.go). It answers how many of the
// open tasks fall where (database_my_tasks_due.go), in all and in each
// workspace, and gives each kind ?due= names its window, earliest due first
// across all of them (database_my_tasks_by_due.go), each task naming its
// workspace and kind — what a workspace's own My tasks answers with
// ?counts=due and ?due=, taking the same ?today=, ?soonUntil=, ?due=,
// ?limit= (of each kind), ?cursor=, ?scope= and ?assignee=: the tasks My
// tasks shows the person in each workspace, unless ?scope= says otherwise
// (myTasksAsked). Its counts come whether ?counts=due is said or not, as
// the windows' reading counts them.

func registerDatabaseMyTasksAcrossRoute(event *core.ServeEvent) {
	event.Router.Route(databaseMyTasksAcrossMethod, apiRoot+databaseMyTasksAcrossPath, readDatabaseMyTasksAcross)
}

func readDatabaseMyTasksAcross(event *core.RequestEvent) error {
	user, ok, err := databaseToolbarConfigActor(event)
	if !ok {
		return err
	}
	ask, err := myTasksAsked(event)
	switch {
	case err != nil:
	case ask.due.today == "":
		err = refuse(errDatabaseToolbarConfigInvalid,
			"today is the person's day as YYYY-MM-DD, with counts=due or due=: tasks across workspaces are read by when they are due")
	case ask.after.ID != "":
		err = refuse(errDatabaseToolbarConfigInvalid, "cursor goes on a window of due=, with the due= it was given with")
	}
	if err != nil {
		return writeDatabaseToolbarConfigError(event, err)
	}
	workspaces, unreached, err := readAcrossWorkspaces(event, user.Id, errDatabaseToolbarConfigInvalid)
	if err != nil {
		return writeDatabaseToolbarConfigError(event, err)
	}
	targets, read := []myTasksDueTarget{}, []acrossWorkspace{}
	for _, workspace := range workspaces {
		authorization, err := authorizeWorkspaceReader(event.App, user.Id, workspace.ID)
		if isPermissionDenied(err) {
			unreached = append(unreached, workspace.ID)
			continue
		}
		if err != nil {
			return writeDatabaseToolbarConfigError(event, err)
		}
		target, err := myTasksTargetOf(event.App, user.Id, authorization, ask.sources, ask.own)
		if err != nil {
			return writeDatabaseToolbarConfigError(event, err)
		}
		targets, read = append(targets, target), append(read, workspace)
	}
	limit := 0
	if ask.due.only != nil {
		limit = ask.limit
	}
	found, err := readMyTasksByDue(event.Request.Context(), event.App, user.Id, targets, ask.due, limit, ask.dueAfter)
	if err != nil {
		return writeDatabaseToolbarConfigError(event, err)
	}
	markMyTasksInSources(found.tasks, targets...)
	response := databaseMyTasksAcrossResponse{Tasks: found.tasks, NextCursor: found.next,
		Workspaces: make([]databaseMyTasksAcrossWorkspaceWire, len(read)), Unreached: unreached}
	ids := make([]string, len(read))
	for index, workspace := range read {
		counts := found.counts[index]
		response.Workspaces[index] = databaseMyTasksAcrossWorkspaceWire{ID: workspace.ID, Name: workspace.Name, DueCounts: counts}
		response.DueCounts.Overdue += counts.Overdue
		response.DueCounts.Today += counts.Today
		response.DueCounts.Soon += counts.Soon
		response.DueCounts.Later += counts.Later
		response.DueCounts.Undated += counts.Undated
		ids[index] = workspace.ID
	}
	noteAcrossWorkspacesRead(event, ids)
	return event.JSON(http.StatusOK, response)
}
