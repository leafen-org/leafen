package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// importWait is how long an import may take to end: the walks bring a few
// pages, though a Notion import goes at Notion's pace and waits out its
// asks to slow down.
const importWait = 3 * time.Minute

// importHost starts the server on an empty folder, with env (NAME=value)
// added to its environment, runs its first run by commands and connects an
// agent, as the core path does (TestCorePath), and answers the walk with the
// agent's key and workspace.
func importHost(t *testing.T, env ...string) *walk {
	t.Helper()
	w := &walk{owner: t, program: program(t), root: t.TempDir()}
	w.port, w.door = ports(t)
	for _, step := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"ServeEmptyFolder", func(t *testing.T) { w.serveEmptyFolderWith(t, env...) }},
		{"FirstSetupByCommand", w.firstSetupByCommand},
		{"AgentConnectsAfterYes", w.agentConnectsAfterYes},
	} {
		if !t.Run(step.name, step.run) {
			t.Fatalf("the server wasn't ready to import into: %s failed", step.name)
		}
	}
	return w
}

// importListener listens on loopback for a second server a test runs
// beside Leafen: on the first port LEAFEN_SMOKE_EXTRA_PORTS ("<port>,<port>")
// names, or on one the system gives as it listens, so no other program can
// take the port between its picking and the listening.
func importListener(t *testing.T) net.Listener {
	t.Helper()
	address := "127.0.0.1:0"
	if named := strings.TrimSpace(os.Getenv("LEAFEN_SMOKE_EXTRA_PORTS")); named != "" {
		first, _, _ := strings.Cut(named, ",")
		port, err := strconv.Atoi(strings.TrimSpace(first))
		if err != nil {
			t.Fatalf("LEAFEN_SMOKE_EXTRA_PORTS is \"<port>,<port>\", not %q", named)
		}
		address = "127.0.0.1:" + strconv.Itoa(port)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

// importUntil asks again until check answers true, failing the step with
// what check last said once within is over.
func importUntil(t *testing.T, what string, within time.Duration, check func() (bool, string)) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		done, said := check()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't happen within %s: %s", what, within, said)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// importUpload sends one file to the workspace as the import screen sends a
// document's picture, and answers its file ID.
func importUpload(t *testing.T, w *walk, name, contentType string, data []byte) string {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for field, value := range map[string]string{"requestId": "import-file-" + newID(t), "workspaceId": w.workspaceID} {
		if err := form.WriteField(field, value); err != nil {
			t.Fatal(err)
		}
	}
	header := map[string][]string{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="file"; filename=%q`, name)},
		"Content-Type":        {contentType},
	}
	part, err := form.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.server.origin+apiPath+"/files", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+w.key)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var file struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&file); err != nil || response.StatusCode != http.StatusCreated || file.ID == "" {
		t.Fatalf("uploading %s answered %d (%v)", name, response.StatusCode, err)
	}
	return file.ID
}

// importPageRead is what GET /pages/{id} answers of a page.
type importPageRead struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	ParentID string `json:"parentId"`
	Kind     string `json:"kind"`
	InTrash  bool   `json:"inTrash"`
}

// importPage reads a page as GET /pages/{id} answers it.
func importPage(t *testing.T, w *walk, pageID string) importPageRead {
	t.Helper()
	var page importPageRead
	api(t, w.server.origin, w.key, http.MethodGet, "/pages/"+pageID, nil, &page, http.StatusOK)
	return page
}

// importSpan is a run of a cell's text, a mention among them.
type importSpan struct {
	Text    string `json:"text"`
	Mention string `json:"mention"`
	PageID  string `json:"pageId"`
}

// importBlock is a block of a page's content graph; its text is in the
// page's document, which an agent reads with leafen_fetch (fetchPage).
type importBlock struct {
	ID       string          `json:"id"`
	ParentID *string         `json:"parentId"`
	Type     string          `json:"type"`
	Content  json.RawMessage `json:"content"`
}

// importProperty is a database property of a page's content graph.
type importProperty struct {
	ID           string          `json:"id"`
	DataSourceID string          `json:"dataSourceId"`
	Type         string          `json:"type"`
	Name         string          `json:"name"`
	Config       json.RawMessage `json:"config"`
}

// importGraph is what a page's content graph holds, by kind.
type importGraph struct {
	Blocks      []importBlock
	Properties  []importProperty
	DataSources []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	Raw []byte
}

// importReadGraph reads a page's content graph: its blocks, and the
// databases on it with their properties.
func importReadGraph(t *testing.T, w *walk, pageID string) importGraph {
	t.Helper()
	var answer struct {
		Items []struct {
			Kind  string          `json:"kind"`
			Value json.RawMessage `json:"value"`
		} `json:"items"`
	}
	api(t, w.server.origin, w.key, http.MethodGet, "/pages/"+pageID+"/content-graph", nil, &answer, http.StatusOK)
	graph := importGraph{}
	graph.Raw, _ = json.Marshal(answer)
	for _, item := range answer.Items {
		var err error
		switch item.Kind {
		case "block":
			var block importBlock
			err = json.Unmarshal(item.Value, &block)
			graph.Blocks = append(graph.Blocks, block)
		case "property":
			var property importProperty
			err = json.Unmarshal(item.Value, &property)
			graph.Properties = append(graph.Properties, property)
		case "dataSource":
			var source struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			}
			err = json.Unmarshal(item.Value, &source)
			graph.DataSources = append(graph.DataSources, source)
		}
		if err != nil {
			t.Fatalf("the content graph of %s holds a %s that doesn't read: %v", pageID, item.Kind, err)
		}
	}
	return graph
}

// blocksOf are a graph's blocks of one type.
func (g importGraph) blocksOf(kind string) []importBlock {
	found := []importBlock{}
	for _, block := range g.Blocks {
		if block.Type == kind {
			found = append(found, block)
		}
	}
	return found
}

// importContent reads one field of a block's content as text.
func importContent(block importBlock, field string) string {
	var content map[string]any
	_ = json.Unmarshal(block.Content, &content)
	if value, ok := content[field].(string); ok {
		return value
	}
	return ""
}

// importRow is a database row as its query answers it.
type importRow struct {
	ID     string `json:"id"`
	Values map[string]struct {
		Type  string          `json:"type"`
		Value json.RawMessage `json:"value"`
		Spans []importSpan    `json:"spans"`
	} `json:"values"`
}

// importRows answers every row of a page's database.
func importRows(t *testing.T, w *walk, pageID, dataSourceID string) []importRow {
	t.Helper()
	var query struct {
		Rows []importRow `json:"rows"`
	}
	api(t, w.server.origin, w.key, http.MethodPost, "/pages/"+pageID+"/database-query", map[string]any{
		"dataSourceId": dataSourceID, "sorts": []any{}, "subitemScope": "all", "archiveScope": "active",
		"timeZone": "UTC", "limit": 100, "countOnly": false,
	}, &query, http.StatusOK)
	return query.Rows
}

// importPages are every page the agent's person reads, as the sidebar is
// first drawn from them (GET /bootstrap).
func importPages(t *testing.T, w *walk) []importPageRead {
	t.Helper()
	var answer struct {
		Pages   []importPageRead `json:"pages"`
		HasMore bool             `json:"hasMore"`
	}
	api(t, w.server.origin, w.key, http.MethodGet, "/bootstrap", nil, &answer, http.StatusOK)
	if answer.HasMore {
		t.Fatalf("the walk's few pages came in more than one window (%d in the first)", len(answer.Pages))
	}
	return answer.Pages
}

// importTitled are the pages of one title not in the trash.
func importTitled(pages []importPageRead, title string) []importPageRead {
	found := []importPageRead{}
	for _, page := range pages {
		if page.Title == title && !page.InTrash {
			found = append(found, page)
		}
	}
	return found
}

// importMentions says whether a page's text, as an agent reads it, holds a
// mention of the page.
func importMentions(content, pageID string) bool {
	compact := strings.ReplaceAll(pageID, "-", "")
	for _, line := range strings.Split(content, "\n") {
		if strings.Contains(line, "<mention") && (strings.Contains(line, pageID) || strings.Contains(line, compact)) {
			return true
		}
	}
	return false
}
