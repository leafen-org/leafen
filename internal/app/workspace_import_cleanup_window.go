package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Taking out what a stopped import brought goes a turn at a time, as a
// workspace's deletion does (workspace_deletion_pages.go): a page's residue
// lane by lane, then the page, then the next, while the turn's window has
// room. Most of a page's lanes hold nothing, and a turn each — a write of
// its own and the wait before the next — took a second a page: an import of
// 60 pages kept its workspace from taking another for 45 seconds after it was
// canceled. Between two turns the import waits for other writers
// (workspaceImportTurnDelay), and none waits for longer than a window. What
// a page's copy that failed made goes the same way
// (page_duplication_cleanup.go).

// workspaceImportCleanupFirstLane is a page's first lane: those before it
// are jobs naming the page, an import's own among them, which go as it ends.
const workspaceImportCleanupFirstLane = 4

type workspaceImportCleanupWindow struct {
	started time.Time
	begun   bool
}

func newWorkspaceImportCleanupWindow() *workspaceImportCleanupWindow {
	return &workspaceImportCleanupWindow{started: time.Now()}
}

// open says whether there is room for more; the first piece always has it.
func (window *workspaceImportCleanupWindow) open() bool {
	open := !window.begun || time.Since(window.started) < workspaceDeletionPageStepTime
	window.begun = true
	return open
}

// emptyPage takes out what is kept beside a page from lane on, and says
// whether all of it is out; lane is where the next turn goes on.
func (window *workspaceImportCleanupWindow) emptyPage(app core.App, pageID string, lane *int) (bool, error) {
	for *lane < pagePermanentDeleteCleanupLaneCount {
		more, err := cleanPagePermanentDeleteResidueLane(app, pageID, *lane)
		if err != nil {
			return false, err
		}
		if !more {
			*lane++
		}
		if !window.open() {
			break
		}
	}
	return *lane >= pagePermanentDeleteCleanupLaneCount, nil
}
