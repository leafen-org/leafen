package smoke

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestNotionAPIImport moves the made-up Notion workspace (fakeNotion) into
// Leafen as the import screen and an agent do — a connection with the
// token, a migration of its top page scanned, its plan run as drafted — and
// checks what came: the page tree, the databases with their properties and
// rows, the relation between them, the picture copied and the mention. A
// picture Notion no longer gives is reported, with its page, to copy again;
// the sub-pages the connection wasn't given are said, with where they stood
// and their addresses, and aren't counted as moved; the lists came two items
// a page and Notion asked once to wait, and the run said how far it got while
// it ran. A second run reads Notion again and makes nothing twice, and once
// the connection is given them, they come where they stood.
func TestNotionAPIImport(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the import walk starts the server program; skipped with -short")
	}
	fake := startFakeNotion(t)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("what the import asked Notion:\n%s", strings.Join(fake.questions(), "\n"))
		}
	})
	// The server reads Notion's API at the made-up one's address.
	w := importHost(t, "LEAFEN_NOTION_API_BASE_URL="+fake.origin)
	base := "/workspaces/" + w.workspaceID
	var connection struct {
		ID string `json:"id"`
	}
	api(t, w.server.origin, w.key, http.MethodPost, base+"/notion-import/connections", map[string]any{
		"requestId": "notion-connection-" + newID(t), "token": fakeNotionToken, "label": "Import walk",
	}, &connection, http.StatusCreated, http.StatusOK)
	var migration notionRun
	api(t, w.server.origin, w.key, http.MethodPost, base+"/notion-migrations", map[string]any{
		"connectionId": connection.ID, "roots": []any{map[string]any{"id": handbookID, "title": handbookTitle, "kind": "page"}},
	}, &migration, http.StatusCreated, http.StatusOK)

	first := runNotionMigration(t, w, migration.ID)
	if first.RunState != "done" {
		t.Fatalf("the run ended %q: %+v", first.RunState, first)
	}
	t.Run("ProgressWhileRunning", func(t *testing.T) {
		reading := slices.ContainsFunc(first.seen, func(said notionProgress) bool { return said.Reading })
		backwards := false
		for index := 1; index < len(first.seen); index++ {
			backwards = backwards || first.seen[index].Processed < first.seen[index-1].Processed
		}
		if len(first.seen) == 0 || !reading || backwards {
			t.Fatalf("while it ran, the import said %+v", first.seen)
		}
		var job struct {
			ProcessedItems int `json:"processedItems"`
			TotalItems     int `json:"totalItems"`
		}
		api(t, w.server.origin, w.key, http.MethodGet, base+"/notion-import/jobs/"+first.ImportJobID, nil, &job, http.StatusOK)
		if job.TotalItems == 0 || job.ProcessedItems != job.TotalItems {
			t.Fatalf("the finished import says %d of %d", job.ProcessedItems, job.TotalItems)
		}
		if tally := first.RunReport.Tally; tally == nil || tally.Made.Pages != 2 || tally.Made.Databases != 2 || tally.Made.Rows != 5 {
			t.Fatalf("the run says it made %+v, not the 2 pages, 2 databases and 5 rows", tally)
		}
	})
	t.Run("ListsPagedAndWaitedOut", func(t *testing.T) {
		asked := fake.questions()
		paged := slices.Contains(asked, "GET /v1/blocks/"+handbookID+"/children from 2")
		waited := slices.IndexFunc(asked, func(line string) bool { return strings.HasSuffix(line, "(asked to wait)") })
		// The query Notion asked to wait was asked again, and its rows read
		// on past the first two.
		again := waited >= 0 && slices.ContainsFunc(asked[waited+1:], func(line string) bool {
			return line == strings.TrimSuffix(asked[waited], " (asked to wait)")
		})
		rowsPaged := slices.ContainsFunc(asked, func(line string) bool {
			return line == "POST /v1/data_sources/"+tasksDSID+"/query from 2" || line == "POST /v1/databases/"+tasksDBID+"/query from 2"
		})
		if !paged || !again || !rowsPaged {
			t.Fatalf("blocks paged %t, asked to wait and asked again %t, rows paged %t", paged, again, rowsPaged)
		}
	})
	pages := importPages(t, w)
	top := importTitled(pages, handbookTitle)
	t.Run("PageTree", func(t *testing.T) {
		plans := importTitled(pages, plansTitle)
		if len(top) != 1 || len(plans) != 1 || plans[0].ParentID != top[0].ID {
			t.Fatalf("the top page came %d times and its sub-page %d times (%+v)", len(top), len(plans), plans)
		}
		session := connectMCP(t, w.mcpURL, w.key)
		_, content := fetchPage(t, session, top[0].ID)
		if !importMentions(content, plans[0].ID) {
			t.Fatalf("the top page's text doesn't mention its sub-page %s:\n%s", plans[0].ID, content)
		}
		if _, text := fetchPage(t, session, plans[0].ID); !strings.Contains(text, plansText) {
			t.Fatalf("the sub-page's text is %q", text)
		}
		// A mention in a table's cell comes as one in a line does.
		cells, err := json.Marshal(importReadGraph(t, w, plans[0].ID).blocksOf("table_row"))
		if err != nil || !strings.Contains(string(cells), `"pageId":"`+top[0].ID+`"`) {
			t.Fatalf("the table's cell doesn't mention the top page %s: %s (%v)", top[0].ID, cells, err)
		}
		graph := importReadGraph(t, w, top[0].ID)
		copied := slices.DeleteFunc(graph.blocksOf("image"), func(block importBlock) bool { return importContent(block, "fileId") == "" })
		if len(copied) != 1 {
			t.Fatalf("the picture wasn't copied into Leafen:\n%s", graph.Raw)
		}
	})
	t.Run("DatabasesAndRelation", func(t *testing.T) { checkNotionDatabases(t, w, top[0].ID) })
	// The sub-page the connection wasn't given keeps its place and title and
	// says why it is empty; one Notion didn't even list has a line where it
	// stood. The import says both on the page that holds them, with their
	// addresses, never that nothing differs, and goes on.
	t.Run("PageWithoutAccessReported", func(t *testing.T) {
		locked := importTitled(pages, lockedTitle)
		if len(locked) != 1 || locked[0].ParentID != top[0].ID {
			t.Fatalf("the sub-page the connection wasn't given is %+v", locked)
		}
		if lines := notGivenLines(t, w, locked[0].ID, lockedID); len(lines) != 1 || len(importReadGraph(t, w, locked[0].ID).Blocks) != 1 {
			t.Fatalf("the sub-page the connection wasn't given says %q, not the one line saying why it is empty", lines)
		}
		if lines := notGivenLines(t, w, top[0].ID, absentID); len(lines) != 1 || len(importTitled(pages, absentTitle)) != 0 {
			t.Fatalf("the sub-page Notion left out has %d lines where it stood", len(lines))
		}
		if verify := first.RunReport.Verify; verify == nil || verify.NotGiven != 2 {
			t.Fatalf("the check against Notion says %+v, not the two pages it wasn't given", verify)
		}
		_, report := fetchPage(t, connectMCP(t, w.mcpURL, w.key), first.RunReport.ReportPageID)
		for _, id := range []string{lockedID, absentID} {
			if !strings.Contains(report, strings.ReplaceAll(id, "-", "")) {
				t.Fatalf("the report page doesn't give the address of %s:\n%s", id, report)
			}
		}
		var issues struct {
			Items []struct {
				PageID    string `json:"pageId"`
				BlockType string `json:"blockType"`
				Count     int    `json:"count"`
			} `json:"items"`
		}
		api(t, w.server.origin, w.key, http.MethodGet, base+"/notion-import/jobs/"+first.ImportJobID+"/block-issues", nil, &issues, http.StatusOK)
		said := 0
		for _, item := range issues.Items {
			if item.PageID != top[0].ID && item.PageID != locked[0].ID {
				t.Fatalf("the import's report says %+v, not only the two sub-pages it wasn't given", issues.Items)
			}
			said += item.Count
		}
		if said != 2 {
			t.Fatalf("the import's report says %+v, not the two sub-pages it wasn't given", issues.Items)
		}
	})
	// The picture whose file Notion no longer gives: the run says one file
	// wasn't copied, its outcome names the page it was on, to copy again, and
	// the report page lists it with that page.
	t.Run("FileNotCopiedReported", func(t *testing.T) {
		var run struct {
			FilesNotCopied int `json:"filesNotCopied"`
			RunReport      struct {
				ReportPageID string `json:"reportPageId"`
			} `json:"runReport"`
		}
		api(t, w.server.origin, w.key, http.MethodGet, base+"/notion-migrations/"+migration.ID, nil, &run, http.StatusOK)
		var outcomes struct {
			Items []struct {
				Status string `json:"status"`
				PageID string `json:"pageId"`
			} `json:"items"`
		}
		api(t, w.server.origin, w.key, http.MethodGet, base+"/notion-import/jobs/"+first.ImportJobID+"/file-outcomes", nil, &outcomes, http.StatusOK)
		omitted := slices.DeleteFunc(outcomes.Items, func(item struct {
			Status string `json:"status"`
			PageID string `json:"pageId"`
		}) bool {
			return item.Status != "omitted"
		})
		if run.FilesNotCopied != 1 || len(omitted) != 1 || omitted[0].PageID != top[0].ID || run.RunReport.ReportPageID == "" {
			t.Fatalf("the run says %d files weren't copied, its outcomes %+v, its report %q", run.FilesNotCopied, outcomes.Items, run.RunReport.ReportPageID)
		}
		_, report := fetchPage(t, connectMCP(t, w.mcpURL, w.key), run.RunReport.ReportPageID)
		found := slices.ContainsFunc(strings.Split(report, "\n"), func(line string) bool {
			return strings.Contains(line, lostPictureName) && importMentions(line, top[0].ID)
		})
		if !found {
			t.Fatalf("the report page doesn't name %s on the top page:\n%s", lostPictureName, report)
		}
		if places := lostPicturePlaces(t, w, top[0].ID); len(places) != 1 || importContent(places[0], "fileId") != "" {
			t.Fatalf("the lost picture's place on the top page is %+v, not one empty block named %s", places, lostPictureName)
		}
	})
	latest := notionRun{}
	t.Run("RunAgainMakesNothingTwice", func(t *testing.T) {
		again := runNotionMigration(t, w, migration.ID)
		if again.RunState != "done" {
			t.Fatalf("the second run ended %q: %+v", again.RunState, again)
		}
		if tally := again.RunReport.Tally; tally == nil || tally.Made.Pages != 0 || tally.Made.Databases != 0 || tally.Made.Rows != 0 {
			t.Fatalf("the second run says it made %+v", tally)
		}
		after := importPages(t, w)
		if len(after) != len(pages) || len(importTitled(after, handbookTitle)) != 1 || len(importTitled(after, plansTitle)) != 1 {
			t.Fatalf("after the second run there are %d pages, not %d", len(after), len(pages))
		}
		graph := importReadGraph(t, w, top[0].ID)
		for _, source := range graph.DataSources {
			want := map[string]int{tasksTitle: 3, "Projects": 2}[source.Title]
			if rows := importRows(t, w, top[0].ID, source.ID); len(rows) != want {
				t.Fatalf("the database %q has %d rows after the second run, not %d", source.Title, len(rows), want)
			}
		}
		// The picture still lost keeps its one empty place, and neither run's
		// check against Notion counts it as a difference.
		if places := lostPicturePlaces(t, w, top[0].ID); len(places) != 1 || importContent(places[0], "fileId") != "" {
			t.Fatalf("after the second run the lost picture's places are %+v", places)
		}
		for _, run := range []notionRun{first, again} {
			if verify := run.RunReport.Verify; verify == nil || verify.RemainingTotal != 0 {
				t.Fatalf("a run's check against Notion found differences: %+v", verify)
			}
		}
		latest = again
	})
	// Once Notion gives the file again, "copy again" puts it in its place.
	t.Run("CopyAgainFillsThePlace", func(t *testing.T) {
		if latest.ImportJobID == "" {
			t.Skip("the second run didn't end")
		}
		fake.giveLostPicture()
		var outcome struct {
			Status string `json:"status"`
			FileID string `json:"fileId"`
		}
		api(t, w.server.origin, w.key, http.MethodPost, base+"/notion-import/jobs/"+latest.ImportJobID+"/file-outcomes/"+lostPictureID+"/retry",
			nil, &outcome, http.StatusOK)
		places := lostPicturePlaces(t, w, top[0].ID)
		if outcome.Status != "copied" || len(places) != 1 || importContent(places[0], "fileId") != outcome.FileID {
			t.Fatalf("copy again answered %+v and left the places %+v", outcome, places)
		}
		var run struct {
			FilesNotCopied int `json:"filesNotCopied"`
		}
		api(t, w.server.origin, w.key, http.MethodGet, base+"/notion-migrations/"+migration.ID, nil, &run, http.StatusOK)
		if run.FilesNotCopied != 0 {
			t.Fatalf("after copy again the migration says %d files weren't copied", run.FilesNotCopied)
		}
	})
	// Once the connection is given the two pages, the next run brings them
	// where they stood, in place of the lines that said why they were gone.
	t.Run("GivenLaterComesWhereItStood", func(t *testing.T) {
		fake.open()
		opened := runNotionMigration(t, w, migration.ID)
		if tally := opened.RunReport.Tally; opened.RunState != "done" || tally == nil || tally.Made.Pages < 1 {
			t.Fatalf("the run after the pages were given ended %q and made %+v", opened.RunState, tally)
		}
		if verify := opened.RunReport.Verify; verify == nil || verify.NotGiven != 0 || verify.RemainingTotal != 0 {
			t.Fatalf("the check against Notion still says %+v", verify)
		}
		after := importPages(t, w)
		locked, absent := importTitled(after, lockedTitle), importTitled(after, absentTitle)
		if len(locked) != 1 || len(absent) != 1 || absent[0].ParentID != top[0].ID {
			t.Fatalf("after they were given, the locked page is there %d times and the absent one %+v", len(locked), absent)
		}
		_, text := fetchPage(t, connectMCP(t, w.mcpURL, w.key), locked[0].ID)
		if !strings.Contains(text, lockedText) || len(importReadGraph(t, w, locked[0].ID).Blocks) != 1 {
			t.Fatalf("the locked page says %q, not its own text alone", text)
		}
		if lines := notGivenLines(t, w, top[0].ID, absentID); len(lines) != 0 {
			t.Fatalf("the line saying the absent page was gone is still there: %q", lines)
		}
	})
}

// notGivenLines are the lines of the page's text that give the address of
// what Notion didn't give.
func notGivenLines(t *testing.T, w *walk, pageID, notionID string) []string {
	t.Helper()
	_, text := fetchPage(t, connectMCP(t, w.mcpURL, w.key), pageID)
	return slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool {
		return !strings.Contains(line, strings.ReplaceAll(notionID, "-", ""))
	})
}

// lostPicturePlaces are the image blocks on the page named after the
// picture whose file Notion no longer gave.
func lostPicturePlaces(t *testing.T, w *walk, pageID string) []importBlock {
	t.Helper()
	return slices.DeleteFunc(importReadGraph(t, w, pageID).blocksOf("image"), func(block importBlock) bool {
		return importContent(block, "name") != lostPictureName
	})
}

// notionRun is a migration as its run ended, and what the walk saw of it
// while it ran.
type notionRun struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	RunState    string `json:"runState"`
	ImportJobID string `json:"importJobId"`
	ErrorCode   string `json:"errorCode"`
	RunReport   struct {
		ReportPageID string `json:"reportPageId"`
		Verify       *struct {
			RemainingTotal int `json:"remainingTotal"`
			NotGiven       int `json:"notGiven"`
		} `json:"verify"`
		Tally *struct {
			Made, Changed, Kept struct {
				Pages     int `json:"pages"`
				Databases int `json:"databases"`
				Rows      int `json:"rows"`
			}
		} `json:"tally"`
	} `json:"runReport"`
	// What the import said of itself while it ran: done of all, and
	// whether it said how far its reading got.
	seen []notionProgress
}

type notionProgress struct {
	Processed, Total int
	Reading          bool
}

// runNotionMigration scans the migration, runs its plan as drafted, and
// follows the run to its end, as the import screen does.
func runNotionMigration(t *testing.T, w *walk, migrationID string) notionRun {
	t.Helper()
	path := "/workspaces/" + w.workspaceID + "/notion-migrations/" + migrationID
	var run notionRun
	importUntil(t, "the scan's end", importWait, func() (bool, string) {
		api(t, w.server.origin, w.key, http.MethodPost, path+"/scan", map[string]any{}, &run, http.StatusOK, http.StatusAccepted)
		return run.Status != "scanning", fmt.Sprintf("%+v", run)
	})
	if run.Status != "scanned" {
		t.Fatalf("the scan ended %q (%s)", run.Status, run.ErrorCode)
	}
	// The draft is saved as the plan first, as the screen's yes does; run
	// again, the plan saved before runs.
	var plan struct {
		Revision int             `json:"revision"`
		Plan     json.RawMessage `json:"plan"`
		Draft    json.RawMessage `json:"draft"`
		Check    *struct {
			OK       bool            `json:"ok"`
			Problems json.RawMessage `json:"problems"`
		} `json:"check"`
	}
	api(t, w.server.origin, w.key, http.MethodGet, path+"/plan", nil, &plan, http.StatusOK)
	if len(plan.Plan) == 0 || string(plan.Plan) == "null" {
		api(t, w.server.origin, w.key, http.MethodPut, path+"/plan", map[string]any{
			"baseRevision": plan.Revision, "plan": plan.Draft,
		}, &plan, http.StatusOK)
		if plan.Check == nil || !plan.Check.OK {
			t.Fatalf("the drafted plan didn't pass its check: %s", plan.Check.Problems)
		}
	}
	api(t, w.server.origin, w.key, http.MethodPost, path+"/run", map[string]any{
		"requestId": "notion-run-" + newID(t), "planRevision": plan.Revision,
	}, &run, http.StatusOK, http.StatusAccepted, http.StatusCreated)
	importUntil(t, "the run's end", importWait, func() (bool, string) {
		// A count that is none isn't in the answer, so each is read afresh.
		run = notionRun{seen: run.seen}
		api(t, w.server.origin, w.key, http.MethodGet, path, nil, &run, http.StatusOK)
		if run.RunState == "running" && run.ImportJobID != "" {
			var job struct {
				ProcessedItems int `json:"processedItems"`
				TotalItems     int `json:"totalItems"`
				Progress       *struct {
					ReadPages int `json:"readPages"`
					ReadRows  int `json:"readRows"`
				} `json:"progress"`
			}
			api(t, w.server.origin, w.key, http.MethodGet, "/workspaces/"+w.workspaceID+"/notion-import/jobs/"+run.ImportJobID, nil, &job, http.StatusOK)
			run.seen = append(run.seen, notionProgress{
				Processed: job.ProcessedItems, Total: job.TotalItems,
				Reading: job.Progress != nil && (job.Progress.ReadPages > 0 || job.Progress.ReadRows > 0),
			})
		}
		return run.RunState != "running" && run.RunState != "", fmt.Sprintf("%+v", run)
	})
	return run
}

// The tasks and the projects came as databases on the top page, the tasks'
// properties with their types, its rows with their values, each task
// related to its project, and a task's page with its text.
func checkNotionDatabases(t *testing.T, w *walk, topID string) {
	graph := importReadGraph(t, w, topID)
	sources := map[string]string{}
	for _, source := range graph.DataSources {
		sources[source.Title] = source.ID
	}
	if sources[tasksTitle] == "" || sources["Projects"] == "" {
		t.Fatalf("the top page holds the databases %v\n%s", sources, graph.Raw)
	}
	types, ids := map[string]string{}, map[string]string{}
	for _, property := range graph.Properties {
		if property.DataSourceID == sources[tasksTitle] {
			types[property.Name], ids[property.Name] = property.Type, property.ID
		}
	}
	for name, want := range map[string]string{"Name": "title", "Done": "checkbox", "Points": "number", "Stage": "select", "Project": "relation"} {
		if types[name] != want {
			t.Fatalf("the tasks' %q is a %q property, not %q (all: %v)", name, types[name], want, types)
		}
	}
	projects := map[string]string{}
	for _, row := range importRows(t, w, topID, sources["Projects"]) {
		for _, value := range row.Values {
			if value.Type == "title" {
				projects[row.ID] = strings.Trim(string(value.Value), `"`)
			}
		}
	}
	rows := importRows(t, w, topID, sources[tasksTitle])
	if len(rows) != 3 || len(projects) != 2 {
		t.Fatalf("the tasks have %d rows and the projects %d", len(rows), len(projects))
	}
	for _, row := range rows {
		title := strings.Trim(string(row.Values[ids["Name"]].Value), `"`)
		if title != outlineTitle {
			continue
		}
		related := string(row.Values[ids["Project"]].Value)
		alpha := ""
		for id, name := range projects {
			if name == "Alpha" {
				alpha = id
			}
		}
		if alpha == "" {
			t.Fatalf("no project is Alpha: %v", projects)
		}
		if string(row.Values[ids["Done"]].Value) != "true" || string(row.Values[ids["Points"]].Value) != "3" || !strings.Contains(related, alpha) {
			t.Fatalf("the task %q holds %+v; Alpha is %s", title, row.Values, alpha)
		}
		var rowPage struct {
			Body json.RawMessage `json:"body"`
		}
		api(t, w.server.origin, w.key, http.MethodGet, "/database-rows/"+row.ID+"/page", nil, &rowPage, http.StatusOK)
		if !strings.Contains(string(rowPage.Body), outlineRowText) {
			t.Fatalf("the task's page holds %s, not its text in Notion", rowPage.Body)
		}
		return
	}
	t.Fatalf("no task is %q", outlineTitle)
}
