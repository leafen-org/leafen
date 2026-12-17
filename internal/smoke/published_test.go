package smoke

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestPublishedDataCarriesOver holds Leafen to its promise that data carries
// over across updates. Each folder under testdata/published is a data folder
// a published version made, with the core path's data in it (made.json says
// how; TestMakePublishedFolder makes one as each version comes out). This
// build opens a copy of each as an update does: it brings the data up to its
// own schema as it starts, keeping the data from before beside it, and then
// reads all of it as the published version wrote it — the first
// administrator, the agent's key, the page with its paragraph, the database
// with its row — takes a new page, and does the same on its second start,
// with nothing more to bring up.
func TestPublishedDataCarriesOver(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	made, err := filepath.Glob(filepath.Join("testdata", "published", "*", "made.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(made) < 2 {
		t.Fatalf("testdata/published holds %d published versions' folders, not each of 0.1.0 and 0.2.0 and later", len(made))
	}
	program := program(t)
	for _, path := range made {
		var folder publishedFolder
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &folder); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		// Each version's folder on its own copy and ports, so they run side
		// by side.
		t.Run(folder.Version, func(t *testing.T) {
			t.Parallel()
			port, door := ports(t)
			u := &update{folder: folder, program: program, port: port, door: door, dir: filepath.Join(t.TempDir(), "data")}
			if err := unpackFolder(filepath.Join(filepath.Dir(path), "data.tar.gz"), u.dir); err != nil {
				t.Fatal(err)
			}
			u.firstStart(t)
			u.secondStart(t)
		})
	}
}

// update is one published version's folder opened by this build.
type update struct {
	folder           publishedFolder
	program, dir     string
	port, door       int
	key, writtenPage string
}

const writtenAfterUpdate = "Written after the update"

// The first start brings the data up, keeping the data from before, and
// reads it as the published version wrote it; the folder then takes a new
// page, and the doctor finds it sound.
func (u *update) firstStart(t *testing.T) {
	s := serve(t, t, u.program, u.dir, u.port, u.door)
	start := startLine(t, s)
	if start.schema < u.folder.Schema {
		t.Fatalf("this build's data schema %d is before the published %s's (%d)", start.schema, u.folder.Version, u.folder.Schema)
	}
	if start.previous != u.folder.Build {
		t.Fatalf("the start didn't say the folder ran %s before: %s", u.folder.Build, start.text)
	}
	if start.schema == u.folder.Schema {
		if start.movedFrom != 0 {
			t.Fatalf("the start brought up a folder already at its schema: %s", start.text)
		}
	} else {
		u.keptFromBefore(t, start)
	}
	u.key = u.agentKey(t)
	u.readsAsWritten(t, s)
	var made pageAnswer
	api(t, s.origin, u.key, http.MethodPost, "/pages", map[string]any{
		"requestId": "after-update-" + newID(t), "workspaceId": u.folder.WorkspaceID, "title": writtenAfterUpdate,
	}, &made, http.StatusCreated, http.StatusOK)
	if made.Page.ID == "" || made.Page.Title != writtenAfterUpdate {
		t.Fatalf("POST /pages after the update answered %+v", made)
	}
	u.writtenPage = made.Page.ID
	s.stop()
	var doctor struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	leafenJSON(t, u.program, u.dir, u.door, &doctor, "doctor")
	if doctor.Status != "ok" {
		t.Fatalf("the doctor found the updated folder %q: %s", doctor.Status, doctor.Reason)
	}
}

// The second start has nothing to bring up and reads the same, the page
// written after the update with it.
func (u *update) secondStart(t *testing.T) {
	s := serve(t, t, u.program, u.dir, u.port, u.door)
	if start := startLine(t, s); start.movedFrom != 0 || start.previous != "" {
		t.Fatalf("the second start brought the data up again, or named another build: %s", start.text)
	}
	u.readsAsWritten(t, s)
	var page struct {
		Title string `json:"title"`
	}
	api(t, s.origin, u.key, http.MethodGet, "/pages/"+u.writtenPage, nil, &page, http.StatusOK)
	if page.Title != writtenAfterUpdate {
		t.Fatalf("the page written after the update has the title %q", page.Title)
	}
	s.stop()
}

// keptFromBefore checks the copy of the data from before the update, which
// the start names, and its receipt beside it.
func (u *update) keptFromBefore(t *testing.T, start startSaid) {
	if start.movedFrom != u.folder.Schema {
		t.Fatalf("the start didn't bring the data up from schema %d: %s", u.folder.Schema, start.text)
	}
	name := fmt.Sprintf("leafen_pre_migration_v%03d_to_v%03d", u.folder.Schema, start.schema)
	kept := filepath.Join(u.dir, "backups", "migrations", name)
	if !strings.Contains(start.text, "(the data from before is kept in ") || !strings.Contains(start.text, name+")") {
		t.Fatalf("the start didn't name the copy of the data from before (%s): %s", name, start.text)
	}
	if _, err := os.Stat(filepath.Join(kept, "data.db")); err != nil {
		t.Fatalf("the copy of the data from before has no database: %v", err)
	}
	var receipt struct {
		Status      string `json:"status"`
		FromVersion int    `json:"fromVersion"`
		ToVersion   int    `json:"toVersion"`
	}
	raw, err := os.ReadFile(kept + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "created" || receipt.FromVersion != u.folder.Schema || receipt.ToVersion != start.schema {
		t.Fatalf("the copy's receipt says %+v", receipt)
	}
}

// agentKey is the key the agent was given in the published version, while
// it lasts; after its year, the agent connects again on its person's yes.
func (u *update) agentKey(t *testing.T) string {
	ends, err := time.Parse(time.DateOnly, u.folder.KeyEndsAt)
	if err != nil {
		t.Fatalf("made.json's keyEndsAt: %v", err)
	}
	if time.Now().Before(ends) {
		return u.folder.AgentKey
	}
	t.Logf("the agent's key from %s ended on %s; checking the data with a new connection", u.folder.MadeAt, u.folder.KeyEndsAt)
	var connected struct {
		Key string `json:"key"`
	}
	leafenJSON(t, u.program, u.dir, u.door, &connected, "connect", "--name", agentName+" after the update", "--approved", "--json")
	if connected.Key == "" {
		t.Fatal("connect --approved gave no key")
	}
	return connected.Key
}

// readsAsWritten reads the folder's data as the published version wrote it.
func (u *update) readsAsWritten(t *testing.T, s *server) {
	var status setupStatus
	leafenJSON(t, u.program, u.dir, u.door, &status, "setup", "status", "--json")
	if !status.Facts.Configured || status.Facts.Administrator != personName || status.Facts.Language != "en" {
		t.Fatalf("setup status answered %+v", status)
	}
	var page struct {
		Title string `json:"title"`
	}
	api(t, s.origin, u.key, http.MethodGet, "/pages/"+u.folder.PageID, nil, &page, http.StatusOK)
	if page.Title != pageTitle {
		t.Fatalf("the page's title is %q", page.Title)
	}
	if types := graphBlockTypes(t, s.origin, u.key, u.folder.PageID); !slices.Contains(types, "paragraph") ||
		!slices.Contains(types, "inline_database") {
		t.Fatalf("the page's content graph holds the blocks %q", types)
	}
	if title, content := fetchPage(t, connectMCP(t, s.origin+mcpPath, u.key), u.folder.PageID); title != pageTitle ||
		!strings.Contains(content, paragraphText) {
		t.Fatalf("leafen_fetch answered the title %q and the content %q", title, content)
	}
	w := &walk{key: u.key, pageID: u.folder.PageID, sourceID: u.folder.DataSourceID, titleID: u.folder.TitlePropertyID}
	if titles := w.rowTitles(t, s.origin); !slices.Equal(titles, []string{rowTitle}) {
		t.Fatalf("the database's query answered the rows %q", titles)
	}
}

// startSaid is the line the server prints as it starts (leafen: build …):
// its build and data schema, whether the folder was new or brought up from an
// earlier schema, and the build it ran before.
type startSaid struct {
	text, build, previous string
	schema, movedFrom     int
	fresh                 bool
}

func (s startSaid) version() string {
	version, _, _ := strings.Cut(s.build, "+")
	return version
}

var (
	startPattern    = regexp.MustCompile(`leafen: build (\S+), data schema (\d+)[^\n]*`)
	movedPattern    = regexp.MustCompile(`, brought up from schema (\d+) as it started`)
	previousPattern = regexp.MustCompile(`; it ran (\S+) before`)
)

// startLine reads the start's line from the server's log, which it prints
// as it starts serving.
func startLine(t *testing.T, s *server) startSaid {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		raw, err := os.ReadFile(s.log)
		if err != nil {
			t.Fatal(err)
		}
		if match := startPattern.FindStringSubmatch(string(raw)); match != nil {
			said := startSaid{text: match[0], build: match[1], fresh: strings.Contains(match[0], ", a new data folder")}
			said.schema, _ = strconv.Atoi(match[2])
			if moved := movedPattern.FindStringSubmatch(match[0]); moved != nil {
				said.movedFrom, _ = strconv.Atoi(moved[1])
			}
			if previous := previousPattern.FindStringSubmatch(match[0]); previous != nil {
				said.previous = previous[1]
			}
			return said
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server's log has no start line (leafen: build …) after %s", 30*time.Second)
		}
		time.Sleep(250 * time.Millisecond)
	}
}
