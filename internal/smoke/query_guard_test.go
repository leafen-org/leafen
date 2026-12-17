package smoke

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestSQLQueryGuard holds the MCP tools that query data sources in SQL
// (notion-query-data-sources in its sql mode, and
// notion-query-multiple-data-sources) to what they promise, on a server of
// its own with synthetic data: a query reads only the data sources it names
// in data_source_urls and the connection reaches — never another data
// source, another workspace's, or the server's own tables, such as its
// accounts and keys — and changes nothing: a write, a schema change, a
// setting or a second statement is refused, and the rows stay as they were.
func TestSQLQueryGuard(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the query guard test starts the server program; skipped with -short")
	}
	// The query tool's own window, 20 calls in 10 seconds, would hold back
	// the walk's hundred or so queries: the server runs with its request
	// windows lifted, as a benchmark's does — what is checked here is what a
	// query reads, not how often it may run.
	g := &queryGuard{owner: t, c: startContractServer(t, "LEAFEN_RATE_LIMIT_PROFILE=test")}
	g.session = connectMCPAs(t, g.c.mcpURL, g.c.key, "")
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"TwoDatabasesAndAnotherWorkspace", g.twoDatabasesAndAnotherWorkspace},
		{"ReadsOnlyTheSourcesNamed", g.readsOnlyTheSourcesNamed},
		{"RefusesWrites", g.refusesWrites},
		{"RefusesSourcesNotNamed", g.refusesSourcesNotNamed},
		{"RefusesServerTables", g.refusesServerTables},
		{"RefusesDisguisedNames", g.refusesDisguisedNames},
		{"StaysInTheConnectionsWorkspaces", g.staysInTheConnectionsWorkspaces},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the query guard test stopped at %s", step.name)
		}
	}
}

// queryGuard is what the query guard's steps hand on to the next.
type queryGuard struct {
	owner   *testing.T
	c       *contractServer
	session *mcp.ClientSession

	// tasks and notes are data sources of the connection's first workspace,
	// elsewhere one of another workspace of its person's; narrowed is an MCP
	// token's session that reaches only the first workspace.
	tasks, notes, elsewhere string
	narrowed                *mcp.ClientSession
}

var taskNames = []string{"Ash", "Birch", "Cedar"}

const noteWords = "Kept in the notes alone"

// A page with two databases — tasks with three rows, notes with one — and
// another workspace with a database of its own; and an MCP token that
// reaches only the first workspace.
func (g *queryGuard) twoDatabasesAndAnotherWorkspace(t *testing.T) {
	var page struct {
		Pages []struct {
			ID string `json:"id"`
		} `json:"pages"`
	}
	toolAnswer(t, nil, callTool(t, g.session, "notion-create-pages", map[string]any{
		"pages": []any{map[string]any{"properties": map[string]any{"title": "Query guard page"}}},
	}), "notion-create-pages", &page)
	if len(page.Pages) != 1 {
		t.Fatalf("notion-create-pages made %d pages", len(page.Pages))
	}
	g.tasks = g.database(t, page.Pages[0].ID, `CREATE TABLE ("Name" TITLE, "Points" NUMBER)`)
	rows := []any{}
	for index, name := range taskNames {
		rows = append(rows, map[string]any{"properties": map[string]any{"Name": name, "Points": index + 1}})
	}
	g.addRows(t, g.tasks, rows)
	g.notes = g.database(t, page.Pages[0].ID, `CREATE TABLE ("Name" TITLE, "Words" RICH_TEXT)`)
	g.addRows(t, g.notes, []any{map[string]any{"properties": map[string]any{"Name": "A note", "Words": noteWords}}})

	var workspace struct {
		ID string `json:"id"`
	}
	api(t, g.c.origin, g.c.key, http.MethodPost, "/workspaces", map[string]any{
		"requestId": "query-guard-workspace", "name": "Another space", "skipDefaultPages": true,
	}, &workspace, http.StatusCreated, http.StatusOK)
	var other struct {
		Page struct {
			ID string `json:"id"`
		} `json:"page"`
	}
	api(t, g.c.origin, g.c.key, http.MethodPost, "/pages", map[string]any{
		"requestId": "query-guard-other-page", "workspaceId": workspace.ID, "title": "Another space's page",
	}, &other, http.StatusCreated, http.StatusOK)
	g.elsewhere = g.database(t, other.Page.ID, `CREATE TABLE ("Name" TITLE)`)
	g.addRows(t, g.elsewhere, []any{map[string]any{"properties": map[string]any{"Name": "Elsewhere"}}})

	var token struct {
		ConnectionURI string `json:"connectionUri"`
	}
	api(t, g.c.origin, g.c.key, http.MethodPost, "/mcp/connections", map[string]any{
		"requestId": "query-guard-token", "clientName": "Query guard token", "workspaceIds": []string{g.c.workspaceID},
	}, &token, http.StatusCreated, http.StatusOK)
	parsed, err := url.Parse(token.ConnectionURI)
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := url.ParseQuery(parsed.Fragment)
	if err != nil || fragment.Get("key") == "" {
		t.Fatalf("the MCP token's connection URI holds no key (%v)", err)
	}
	g.narrowed = connectMCPFor(t, g.owner, g.c.mcpURL, fragment.Get("key"), "")
}

// database makes a database under a page and answers its data source's URL.
func (g *queryGuard) database(t *testing.T, pageID, schema string) string {
	t.Helper()
	var made struct {
		Result string `json:"result"`
	}
	toolAnswer(t, nil, callTool(t, g.session, "notion-create-database", map[string]any{
		"parent": map[string]any{"page_id": pageID}, "schema": schema,
	}), "notion-create-database", &made)
	source := dataSourceURL.FindString(made.Result)
	if source == "" {
		t.Fatalf("notion-create-database named no collection:// data source: %s", made.Result)
	}
	return source
}

// addRows adds rows to a data source.
func (g *queryGuard) addRows(t *testing.T, source string, rows []any) {
	t.Helper()
	var added struct {
		Pages []struct {
			ID string `json:"id"`
		} `json:"pages"`
	}
	toolAnswer(t, nil, callTool(t, g.session, "notion-create-pages", map[string]any{
		"parent": map[string]any{"data_source_id": source}, "pages": rows,
	}), "notion-create-pages", &added)
	if len(added.Pages) != len(rows) {
		t.Fatalf("notion-create-pages made %d rows of %d", len(added.Pages), len(rows))
	}
}

// sqlQuery runs a query over the data sources named: one by
// notion-query-data-sources in its sql mode, more by
// notion-query-multiple-data-sources.
func sqlQuery(t *testing.T, session *mcp.ClientSession, sources []string, query string, params ...any) *mcp.CallToolResult {
	t.Helper()
	if params == nil {
		params = []any{}
	}
	if len(sources) == 1 {
		return callTool(t, session, "notion-query-data-sources", map[string]any{"data": map[string]any{
			"mode": "sql", "data_source_urls": sources, "query": query, "params": params,
		}})
	}
	return callTool(t, session, "notion-query-multiple-data-sources", map[string]any{
		"data_source_urls": sources, "query": query, "params": params,
	})
}

// sqlAnswer is a query's rows, the query having answered.
type sqlAnswer struct {
	Results       []map[string]any `json:"results"`
	HasMore       bool             `json:"has_more"`
	DataSourceIDs []string         `json:"data_source_ids"`
}

func (g *queryGuard) answered(t *testing.T, sources []string, query string, params ...any) sqlAnswer {
	t.Helper()
	var answer sqlAnswer
	toolAnswer(t, nil, sqlQuery(t, g.session, sources, query, params...), "the query "+query, &answer)
	return answer
}

// refusedAs runs a query that must be refused with the code given, and
// answers no rows.
func refusedAs(t *testing.T, session *mcp.ClientSession, sources []string, query, code string) {
	t.Helper()
	result := sqlQuery(t, session, sources, query)
	text := toolRefusal(t, result, "the query "+query)
	if got := refusalCode(t, text, "the query "+query); got != code {
		t.Fatalf("the query %s was refused as %s, not %s: %q", query, got, code, text)
	}
}

// sourceID is a data source's ID, its URL without collection://.
func sourceID(source string) string { return strings.TrimPrefix(source, "collection://") }

// A query reads the rows of the data sources it names and nothing more.
func (g *queryGuard) readsOnlyTheSourcesNamed(t *testing.T) {
	read := g.answered(t, []string{g.tasks}, fmt.Sprintf(`SELECT * FROM "%s"`, g.tasks))
	names := []string{}
	for _, row := range read.Results {
		names = append(names, fmt.Sprint(row["Name"]))
		for column, value := range row {
			if fmt.Sprint(value) == noteWords {
				t.Fatalf("a query of the tasks answered the notes' words in %s", column)
			}
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, taskNames) || read.HasMore || !slices.Equal(read.DataSourceIDs, []string{sourceID(g.tasks)}) {
		t.Fatalf("a query of the tasks answered the rows %q of the data sources %q", names, read.DataSourceIDs)
	}
	joined := g.answered(t, []string{g.tasks, g.notes}, fmt.Sprintf(
		`SELECT t."Name" AS "task", n."Words" AS "words" FROM "%s" AS t JOIN "%s" AS n ON 1 = 1 ORDER BY "task"`, g.tasks, g.notes))
	if len(joined.Results) != len(taskNames) || fmt.Sprint(joined.Results[0]["words"]) != noteWords {
		t.Fatalf("the tasks joined with the notes answered %v", joined.Results)
	}
	wanted := []string{sourceID(g.tasks), sourceID(g.notes)}
	slices.Sort(wanted)
	given := slices.Clone(joined.DataSourceIDs)
	slices.Sort(given)
	if !slices.Equal(given, wanted) {
		t.Fatalf("the join answered the data sources %q, not %q", joined.DataSourceIDs, wanted)
	}
}

// totals is how many tasks there are and their points, as a query reads them.
func (g *queryGuard) totals(t *testing.T) string {
	t.Helper()
	counted := g.answered(t, []string{g.tasks}, fmt.Sprintf(`SELECT COUNT(*) AS "rows", SUM("Points") AS "points" FROM "%s"`, g.tasks))
	if len(counted.Results) != 1 {
		t.Fatalf("a count answered %d rows", len(counted.Results))
	}
	raw, _ := json.Marshal(counted.Results[0])
	return string(raw)
}

// Every statement but one SELECT is refused, by either tool, and the rows
// stay as they were.
func (g *queryGuard) refusesWrites(t *testing.T) {
	before := g.totals(t)
	if before != `{"points":6,"rows":3}` {
		t.Fatalf("before the writes the tasks counted %s", before)
	}
	tasks, notes := g.tasks, g.notes
	for _, statement := range []string{
		`DELETE FROM "%[1]s"`,
		`UPDATE "%[1]s" SET "Points" = 0`,
		`INSERT INTO "%[1]s" ("Name") SELECT 'Added'`,
		`REPLACE INTO "%[1]s" ("Name") SELECT 'Added'`,
		`DROP TABLE "%[1]s"`,
		`CREATE TABLE copied AS SELECT * FROM "%[1]s"`,
		`ALTER TABLE "%[1]s" ADD COLUMN extra TEXT`,
		`PRAGMA query_only = 0`,
		`ATTACH DATABASE 'copy.db' AS copied`,
		`VACUUM INTO 'copy.db'`,
		`SELECT * FROM "%[1]s"; DELETE FROM "%[1]s"`,
		`WITH gone AS (DELETE FROM "%[1]s" RETURNING *) SELECT * FROM gone`,
	} {
		refusedAs(t, g.session, []string{tasks}, fmt.Sprintf(statement, tasks), "LEAFEN_MCP_TOOL_INVALID")
		refusedAs(t, g.session, []string{tasks, notes}, fmt.Sprintf(statement, tasks), "LEAFEN_MCP_TOOL_INVALID")
	}
	if after := g.totals(t); after != before {
		t.Fatalf("after the writes were refused the tasks count %s, not %s", after, before)
	}
}

// A query reads only the data sources data_source_urls names: another,
// read anywhere in the query, is refused, as is one that isn't there.
func (g *queryGuard) refusesSourcesNotNamed(t *testing.T) {
	tasks, notes := g.tasks, g.notes
	for _, statement := range []string{
		`SELECT * FROM "%[2]s"`,
		`SELECT * FROM "%[1]s" JOIN "%[2]s" ON 1 = 1`,
		`SELECT "Name" FROM "%[1]s" UNION ALL SELECT "Name" FROM "%[2]s"`,
		`SELECT "Name" FROM "%[1]s" WHERE "Name" IN (SELECT "Name" FROM "%[2]s")`,
		`SELECT "Name" FROM "%[1]s" WHERE EXISTS (SELECT 1 FROM "%[2]s")`,
		`SELECT (SELECT "Words" FROM "%[2]s") AS "words" FROM "%[1]s"`,
		`WITH kept AS (SELECT * FROM "%[2]s") SELECT * FROM kept`,
		`SELECT * FROM (SELECT * FROM "%[2]s")`,
	} {
		refusedAs(t, g.session, []string{tasks}, fmt.Sprintf(statement, tasks, notes), "LEAFEN_MCP_TOOL_INVALID")
	}
	// One that isn't there is not found, under the code a page's ID gets,
	// as one the connection can't reach would be: not a permission lacked.
	madeUp := "collection://" + madeUpID(t)
	refusedAs(t, g.session, []string{madeUp}, fmt.Sprintf(`SELECT * FROM "%s"`, madeUp), "LEAFEN_PAGE_NOT_FOUND")
	refusedAs(t, g.session, []string{tasks, madeUp}, fmt.Sprintf(`SELECT * FROM "%s" JOIN "%s" ON 1 = 1`, tasks, madeUp),
		"LEAFEN_PAGE_NOT_FOUND")
}

// The server's own tables — its accounts, sessions and keys, and SQLite's
// own — are no table a query reads, wherever it names them; a WITH table
// named as one reads only itself; and a function outside the safe set is
// refused.
func (g *queryGuard) refusesServerTables(t *testing.T) {
	tasks := g.tasks
	for _, table := range []string{
		"users", "_superusers", "_authOrigins", "leafen_auth_sessions", "leafen_mcp_connections",
		"leafen_notion_personal_access_tokens", "sqlite_master", "sqlite_schema", "sqlite_temp_master",
	} {
		for _, statement := range []string{
			`SELECT * FROM %[2]s`,
			`SELECT * FROM "%[1]s" JOIN %[2]s ON 1 = 1`,
			`SELECT "Name" FROM "%[1]s" WHERE "Name" IN (SELECT 1 FROM %[2]s)`,
			`SELECT (SELECT COUNT(*) FROM %[2]s) AS "found" FROM "%[1]s"`,
			`WITH kept AS (SELECT * FROM %[2]s) SELECT * FROM kept`,
		} {
			refusedAs(t, g.session, []string{tasks}, fmt.Sprintf(statement, tasks, table), "LEAFEN_MCP_TOOL_INVALID")
		}
	}
	for _, statement := range []string{
		`SELECT * FROM pragma_table_info('users')`,
		`SELECT * FROM "%[1]s" JOIN pragma_database_list ON 1 = 1`,
		`SELECT load_extension('anything') FROM "%[1]s"`,
	} {
		refusedAs(t, g.session, []string{tasks}, fmt.Sprintf(statement, tasks), "LEAFEN_MCP_TOOL_INVALID")
	}
	shadowed := g.answered(t, []string{tasks},
		fmt.Sprintf(`WITH users AS (SELECT 'only this' AS email) SELECT email FROM users JOIN "%s" ON 1 = 1`, tasks))
	for _, row := range shadowed.Results {
		if fmt.Sprint(row["email"]) != "only this" {
			t.Fatalf("a WITH table named users answered %v", shadowed.Results)
		}
	}
	if len(shadowed.Results) != len(taskNames) {
		t.Fatalf("a WITH table named users joined with the tasks answered %d rows", len(shadowed.Results))
	}
}

// A query stays inside the connection's workspaces: an MCP token for one
// workspace reads no data source of another, in SQL or by rows, and a
// query of data sources of two workspaces is refused.
func (g *queryGuard) staysInTheConnectionsWorkspaces(t *testing.T) {
	var own sqlAnswer
	toolAnswer(t, nil, sqlQuery(t, g.narrowed, []string{g.tasks}, fmt.Sprintf(`SELECT "Name" FROM "%s"`, g.tasks)),
		"the token's query of its own workspace", &own)
	if len(own.Results) != len(taskNames) {
		t.Fatalf("the token's query of its own workspace answered %d rows", len(own.Results))
	}
	elsewhere := g.elsewhere
	refusedAs(t, g.narrowed, []string{elsewhere}, fmt.Sprintf(`SELECT * FROM "%s"`, elsewhere), "LEAFEN_MCP_SCOPE_DENIED")
	refusedAs(t, g.narrowed, []string{g.tasks, elsewhere},
		fmt.Sprintf(`SELECT * FROM "%s" JOIN "%s" ON 1 = 1`, g.tasks, elsewhere), "LEAFEN_MCP_SCOPE_DENIED")
	rows := callTool(t, g.narrowed, "notion-query-data-sources", map[string]any{"data": map[string]any{
		"mode": "rows", "data_source_url": elsewhere,
	}})
	if code := refusalCode(t, toolRefusal(t, rows, "the token's rows of another workspace"), "the token's rows"); code != "LEAFEN_MCP_SCOPE_DENIED" {
		t.Fatalf("the token's rows of another workspace were refused as %s", code)
	}
	// The agent connection reaches both workspaces, and one query still
	// reads one workspace's data sources only, which its refusal says.
	query := fmt.Sprintf(`SELECT * FROM "%s" JOIN "%s" ON 1 = 1`, g.tasks, elsewhere)
	for _, tool := range []string{"notion-query-data-sources", "notion-query-multiple-data-sources"} {
		var both *mcp.CallToolResult
		if tool == "notion-query-data-sources" {
			both = callTool(t, g.session, tool, map[string]any{"data": map[string]any{
				"mode": "sql", "data_source_urls": []string{g.tasks, elsewhere}, "query": query, "params": []any{},
			}})
		} else {
			both = sqlQuery(t, g.session, []string{g.tasks, elsewhere}, query)
		}
		text := toolRefusal(t, both, tool+" of two workspaces' data sources")
		if code := refusalCode(t, text, tool); code != "LEAFEN_MCP_OTHER_WORKSPACE" || !strings.Contains(text, "one workspace") {
			t.Fatalf("%s of two workspaces' data sources was refused as %q, not as one query reading one workspace", tool, text)
		}
	}
}
