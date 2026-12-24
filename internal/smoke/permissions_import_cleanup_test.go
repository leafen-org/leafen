package smoke

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestImportCleanupInAPlaceTheOwnerOnlyViews holds an import into a page
// someone already has to ending, whoever's page it is: a member's
// replacement or addition of Markdown in a teamspace the member made, which
// the workspace's owner has not joined and only views, cancelled while it
// runs, ends — what it put in comes out, the page takes changes again — and
// never waits on the owner's role there. Markdown put into a full-page
// database, which holds only its database, is refused before anything
// starts, and the database takes rows as before.
func TestImportCleanupInAPlaceTheOwnerOnlyViews(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the walk starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t))
	r := &realm{site: s}
	r.owner = s.claimFirstAdministrator(t, "Owner Person", "")
	r.workspaceID = s.firstWorkspace(t, r.owner)
	r.member = s.account(t, r.owner, "Member Person")
	s.call(t, r.owner.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/members/"+r.member.id, map[string]any{"role": "member"}).
		want(t, "adding the member", "", http.StatusCreated)
	var team struct {
		TeamspaceID string `json:"teamspaceId"`
	}
	r.teamspaceChange(t, r.member, map[string]any{
		"action": "create", "expectedRevision": 0, "name": "Member Team", "icon": "", "description": "", "access": "open",
		"memberPageRole": "edit", "openPageRole": "view", "membersCanInvite": true, "membersCanEditSidebar": true,
		"disablePublishing": false, "disableGuests": false, "disableExport": false,
	}).want(t, "the member making a teamspace", "", http.StatusOK, http.StatusCreated).into(t, &team)

	// A full-page database: Markdown into it is refused at once, no import made.
	tasks := r.newPage(t, r.member, "Tasks", team.TeamspaceID)
	r.sourceID, r.titleID = cleanupFullPageDatabase(t, r, tasks)
	markdown := map[string]any{"requestId": accessRequestID("replace"), "markdown": "# Replaced\n\nOne line.\n"}
	s.call(t, r.member.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/pages/"+tasks+"/imports/markdown/replace", markdown).
		want(t, "Markdown put in place of a full-page database's body", "LEAFEN_WORKSPACE_IMPORT_INVALID", http.StatusBadRequest)
	markdown["requestId"] = accessRequestID("append")
	s.call(t, r.member.token, http.MethodPost, "/workspaces/"+r.workspaceID+"/pages/"+tasks+"/imports/markdown", markdown).
		want(t, "Markdown added to a full-page database's body", "LEAFEN_WORKSPACE_IMPORT_INVALID", http.StatusBadRequest)
	r.addRow(t, r.member, tasks, "Still takes rows").want(t, "a row added after", "", http.StatusOK, http.StatusCreated)

	// A replacement cancelled at once ends, and the page takes changes again;
	// one made by then, in its one write, says so, and stands whole.
	notes := r.newPage(t, r.member, "Notes", team.TeamspaceID)
	r.writeText(t, r.member, notes, "Kept line").want(t, "writing the page", "", http.StatusOK, http.StatusCreated)
	long := cleanupLongMarkdown("Replacement line")
	job := cleanupImportStart(t, r, http.MethodPut, notes, "/imports/markdown/replace", long)
	cancelled := cleanupReplacementCancel(t, r, job)
	r.writeText(t, r.member, notes, "Written after").want(t, "writing the page after the replacement ended", "", http.StatusOK, http.StatusCreated)
	if cancelled {
		cleanupNoBlocksOf(t, r, notes, job)
	}

	// So does an addition, which goes in at once too.
	job = cleanupImportStart(t, r, http.MethodPost, notes, "/imports/markdown", cleanupLongMarkdown("Appended line"))
	if cleanupReplacementCancel(t, r, job) {
		cleanupNoBlocksOf(t, r, notes, job)
	}
}

// cleanupFullPageDatabase makes a page a full-page database with a title
// property, as the screen's start does.
func cleanupFullPageDatabase(t *testing.T, r *realm, pageID string) (string, string) {
	t.Helper()
	block, view, source, title := newID(t), newID(t), newID(t), newID(t)
	r.site.call(t, r.member.token, http.MethodPost, "/pages/"+pageID+"/content-graph/mutations", map[string]any{
		"mutationId": accessRequestID("database"), "pageKind": "database",
		"operations": []any{
			map[string]any{"kind": "upsertBlock", "block": map[string]any{
				"id": block, "parentId": nil, "afterId": nil, "position": "a0", "type": "inline_database",
				"content": map[string]any{"dataSourceId": source, "viewId": view},
			}},
			map[string]any{"kind": "upsertDataSource", "dataSource": map[string]any{"id": source, "title": "Tasks"}},
			map[string]any{"kind": "upsertView", "view": map[string]any{
				"id": view, "dataSourceId": source, "type": "table", "name": "Table", "position": "a0",
				"config": map[string]any{"rowOrder": []any{}},
			}},
			map[string]any{"kind": "upsertProperty", "property": map[string]any{
				"id": title, "dataSourceId": source, "type": "title", "name": "Name", "position": "a0", "config": map[string]any{},
			}},
		},
	}).want(t, "making the full-page database", "", http.StatusCreated, http.StatusOK)
	return source, title
}

// cleanupLongMarkdown is Markdown long enough to take many turns.
func cleanupLongMarkdown(line string) string {
	var text strings.Builder
	for index := range 3000 {
		text.WriteString("- " + line + " " + strings.Repeat("x", index%7) + "\n")
	}
	return text.String()
}

type cleanupImport struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func cleanupImportStart(t *testing.T, r *realm, method, pageID, route, markdown string) string {
	t.Helper()
	var job cleanupImport
	r.site.call(t, r.member.token, method, "/workspaces/"+r.workspaceID+"/pages/"+pageID+route,
		map[string]any{"requestId": accessRequestID("import"), "markdown": markdown}).
		want(t, "the member's import "+route, "", http.StatusAccepted, http.StatusOK, http.StatusCreated).into(t, &job)
	return job.ID
}

func cleanupImportRead(t *testing.T, r *realm, jobID string) cleanupImport {
	t.Helper()
	var job cleanupImport
	r.site.call(t, r.member.token, http.MethodGet, "/workspaces/"+r.workspaceID+"/imports/"+jobID, nil).
		want(t, "following the import", "", http.StatusOK).into(t, &job)
	return job
}

// cleanupReplacementCancel cancels a replacement or an addition and waits for its end: true
// for one that ended as cancelled, false for one that was made before the
// cancel came, which says it is.
func cleanupReplacementCancel(t *testing.T, r *realm, jobID string) bool {
	t.Helper()
	answer := r.site.call(t, r.member.token, http.MethodPost, "/workspaces/"+r.workspaceID+"/imports/"+jobID+"/cancel", map[string]any{})
	if answer.ok() {
		cleanupImportEnds(t, r, jobID)
		return true
	}
	answer.want(t, "cancelling an import already made", "LEAFEN_WORKSPACE_IMPORT_STATE_INVALID", http.StatusConflict)
	deadline := time.Now().Add(time.Minute)
	for cleanupImportRead(t, r, jobID).Status != "completed" {
		if time.Now().After(deadline) {
			t.Fatalf("the import %s was made and never ended", jobID)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// cleanupImportEnds waits for the import to show it ended as cancelled.
func cleanupImportEnds(t *testing.T, r *realm, jobID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		job := cleanupImportRead(t, r, jobID)
		if job.Status == "cancelled" {
			return
		}
		if job.Status == "completed" || job.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("the cancelled import %s is %s, not cancelled", jobID, job.Status)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// cleanupNoBlocksOf fails if a block the import put in is still on the page.
func cleanupNoBlocksOf(t *testing.T, r *realm, pageID, jobID string) {
	t.Helper()
	answer := r.site.call(t, r.member.token, http.MethodGet, "/pages/"+pageID+"/content-graph", nil).
		want(t, "reading the page", "", http.StatusOK)
	if strings.Contains(string(answer.raw), jobID) {
		t.Fatalf("a block of the import %s is still on the page", jobID)
	}
	if !strings.Contains(string(answer.raw), "paragraph") {
		t.Fatal("the page's own paragraphs are gone")
	}
}
