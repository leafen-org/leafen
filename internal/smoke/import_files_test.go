package smoke

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The import screen reads a Notion export's ZIP in the browser: its folders,
// its Markdown and HTML pages (HTML turned into Markdown there), its CSV
// databases and their row pages, and the files they use, which it uploads
// first. It sends the server one batch: the items in their tree, then each
// document's text, where a link to another page of the batch is
// [words](leafen-page:<page ID>), the place of a page's own sub-page or
// database a line [title](leafen-subpage:<page ID>), and an uploaded file a
// line ![words](leafen-file:<file ID>). The server makes the pages, the
// databases with their columns typed by their values and the rows, puts the
// row pages' text into their rows, and turns the links into mentions.
// TestExportBatchImport sends such a batch for a small export made up here,
// as the browser sends it once it has read the ZIP; the ZIP's reading
// itself is the browser's, out of this package's reach.

const (
	exportName     = "Synthetic export"
	notesTitle     = "Field notes"
	plansTitle     = "Plans"
	tasksTitle     = "Tasks"
	outlineTitle   = "Write the outline"
	figuresTitle   = "Check the figures"
	outlineBody    = "The outline goes first, before the figures."
	plansParagraph = "What comes after the field notes."
	// The picture the browser couldn't upload.
	missingFileName = "lake map.png"
)

// exportItems are the batch's items, parents first: the ZIP's own page, the
// export's top page with a sub-page and a database, and a row page of it.
func exportItems() []map[string]any {
	item := func(position, parent int, kind, title, name string) map[string]any {
		return map[string]any{"position": position, "parentPosition": parent, "kind": kind, "title": title, "name": name}
	}
	folder := notesTitle + " 0a1b2c3d4e5f60718293a4b5c6d7e8f9"
	return []map[string]any{
		item(0, -1, "folder", exportName, exportName+".zip"),
		item(1, 0, "document", notesTitle, folder+".md"),
		item(2, 1, "document", plansTitle, folder+"/"+plansTitle+" 1b2c3d4e5f60718293a4b5c6d7e8f90a.md"),
		item(3, 1, "database", tasksTitle, folder+"/"+tasksTitle+" 2c3d4e5f60718293a4b5c6d7e8f90a1b.csv"),
		item(4, 3, "document", outlineTitle, folder+"/"+tasksTitle+"/"+outlineTitle+" 3d4e5f60718293a4b5c6d7e8f90a1b2c.md"),
	}
}

// exportDocuments are the batch's documents as the browser sends them, with
// the pages' and the file's IDs in their links.
func exportDocuments(pages map[int]string, fileID string) []map[string]any {
	notes := strings.Join([]string{
		"# Kept for the import walk",
		"",
		fmt.Sprintf("The plans are in [%s](leafen-page:%s), the work in a database.", plansTitle, pages[2]),
		"",
		fmt.Sprintf("[%s](leafen-subpage:%s)", plansTitle, pages[2]),
		"",
		fmt.Sprintf("![A small diagram](leafen-file:%s)", fileID),
		"",
		"![A map of the lake](leafen-file-missing:" + strings.ReplaceAll(missingFileName, " ", "%20") + ")",
		"",
		fmt.Sprintf("[%s](leafen-subpage:%s)", tasksTitle, pages[3]),
		"",
	}, "\n")
	tasks := strings.Join([]string{
		"Name,Done,Points,Due,Contact,Notes",
		fmt.Sprintf("%s,Yes,3,2026-11-02,ada@example.com,See [%s](leafen-page:%s)", outlineTitle, plansTitle, pages[2]),
		figuresTitle + ",No,5,2026-11-09,bo@example.com,",
		"",
	}, "\n")
	document := func(position int, format, content string) map[string]any {
		return map[string]any{"position": position, "format": format, "content": content}
	}
	// The picture the browser couldn't upload keeps its place, and the
	// document names it in its details.
	top := document(1, "markdown", notes)
	top["message"], top["details"] = "1 file it uses couldn't be imported: "+missingFileName, missingFileName
	return []map[string]any{
		top,
		document(2, "markdown", plansParagraph+"\n"),
		document(3, "csv", tasks),
		document(4, "markdown", outlineBody+"\n"),
	}
}

type exportJob struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	Phase          string `json:"phase"`
	ProcessedItems int    `json:"processedItems"`
	TotalItems     int    `json:"totalItems"`
	Duplicate      bool   `json:"duplicate"`
	ErrorCode      string `json:"errorCode"`
	ErrorDetail    string `json:"errorDetail"`
}

// sendExportBatch sends the batch under its request ID as the browser does
// — opens it, declares its items, sends the documents the server still
// lacks, at most upTo of them, and starts it once they are all in — and
// answers the job, the pages the server gave the items, by position, and
// how many documents it sent.
func sendExportBatch(t *testing.T, w *walk, requestID, fileID string, upTo int) (exportJob, map[int]string, int) {
	t.Helper()
	base := "/workspaces/" + w.workspaceID + "/imports/batches"
	var job exportJob
	api(t, w.server.origin, w.key, http.MethodPost, base, map[string]any{
		"requestId": requestID, "title": exportName + ".zip", "total": 4, "locale": "en",
	}, &job, http.StatusCreated, http.StatusOK)
	var declared struct {
		Items []struct {
			Position int    `json:"position"`
			PageID   string `json:"pageId"`
			State    string `json:"state"`
		} `json:"items"`
	}
	api(t, w.server.origin, w.key, http.MethodPost, base+"/"+job.ID+"/items",
		map[string]any{"items": exportItems()}, &declared, http.StatusOK, http.StatusCreated)
	pages, pending := map[int]string{}, map[int]bool{}
	for _, item := range declared.Items {
		pages[item.Position], pending[item.Position] = item.PageID, item.State == "pending"
	}
	documents := []map[string]any{}
	for _, document := range exportDocuments(pages, fileID) {
		if position := document["position"].(int); pending[position] && len(documents) < upTo {
			documents = append(documents, document)
		}
	}
	if len(documents) > 0 {
		api(t, w.server.origin, w.key, http.MethodPost, base+"/"+job.ID+"/documents",
			map[string]any{"documents": documents}, nil, http.StatusOK, http.StatusCreated)
	}
	if left := slices.ContainsFunc(exportDocuments(pages, fileID), func(document map[string]any) bool {
		return pending[document["position"].(int)] && !slices.ContainsFunc(documents, func(sent map[string]any) bool {
			return sent["position"] == document["position"]
		})
	}); !left {
		api(t, w.server.origin, w.key, http.MethodPost, base+"/"+job.ID+"/start", nil, nil, http.StatusOK, http.StatusAccepted)
	}
	return job, pages, len(documents)
}

// waitForExport waits until the import ends and answers it as it ended.
func waitForExport(t *testing.T, w *walk, jobID string) exportJob {
	t.Helper()
	var job exportJob
	importUntil(t, "the import's end", importWait, func() (bool, string) {
		api(t, w.server.origin, w.key, http.MethodGet, "/workspaces/"+w.workspaceID+"/imports/"+jobID, nil, &job, http.StatusOK)
		return job.Status != "queued" && job.Status != "running", fmt.Sprintf("%+v", job)
	})
	return job
}

// TestExportBatchImport sends the batch as a browser closed after two of
// its documents does, then all of it again, as the same ZIP chosen again
// does: only what the server lacks goes, into the same pages. It checks
// what the import made, and that the same batch once more makes nothing
// twice.
func TestExportBatchImport(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the import walk starts the server program; skipped with -short")
	}
	w := importHost(t)
	fileID := importUpload(t, w, "diagram.png", "image/png", tinyPNG(t))
	requestID := "export-batch-" + newID(t)
	cut, pages, _ := sendExportBatch(t, w, requestID, fileID, 2)
	job, pagesAgain, rest := sendExportBatch(t, w, requestID, fileID, len(exportItems()))
	if len(pages) != len(exportItems()) || job.ID != cut.ID || !job.Duplicate || !samePages(pages, pagesAgain) {
		t.Fatalf("the batch chosen again answered the job %+v with the pages %v, not %s with %v", job, pagesAgain, cut.ID, pages)
	}
	if rest != 2 {
		t.Fatalf("chosen again, the batch still lacked %d documents, not the 2 not sent", rest)
	}
	if done := waitForExport(t, w, job.ID); done.Status != "completed" || done.ProcessedItems != done.TotalItems || done.TotalItems != 4 {
		t.Fatalf("the import ended %+v", done)
	}
	before := importPages(t, w)
	t.Run("PageTree", func(t *testing.T) { checkExportTree(t, w, pages) })
	t.Run("MentionAndFile", func(t *testing.T) { checkExportPage(t, w, pages, fileID) })
	t.Run("DatabaseColumnsAndRows", func(t *testing.T) { checkExportDatabase(t, w, pages) })
	t.Run("FileThatDidntComeIn", func(t *testing.T) { checkExportMissingFile(t, w, pages) })
	t.Run("SameBatchAgain", func(t *testing.T) {
		again, pagesAgain, sent := sendExportBatch(t, w, requestID, fileID, len(exportItems()))
		if again.ID != job.ID || !again.Duplicate || !samePages(pages, pagesAgain) || sent != 0 {
			t.Fatalf("the same request again answered the job %+v with the pages %v and took %d documents, not %s with %v", again, pagesAgain, sent, job.ID, pages)
		}
		waitForExport(t, w, job.ID)
		after := importPages(t, w)
		for _, title := range []string{exportName, notesTitle, plansTitle, tasksTitle} {
			if got := len(importTitled(after, title)); got != 1 {
				t.Fatalf("after the same batch again there are %d pages %q", got, title)
			}
		}
		if len(after) != len(before) {
			t.Fatalf("the same batch again left %d pages, not the %d it made", len(after), len(before))
		}
		graph := importReadGraph(t, w, pages[3])
		if rows := importRows(t, w, pages[3], graph.DataSources[0].ID); len(rows) != 2 {
			t.Fatalf("after the same batch again the database has %d rows", len(rows))
		}
	})
}

func samePages(a, b map[int]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

// The ZIP's page holds the export's top page, which holds its sub-page and
// its database, each where the batch said.
func checkExportTree(t *testing.T, w *walk, pages map[int]string) {
	for position, want := range map[int]struct {
		title  string
		parent int
	}{0: {exportName, -1}, 1: {notesTitle, 0}, 2: {plansTitle, 1}, 3: {tasksTitle, 1}} {
		page := importPage(t, w, pages[position])
		if page.Title != want.title || (want.parent >= 0 && page.ParentID != pages[want.parent]) {
			t.Fatalf("item %d became the page %+v, not %q under item %d", position, page, want.title, want.parent)
		}
	}
}

// The top page's link is a mention of the sub-page, the sub-page and the
// database stand where their lines were, and the picture is the file
// uploaded first.
func checkExportPage(t *testing.T, w *walk, pages map[int]string, fileID string) {
	graph := importReadGraph(t, w, pages[1])
	uploaded := slices.DeleteFunc(graph.blocksOf("image"), func(block importBlock) bool { return importContent(block, "fileId") == "" })
	if len(uploaded) != 1 || importContent(uploaded[0], "fileId") != fileID {
		t.Fatalf("the top page's uploaded pictures are %+v, not the file %s\n%s", uploaded, fileID, graph.Raw)
	}
	held := []string{}
	for _, block := range graph.blocksOf("child_page") {
		held = append(held, importContent(block, "childPageId"))
	}
	if !slices.Equal(held, []string{pages[2], pages[3]}) {
		t.Fatalf("the top page holds the pages %v, not the sub-page and the database %v\n%s", held, []string{pages[2], pages[3]}, graph.Raw)
	}
	session := connectMCP(t, w.mcpURL, w.key)
	_, content := fetchPage(t, session, pages[1])
	if !importMentions(content, pages[2]) {
		t.Fatalf("the top page's text doesn't mention the sub-page %s:\n%s", pages[2], content)
	}
	if _, plans := fetchPage(t, session, pages[2]); !strings.Contains(plans, plansParagraph) {
		t.Fatalf("the sub-page's text is %q", plans)
	}
}

// The CSV's columns are typed by their values, its rows are there, a cell's
// link is a mention, and the row page's text is in its row.
func checkExportDatabase(t *testing.T, w *walk, pages map[int]string) {
	graph := importReadGraph(t, w, pages[3])
	if len(graph.DataSources) != 1 {
		t.Fatalf("the database's page holds %d data sources\n%s", len(graph.DataSources), graph.Raw)
	}
	types := map[string]string{}
	ids := map[string]string{}
	for _, property := range graph.Properties {
		types[property.Name], ids[property.Name] = property.Type, property.ID
	}
	for name, want := range map[string]string{
		"Name": "title", "Done": "checkbox", "Points": "number", "Due": "date", "Contact": "email", "Notes": "rich_text",
	} {
		if types[name] != want {
			t.Fatalf("the column %q became a %q property, not %q (all: %v)", name, types[name], want, types)
		}
	}
	rows := importRows(t, w, pages[3], graph.DataSources[0].ID)
	if len(rows) != 2 {
		t.Fatalf("the database has %d rows, not 2", len(rows))
	}
	byTitle := map[string]importRow{}
	for _, row := range rows {
		byTitle[strings.Trim(string(row.Values[ids["Name"]].Value), `"`)] = row
	}
	outline, found := byTitle[outlineTitle]
	if !found || string(outline.Values[ids["Done"]].Value) != "true" || string(outline.Values[ids["Points"]].Value) != "3" {
		t.Fatalf("the row %q holds %+v (rows: %v)", outlineTitle, outline, byTitle)
	}
	mentioned := false
	for _, span := range outline.Values[ids["Notes"]].Spans {
		mentioned = mentioned || span.PageID == pages[2]
	}
	if !mentioned {
		t.Fatalf("the row's Notes cell %+v doesn't mention the sub-page %s", outline.Values[ids["Notes"]], pages[2])
	}
	var rowPage struct {
		Body json.RawMessage `json:"body"`
	}
	api(t, w.server.origin, w.key, http.MethodGet, "/database-rows/"+outline.ID+"/page", nil, &rowPage, http.StatusOK)
	if !strings.Contains(string(rowPage.Body), "outline goes first") {
		t.Fatalf("the row's page holds %s, not the row page's text", rowPage.Body)
	}
}

// tinyPNG is a picture made here: four pixels.
func tinyPNG(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.Set(0, 0, color.RGBA{R: 200, A: 255})
	picture.Set(1, 1, color.RGBA{B: 200, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// The picture the browser couldn't upload keeps an empty place on its page,
// named, and the import's log page says it didn't come in and where.
func checkExportMissingFile(t *testing.T, w *walk, pages map[int]string) {
	places := slices.DeleteFunc(importReadGraph(t, w, pages[1]).blocksOf("image"), func(block importBlock) bool {
		return importContent(block, "fileId") != "" || importContent(block, "name") != missingFileName
	})
	if len(places) != 1 {
		t.Fatalf("the top page has %d empty places named %q", len(places), missingFileName)
	}
	logs := slices.DeleteFunc(importPages(t, w), func(page importPageRead) bool {
		return !strings.HasPrefix(page.Title, "Zip Import - "+exportName)
	})
	if len(logs) != 1 {
		t.Fatalf("the import left %d log pages", len(logs))
	}
	_, log := fetchPage(t, connectMCP(t, w.mcpURL, w.key), logs[0].ID)
	if !strings.Contains(log, "Files that didn’t come in: 1") || !strings.Contains(log, missingFileName) || !importMentions(log, pages[1]) {
		t.Fatalf("the import's log page doesn't say the picture didn't come in on the top page:\n%s", log)
	}
}
