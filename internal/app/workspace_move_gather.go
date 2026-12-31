package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move tells before it takes: from the moment it begins every screen hears
// that the workspace is on its way and stops taking edits, while the server
// goes on taking, for a moment more, what was typed before they heard and is
// still coming. Only then is the fence shut, and the bundle written after it.
// Shut at once, it refused what was on its way: ten words typed over a second
// at a hundred milliseconds from the server were in neither place, and the
// writer's own screen went on showing them.
//
// What comes later still — typed away from the server, or on a line slower
// than that — is told to its writer, to copy (web lib/movedTextTold.ts).

// workspaceMoveGather is how long a workspace that began to move still takes
// what comes: a screen a third of a second away hears of the move, asks what
// it may do now, and what it sent until then arrives.
var workspaceMoveGather = 2 * time.Second

// workspaceMoveGathering says whether a workspace on its way still takes what
// was sent before its screens heard of it.
func workspaceMoveGathering(workspaceID string) bool {
	workspaceMoveFences.RLock()
	defer workspaceMoveFences.RUnlock()
	until, gathers := workspaceMoveFences.gathers[workspaceID]
	return gathers && time.Now().Before(until)
}

// pageStopsTakingEdits says whether screens are told that a page takes no
// edits for now, whoever may edit it: its content is being replaced from
// Markdown (page_replacing_refusal.go), or its workspace is on its way, and
// takes only what is still coming.
func pageStopsTakingEdits(app core.App, pageID string) (bool, error) {
	if replacing, err := workspaceMarkdownReplacePageLeased(app, pageID, ""); err != nil || replacing {
		return replacing, err
	}
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return workspaceMoveGathering(page.GetString("workspace")), nil
}
