package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A window of a job's work that ends the server — the system ends it past
// the memory its container allows — leaves the job as it stood before the
// window, and the next start runs the same window again: a server its
// platform starts again would end at the same place at every start, the
// job never done and everyone on the server cut off each time (2026-12-21:
// a moved workspace's 10,000-paragraph page in a 512 MiB container). So
// each window leaves a mark in the data folder's diagnostics while it runs,
// taken away as it ends, however it ends; a mark found at a start is a
// window the server ended in. A job whose window ended the server
// durableJobWindowStops times at the same place — none of its windows kept
// since — doesn't run it again, and its kind doesn't try it again after a
// rest either, as a page copy, a block move, a page's workspace move or a
// wiki change does a failed window, its count begun anew there: its
// attempts are spent, so it fails, a kind that undoes what it began undoing
// it now, and says that the server stopped there (errorCodeJobServerStopped),
// which a server given more memory gets past. A background runner's item —
// a page's search entry, its reminders, the merge of its saved changes —
// has a window of the same marks (runner_item_window_marks.go).

const (
	durableJobWindowStops     = 3
	errorCodeJobServerStopped = "LEAFEN_JOB_SERVER_STOPPED"
	durableJobWindowsStoreKey = "leafenJobWindowMarks"
)

var errDurableJobWindowStoppedServer = errors.New(errorCodeJobServerStopped)

var durableJobWindowMarkID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// durableJobWindowMarks are the marks of the windows under way, and those a
// start found: the windows the server ended in.
type durableJobWindowMarks struct {
	folder string
	mu     sync.Mutex
	ended  map[string]durableJobWindowMark
	// letGo are the items held whose hold the start let go of, made again
	// once by their runners (runner_item_window_marks.go).
	letGo     []string
	againOnce sync.Once
}

// durableJobWindowMark is a window's place in its job — how its job stood
// when it began — and how many times running it ended the server before.
// An item's keeps its size in place of its place, the memory the server
// planned for as it ran, and, held, the reference its hold was logged under
// (runner_item_window_marks.go).
type durableJobWindowMark struct {
	Place     string `json:"place"`
	Ends      int    `json:"ends"`
	Size      int64  `json:"size,omitempty"`
	Memory    int64  `json:"memory,omitempty"`
	Held      bool   `json:"held,omitempty"`
	Asked     bool   `json:"asked,omitempty"`
	Reference string `json:"reference,omitempty"`
}

// serverWindowMarks are the server's marks, read as it starts and then kept:
// the job runner's windows and the background runners' items' alike.
func serverWindowMarks(app core.App) *durableJobWindowMarks {
	marks := app.Store().GetOrSet(durableJobWindowsStoreKey, func() any { return readDurableJobWindowMarks(app) }).(*durableJobWindowMarks)
	marks.queueLetGoAgain(app)
	return marks
}

// readDurableJobWindowMarks takes up the marks a server that ended left in
// the data folder, each one more end of its window; an item's held mark
// stays where it is, as its hold does.
func readDurableJobWindowMarks(app core.App) *durableJobWindowMarks {
	marks := &durableJobWindowMarks{
		folder: filepath.Join(app.DataDir(), ".diagnostics", "job-windows"), ended: map[string]durableJobWindowMark{},
	}
	entries, err := os.ReadDir(marks.folder)
	if err != nil {
		return marks
	}
	for _, entry := range entries {
		path := filepath.Join(marks.folder, entry.Name())
		key := entry.Name()[:len(entry.Name())-len(filepath.Ext(entry.Name()))]
		content, readErr := os.ReadFile(path)
		mark := durableJobWindowMark{}
		item := runnerItemWindowKey.MatchString(key)
		if readErr != nil || json.Unmarshal(content, &mark) != nil || !item && !durableJobWindowMarkID.MatchString(key) {
			_ = os.Remove(path)
			continue
		}
		if item {
			marks.takeItemMark(app, key, mark)
			continue
		}
		_ = os.Remove(path)
		mark.Ends++
		marks.ended[key] = mark
		app.Logger().Warn("the server ended during a job's window", "jobId", key, "times", mark.Ends)
	}
	return marks
}

// write leaves a window's mark under key, and gives what takes it away; a
// mark that can't be left lets the window run unmarked.
func (marks *durableJobWindowMarks) write(key string, mark durableJobWindowMark) func() {
	content, err := json.Marshal(mark)
	if err != nil {
		return func() {}
	}
	path := filepath.Join(marks.folder, key+".json")
	if os.WriteFile(path, content, 0o600) != nil {
		// A folder made only now; without one the window runs unmarked.
		if os.MkdirAll(marks.folder, 0o700) != nil || os.WriteFile(path, content, 0o600) != nil {
			return func() {}
		}
	}
	return func() { _ = os.Remove(path) }
}

// begin marks a job's window as under way, and gives what takes the mark
// away as it ends; a window that ended the server durableJobWindowStops
// times at this place doesn't begin, and its error says so.
func (marks *durableJobWindowMarks) begin(app core.App, job storedJob) (func(), error) {
	if marks == nil || !durableJobWindowMarkID.MatchString(job.ID) {
		return func() {}, nil
	}
	place := fmt.Sprintf("%d:%d:%d:%s", job.Updated, job.ChunkCount, job.Processed, job.Cursor)
	marks.mu.Lock()
	mark, found := marks.ended[job.ID]
	if found && (mark.Place != place || mark.Ends >= durableJobWindowStops) {
		delete(marks.ended, job.ID)
	}
	marks.mu.Unlock()
	if !found || mark.Place != place {
		mark = durableJobWindowMark{Place: place}
	}
	if mark.Ends >= durableJobWindowStops {
		app.Logger().Error("a job's window ended the server again and again; the job stops there",
			"jobId", job.ID, "kind", job.Kind, "times", mark.Ends)
		if job.Kind == workspaceImportJobKind {
			return nil, &workspaceImportFailureError{code: errorCodeJobServerStopped, cause: errDurableJobWindowStoppedServer,
				stage: "job-window", sourcePosition: diagnosticSourcePosition(0)}
		}
		return nil, errDurableJobWindowStoppedServer
	}
	return marks.write(job.ID, mark), nil
}

// spendDurableJobAttempts has a job whose window was refused for ending the
// server again and again spend its attempts, so its kind takes the step it
// takes after its last.
func spendDurableJobAttempts(app core.App, jobID string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[attempt]] = MAX([[attempt]], [[max_attempts]] - 1)
		WHERE [[id]] = {:id} AND [[status]] = 'queued'
	`).Bind(dbx.Params{"id": jobID}).Execute()
	return err
}

// jobStoppedCode is the code a job's failure says: that the server stopped in
// its window, when it did again and again, or else code.
func jobStoppedCode(applyErr error, code string) string {
	if errors.Is(applyErr, errDurableJobWindowStoppedServer) {
		return errorCodeJobServerStopped
	}
	return code
}
