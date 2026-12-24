package smoke

import (
	"net/http"
	"strings"
	"testing"
)

// TestAPageBeingReplacedRefusesWritesAsHeld holds a write that meets a page
// whose content a Markdown replacement holds to that refusal, whichever road
// it came by, never the server's failure: a row added to a database on the
// page and a row's value changed through the Notion-compatible API answer 409
// conflict_error, and a task added there from My tasks 423 LEAFEN_PAGE_BUSY.
// A write is taken only once the page has its new text whole, the old text
// gone; the replacement cancelled or made, each goes through.
func TestAPageBeingReplacedRefusesWritesAsHeld(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the walk starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t))
	r := &realm{site: s}
	r.owner = s.claimFirstAdministrator(t, "Owner Person", "")
	r.member = r.owner
	r.workspaceID = s.firstWorkspace(t, r.owner)
	page := r.newPage(t, r.owner, "Tasks page", "")
	r.writeText(t, r.owner, page, "Kept line").want(t, "writing the page", "", http.StatusOK, http.StatusCreated)
	source, row := heldTaskDatabase(t, r, page)
	key := replaceAPIKey(t, r)
	newRow := map[string]any{
		"parent":     map[string]any{"type": "data_source_id", "data_source_id": source},
		"properties": map[string]any{"Name": map[string]any{"title": []any{map[string]any{"text": map[string]any{"content": "Added row"}}}}},
	}
	renamed := map[string]any{
		"properties": map[string]any{"Name": map[string]any{"title": []any{map[string]any{"text": map[string]any{"content": "Renamed row"}}}}},
	}
	task := func() accessAnswer {
		return s.call(t, r.owner.token, http.MethodPost, "/workspaces/"+r.workspaceID+"/my-tasks",
			map[string]any{"requestId": accessRequestID("task"), "dataSourceId": source, "title": "Added task"})
	}

	job := cleanupImportStart(t, r, http.MethodPut, page, "/imports/markdown/replace", cleanupLongMarkdown("Held line"))
	added := replaceNotionCall(t, s, key, http.MethodPost, "/v1/pages", newRow)
	changed := replaceNotionCall(t, s, key, http.MethodPatch, "/v1/pages/"+row, renamed)
	tasked := task()
	body := s.call(t, r.owner.token, http.MethodGet, "/pages/"+page+"/markdown", nil).want(t, "reading the page", "", http.StatusOK)
	replaced := strings.Contains(string(body.raw), "Held line") && !strings.Contains(string(body.raw), "Kept line")
	held := func(what string, answer accessAnswer, code string, status int) {
		if replaced && answer.status < http.StatusInternalServerError {
			// Taken, or refused as the database went with the text it stood in.
			t.Logf("%s came once the page was replaced (%d)", what, answer.status)
			return
		}
		answer.want(t, what+" while the page is being replaced", code, status)
	}
	held("a row added through POST /v1/pages", added, "conflict_error", http.StatusConflict)
	held("a row's value changed through PATCH /v1/pages/{id}", changed, "conflict_error", http.StatusConflict)
	held("a task added from My tasks", tasked, "LEAFEN_PAGE_BUSY", http.StatusLocked)

	if !cleanupReplacementCancel(t, r, job) {
		return
	}
	replaceNotionCall(t, s, key, http.MethodPost, "/v1/pages", newRow).
		want(t, "a row added once the replacement ended", "", http.StatusOK)
	replaceNotionCall(t, s, key, http.MethodPatch, "/v1/pages/"+row, renamed).
		want(t, "a row's value changed once the replacement ended", "", http.StatusOK)
	task().want(t, "a task added once the replacement ended", "", http.StatusOK, http.StatusCreated)
}

// heldTaskDatabase puts a task database with one row into a page, as the
// screen's task database does, and answers its data source and the row.
func heldTaskDatabase(t *testing.T, r *realm, pageID string) (string, string) {
	t.Helper()
	block, view, source, title, person, status, due, row := newID(t), newID(t), newID(t), newID(t), newID(t), newID(t), newID(t), newID(t)
	property := func(id, kind, name, position string) map[string]any {
		return map[string]any{"kind": "upsertProperty", "property": map[string]any{
			"id": id, "dataSourceId": source, "type": kind, "name": name, "position": position, "config": map[string]any{},
		}}
	}
	r.site.call(t, r.owner.token, http.MethodPost, "/pages/"+pageID+"/content-graph/mutations", map[string]any{
		"mutationId": accessRequestID("database"),
		"operations": []any{
			map[string]any{"kind": "upsertBlock", "block": map[string]any{
				"id": block, "parentId": nil, "afterId": nil, "position": "b0", "type": "inline_database",
				"content": map[string]any{"dataSourceId": source, "viewId": view},
			}},
			map[string]any{"kind": "upsertDataSource", "dataSource": map[string]any{"id": source, "title": "Tasks"}},
			map[string]any{"kind": "upsertView", "view": map[string]any{
				"id": view, "dataSourceId": source, "type": "table", "name": "Table", "position": "a0",
				"config": map[string]any{"rowOrder": []any{}},
			}},
			property(title, "title", "Name", "a0"), property(person, "person", "Assignee", "a1"),
			property(status, "status", "Status", "a2"), property(due, "date", "Due", "a3"),
			map[string]any{"kind": "upsertRow", "row": map[string]any{
				"id": row, "dataSourceId": source, "subitemParentId": nil, "position": "a0",
				"values": map[string]any{title: map[string]any{"type": "title", "value": "First row"}},
			}},
		},
	}).want(t, "adding the task database", "", http.StatusCreated, http.StatusOK)
	var config struct {
		WorkspaceContentRevision int `json:"workspaceContentRevision"`
		TaskFeatures             struct {
			Revision int `json:"revision"`
		} `json:"taskFeatures"`
	}
	settings := "/pages/" + pageID + "/databases/" + source + "/toolbar-config"
	r.site.call(t, r.owner.token, http.MethodGet, settings, nil).want(t, "reading the database's settings", "", http.StatusOK).into(t, &config)
	r.site.call(t, r.owner.token, http.MethodPost, settings+"/mutations", map[string]any{
		"requestId": accessRequestID("tasks"), "expectedWorkspaceContentRevision": config.WorkspaceContentRevision,
		"operations": []any{map[string]any{
			"kind": "configureTaskFeatures", "expectedRevision": config.TaskFeatures.Revision,
			"taskFeatures": map[string]any{
				"revision": config.TaskFeatures.Revision, "subitems": nil, "dependencies": nil,
				"tasks": map[string]any{"enabled": true, "assigneePropertyId": person, "statusPropertyId": status, "dueDatePropertyId": due},
			},
		}},
	}).want(t, "turning the database into a task database", "", http.StatusOK)
	return source, row
}
