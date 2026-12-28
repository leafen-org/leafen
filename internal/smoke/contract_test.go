package smoke

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMCPContract holds Leafen's MCP to what it promises the agents that
// connect to it, on a server of its own with synthetic data:
//
//   - the tools each endpoint lists, and the inputs each requires, are the
//     ones committed in testdata/contract/mcp-tools.json, under the
//     protocol of 2026-07-28 and under the older one of 2025-11-25 alike;
//   - a call without a working key is refused as MCP's authorization says;
//   - the core tools — search, make a page, change it, read it, a
//     database's query, comments — answer in the shape their output schema
//     gives, and a query's rows come page after page by its cursor;
//   - a refused call says why: Leafen's own refusals as "LEAFEN_…: what to
//     change", an input that doesn't fit its schema by naming the input, and
//     what isn't MCP at all as JSON-RPC's errors;
//   - every result under the protocol of 2026-07-28 says it is complete,
//     whichever tool, service or refusal it is, and none under the older one;
//   - leafen_call reaches the API's operations by method and path.
//
// A tool added, removed or renamed, or an input made required or no longer
// required, is a change agents see: when it is meant, write the list again
// in the same commit by running the test with LEAFEN_SMOKE_REWRITE=1
// (LEAFEN_SMOKE_REWRITE=1 go test -run TestMCPContract ./internal/smoke),
// and the diff shows it.
func TestMCPContract(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the contract test starts the server program; skipped with -short")
	}
	m := &mcpContract{c: startContractServer(t, everyService)}
	// The steps share one session, as an agent's conversation does.
	m.session = connectMCPAs(t, m.c.mcpURL, m.c.key, "")
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"ToolsAsCommitted", m.toolsAsCommitted},
		{"OlderProtocolListsTheSame", m.olderProtocolListsTheSame},
		{"RefusesWithoutKey", m.refusesWithoutKey},
		{"PageTools", m.pageTools},
		{"DatabaseTools", m.databaseTools},
		{"CommentTools", m.commentTools},
		{"RefusalsSayWhy", m.refusalsSayWhy},
		{"ResultsSayComplete", m.resultsSayComplete},
		{"ProtocolErrors", m.protocolErrors},
		{"LeafenCallReachesTheAPI", m.leafenCallReachesTheAPI},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the contract test stopped at %s", step.name)
		}
	}
}

// mcpContract is what the MCP contract's steps hand on to the next.
type mcpContract struct {
	c       *contractServer
	session *mcp.ClientSession
	tools   map[string]listedTool
	native  []string

	pageID, pageTitle string
}

const (
	mcpProtocolNow   = "2026-07-28"
	mcpProtocolOlder = "2025-11-25"
	searchWord       = "Quillwort"
)

// Without a key, or with one Leafen didn't give, both endpoints answer 401
// with where to find how to authorize, and a JSON-RPC error that says so.
func (m *mcpContract) refusesWithoutKey(t *testing.T) {
	for _, endpoint := range []string{mcpPath, "/mcp"} {
		for _, key := range []string{"", "made-up-key"} {
			answer := send(t, http.MethodPost, m.c.origin+endpoint, key,
				[]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			wanted := fmt.Sprintf(`resource_metadata="%s/.well-known/oauth-protected-resource%s"`, m.c.origin, endpoint)
			if answer.status != http.StatusUnauthorized ||
				!strings.HasPrefix(answer.header.Get("WWW-Authenticate"), "Bearer ") ||
				!strings.Contains(answer.header.Get("WWW-Authenticate"), wanted) {
				t.Fatalf("%s answered %d with WWW-Authenticate %q to the key %q", endpoint, answer.status,
					answer.header.Get("WWW-Authenticate"), key)
			}
			var refusal struct {
				Error struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(answer.body, &refusal); err != nil ||
				!strings.HasPrefix(refusal.Error.Message, "LEAFEN_MCP_UNAUTHORIZED: ") || refusal.Error.Code == 0 {
				t.Fatalf("%s's 401 isn't a JSON-RPC error saying LEAFEN_MCP_UNAUTHORIZED: %.300s", endpoint, answer.body)
			}
		}
		var metadata struct {
			Resource             string   `json:"resource"`
			AuthorizationServers []string `json:"authorization_servers"`
		}
		answer := send(t, http.MethodGet, m.c.origin+"/.well-known/oauth-protected-resource"+endpoint, "", nil)
		if err := json.Unmarshal(answer.body, &metadata); answer.status != http.StatusOK || err != nil {
			t.Fatalf("%s's protected resource metadata answered %d: %.300s", endpoint, answer.status, answer.body)
		}
		if metadata.Resource != m.c.origin+endpoint || len(metadata.AuthorizationServers) == 0 {
			t.Fatalf("%s's protected resource metadata names %q with %d authorization servers", endpoint,
				metadata.Resource, len(metadata.AuthorizationServers))
		}
	}
}

// A page is made, changed, read and found, each tool answering as its
// output schema says.
func (m *mcpContract) pageTools(t *testing.T) {
	m.pageTitle = "Contract page"
	var made struct {
		Pages []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"pages"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-create-pages", map[string]any{
		"pages": []any{map[string]any{"properties": map[string]any{"title": m.pageTitle},
			"content": "Made by the contract test, with the word " + searchWord + " to find it by."}},
	}), "notion-create-pages", &made)
	if len(made.Pages) != 1 || made.Pages[0].ID == "" || !strings.HasPrefix(made.Pages[0].URL, m.c.origin+"/") {
		t.Fatalf("notion-create-pages answered %+v", made)
	}
	m.pageID = made.Pages[0].ID
	var updated struct {
		PageID string `json:"page_id"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-update-page", map[string]any{
		"page_id": m.pageID, "command": "insert_content", "content": "A second paragraph, added by an update.",
	}), "notion-update-page", &updated)
	if updated.PageID != m.pageID {
		t.Fatalf("notion-update-page answered the page %q, not %s", updated.PageID, m.pageID)
	}
	var fetched struct {
		Metadata struct {
			Type string `json:"type"`
		} `json:"metadata"`
		Title string `json:"title"`
		URL   string `json:"url"`
		Text  string `json:"text"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-fetch", map[string]any{"id": m.pageID}), "notion-fetch", &fetched)
	if fetched.Metadata.Type != "page" || fetched.Title != m.pageTitle || fetched.URL != made.Pages[0].URL ||
		!strings.Contains(fetched.Text, searchWord) || !strings.Contains(fetched.Text, "added by an update") {
		t.Fatalf("notion-fetch answered the type %q, the title %q, the address %q and the text %q",
			fetched.Metadata.Type, fetched.Title, fetched.URL, fetched.Text)
	}
	for _, tool := range []string{"notion-search", "leafen_search"} {
		m.findsThePage(t, tool)
	}
}

// findsThePage searches for the page's word with a search tool until the
// page is among the results, the index taking it in its own time.
func (m *mcpContract) findsThePage(t *testing.T, tool string) {
	t.Helper()
	deadline := time.Now().Add(requestWait)
	for {
		var found struct {
			Results []struct {
				ID          string `json:"id"`
				Title       string `json:"title"`
				WorkspaceID string `json:"workspace_id"`
			} `json:"results"`
		}
		toolAnswer(t, m.tools, callTool(t, m.session, tool, map[string]any{"query": searchWord}), tool, &found)
		for _, result := range found.Results {
			if result.ID == m.pageID {
				if result.Title != m.pageTitle || tool == "leafen_search" && result.WorkspaceID != m.c.workspaceID {
					t.Fatalf("%s found the page as %+v", tool, result)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't find the page within %s: %+v", tool, requestWait, found.Results)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

var dataSourceURL = regexp.MustCompile(`collection://[0-9a-f-]{36}`)

// A database is made in the page and takes rows; its query answers them a
// page at a time, each once, by its cursor, and in SQL.
func (m *mcpContract) databaseTools(t *testing.T) {
	var made struct {
		Result string `json:"result"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-create-database", map[string]any{
		"parent": map[string]any{"page_id": m.pageID}, "title": "Contract tasks",
		"schema": `CREATE TABLE ("Name" TITLE, "Points" NUMBER)`,
	}), "notion-create-database", &made)
	source := dataSourceURL.FindString(made.Result)
	if source == "" {
		t.Fatalf("notion-create-database named no collection:// data source: %s", made.Result)
	}
	names := []string{"Ash", "Birch", "Cedar", "Elm", "Fir"}
	rows := []any{}
	for index, name := range names {
		rows = append(rows, map[string]any{"properties": map[string]any{"Name": name, "Points": index + 1}})
	}
	var added struct {
		Pages []struct {
			ID string `json:"id"`
		} `json:"pages"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-create-pages", map[string]any{
		"parent": map[string]any{"data_source_id": source}, "pages": rows,
	}), "notion-create-pages", &added)
	if len(added.Pages) != len(names) {
		t.Fatalf("notion-create-pages made %d rows of %d", len(added.Pages), len(names))
	}
	seen := []string{}
	cursor := ""
	for turn := 0; ; turn++ {
		data := map[string]any{"mode": "rows", "data_source_url": source, "limit": 2}
		if cursor != "" {
			data["start_cursor"] = cursor
		}
		var page struct {
			Results []struct {
				Name string `json:"Name"`
			} `json:"results"`
			HasMore    bool   `json:"has_more"`
			NextCursor string `json:"next_cursor"`
		}
		toolAnswer(t, m.tools, callTool(t, m.session, "notion-query-data-sources", map[string]any{"data": data}),
			"notion-query-data-sources", &page)
		if len(page.Results) > 2 || turn > len(names) {
			t.Fatalf("a query of limit 2 answered %d rows on its turn %d", len(page.Results), turn)
		}
		for _, row := range page.Results {
			seen = append(seen, row.Name)
		}
		if !page.HasMore {
			break
		}
		if page.NextCursor == "" {
			t.Fatal("a query with more rows to come gave no next_cursor")
		}
		cursor = page.NextCursor
	}
	slices.Sort(seen)
	if !slices.Equal(seen, names) {
		t.Fatalf("the query's pages answered the rows %q, not each of %q once", seen, names)
	}
	var sql struct {
		Results []struct {
			Name string `json:"Name"`
		} `json:"results"`
		HasMore bool `json:"has_more"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-query-data-sources", map[string]any{"data": map[string]any{
		"mode": "sql", "data_source_urls": []string{source},
		"query":  fmt.Sprintf(`SELECT "Name" FROM "%s" WHERE "Points" > ? ORDER BY "Points" DESC`, source),
		"params": []any{3},
	}}), "notion-query-data-sources", &sql)
	if len(sql.Results) != 2 || sql.Results[0].Name != "Fir" || sql.Results[1].Name != "Elm" || sql.HasMore {
		t.Fatalf("the SQL query answered %+v", sql)
	}
}

// A comment goes on the page, and the page's comments list it.
func (m *mcpContract) commentTools(t *testing.T) {
	var made struct {
		Result struct {
			Status       string `json:"status"`
			ID           string `json:"id"`
			DiscussionID string `json:"discussion_id"`
		} `json:"result"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-create-comment", map[string]any{
		"page_id": m.pageID, "markdown": "A comment from the contract test.",
	}), "notion-create-comment", &made)
	if made.Result.Status != "success" || made.Result.ID == "" || made.Result.DiscussionID == "" {
		t.Fatalf("notion-create-comment answered %+v", made.Result)
	}
	var listed struct {
		Text string `json:"text"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "notion-get-comments", map[string]any{"page_id": m.pageID}),
		"notion-get-comments", &listed)
	if !strings.Contains(listed.Text, made.Result.ID) || !strings.Contains(listed.Text, "A comment from the contract test.") {
		t.Fatalf("notion-get-comments doesn't list the comment %s: %s", made.Result.ID, listed.Text)
	}
}

// A refused call is an error result that says why: what the input lacks
// or holds wrong, naming it; and Leafen's own refusals by their code.
func (m *mcpContract) refusalsSayWhy(t *testing.T) {
	for _, input := range []struct {
		tool      string
		arguments map[string]any
		names     string
	}{
		{"notion-fetch", map[string]any{}, "id"},
		{"notion-create-comment", map[string]any{"page_id": 42}, "page_id"},
		{"notion-search", map[string]any{"query": "x", "page_size": "many"}, "page_size"},
	} {
		text := toolRefusal(t, callTool(t, m.session, input.tool, input.arguments), input.tool)
		if !strings.Contains(text, input.names) || !strings.Contains(text, input.tool) {
			t.Fatalf("%s's refusal of %v doesn't name %s and the tool: %q", input.tool, input.arguments, input.names, text)
		}
	}
	for _, refused := range []struct {
		tool      string
		arguments map[string]any
		code      string
	}{
		{"notion-fetch", map[string]any{"id": madeUpID(t)}, "LEAFEN_PAGE_NOT_FOUND"},
		{"notion-update-page", map[string]any{"page_id": madeUpID(t), "command": "insert_content", "content": "x"}, "LEAFEN_PAGE_NOT_FOUND"},
		{"notion-update-page", map[string]any{"page_id": m.pageID, "command": "no_such_command"}, "LEAFEN_MCP_TOOL_INVALID"},
		{"notion-create-comment", map[string]any{"page_id": madeUpID(t), "markdown": "x"}, "LEAFEN_PAGE_NOT_FOUND"},
	} {
		text := toolRefusal(t, callTool(t, m.session, refused.tool, refused.arguments), refused.tool)
		if code := refusalCode(t, text, refused.tool); code != refused.code {
			t.Fatalf("%s refused %v with %s, not %s: %q", refused.tool, refused.arguments, code, refused.code, text)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	_, err := m.session.CallTool(ctx, &mcp.CallToolParams{Name: "no-such-tool", Arguments: map[string]any{}})
	var wire *jsonrpc.Error
	if !errors.As(err, &wire) || wire.Code != -32602 {
		t.Fatalf("calling a tool that isn't there answered %v, not JSON-RPC's invalid params (-32602)", err)
	}
}

// What isn't an MCP request is answered with JSON-RPC's own errors.
func (m *mcpContract) protocolErrors(t *testing.T) {
	for _, sent := range []struct {
		body string
		code int
	}{
		{`{"jsonrpc":"2.0","id":1,"method":`, -32700},
		{`{"jsonrpc":"2.0","id":1,"method":"no/such-method"}`, -32601},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), requestWait)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.c.mcpURL, strings.NewReader(sent.body))
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+m.c.key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		var answer struct {
			Error struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		err = json.NewDecoder(response.Body).Decode(&answer)
		response.Body.Close()
		cancel()
		if err != nil || answer.Error.Code != sent.code || answer.Error.Message == "" {
			t.Fatalf("%s answered %d with the JSON-RPC error %+v (%v), not %d", sent.body, response.StatusCode, answer.Error, err, sent.code)
		}
	}
}

// leafen_call runs an API operation by its method and path, answering its
// status and body as the API does.
func (m *mcpContract) leafenCallReachesTheAPI(t *testing.T) {
	var read struct {
		Status int `json:"status"`
		Body   struct {
			Title string `json:"title"`
		} `json:"body"`
	}
	toolAnswer(t, m.tools, callTool(t, m.session, "leafen_call", map[string]any{
		"method": "GET", "path": "/pages/" + m.pageID,
	}), "leafen_call", &read)
	if read.Status != http.StatusOK || read.Body.Title != m.pageTitle {
		t.Fatalf("leafen_call GET /pages/{id} answered %d with the title %q", read.Status, read.Body.Title)
	}
	var missing struct {
		Status int            `json:"status"`
		Body   apiRefusalBody `json:"body"`
	}
	refused := callTool(t, m.session, "leafen_call", map[string]any{"method": "GET", "path": "/no-such-operation"})
	if !refused.IsError {
		t.Fatalf("leafen_call of an operation that isn't there isn't marked as an error: %s", toolText(refused))
	}
	decodeAs(t, refused.StructuredContent, &missing, "leafen_call's refusal")
	if missing.Status != http.StatusNotFound || missing.Body.Error.Code != "LEAFEN_API_ROUTE_NOT_FOUND" {
		t.Fatalf("leafen_call of an operation that isn't there answered %d %q", missing.Status, missing.Body.Error.Code)
	}
}
