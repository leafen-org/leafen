package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/datafiles"
)

// How far a screen has heard goes with every word its change socket says, and
// every so often alone while nothing changes: {"heard":"<this start of the
// server>.<ms since it>"}. A screen out of sight holds no socket, and one
// whose line broke has none for a while; as its socket opens again it says how
// far it had heard (heard, in the address), and is told, as any opening is
// (workspace_change_missed.go), the changes made since, and reads again only
// those — or {"missed":true} where the marks kept don't reach back so far, the
// server started again meanwhile, or the command line wrote to the data. The
// server says how far, never the screen: a word lost on a line that broke
// unnoticed was heard by neither count, and is said again. (2026-12-23: each
// time a tab came back it read about ten things again — the server's settings,
// the account's state and preferences, the sidebar layout, the workspaces, the
// apps — though nothing had changed.)

const (
	// changeSocketHeardAlone is how long a socket goes at least before it
	// says how far its screen has heard with nothing else to say.
	changeSocketHeardAlone = 20 * time.Second
	// commandLineWroteFile in the data folder's scratch folder is as old as
	// the last command that worked on the data beside the running server.
	commandLineWroteFile = "command-line-wrote"
)

// heardAt says how far a screen told everything up to at has heard, by the
// clock the marks are kept by; "" before the server serves.
func heardAt(at time.Time) string {
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	if missedMarks.from.IsZero() {
		return ""
	}
	return missedMarks.run + "." + strconv.FormatInt(at.Sub(missedMarks.from).Milliseconds(), 10)
}

// heardSince is when a screen that heard so far wants to hear the changes
// from, less the slack, a mark being kept a moment before the waiters are
// marked; zero for one that heard another start of the server.
func heardSince(heard string) time.Time {
	run, ms, _ := strings.Cut(heard, ".")
	elapsed, err := strconv.ParseInt(ms, 10, 64)
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	if err != nil || elapsed < 0 || run == "" || run != missedMarks.run {
		return time.Time{}
	}
	since := missedMarks.from.Add(time.Duration(elapsed)*time.Millisecond - missedMarksSlack)
	if since.Before(missedMarks.from) {
		return missedMarks.from
	}
	return since
}

// keepGraphChanged keeps when a page's graph last changed, for the screens
// whose sidebar draws it and that open again in the next minutes.
func keepGraphChanged(pageID string) {
	now := time.Now()
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	if missedMarks.graphs == nil {
		missedMarks.graphs = map[string]time.Time{}
	}
	if len(missedMarks.graphs) >= missedMarks.graphsNext {
		for page, changed := range missedMarks.graphs {
			if now.Sub(changed) > missedMarksKept {
				delete(missedMarks.graphs, page)
			}
		}
		missedMarks.graphsNext = max(1024, 2*len(missedMarks.graphs))
	}
	missedMarks.graphs[pageID] = now
}

// graphsChangedSince are those of the pages whose graph changed from since on.
func graphsChangedSince(pages map[string]struct{}, since time.Time) []string {
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	changed := []string{}
	for page := range pages {
		if at, kept := missedMarks.graphs[page]; kept && !at.Before(since) {
			changed = append(changed, page)
		}
	}
	return changed
}

// notesDataWritten has a command that works on a server's data folder, and
// every command under it, note that it did, whether it went through or not: a
// server running on the folder hears nothing of what another process writes,
// and has the screens that open from then on read all they show.
func notesDataWritten(command *cobra.Command, dataDir func() string) *cobra.Command {
	if run := command.RunE; run != nil {
		command.RunE = func(cmd *cobra.Command, args []string) error {
			defer noteCommandLineWrote(dataDir())
			return run(cmd, args)
		}
	}
	for _, under := range command.Commands() {
		notesDataWritten(under, dataDir)
	}
	return command
}

func noteCommandLineWrote(dataDir string) {
	if _, err := os.Stat(filepath.Join(dataDir, "data.db")); err != nil {
		return
	}
	path, now := filepath.Join(dataDir, datafiles.ScratchFolder, commandLineWroteFile), time.Now()
	if err := os.Chtimes(path, now, now); err != nil {
		// Unwritten, the open screens show the change at their next whole read.
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		_ = os.WriteFile(path, nil, 0o600)
	}
}

// commandLineWroteSince says whether a command worked on the data from since on.
func commandLineWroteSince(app core.App, since time.Time) bool {
	wrote, err := os.Stat(filepath.Join(app.DataDir(), datafiles.ScratchFolder, commandLineWroteFile))
	// The file's time is the wall clock's.
	return err == nil && !wrote.ModTime().Before(since.Round(0))
}
