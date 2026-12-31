package app

import (
	"context"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export's pages are drawn in one turn of the one runner every export,
// import and copy on the server waits for, and a page may take long: so what
// draws them looks, now and then, whether anyone still wants it
// (workspace_export_wanted.go). And what synced copies add has an end
// (synced_copies_written.go): an export past it fails saying the document is
// too large.

// How much the synced copies of a whole export may add together, in times
// what one page's may: files written one after another take more than a
// printable export, held whole as it is drawn.
const (
	workspaceExportCopiesInFiles = 16
	workspaceExportCopiesInPrint = 4
)

type workspaceExportDrawing struct {
	// Its err is why the drawing stopped; what was drawn is not to be written.
	workspaceExportWanted
	steps  int
	copies *syncedCopiesWritten
	// added is what the copies of the pages before this one added.
	added int64
	most  int64
	// coloring is how long the code drawn so far took to color
	// (workspace_export_document_code.go).
	coloring time.Duration
}

func newWorkspaceExportDrawing(ctx context.Context, app core.App, jobID, mode string) *workspaceExportDrawing {
	drawing := &workspaceExportDrawing{
		workspaceExportWanted: workspaceExportWanted{ctx: ctx, app: app, jobID: jobID, looked: time.Now()},
		copies:                newSyncedCopiesWritten(syncedCopiesInExport),
	}
	drawing.most = drawing.copies.most * workspaceExportCopiesInFiles
	if mode == workspaceExportModePrint {
		drawing.most = drawing.copies.most * workspaceExportCopiesInPrint
	}
	return drawing
}

// drawn is the drawing of the document's pages; one of a document put
// together without a job has no one to stop it.
func (document *workspaceExportDocument) drawn() *workspaceExportDrawing {
	if document.drawing == nil {
		document.drawing = newWorkspaceExportDrawing(context.Background(), nil, "", "")
	}
	return document.drawing
}

// page begins a page: what its copies add is counted anew.
func (drawing *workspaceExportDrawing) page() {
	drawing.added += drawing.copies.bytes
	drawing.copies.bytes = 0
}

// goesOn says whether to draw the next block or row, which weighs bytes.
func (drawing *workspaceExportDrawing) goesOn(bytes int64) bool {
	if drawing.err != nil {
		return false
	}
	if !drawing.copies.takes(bytes) || drawing.added+drawing.copies.bytes > drawing.most {
		drawing.err = newWorkspaceExportFailure(errorCodeWorkspaceExportDocumentTooLarge)
		return false
	}
	if drawing.steps++; drawing.steps%64 == 0 {
		drawing.look()
	}
	return drawing.err == nil
}

// workspaceExportDrawingOver says whether a build that failed is over as it
// is: drawn again, it would stop at the same place.
func workspaceExportDrawingOver(err error) bool {
	code := stableWorkspaceExportFailureCode(err)
	return errors.Is(err, errWorkspaceExportLetGo) || errors.Is(err, context.Canceled) ||
		code == errorCodeWorkspaceExportDocumentTooLarge || code == errorCodeWorkspaceExportPrintTooLarge
}
