package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"
)

// TestMarkdownReplacesADatabasePageBody holds Markdown put in place of a
// database page's body to its row's own permission, as Markdown added to it
// is: someone who may edit the row replaces its page's body, and the row's
// values stay as they were; someone who may only view it is refused, and
// the body stays. A replacement whose row goes to the trash before its text
// is in ends without it, the row's page as it was.
func TestMarkdownReplacesADatabasePageBody(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the walk starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t))
	r := &realm{site: s}
	r.owner = s.claimFirstAdministrator(t, "Owner Person", "")
	r.workspaceID = s.firstWorkspace(t, r.owner)
	r.member = s.account(t, r.owner, "Member Person")
	r.colleague = s.account(t, r.owner, "Colleague Person")
	for _, person := range []accessPerson{r.member, r.colleague} {
		s.call(t, r.owner.token, http.MethodPut, "/workspaces/"+r.workspaceID+"/members/"+person.id, map[string]any{"role": "member"}).
			want(t, "adding "+person.name, "", http.StatusCreated)
	}
	// An open teamspace the member made: its members edit its pages, the
	// colleague, not in it, only views them.
	var team struct {
		TeamspaceID string `json:"teamspaceId"`
	}
	r.teamspaceChange(t, r.member, map[string]any{
		"action": "create", "expectedRevision": 0, "name": "Member Team", "icon": "", "description": "", "access": "open",
		"memberPageRole": "edit", "openPageRole": "view", "membersCanInvite": true, "membersCanEditSidebar": true,
		"disablePublishing": false, "disableGuests": false, "disableExport": false,
	}).want(t, "the member making a teamspace", "", http.StatusOK, http.StatusCreated).into(t, &team)
	holder := r.newPage(t, r.member, "Holder", team.TeamspaceID)
	r.sourceID, r.titleID = r.addDatabase(t, r.member, holder, "First row")
	row := newID(t)
	s.call(t, r.member.token, http.MethodPost, "/pages/"+holder+"/content-graph/mutations", map[string]any{
		"mutationId": accessRequestID("row"),
		"operations": []any{map[string]any{"kind": "upsertRow", "row": map[string]any{
			"id": row, "dataSourceId": r.sourceID, "subitemParentId": nil, "position": "b0",
			"values": map[string]any{r.titleID: map[string]any{"type": "title", "value": "Kept row"}},
		}}},
	}).want(t, "adding the row", "", http.StatusOK, http.StatusCreated)
	r.writeText(t, r.member, row, "Old body").want(t, "writing the row's page", "", http.StatusOK, http.StatusCreated)
	before := replaceBodyBlocks(t, r, row)
	if len(before) != 1 {
		t.Fatalf("the row's page holds %d blocks, not its one paragraph", len(before))
	}

	path := "/workspaces/" + r.workspaceID + "/pages/" + row + "/imports/markdown/replace"
	markdown := map[string]any{"requestId": accessRequestID("replace"), "markdown": "# New heading\n\nNew line.\n"}
	s.call(t, r.colleague.token, http.MethodPut, path, markdown).
		want(t, "the colleague, who only views, replacing the row's page", "LEAFEN_PERMISSION_DENIED", http.StatusForbidden)
	if body := replaceBodyBlocks(t, r, row); !slices.Equal(body, before) {
		t.Fatalf("a refused replacement changed the row's page: %v, before %v", body, before)
	}

	var job cleanupImport
	markdown["requestId"] = accessRequestID("replace")
	s.call(t, r.member.token, http.MethodPut, path, markdown).
		want(t, "the member replacing the row's page", "", http.StatusAccepted, http.StatusOK, http.StatusCreated).into(t, &job)
	replaceImportEnds(t, r, job.ID, "completed")
	body := replaceBodyBlocks(t, r, row)
	if len(body) != 2 || slices.Contains(body, before[0]) {
		t.Fatalf("the replaced row's page holds %v, not the Markdown's heading and paragraph alone", body)
	}
	if titles := r.rowTitles(t, r.member, holder); !slices.Contains(titles, "Kept row") || !slices.Contains(titles, "First row") {
		t.Fatalf("the database's rows after the replacement are %v", titles)
	}

	// The row goes to the trash as soon as a long replacement is asked for. All
	// its text goes in as one write, which finds the row there and ends.
	key := replaceAPIKey(t, r)
	replaced := body
	job.ID = cleanupImportStart(t, r, http.MethodPut, row, "/imports/markdown/replace", cleanupLongMarkdown("Trashed line"))
	trash := func() accessAnswer {
		return replaceNotionCall(t, s, key, http.MethodPatch, "/v1/pages/"+row, map[string]any{"in_trash": true})
	}
	trashed := trash()
	if trashed.status == http.StatusConflict {
		// The text went in while the row was on its way there: asked again, it goes.
		trashed = trash()
	}
	trashed.want(t, "moving the row to the trash", "", http.StatusOK)
	if replaceImportEnds(t, r, job.ID, "failed", "completed") == "completed" {
		t.Log("the long replacement finished before its row went to the trash")
		return
	}
	if body := replaceBodyBlocks(t, r, row); !slices.Equal(body, replaced) {
		t.Fatalf("the row's page after its replacement ended in the trash holds %d blocks, not its %d", len(body), len(replaced))
	}
}

// replaceBodyBlocks answers the ids of the blocks of a page's body, in the
// order its content graph lists them.
func replaceBodyBlocks(t *testing.T, r *realm, pageID string) []string {
	t.Helper()
	var graph struct {
		Items []struct {
			Kind  string          `json:"kind"`
			Value json.RawMessage `json:"value"`
		} `json:"items"`
	}
	r.site.call(t, r.member.token, http.MethodGet, "/pages/"+pageID+"/content-graph", nil).
		want(t, "reading the page's content", "", http.StatusOK).into(t, &graph)
	blocks := []string{}
	for _, item := range graph.Items {
		var block struct {
			ID string `json:"id"`
		}
		if item.Kind == "block" && json.Unmarshal(item.Value, &block) == nil {
			blocks = append(blocks, block.ID)
		}
	}
	slices.Sort(blocks)
	return blocks
}

// replaceImportEnds waits for the member's import to end as one of ended,
// and answers how it ended.
func replaceImportEnds(t *testing.T, r *realm, jobID string, ended ...string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		job := cleanupImportRead(t, r, jobID)
		if slices.Contains(ended, job.Status) {
			return job.Status
		}
		if job.Status == "completed" || job.Status == "failed" || job.Status == "cancelled" || time.Now().After(deadline) {
			t.Fatalf("the import %s is %s, not %v", jobID, job.Status, ended)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// replaceNotionCall calls the Notion-compatible API with an API key, its code
// read from a Notion error's body.
func replaceNotionCall(t *testing.T, s *accessSite, key, method, path string, body any) accessAnswer {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.origin+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Notion-Version", "2025-09-03")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	answered, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(answered, &refusal)
	return accessAnswer{status: response.StatusCode, code: refusal.Code, raw: answered}
}

// replaceAPIKey makes an API key of the realm's member, who may edit its
// pages, for the Notion-compatible API.
func replaceAPIKey(t *testing.T, r *realm) string {
	t.Helper()
	var key struct {
		Secret string `json:"secret"`
	}
	r.site.call(t, r.member.token, http.MethodPost, "/workspaces/"+r.workspaceID+"/personal-access-tokens",
		map[string]any{"name": "Replaced pages", "expiresIn": "7d"}).
		want(t, "making an API key", "", http.StatusOK, http.StatusCreated).into(t, &key)
	return key.Secret
}
