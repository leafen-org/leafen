package smoke

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestCSVIntoDatabase holds the two ways an agent puts a CSV's rows into a
// database it already has to one call each, on a server of its own with
// synthetic data: the import route given the CSV and the database
// (POST /workspaces/{ws}/imports, format "csv" with dataSourceId), and the
// database's own CSV merge sent the CSV alone (POST
// /workspaces/{ws}/data-sources/{id}/imports/csv), by the API and through
// MCP's leafen_call. Neither asks the agent to pair the columns: each column
// fills the property its header names, letter case and the spaces around it
// aside, while no header names the title the first text column fills it,
// and the rest make new properties. The merge sent with columnPropertyIds
// puts each column where they say, as it always has; the same request sent
// again is done once; and what can't be done is refused saying why.
func TestCSVIntoDatabase(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the test starts the server program; skipped with -short")
	}
	d := &csvIntoDatabase{c: startContractServer(t)}
	d.session = connectMCPAs(t, d.c.mcpURL, d.c.key, "")
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"MakeTheDatabase", d.makeTheDatabase},
		{"ImportRouteMergesByHeaders", d.importRouteMergesByHeaders},
		{"MergeSentTheCSVAloneThroughMCP", d.mergeSentTheCSVAloneThroughMCP},
		{"MergeWithColumnsAsBefore", d.mergeWithColumnsAsBefore},
		{"RefusalsSayWhy", d.refusalsSayWhy},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the CSV merge test stopped at %s", step.name)
		}
	}
}

// csvIntoDatabase is what the steps hand on to the next.
type csvIntoDatabase struct {
	c       *contractServer
	session *mcp.ClientSession
	// source is the database's collection:// address, as the tools give it.
	source string
}

// mergeJob is an import's job as its routes answer it.
type mergeJob struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Duplicate bool   `json:"duplicate"`
	ErrorCode string `json:"errorCode"`
}

// dataSourceID is the database's ID without its address's scheme, as a
// route's path takes it.
func (d *csvIntoDatabase) dataSourceID() string {
	return strings.TrimPrefix(d.source, "collection://")
}

// A page with a database whose properties a CSV's headers name, one in
// another case, one with spaces around it, one not at all.
func (d *csvIntoDatabase) makeTheDatabase(t *testing.T) {
	session := d.session
	var page struct {
		Pages []struct {
			ID string `json:"id"`
		} `json:"pages"`
	}
	toolAnswer(t, nil, callTool(t, session, "notion-create-pages", map[string]any{
		"pages": []any{map[string]any{"properties": map[string]any{"title": "CSV merge page"}}},
	}), "notion-create-pages", &page)
	if len(page.Pages) != 1 {
		t.Fatalf("notion-create-pages answered %+v", page)
	}
	var made struct {
		Result string `json:"result"`
	}
	toolAnswer(t, nil, callTool(t, session, "notion-create-database", map[string]any{
		"parent": map[string]any{"page_id": page.Pages[0].ID}, "title": "Merged tasks",
		"schema": `CREATE TABLE ("Name" TITLE, "Points" NUMBER, "Note Text" RICH_TEXT)`,
	}), "notion-create-database", &made)
	if d.source = dataSourceURL.FindString(made.Result); d.source == "" {
		t.Fatalf("notion-create-database named no collection:// data source: %s", made.Result)
	}
}

// The import route given format "csv" and the database merges the rows
// there: " name " and "POINTS" fill Name and Points, "Note Text" its
// property, and "Extra", which names none, a new text property. Sent again,
// the same request is the same job.
func (d *csvIntoDatabase) importRouteMergesByHeaders(t *testing.T) {
	request := map[string]any{
		"requestId": "csv-into-database-import", "format": "csv", "title": "Rows for the tasks",
		"csv":          " name ,POINTS,Note Text,Extra\nAsh,1,first,e1\nBirch,2,second,e2\n",
		"dataSourceId": d.source,
	}
	var job mergeJob
	api(t, d.c.origin, d.c.key, http.MethodPost, "/workspaces/"+d.c.workspaceID+"/imports", request, &job, http.StatusAccepted)
	d.waitForJob(t, job.ID)
	rows := d.rows(t, `SELECT "Name", "Points", "Note Text", "Extra" FROM "%s" WHERE "Name" IN ('Ash', 'Birch') ORDER BY "Points"`)
	if got := fmt.Sprint(rows); got != "[[Ash 1 first e1] [Birch 2 second e2]]" {
		t.Fatalf("the import route's rows read %s, not Ash and Birch with their points, notes and a new Extra", got)
	}
	var again mergeJob
	api(t, d.c.origin, d.c.key, http.MethodPost, "/workspaces/"+d.c.workspaceID+"/imports", request, &again, http.StatusOK)
	if again.ID != job.ID || !again.Duplicate {
		t.Fatalf("the same request sent again answered the job %q (duplicate %t), not %q", again.ID, again.Duplicate, job.ID)
	}
}

// The database's own merge, called through leafen_call with the CSV alone:
// no header names the title, so Item fills it; Score and NoteText name no
// property ("NoteText" isn't "Note Text") and make new ones.
func (d *csvIntoDatabase) mergeSentTheCSVAloneThroughMCP(t *testing.T) {
	session := d.session
	var called struct {
		Status int      `json:"status"`
		Body   mergeJob `json:"body"`
	}
	toolAnswer(t, nil, callTool(t, session, "leafen_call", map[string]any{
		"method": "POST", "path": "/workspaces/" + d.c.workspaceID + "/data-sources/" + d.dataSourceID() + "/imports/csv",
		"body": map[string]any{"requestId": "csv-into-database-mcp", "csv": "Item,Score,NoteText\nCedar,3,third\n"},
	}), "leafen_call", &called)
	if called.Status != http.StatusAccepted || called.Body.ID == "" {
		t.Fatalf("leafen_call of the merge with the CSV alone answered %d %+v", called.Status, called.Body)
	}
	d.waitForJob(t, called.Body.ID)
	rows := d.rows(t, `SELECT "Name", "Score", "NoteText" FROM "%s" WHERE "Name" = 'Cedar'`)
	if got := fmt.Sprint(rows); got != "[[Cedar 3 third]]" {
		t.Fatalf("the merge's row reads %s, not Cedar with a new Score and NoteText", got)
	}
}

// mergeTarget is a database's properties a CSV's column can fill, as the
// merge's target answers them.
type mergeTarget struct {
	Properties []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"properties"`
}

// The merge sent with columnPropertyIds fills the properties they name, in
// the CSV's order, whatever its headers say, and makes none of its own.
func (d *csvIntoDatabase) mergeWithColumnsAsBefore(t *testing.T) {
	path := "/workspaces/" + d.c.workspaceID + "/data-sources/" + d.dataSourceID() + "/imports/csv"
	var target mergeTarget
	api(t, d.c.origin, d.c.key, http.MethodGet, path, nil, &target, http.StatusOK)
	ids := map[string]string{}
	for _, property := range target.Properties {
		ids[property.Name] = property.ID
	}
	if ids["Name"] == "" || ids["Points"] == "" {
		t.Fatalf("the merge's target lists %+v, without Name and Points", target.Properties)
	}
	var job mergeJob
	api(t, d.c.origin, d.c.key, http.MethodPost, path, map[string]any{
		"requestId": "csv-into-database-columns", "csv": "Points,Score\nElm,5\n",
		"columnPropertyIds": []string{ids["Name"], ids["Points"]}, "newProperties": []any{},
	}, &job, http.StatusAccepted)
	d.waitForJob(t, job.ID)
	rows := d.rows(t, `SELECT "Name", "Points" FROM "%s" WHERE "Name" = 'Elm'`)
	if got := fmt.Sprint(rows); got != "[[Elm 5]]" {
		t.Fatalf("the merge with its columns' properties reads %s, not Elm in Name and 5 in Points", got)
	}
	var after mergeTarget
	api(t, d.c.origin, d.c.key, http.MethodGet, path, nil, &after, http.StatusOK)
	if len(after.Properties) != len(target.Properties) {
		t.Fatalf("the merge with its columns' properties made properties: %+v, before %+v", after.Properties, target.Properties)
	}
}

// What a merge can't do is refused, saying what to change: new properties
// with no columns to fill them, and a new database's column types sent with
// the database the rows go into.
func (d *csvIntoDatabase) refusalsSayWhy(t *testing.T) {
	for _, refused := range []struct {
		what, path, names string
		body              map[string]any
	}{{
		"a merge's newProperties without columnPropertyIds",
		"/workspaces/" + d.c.workspaceID + "/data-sources/" + d.dataSourceID() + "/imports/csv", "newProperties",
		map[string]any{"requestId": "csv-into-database-refused-1", "csv": "Name\nFir\n",
			"newProperties": []any{map[string]any{"id": "csvnewproperty1", "name": "More", "type": "rich_text", "config": map[string]any{}}}},
	}, {
		"an import of a CSV into a database with csvColumnTypes",
		"/workspaces/" + d.c.workspaceID + "/imports", "csvColumnTypes",
		map[string]any{"requestId": "csv-into-database-refused-2", "format": "csv", "title": "Rows", "csv": "Name\nFir\n",
			"dataSourceId": d.source, "csvColumnTypes": []string{"title"}},
	}} {
		refusal := refusalOf(t, send(t, http.MethodPost, d.c.origin+apiPath+refused.path, d.c.key, jsonBody(t, refused.body)),
			refused.what, http.StatusBadRequest)
		if refusal.Error.Code != "LEAFEN_WORKSPACE_IMPORT_INVALID" || !strings.Contains(refusal.Error.Message, refused.names) {
			t.Fatalf("%s was refused as %s %q, not LEAFEN_WORKSPACE_IMPORT_INVALID naming %s",
				refused.what, refusal.Error.Code, refusal.Error.Message, refused.names)
		}
	}
}

// waitForJob follows an import until it is done, failing the step unless
// it completes.
func (d *csvIntoDatabase) waitForJob(t *testing.T, jobID string) {
	t.Helper()
	if jobID == "" {
		t.Fatal("the import answered no job")
	}
	var job mergeJob
	importUntil(t, "the import "+jobID+" ending", importWait, func() (bool, string) {
		api(t, d.c.origin, d.c.key, http.MethodGet, "/workspaces/"+d.c.workspaceID+"/imports/"+jobID, nil, &job, http.StatusOK)
		return job.Status == "completed" || job.Status == "failed" || job.Status == "cancelled", job.Status
	})
	if job.Status != "completed" {
		t.Fatalf("the import %s ended %s (%s)", jobID, job.Status, job.ErrorCode)
	}
}

// rows queries the database in SQL (query names it by %s), each row its
// columns' values in the query's order.
func (d *csvIntoDatabase) rows(t *testing.T, query string) [][]any {
	t.Helper()
	result := callTool(t, d.session, "notion-query-data-sources", map[string]any{"data": map[string]any{
		"mode": "sql", "data_source_urls": []string{d.source}, "query": fmt.Sprintf(query, d.source),
	}})
	var answer struct {
		Results []map[string]json.RawMessage `json:"results"`
	}
	toolAnswer(t, nil, result, "notion-query-data-sources", &answer)
	columns := sqlColumns(query)
	rows := [][]any{}
	for _, result := range answer.Results {
		row := []any{}
		for _, column := range columns {
			var value any
			if raw, ok := result[column]; ok {
				decodeAs(t, raw, &value, column)
			}
			row = append(row, value)
		}
		rows = append(rows, row)
	}
	return rows
}

// sqlColumns are the quoted column names a SELECT lists before its FROM.
func sqlColumns(query string) []string {
	head, _, _ := strings.Cut(query, " FROM ")
	columns := []string{}
	for _, part := range strings.Split(strings.TrimPrefix(head, "SELECT "), ",") {
		columns = append(columns, strings.Trim(strings.TrimSpace(part), `"`))
	}
	return columns
}
