package app

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export's pages are drawn in one turn of the one runner every export,
// import and copy on the server waits for, and a page may take long: so what
// draws them looks, now and then, whether anyone still wants it. One canceled
// stops there, its file thrown away, and the next job begins; one the server
// stops in goes on at the next start, from its first page. And what synced
// copies add has an end (synced_copies_written.go): an export past it fails
// saying the document is too large.

// workspaceExportDrawingLook is how often a drawing looks at its job.
const workspaceExportDrawingLook = 250 * time.Millisecond

// How much the synced copies of a whole export may add together, in times
// what one page's may: files written one after another take more than a
// printable export, held whole as it is drawn.
const (
	workspaceExportCopiesInFiles = 16
	workspaceExportCopiesInPrint = 4
)

// errWorkspaceExportLetGo ends the drawing of an export nobody waits for any
// more: canceled, or deleted with its workspace.
var errWorkspaceExportLetGo = errors.New("the export is no longer wanted")

type workspaceExportDrawing struct {
	ctx    context.Context
	app    core.App
	jobID  string
	looked time.Time
	steps  int
	copies *syncedCopiesWritten
	// added is what the copies of the pages before this one added.
	added int64
	most  int64
	// err is why the drawing stopped; what was drawn is not to be written.
	err error
}

func newWorkspaceExportDrawing(ctx context.Context, app core.App, jobID, mode string) *workspaceExportDrawing {
	drawing := &workspaceExportDrawing{ctx: ctx, app: app, jobID: jobID, looked: time.Now(), copies: newSyncedCopiesWritten(syncedCopiesInExport)}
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

// wanted is why the drawing stopped, or stops now: before what was drawn is
// written, and between pages and files.
func (drawing *workspaceExportDrawing) wanted() error {
	if drawing.err == nil {
		drawing.look()
	}
	return drawing.err
}

// look asks whether the server is stopping or the export was let go of.
func (drawing *workspaceExportDrawing) look() {
	if drawing.app == nil || time.Since(drawing.looked) < workspaceExportDrawingLook {
		return
	}
	drawing.looked = time.Now()
	if drawing.err = drawing.ctx.Err(); drawing.err != nil {
		return
	}
	status := ""
	err := drawing.app.DB().NewQuery(`SELECT [[status]] FROM {{leafen_jobs}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": drawing.jobID}).Row(&status)
	if errors.Is(err, sql.ErrNoRows) || err == nil && status != durableJobStatusQueued {
		drawing.err = errWorkspaceExportLetGo
	}
	// dropped read: unread, the export goes on, and the next look asks again
}

// workspaceExportDrawingOver says whether a build that failed is over as it
// is: drawn again, it would stop at the same place.
func workspaceExportDrawingOver(err error) bool {
	code := stableWorkspaceExportFailureCode(err)
	return errors.Is(err, errWorkspaceExportLetGo) || errors.Is(err, context.Canceled) ||
		code == errorCodeWorkspaceExportDocumentTooLarge || code == errorCodeWorkspaceExportPrintTooLarge
}
