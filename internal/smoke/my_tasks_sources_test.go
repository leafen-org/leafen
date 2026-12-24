package smoke

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// myTask is a task as the My tasks reads answer it.
type myTask struct {
	Title        string `json:"title"`
	DataSourceID string `json:"dataSourceId"`
	InSources    bool   `json:"inSources"`
}

// TestMyTasksReadsWhatMyTasksShows holds the API to its promise that an app
// or an agent asking for a person's tasks gets what My tasks shows them: their
// own tasks in the task databases they picked as its sources — none before
// they pick, none of another database, none of someone else's — in a
// workspace and across their workspaces, counted the same. scope=sources
// gives everyone's tasks there, as the page reads them for its views; and
// scope=all the person's own in every task database, each saying whether it
// is in one of the sources.
func TestMyTasksReadsWhatMyTasksShows(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	r := &realm{site: s}
	r.owner = s.claimFirstAdministrator(t, "Tasks Owner", "")
	r.workspaceID = s.firstWorkspace(t, r.owner)
	r.member = s.account(t, r.owner, "Tasks Member")
	s.call(t, r.owner.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/members/"+r.member.id, map[string]any{"role": "member"}).
		want(t, "adding the member", "", http.StatusCreated)
	team, revision := r.newTeamspace(t, "Task team", "private", "edit", "none")
	r.teamspaceChange(t, r.owner, map[string]any{
		"action": "add_member", "teamspaceId": team, "expectedRevision": revision,
		"principalType": "user", "principalId": r.member.id, "memberRole": "member",
	}).want(t, "adding the member to the teamspace", "", http.StatusOK, http.StatusCreated)
	picked := r.taskDatabase(t, team, "Picked tasks")
	other := r.taskDatabase(t, team, "Other tasks")
	r.myTask(t, r.owner, picked, "Owner's picked task")
	r.myTask(t, r.owner, other, "Owner's other task")
	r.myTask(t, r.member, picked, "Member's picked task")

	if tasks := r.myTasks(t, ""); len(tasks) != 0 {
		t.Fatalf("before any source is picked My tasks' read gave %v, not none", tasks)
	}
	for _, task := range r.myTasks(t, "scope=all") {
		if task.InSources {
			t.Fatalf("with no source picked %q is said to be in one", task.Title)
		}
	}
	s.call(t, r.owner.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/my-tasks/sources", map[string]any{"dataSourceIds": []string{picked}}).
		want(t, "picking My tasks' source", "", http.StatusOK)

	wantTasks(t, "My tasks' read", r.myTasks(t, ""), map[string]bool{"Owner's picked task": true})
	wantTasks(t, "the sources' own read", r.myTasks(t, "scope=sources&assignee=me"), map[string]bool{"Owner's picked task": true})
	wantTasks(t, "everyone's in the sources", r.myTasks(t, "scope=sources"),
		map[string]bool{"Owner's picked task": true, "Member's picked task": true})
	wantTasks(t, "every task database", r.myTasks(t, "scope=all"),
		map[string]bool{"Owner's picked task": true, "Owner's other task": false})

	var across struct {
		Tasks     []myTask `json:"tasks"`
		DueCounts struct {
			Undated int `json:"undated"`
		} `json:"dueCounts"`
	}
	today := time.Now().Format("2006-01-02")
	s.call(t, r.owner.token, http.MethodGet, "/my-tasks?today="+today+"&due=overdue,today,soon,later,undated", nil).
		want(t, "My tasks across workspaces", "", http.StatusOK).into(t, &across)
	wantTasks(t, "My tasks across workspaces", across.Tasks, map[string]bool{"Owner's picked task": true})
	if across.DueCounts.Undated != 1 {
		t.Fatalf("My tasks across workspaces counted %d tasks without a date, not 1", across.DueCounts.Undated)
	}
	s.call(t, r.owner.token, http.MethodGet, "/workspaces/"+r.workspaceID+"/my-tasks?scope=everything", nil).
		want(t, "a scope that isn't one", "", http.StatusBadRequest)
}

// taskDatabase makes a task database on a new page of the teamspace, as My
// tasks' "new task database" does, and answers its data source.
func (r *realm) taskDatabase(t *testing.T, teamspaceID, title string) string {
	t.Helper()
	var made struct {
		Page struct {
			ID     string `json:"id"`
			Cursor int    `json:"cursor"`
		} `json:"page"`
	}
	r.newPageAnswer(t, r.owner, title, teamspaceID).want(t, "making the page "+title, "", http.StatusCreated, http.StatusOK).into(t, &made)
	var started struct {
		DataSourceID string `json:"dataSourceId"`
	}
	r.site.call(t, r.owner.token, http.MethodPost, "/pages/"+made.Page.ID+"/database-starter", map[string]any{
		"mutationId": accessRequestID("starter"), "templateId": "tasks", "features": []string{}, "views": []string{"all"},
		"taskDatabase": true, "language": "en", "basePageCursor": made.Page.Cursor, "baseGraphRevision": 0,
	}).want(t, "making "+title+" a task database", "", http.StatusOK, http.StatusCreated).into(t, &started)
	if started.DataSourceID == "" {
		t.Fatalf("%s holds no task database", title)
	}
	return started.DataSourceID
}

// myTask makes a task assigned to the person in the task database, as My
// tasks' "new task" does.
func (r *realm) myTask(t *testing.T, person accessPerson, dataSourceID, title string) {
	t.Helper()
	r.site.call(t, person.token, http.MethodPost, "/workspaces/"+r.workspaceID+"/my-tasks", map[string]any{
		"requestId": accessRequestID("task"), "dataSourceId": dataSourceID, "title": title,
	}).want(t, person.name+" making "+title, "", http.StatusOK, http.StatusCreated)
}

// myTasks is the owner's My tasks in the workspace, read with the query given.
func (r *realm) myTasks(t *testing.T, query string) []myTask {
	t.Helper()
	var read struct {
		Tasks []myTask `json:"tasks"`
	}
	r.site.call(t, r.owner.token, http.MethodGet, "/workspaces/"+r.workspaceID+"/my-tasks?"+query, nil).
		want(t, "My tasks read with "+query, "", http.StatusOK).into(t, &read)
	return read.Tasks
}

// wantTasks fails unless the tasks are those named, each in the sources or
// not as named.
func wantTasks(t *testing.T, what string, tasks []myTask, want map[string]bool) {
	t.Helper()
	titles := []string{}
	for _, task := range tasks {
		inSources, named := want[task.Title]
		if !named || task.InSources != inSources {
			t.Fatalf("%s gave %q (in the sources: %v), not only %v", what, task.Title, task.InSources, want)
		}
		titles = append(titles, task.Title)
	}
	for title := range want {
		if !slices.Contains(titles, title) {
			t.Fatalf("%s gave %v, without %q", what, titles, title)
		}
	}
}
