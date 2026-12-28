package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The line under a held way back's notice (tellUndoHeld), in its
// administrator's language: what is held — the database whose parts are
// still where a block move took them, or a page moved to another workspace
// with part of it still there —, why it went back, that its pages can be read
// but not changed meanwhile so its data isn't left split, and what each choice on the
// server's data page does. Told only that "reversing the move has been stuck
// for over a day", an administrator had to open the page to learn what the
// notice was about, and nothing said why the pages took no changes.

// undoHeldNoticeLine is that line for one; a part it can't read is left out,
// and the rest is said.
func undoHeldNoticeLine(app core.App, jobID, kind string) saidWords {
	what, parts := saidWords{}, saidWords{}
	// dropped read: names only; unread, the line says why and what to do without them
	if split, err := undoHoldSplitOf(app, jobID, kind); err == nil {
		if kind == undoHoldWorkspaceMove {
			// Its sides are the two workspaces; the page is the one it moved.
			// dropped read: a name only; unread, the page is said as “…”
			pageID, _ := undoHoldPageOf(app, jobID, kind)
			what = saysUndoWorkspace(undoHeldName(undoHoldPage(app, pageID).Title), undoHeldName(split.Away.Title))
		} else {
			what = saysUndoBlocks(undoHeldName(split.Back.Title), undoHeldName(split.Away.Title))
			if names := undoHeldDatabaseNames(split.AwayParts); names != "" {
				parts = saysUndoDatabases(saidText(names), undoHeldName(split.Away.Title))
			}
		}
	}
	reason := undoHoldReason(app, jobID, kind)
	why := saysUndoFailed
	switch {
	case strings.HasSuffix(reason, "_CONFLICT"):
		why = saysUndoConflict
	case strings.HasSuffix(reason, "_ACCESS_LOST"):
		why = saysUndoAccess
	}
	return saidSentences(what, parts, why, saysUndoMeanwhile, saysUndoChoices)
}

// undoHeldDatabaseNames names the databases whose parts are away, each once,
// in quotes.
func undoHeldDatabaseNames(parts []undoHoldPart) string {
	names := []string{}
	for _, part := range parts {
		if name := strings.TrimSpace(part.Name); name != "" && !slices.Contains(names, "“"+name+"”") {
			names = append(names, "“"+name+"”")
		}
	}
	return strings.Join(names, ", ")
}

// undoHeldName is a page's or a workspace's name in the line, an unnamed one "…".
func undoHeldName(name string) saidWords {
	return saidText(firstNonempty(strings.TrimSpace(name), "…"))
}
