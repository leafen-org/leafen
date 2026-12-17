package smoke

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestImportsIntoADatabase holds who may bring a CSV's rows, or files as
// rows, into a database through the import routes to what they may do in
// the database itself: a guest its page is shared with to edit brings rows
// in through POST /workspaces/{ws}/imports (format "csv" or a Markdown file,
// with dataSourceId), through the database's CSV merge and through a batch
// of files into it, follows each import to its end, and so does their
// agent's key, by the API and through MCP; a guest who only views it is
// refused each; a member does all of it as before. A key held to one of its
// person's workspaces brings no rows into a database of another, by either
// route, and does as before in its own. The file windows' list of databases
// (GET /workspaces/{ws}/imports/csv/targets) holds the database for the
// guest and the member, not for the guest who only views it; and a guest
// leaves the workspace themselves — every page of it shared with them stops
// being shared — but takes no one else out, and a member asking it for
// themselves takes nothing.
func TestImportsIntoADatabase(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the walk starts the server program; skipped with -short")
	}
	w := &importsWalk{r: &realm{site: startAccessSite(t, program(t))}}
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"PeopleAndTheDatabase", w.peopleAndTheDatabase},
		{"GuestBringsRowsAndFollowsThem", w.guestBringsRowsAndFollowsThem},
		{"ViewerIsRefused", w.viewerIsRefused},
		{"MemberAsBefore", w.memberAsBefore},
		{"GuestsAgentKey", w.guestsAgentKey},
		{"KeyHeldToOneWorkspace", w.keyHeldToOneWorkspace},
		{"FileWindowsListTheDatabase", w.fileWindowsListTheDatabase},
		{"GuestLeavesTheWorkspace", w.guestLeavesTheWorkspace},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the walk stopped at %s", step.name)
		}
	}
}

// importsWalk is what the walk's steps hand on: the realm's people, the
// page holding the database, and a guest who only views it.
type importsWalk struct {
	r      *realm
	page   string
	viewer accessPerson
}

// The owner's page with a database is shared with a guest to edit, with
// another guest to view, and with a member of the workspace to edit.
func (w *importsWalk) peopleAndTheDatabase(t *testing.T) {
	r, s := w.r, w.r.site
	r.owner = s.claimFirstAdministrator(t, "Owner Person", "")
	r.workspaceID = s.firstWorkspace(t, r.owner)
	r.member = s.account(t, r.owner, "Member Person")
	r.guest = s.account(t, r.owner, "Guest Person")
	w.viewer = s.account(t, r.owner, "Viewing Guest")
	s.call(t, r.owner.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/members/"+r.member.id, map[string]any{"role": "member"}).
		want(t, "adding the member", "", http.StatusCreated)
	w.page = r.newPage(t, r.owner, "Rows from outside", "")
	r.sourceID, r.titleID = r.addDatabase(t, r.owner, w.page, "Owner's row")
	r.share(t, r.owner, w.page, map[string]any{"action": "grant_permission", "principalType": "email", "principalId": r.guest.email, "role": "edit"})
	r.share(t, r.owner, w.page, map[string]any{"action": "grant_permission", "principalType": "email", "principalId": w.viewer.email, "role": "view"})
	r.share(t, r.owner, w.page, map[string]any{"action": "grant_permission", "principalType": "user", "principalId": r.member.id, "role": "edit"})
}

// csvImport is POST /imports with a CSV for the database of one row titled.
func (w *importsWalk) csvImport(t *testing.T, token, title string) accessAnswer {
	t.Helper()
	return w.r.site.call(t, token, http.MethodPost, "/workspaces/"+w.r.workspaceID+"/imports", map[string]any{
		"requestId": accessRequestID("csv-import"), "format": "csv", "title": "Rows", "csv": "Name\n" + title + "\n",
		"dataSourceId": w.r.sourceID,
	})
}

// csvMerge is the database's own CSV merge of one row titled.
func (w *importsWalk) csvMerge(t *testing.T, token, title string) accessAnswer {
	t.Helper()
	return w.r.site.call(t, token, http.MethodPost, "/workspaces/"+w.r.workspaceID+"/data-sources/"+w.r.sourceID+"/imports/csv",
		map[string]any{"requestId": accessRequestID("csv-merge"), "csv": "Name\n" + title + "\n"})
}

// markdownImport is POST /imports of a file into the database as its row.
func (w *importsWalk) markdownImport(t *testing.T, token, title string) accessAnswer {
	t.Helper()
	return w.r.site.call(t, token, http.MethodPost, "/workspaces/"+w.r.workspaceID+"/imports", map[string]any{
		"requestId": accessRequestID("markdown-import"), "format": "markdown", "title": title, "markdown": "A line.\n",
		"dataSourceId": w.r.sourceID,
	})
}

// follow reads an import the answer started until it ends, as its person
// or their key follows it, failing the step unless it completes.
func (w *importsWalk) follow(t *testing.T, token string, started accessAnswer, what string) {
	t.Helper()
	var job struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	started.want(t, what, "", http.StatusAccepted).into(t, &job)
	w.followJob(t, token, job.ID, what)
}

// followJob is follow for a job by its ID.
func (w *importsWalk) followJob(t *testing.T, token, jobID, what string) {
	t.Helper()
	deadline := time.Now().Add(importWait)
	for {
		var job struct {
			Status    string `json:"status"`
			ErrorCode string `json:"errorCode"`
		}
		w.r.site.call(t, token, http.MethodGet, "/workspaces/"+w.r.workspaceID+"/imports/"+jobID, nil).
			want(t, "following "+what, "", http.StatusOK).into(t, &job)
		switch job.Status {
		case "completed":
			return
		case "failed", "cancelled":
			t.Fatalf("%s ended %s (%s)", what, job.Status, job.ErrorCode)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't end within %s: %s", what, importWait, job.Status)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// hasRows fails the step unless the database holds rows of each title, as
// the person reads it.
func (w *importsWalk) hasRows(t *testing.T, person accessPerson, titles ...string) {
	t.Helper()
	read := w.r.rowTitles(t, person, w.page)
	for _, title := range titles {
		if !slices.Contains(read, title) {
			t.Fatalf("the database's rows %q hold no %q", read, title)
		}
	}
}

// The guest who may edit the database brings rows in by each route, files
// as rows too, and follows each to its end.
func (w *importsWalk) guestBringsRowsAndFollowsThem(t *testing.T) {
	guest := w.r.guest
	w.follow(t, guest.token, w.csvImport(t, guest.token, "Guest import row"), "the guest's CSV import into the database")
	w.follow(t, guest.token, w.csvMerge(t, guest.token, "Guest merge row"), "the guest's CSV merge")
	w.follow(t, guest.token, w.markdownImport(t, guest.token, "Guest file row"), "the guest's file into the database")
	w.followJob(t, guest.token, w.fileBatch(t, guest.token, "Guest batch row"), "the guest's batch of files into the database")
	w.hasRows(t, guest, "Guest import row", "Guest merge row", "Guest file row", "Guest batch row")
}

// fileBatch sends a batch of one Markdown file into the database as the
// browser's file window does — opens it, declares the file, sends its text,
// starts it — and answers the batch's job.
func (w *importsWalk) fileBatch(t *testing.T, token, title string) string {
	t.Helper()
	base := "/workspaces/" + w.r.workspaceID + "/imports/batches"
	var job struct {
		ID string `json:"id"`
	}
	w.fileBatchOpen(t, token, title).want(t, "opening the batch", "", http.StatusCreated, http.StatusOK).into(t, &job)
	w.r.site.call(t, token, http.MethodPost, base+"/"+job.ID+"/items", map[string]any{"items": []any{map[string]any{
		"position": 0, "parentPosition": -1, "kind": "document", "title": title, "name": title + ".md",
	}}}).want(t, "declaring the batch's file", "", http.StatusOK, http.StatusCreated)
	w.r.site.call(t, token, http.MethodPost, base+"/"+job.ID+"/documents", map[string]any{"documents": []any{map[string]any{
		"position": 0, "format": "markdown", "content": "A line of " + title + ".\n",
	}}}).want(t, "sending the batch's file", "", http.StatusOK, http.StatusCreated)
	w.r.site.call(t, token, http.MethodPost, base+"/"+job.ID+"/start", nil).want(t, "starting the batch", "", http.StatusOK, http.StatusAccepted)
	return job.ID
}

// fileBatchOpen asks to open a batch of one file into the database.
func (w *importsWalk) fileBatchOpen(t *testing.T, token, title string) accessAnswer {
	t.Helper()
	return w.r.site.call(t, token, http.MethodPost, "/workspaces/"+w.r.workspaceID+"/imports/batches", map[string]any{
		"requestId": accessRequestID("batch"), "title": title, "total": 1, "locale": "en", "dataSourceId": w.r.sourceID,
	})
}

// The guest who only views the database brings no rows in.
func (w *importsWalk) viewerIsRefused(t *testing.T) {
	viewer := w.viewer
	w.csvImport(t, viewer.token, "Viewer row").want(t, "the viewer's CSV import", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	w.csvMerge(t, viewer.token, "Viewer row").want(t, "the viewer's CSV merge", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	w.markdownImport(t, viewer.token, "Viewer row").want(t, "the viewer's file", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	w.fileBatchOpen(t, viewer.token, "Viewer row").want(t, "the viewer's batch", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	if slices.Contains(w.r.rowTitles(t, w.r.owner, w.page), "Viewer row") {
		t.Fatal("the viewer's row is in the database")
	}
}

// A member brings rows and a file in, as before.
func (w *importsWalk) memberAsBefore(t *testing.T) {
	member := w.r.member
	w.follow(t, member.token, w.csvImport(t, member.token, "Member import row"), "the member's CSV import")
	w.follow(t, member.token, w.csvMerge(t, member.token, "Member merge row"), "the member's CSV merge")
	w.follow(t, member.token, w.markdownImport(t, member.token, "Member file row"), "the member's file into the database")
	w.followJob(t, member.token, w.fileBatch(t, member.token, "Member batch row"), "the member's batch of files into the database")
	w.hasRows(t, member, "Member import row", "Member merge row", "Member file row", "Member batch row")
}

// The guest's agent does as the guest does, by the API and through MCP's
// leafen_call, following its imports by its key.
func (w *importsWalk) guestsAgentKey(t *testing.T) {
	agent := w.r.connectAgent(t, w.r.guest, "Guest's agent")
	w.follow(t, agent.key, w.csvImport(t, agent.key, "Guest key row"), "the guest's key's CSV import")
	session := connectMCP(t, agent.mcpURL, agent.key)
	var called struct {
		Status int `json:"status"`
		Body   struct {
			ID string `json:"id"`
		} `json:"body"`
	}
	toolAnswer(t, nil, callTool(t, session, "leafen_call", map[string]any{
		"method": "POST", "path": "/workspaces/" + w.r.workspaceID + "/data-sources/" + w.r.sourceID + "/imports/csv",
		"body": map[string]any{"requestId": accessRequestID("mcp-merge"), "csv": "Name\nGuest agent row\n"},
	}), "leafen_call", &called)
	if called.Status != http.StatusAccepted || called.Body.ID == "" {
		t.Fatalf("the guest's agent's merge through leafen_call answered %d", called.Status)
	}
	w.followJob(t, agent.key, called.Body.ID, "the guest's agent's merge through MCP")
	w.hasRows(t, w.r.guest, "Guest key row", "Guest agent row")
}

// A key its person held to their first workspace brings no rows into the
// database of their second, whichever workspace the call names, and brings
// them into the first as before.
func (w *importsWalk) keyHeldToOneWorkspace(t *testing.T) {
	r, s := w.r, w.r.site
	var other struct {
		ID string `json:"id"`
	}
	s.call(t, r.owner.token, http.MethodPost, "/workspaces", map[string]any{
		"requestId": accessRequestID("workspace"), "name": "Second workspace", "skipDefaultPages": true,
	}).want(t, "making a second workspace", "", http.StatusCreated, http.StatusOK).into(t, &other)
	var page pageAnswer
	s.call(t, r.owner.token, http.MethodPost, "/pages", map[string]any{
		"requestId": accessRequestID("page"), "workspaceId": other.ID, "title": "Second workspace's page",
	}).want(t, "making a page in the second workspace", "", http.StatusCreated, http.StatusOK).into(t, &page)
	otherSource, _ := r.addDatabase(t, r.owner, page.Page.ID, "Second workspace's row")
	var made struct {
		ConnectionURI string `json:"connectionUri"`
	}
	s.call(t, r.owner.token, http.MethodPost, "/mcp/connections", map[string]any{
		"requestId": accessRequestID("held-key"), "clientName": "Held to the first workspace", "workspaceIds": []string{r.workspaceID},
	}).want(t, "making a key held to the first workspace", "", http.StatusCreated, http.StatusOK).into(t, &made)
	_, key, found := strings.Cut(made.ConnectionURI, "#key=")
	if !found || key == "" {
		t.Fatal("the held connection gave no key")
	}
	for _, call := range []struct {
		what, path string
		body       map[string]any
	}{
		{"its CSV into the second workspace's database, naming the first", "/workspaces/" + r.workspaceID + "/imports",
			map[string]any{"requestId": accessRequestID("held"), "format": "csv", "title": "Rows", "csv": "Name\nOutside row\n", "dataSourceId": otherSource}},
		{"a file into it, naming the first", "/workspaces/" + r.workspaceID + "/imports",
			map[string]any{"requestId": accessRequestID("held"), "format": "markdown", "title": "Outside row", "markdown": "x\n", "dataSourceId": otherSource}},
		{"its CSV merge into it, naming the first", "/workspaces/" + r.workspaceID + "/data-sources/" + otherSource + "/imports/csv",
			map[string]any{"requestId": accessRequestID("held"), "csv": "Name\nOutside row\n"}},
		{"its CSV into it, naming the second", "/workspaces/" + other.ID + "/imports",
			map[string]any{"requestId": accessRequestID("held"), "format": "csv", "title": "Rows", "csv": "Name\nOutside row\n", "dataSourceId": otherSource}},
	} {
		answer := s.call(t, key, http.MethodPost, call.path, call.body)
		// A database outside the key's reach is refused, or not found at all — the server does not say
		// whether a data source it will not let this key touch exists.
		if answer.ok() || answer.code != "LEAFEN_PERMISSION_DENIED" && answer.code != "LEAFEN_WORKSPACE_NOT_FOUND" &&
			answer.code != "LEAFEN_DATABASE_DATA_SOURCE_NOT_FOUND" {
			t.Fatalf("the held key's %s answered %s, not a refusal of a database outside its reach", call.what, answer)
		}
	}
	var rows struct {
		Rows []struct {
			Values map[string]struct {
				Value any `json:"value"`
			} `json:"values"`
		} `json:"rows"`
	}
	query := r.rowQuery()
	query["dataSourceId"] = otherSource
	s.call(t, r.owner.token, http.MethodPost, "/pages/"+page.Page.ID+"/database-query", query).
		want(t, "reading the second workspace's database", "", http.StatusOK).into(t, &rows)
	if len(rows.Rows) != 1 {
		t.Fatalf("the second workspace's database holds %d rows after the held key's calls, not its own one", len(rows.Rows))
	}
	w.follow(t, key, w.csvImport(t, key, "Held key row"), "the held key's CSV import into its own workspace")
	w.hasRows(t, r.owner, "Held key row")
}

// listsDatabase is whether the file windows' database list, read by token,
// holds the walk's database.
func (w *importsWalk) listsDatabase(t *testing.T, token, who string) bool {
	t.Helper()
	var list struct {
		Items []struct {
			DataSourceID string `json:"dataSourceId"`
		} `json:"items"`
	}
	w.r.site.call(t, token, http.MethodGet, "/workspaces/"+w.r.workspaceID+"/imports/csv/targets", nil).
		want(t, who+"'s database list", "", http.StatusOK).into(t, &list)
	return slices.ContainsFunc(list.Items, func(item struct {
		DataSourceID string `json:"dataSourceId"`
	}) bool {
		return item.DataSourceID == w.r.sourceID
	})
}

// The database is in the file windows' list for those who may add rows to it.
func (w *importsWalk) fileWindowsListTheDatabase(t *testing.T) {
	if !w.listsDatabase(t, w.r.guest.token, "the guest") {
		t.Fatal("the guest's file windows don't list the database shared with them to edit")
	}
	if !w.listsDatabase(t, w.r.member.token, "the member") {
		t.Fatal("the member's file windows don't list the database")
	}
	if w.listsDatabase(t, w.viewer.token, "the viewer") {
		t.Fatal("the viewer's file windows list a database they may only view")
	}
}

// A guest takes themselves out of the workspace, and no one else.
func (w *importsWalk) guestLeavesTheWorkspace(t *testing.T) {
	r, s := w.r, w.r.site
	remove := "/workspaces/" + r.workspaceID + "/guests/remove"
	s.call(t, r.guest.token, http.MethodPost, remove, map[string]any{"guests": []string{w.viewer.id}}).
		want(t, "the guest taking another guest out", "", http.StatusForbidden, http.StatusNotFound)
	var removed struct {
		Removed int `json:"removed"`
	}
	s.call(t, r.member.token, http.MethodPost, remove, map[string]any{"guests": []string{r.member.id}}).
		want(t, "the member asking it for themselves", "", http.StatusOK).into(t, &removed)
	if removed.Removed != 0 {
		t.Fatalf("the member asking it for themselves took %d guests out", removed.Removed)
	}
	s.call(t, r.guest.token, http.MethodPost, remove, map[string]any{"guests": []string{r.guest.id}}).
		want(t, "the guest leaving", "", http.StatusOK).into(t, &removed)
	if removed.Removed != 1 {
		t.Fatalf("the guest leaving took %d guests out, not themselves", removed.Removed)
	}
	// A guest who left can no longer open the database, so it is not found to them, as for anyone outside it.
	w.csvMerge(t, r.guest.token, "Left guest row").want(t, "the CSV merge of a guest who left", "LEAFEN_DATABASE_DATA_SOURCE_NOT_FOUND", http.StatusNotFound)
	w.csvMerge(t, w.viewer.token, "Viewer row").want(t, "the viewer's CSV merge, as before", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	if !w.listsDatabase(t, r.member.token, "the member, still in") {
		t.Fatal("the member's list lost the database when the guest left")
	}
}
