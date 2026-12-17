package smoke

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestAPIContract holds Leafen's native API (/api/leafen/v1) to what it
// promises the programs that call it, on a server of its own with
// synthetic data:
//
//   - every operation is under the one version's path, and each operation
//     of the published wire contracts (contracts/*-wire.json) is served
//     there by its method and path;
//   - every refusal comes in one shape — {"error": {"code": "LEAFEN_…",
//     "message", "reference": "LF-…"}}, naming what it refers to or the
//     fields to fix where it knows them — with the codes the contracts list;
//   - a write sent again with its request id acts once, and the id reused
//     for another write is refused;
//   - lists come a page at a time by their cursor, each item once, up to
//     the contract's bound.
func TestAPIContract(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the contract test starts the server program; skipped with -short")
	}
	a := &apiContract{c: startContractServer(t)}
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"OnlyUnderItsVersion", a.onlyUnderItsVersion},
		{"PublishedContractsAreServed", a.publishedContractsAreServed},
		{"RefusalsInOneShape", a.refusalsInOneShape},
		{"WritesActOnce", a.writesActOnce},
		{"RefusalsNameWhatIsMissing", a.refusalsNameWhatIsMissing},
		{"DatabaseQueryPages", a.databaseQueryPages},
		{"CommentsPage", a.commentsPage},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the contract test stopped at %s", step.name)
		}
	}
}

// apiContract is what the API contract's steps hand on to the next.
type apiContract struct {
	c      *contractServer
	pageID string
}

// at is an address of the native API.
func (a *apiContract) at(path string) string { return a.c.origin + apiPath + path }

// Operations answer under /api/leafen/v1 only; outside it, and for a
// method or a path it doesn't serve, the answer is a 404 refusal.
func (a *apiContract) onlyUnderItsVersion(t *testing.T) {
	var groups struct {
		Groups []struct {
			Name string `json:"name"`
		} `json:"groups"`
	}
	api(t, a.c.origin, a.c.key, http.MethodGet, "/operations", nil, &groups, http.StatusOK)
	if len(groups.Groups) == 0 {
		t.Fatal("GET /api/leafen/v1/operations answered no groups")
	}
	for _, outside := range []string{"/api/leafen/operations", "/api/leafen/v2/operations", "/api/leafen/v0/health"} {
		refusalOf(t, send(t, http.MethodGet, a.c.origin+outside, a.c.key, nil), "GET "+outside, http.StatusNotFound)
	}
	for _, unserved := range []struct{ method, path string }{
		{http.MethodGet, "/no-such-operation"},
		{http.MethodPatch, "/pages"},
		{http.MethodDelete, "/health"},
	} {
		refusal := refusalOf(t, send(t, unserved.method, a.at(unserved.path), a.c.key, nil),
			unserved.method+" "+unserved.path, http.StatusNotFound)
		operation := unserved.method + " " + unserved.path
		if refusal.Error.Code != "LEAFEN_API_ROUTE_NOT_FOUND" || refusal.Error.Target == nil ||
			refusal.Error.Target.Kind != "operation" || refusal.Error.Target.ID != operation {
			t.Fatalf("%s was refused as %+v, not LEAFEN_API_ROUTE_NOT_FOUND naming the operation", operation, refusal.Error)
		}
	}
}

var pathParameter = regexp.MustCompile(`\{[^}]+\}`)

// unreadQueryHeader names, on an answer, the query names its operation
// doesn't read.
const unreadQueryHeader = "Leafen-Unread-Query"

// Each operation a published contract names is served under the version's
// path: one that reads, or names what it acts on in its path, is sent with
// made-up IDs and answered by the operation itself — a refusal of the IDs,
// never "no such API" nor a failure of the server; one that would make
// something is not sent, and the operations' list names it instead.
func (a *apiContract) publishedContractsAreServed(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "contracts", "*-wire.json"))
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Operations []struct {
			ID string `json:"id"`
		} `json:"operations"`
	}
	api(t, a.c.origin, a.c.key, http.MethodGet, "/operations?detail=list", nil, &listing, http.StatusOK)
	listed := map[string]bool{}
	for _, operation := range listing.Operations {
		listed[operation.ID] = true
	}
	sent, named := 0, 0
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), "-wire.json")
		for _, operation := range readContract(t, name).Operations {
			if operation.Method == "" || !strings.HasPrefix(operation.Path, "/") {
				continue
			}
			id := operation.Method + " " + operation.Path
			if operation.Method != http.MethodGet && !pathParameter.MatchString(operation.Path) {
				if !listed[id] {
					t.Fatalf("contracts/%s-wire.json names %s, which GET /operations doesn't list", name, id)
				}
				named++
				continue
			}
			path := pathParameter.ReplaceAllStringFunc(operation.Path, func(string) string { return madeUpID(t) })
			answer := send(t, operation.Method, a.at(path), a.c.key, nil)
			sent++
			if answer.status < http.StatusBadRequest {
				continue
			}
			refusal := refusalOf(t, answer, id+" (contracts/"+name+"-wire.json)", answer.status)
			switch {
			case refusal.Error.Code == "LEAFEN_API_ROUTE_NOT_FOUND" || refusal.Error.Code == "LEAFEN_POCKETBASE_SURFACE_HIDDEN":
				t.Fatalf("contracts/%s-wire.json names %s, which isn't served: %s %q", name, id, refusal.Error.Code, refusal.Error.Message)
			case answer.status >= http.StatusInternalServerError && answer.status != http.StatusServiceUnavailable:
				t.Fatalf("%s with made-up IDs failed the server: %d %s", id, answer.status, refusal.Error.Code)
			}
		}
	}
	if sent == 0 || named == 0 {
		t.Fatalf("the contracts' operations: %d sent, %d found listed", sent, named)
	}
	t.Logf("the contracts' operations: %d sent with made-up IDs, %d found listed", sent, named)
}

// Refusals come in the one shape, with the code that says what was wrong.
func (a *apiContract) refusalsInOneShape(t *testing.T) {
	page := "/pages/" + madeUpID(t)
	for _, key := range []string{"", "made-up-key"} {
		if refusal := refusalOf(t, send(t, http.MethodGet, a.at(page), key, nil), "a request with the key "+
			fmt.Sprintf("%q", key), http.StatusUnauthorized); refusal.Error.Code != "LEAFEN_UNAUTHORIZED" {
			t.Fatalf("a request with the key %q was refused as %s", key, refusal.Error.Code)
		}
	}
	missing := refusalOf(t, send(t, http.MethodGet, a.at(page), a.c.key, nil), "GET "+page, http.StatusNotFound)
	if missing.Error.Code != "LEAFEN_PAGE_NOT_FOUND" || missing.Error.Target == nil || missing.Error.Target.Kind != "page" ||
		"/pages/"+missing.Error.Target.ID != page {
		t.Fatalf("a page that isn't there was refused as %+v", missing.Error)
	}
	if refusal := refusalOf(t, send(t, http.MethodPost, a.at("/pages"), a.c.key, []byte(`{"requestId":`)),
		"POST /pages with broken JSON", http.StatusBadRequest); refusal.Error.Code != "LEAFEN_INVALID_JSON" {
		t.Fatalf("broken JSON was refused as %s", refusal.Error.Code)
	}
	unnamed := refusalOf(t, send(t, http.MethodPost, a.at("/pages"), a.c.key, jsonBody(t, map[string]any{
		"workspaceId": a.c.workspaceID, "title": "No request id",
	})), "POST /pages without its requestId", http.StatusBadRequest)
	if !slices.ContainsFunc(unnamed.Error.Fields, func(field struct {
		Name    string `json:"name"`
		Problem string `json:"problem"`
	}) bool {
		return field.Name == "requestId" && field.Problem != ""
	}) {
		t.Fatalf("a page asked for without its requestId was refused without naming it: %+v", unnamed.Error)
	}
	outside := refusalOf(t, send(t, http.MethodPost, a.at("/pages"), a.c.key, jsonBody(t, map[string]any{
		"requestId": "contract-outside-" + madeUpID(t), "workspaceId": "not-a-workspace", "title": "Nowhere",
	})), "POST /pages in a workspace the key doesn't reach", http.StatusNotFound)
	if outside.Error.Code != "LEAFEN_WORKSPACE_NOT_FOUND" || outside.Error.Target == nil ||
		outside.Error.Target.Kind != "workspace" || outside.Error.Target.ID != "not-a-workspace" {
		t.Fatalf("a workspace the key doesn't reach was refused as %+v", outside.Error)
	}
}

// A page asked for twice by one request id is made once, its answer
// holding what its contract names; the id reused for another page is
// refused.
func (a *apiContract) writesActOnce(t *testing.T) {
	requestID := "contract-page-" + madeUpID(t)
	body := map[string]any{"requestId": requestID, "workspaceId": a.c.workspaceID, "title": "Contract API page"}
	contract := readContract(t, "workspace-membership")
	var first, again struct {
		Page struct {
			ID string `json:"id"`
		} `json:"page"`
		Duplicate bool `json:"duplicate"`
	}
	for index, into := range []any{&first, &again} {
		answer := send(t, http.MethodPost, a.at("/pages"), a.c.key, jsonBody(t, body))
		if answer.status != http.StatusCreated && answer.status != http.StatusOK {
			t.Fatalf("POST /pages (%d) answered %d: %.300s", index+1, answer.status, answer.body)
		}
		holdsFields(t, answer.body, contract.requiredFields(t, "pageCreateResponse"), "POST /pages")
		if err := json.Unmarshal(answer.body, into); err != nil {
			t.Fatal(err)
		}
	}
	if first.Page.ID == "" || first.Duplicate || again.Page.ID != first.Page.ID || !again.Duplicate {
		t.Fatalf("one request id twice answered %+v, then %+v", first, again)
	}
	a.pageID = first.Page.ID
	body["title"] = "Another page"
	if reused := refusalOf(t, send(t, http.MethodPost, a.at("/pages"), a.c.key, jsonBody(t, body)),
		"a request id reused for another page", http.StatusConflict); reused.Error.Code != "LEAFEN_PAGE_CREATE_IDENTITY_REUSED" {
		t.Fatalf("a request id reused for another page was refused as %s", reused.Error.Code)
	}
}

// A refusal names what the request left out or sent that isn't there: a
// body sent empty, each input its operation needs — as the operation's
// description gives them, required — and a path value nothing answers to,
// that value by its own kind, not the whole call.
func (a *apiContract) refusalsNameWhatIsMissing(t *testing.T) {
	automations := "/pages/" + a.pageID + "/databases/" + madeUpID(t) + "/automations"
	empty := refusalOf(t, send(t, http.MethodPost, a.at(automations), a.c.key, []byte(`{}`)),
		"an automation sent empty", http.StatusBadRequest)
	needed := []string{"actionDocument", "scope", "trigger"}
	for _, name := range needed {
		if !slices.ContainsFunc(empty.Error.Fields, func(field struct {
			Name    string `json:"name"`
			Problem string `json:"problem"`
		}) bool {
			return field.Name == name && field.Problem == "required"
		}) {
			t.Fatalf("an automation sent empty was refused without naming %s required: %+v", name, empty.Error)
		}
	}
	var described struct {
		Input   string `json:"input"`
		Records map[string][]struct {
			Name     string `json:"name"`
			Required bool   `json:"required"`
		} `json:"records"`
	}
	api(t, a.c.origin, a.c.key, http.MethodGet, "/operations?operation="+url.QueryEscape(
		"POST /pages/{pageId}/databases/{databaseId}/automations"), nil, &described, http.StatusOK)
	required := []string{}
	for _, field := range described.Records[described.Input] {
		if field.Required {
			required = append(required, field.Name)
		}
	}
	for _, name := range needed {
		if !slices.Contains(required, name) {
			t.Fatalf("the automation's description gives %q required, not each of %q", required, needed)
		}
	}
	script := refusalOf(t, send(t, http.MethodPost, a.at("/mcp/connect/no-such-script.sh"), a.c.key,
		jsonBody(t, map[string]any{"code": "made-up"})), "a connect script the server doesn't make", http.StatusNotFound)
	if script.Error.Code != "LEAFEN_CONNECT_SCRIPT_NOT_FOUND" || script.Error.Target == nil ||
		script.Error.Target.Kind != "connect script" || script.Error.Target.ID != "no-such-script.sh" ||
		!strings.Contains(script.Error.Message, "claude-code.sh") {
		t.Fatalf("a connect script the server doesn't make was refused as %+v", script.Error)
	}
}

// A database's query answers its rows a page at a time, each once, up to
// the contract's bound, and refuses a cursor it didn't give and a limit
// past the bound with the contract's codes.
func (a *apiContract) databaseQueryPages(t *testing.T) {
	block, view, source, title := madeUpID(t), madeUpID(t), madeUpID(t), madeUpID(t)
	names := []string{"Ash", "Birch", "Cedar", "Elm", "Fir"}
	operations := []any{
		map[string]any{"kind": "upsertBlock", "block": map[string]any{
			"id": block, "parentId": nil, "afterId": nil, "position": "a0", "type": "inline_database",
			"content": map[string]any{"dataSourceId": source, "viewId": view},
		}},
		map[string]any{"kind": "upsertDataSource", "dataSource": map[string]any{"id": source, "title": "Contract rows"}},
		map[string]any{"kind": "upsertView", "view": map[string]any{
			"id": view, "dataSourceId": source, "type": "table", "name": "Table", "position": "a0",
			"config": map[string]any{"rowOrder": []any{}},
		}},
		map[string]any{"kind": "upsertProperty", "property": map[string]any{
			"id": title, "dataSourceId": source, "type": "title", "name": "Name", "position": "a0", "config": map[string]any{},
		}},
	}
	for index, name := range names {
		operations = append(operations, map[string]any{"kind": "upsertRow", "row": map[string]any{
			"id": madeUpID(t), "dataSourceId": source, "subitemParentId": nil, "position": fmt.Sprintf("a%d", index),
			"values": map[string]any{title: map[string]any{"type": "title", "value": name}},
		}})
	}
	api(t, a.c.origin, a.c.key, http.MethodPost, "/pages/"+a.pageID+"/content-graph/mutations", map[string]any{
		"mutationId": "contract-database-" + block, "operations": operations,
	}, nil, http.StatusCreated, http.StatusOK)
	contract := readContract(t, "database-query")
	fields := contract.requiredFields(t, "databaseQueryResponse")
	codes := contract.errorCodes(t)
	query := func(limit int, cursor any) apiAnswer {
		return send(t, http.MethodPost, a.at("/pages/"+a.pageID+"/database-query"), a.c.key, jsonBody(t, map[string]any{
			"dataSourceId": source, "sorts": []any{}, "subitemScope": "all", "archiveScope": "active",
			"timeZone": "UTC", "limit": limit, "cursor": cursor,
		}))
	}
	seen := []string{}
	var cursor any
	for turn := 0; ; turn++ {
		answer := query(2, cursor)
		if answer.status != http.StatusOK {
			t.Fatalf("the database's query answered %d: %.300s", answer.status, answer.body)
		}
		holdsFields(t, answer.body, fields, "POST /pages/{pageId}/database-query")
		var page struct {
			Rows []struct {
				Values map[string]struct {
					Value any `json:"value"`
				} `json:"values"`
			} `json:"rows"`
			NextCursor *string `json:"nextCursor"`
			HasMore    bool    `json:"hasMore"`
		}
		if err := json.Unmarshal(answer.body, &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Rows) > 2 || turn > len(names) {
			t.Fatalf("a query of limit 2 answered %d rows on its turn %d", len(page.Rows), turn)
		}
		for _, row := range page.Rows {
			seen = append(seen, fmt.Sprint(row.Values[title].Value))
		}
		if !page.HasMore {
			if page.NextCursor != nil {
				t.Fatalf("the query's last page gave the cursor %q", *page.NextCursor)
			}
			break
		}
		if page.NextCursor == nil || *page.NextCursor == "" {
			t.Fatal("a query with more rows to come gave no nextCursor")
		}
		cursor = *page.NextCursor
	}
	slices.Sort(seen)
	if !slices.Equal(seen, names) {
		t.Fatalf("the query's pages answered the rows %q, not each of %q once", seen, names)
	}
	bound := contract.bound(t, "resultRows")
	if answer := query(bound, nil); answer.status != http.StatusOK {
		t.Fatalf("a query of the contract's bound of %d rows answered %d: %.300s", bound, answer.status, answer.body)
	}
	for _, refused := range []struct {
		answer apiAnswer
		what   string
		code   string
	}{
		{query(bound+1, nil), fmt.Sprintf("a query of %d rows, past the contract's bound", bound+1), "LEAFEN_DATABASE_QUERY_INVALID"},
		{query(2, "not-a-cursor"), "a query with a cursor it didn't give", "LEAFEN_DATABASE_QUERY_CURSOR_INVALID"},
	} {
		refusal := refusalOf(t, refused.answer, refused.what, http.StatusBadRequest)
		if refusal.Error.Code != refused.code || !slices.Contains(codes, refused.code) {
			t.Fatalf("%s was refused as %s, not %s from contracts/database-query-wire.json", refused.what,
				refusal.Error.Code, refused.code)
		}
	}
}

// A page's comments list a page at a time by limit and cursor, each once
// in the order they were made, the answer naming in Leafen-Unread-Query
// only what the list doesn't read; a comment sent again by its request id
// is made once, and a body of another shape is refused with the contract's
// code.
func (a *apiContract) commentsPage(t *testing.T) {
	contract := readContract(t, "comment")
	comments := "/pages/" + a.pageID + "/comments"
	made := []string{}
	for index := range 3 {
		id := "contract-comment-" + madeUpID(t)
		body := map[string]any{"id": id, "requestId": id,
			"body": map[string]any{"rich": []any{map[string]any{"text": fmt.Sprintf("Comment %d", index+1)}}}}
		for range 2 {
			answer := send(t, http.MethodPost, a.at(comments), a.c.key, jsonBody(t, body))
			if answer.status != http.StatusCreated && answer.status != http.StatusOK {
				t.Fatalf("POST %s answered %d: %.300s", comments, answer.status, answer.body)
			}
			holdsFields(t, answer.body, contract.requiredFields(t, "commentMutationResponse"), "POST "+comments)
		}
		made = append(made, id)
	}
	fields := contract.requiredFields(t, "commentListResponse")
	seen := []string{}
	cursor := ""
	for turn := 0; ; turn++ {
		query := url.Values{"limit": {"2"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		answer := send(t, http.MethodGet, a.at(comments+"?"+query.Encode()), a.c.key, nil)
		if answer.status != http.StatusOK {
			t.Fatalf("GET %s answered %d: %.300s", comments, answer.status, answer.body)
		}
		holdsFields(t, answer.body, fields, "GET "+comments)
		if unread := answer.header.Get(unreadQueryHeader); unread != "" {
			t.Fatalf("GET %s?%s answered %s: %s, though it pages by them", comments, query.Encode(), unreadQueryHeader, unread)
		}
		var page struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
			NextCursor string `json:"nextCursor"`
			HasMore    bool   `json:"hasMore"`
		}
		if err := json.Unmarshal(answer.body, &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Items) > 2 || turn > len(made) {
			t.Fatalf("a list of limit 2 answered %d comments on its turn %d", len(page.Items), turn)
		}
		for _, item := range page.Items {
			seen = append(seen, item.ID)
		}
		if !page.HasMore {
			break
		}
		if page.NextCursor == "" {
			t.Fatal("a list with more comments to come gave no nextCursor")
		}
		cursor = page.NextCursor
	}
	if !slices.Equal(seen, made) {
		t.Fatalf("the comments' pages listed %q, not each of %q once in order", seen, made)
	}
	if unread := send(t, http.MethodGet, a.at(comments+"?limit=2&notRead=1"), a.c.key, nil).header.Get(unreadQueryHeader); unread != "notRead" {
		t.Fatalf("GET %s?limit=2&notRead=1 answered %s: %q, not notRead", comments, unreadQueryHeader, unread)
	}
	shaped := refusalOf(t, send(t, http.MethodPost, a.at(comments), a.c.key, jsonBody(t, map[string]any{
		"id": "contract-shape", "requestId": "contract-shape", "body": "just words",
	})), "a comment whose body is text", http.StatusBadRequest)
	if shaped.Error.Code != "LEAFEN_COMMENT_BODY_SHAPE" || !slices.Contains(contract.errorCodes(t), shaped.Error.Code) {
		t.Fatalf("a comment whose body is text was refused as %s", shaped.Error.Code)
	}
}

// bound is one of a contract's named bounds.
func (c contractFile) bound(t *testing.T, name string) int {
	t.Helper()
	var bounds []struct {
		TSName string `json:"tsName"`
		Value  int    `json:"value"`
	}
	if err := json.Unmarshal(c.Bounds, &bounds); err != nil {
		t.Fatalf("a contract's bounds: %v", err)
	}
	for _, each := range bounds {
		if each.TSName == name {
			return each.Value
		}
	}
	t.Fatalf("the contract has no bound %s", name)
	return 0
}
