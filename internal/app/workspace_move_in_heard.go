package app

import (
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the old server knows of a workspace moved here, as this one knows
// it. The old server says once it has heard the workspace is here and takes
// no changes, or that its owner goes on with it there
// (workspace_move_unheard.go); until then the workspace's owner here reads
// that the old server may not know, and where it is. It also asks what
// changed here, to tell its owner when both took changes.

const (
	// The marks the old server puts on its question how a move goes.
	workspaceMoveHeardMark   = "heard"
	workspaceMoveKeptMark    = "kept"
	workspaceMoveShortMark   = "short"
	workspaceMoveWaitMark    = "wait"
	workspaceMoveChangesMark = "changes"

	// workspaceMoveChangedTitles is how many changed pages are named.
	workspaceMoveChangedTitles = 20
)

// workspaceMoveHeardWithin is how long after a workspace is in the old
// server, asking every few seconds, may not have said it heard so.
var workspaceMoveHeardWithin = 2 * time.Minute

// marked takes what the old server says with its question, under in.mu.
func (in *workspaceMoveIn) marked(slot *workspaceMoveInSlot, marks url.Values) {
	if marks.Has(workspaceMoveWaitMark) {
		in.keepOpen(slot)
		return
	}
	heard, kept := marks.Has(workspaceMoveHeardMark), marks.Has(workspaceMoveKeptMark)
	if (!heard || slot.heard.Load()) && (!kept || slot.kept.Load()) {
		return
	}
	// The last word stands: its owner may give it another way later.
	slot.heard.Store(heard || slot.heard.Load() && !kept)
	slot.kept.Store(kept || slot.kept.Load() && !heard)
	slot.short.Store(kept && marks.Has(workspaceMoveShortMark) || slot.short.Load() && slot.kept.Load())
	if err := keepWorkspaceMoveInSlot(in.app, slot); err != nil {
		in.app.Logger().Warn("workspace move: couldn't keep what the old server knows", "workspaceId", slot.workspaceID, "error", err)
	}
}

// keepOpen keeps a code open while the workspace it is for finishes what goes
// on in it on the old server (workspace_move_wait.go), an hour at a time and
// no longer than a move waits after the code was made.
func (in *workspaceMoveIn) keepOpen(slot *workspaceMoveInSlot) {
	if slot.state != workspaceMoveInWaiting {
		return
	}
	now := time.Now()
	slot.comesAt.Store(now.UnixMilli())
	code := slot.code
	if code.Made == 0 {
		code.Made = code.Expires - serverMoveCodeFor.Milliseconds()
	}
	until := min(now.Add(serverMoveCodeFor).UnixMilli(), code.Made+(workspaceMoveWaitsAtMost+serverMoveCodeFor).Milliseconds())
	// Kept again only every half of its hour.
	if until-slot.expires() < (serverMoveCodeFor / 2).Milliseconds() {
		return
	}
	slot.openUntil.Store(until)
	code.Expires = until
	if code.Secret == "" {
		return
	}
	if err := keepMoveCode(in.app, workspaceMoveCodeKept+slot.workspaceID, encodeMoveCode(workspaceMoveCodePrefix, code), slot.ownerID); err != nil {
		in.app.Logger().Warn("workspace move: the code couldn't be kept while the workspace is coming", "workspaceId", slot.workspaceID, "error", err)
	}
}

// expires is when a code no one used runs out.
func (slot *workspaceMoveInSlot) expires() int64 {
	return max(slot.code.Expires, slot.openUntil.Load())
}

// heardThere says whether the old server knows the workspace is here, or
// goes on with it itself. One of a version that doesn't say so is taken to
// know once it was told.
func (slot *workspaceMoveInSlot) heardThere() bool {
	return slot.heard.Load() || slot.kept.Load() || slot.from == "" && slot.toldDone.Load()
}

// sayHeard adds to a move's status what its workspace's owner here should
// know of the old server.
func (slot *workspaceMoveInSlot) sayHeard(status *workspaceMoveInStatus, job storedJob) {
	status.From, status.KeptThere, status.Short = slot.from, slot.kept.Load(), slot.short.Load()
	if job.Status == durableJobStatusQueued {
		payload, err := decodeWorkspaceImportPayload(job)
		status.Shown = err == nil && payload.Phase == workspaceImportPhasePublishCleanup
	}
	if job.Status == durableJobStatusCompleted {
		status.Shown = true
		status.Unheard = slot.from != "" && !slot.heard.Load() && !slot.kept.Load() &&
			time.Since(time.UnixMilli(job.Updated)) > workspaceMoveHeardWithin
	}
}

// changedHere is what changed here of the workspace a move brought: its
// pages came with the times they had there, earlier than their import.
func (slot *workspaceMoveInSlot) changedHere(app core.App) (workspaceMoveChanged, error) {
	job, err := loadStoredJob(app, slot.jobID, slot.ownerID)
	if err != nil {
		return workspaceMoveChanged{}, err
	}
	return workspaceChangedSince(app, slot.workspaceID, job.Created)
}

// workspaceMoveChanged are the pages of a workspace changed since a moment:
// how many, and the names of the last of them its owner opens.
type workspaceMoveChanged struct {
	Count int                        `json:"count"`
	Pages []workspaceMoveChangedPage `json:"pages"`
}

type workspaceMoveChangedPage struct {
	ID    string `json:"id" db:"id"`
	Title string `json:"title" db:"title"`
}

// changed is what the new server says changed there.
func (heard workspaceMoveHeard) changed() workspaceMoveChanged {
	if heard.status.Changed == nil {
		return workspaceMoveChanged{Pages: []workspaceMoveChangedPage{}}
	}
	return *heard.status.Changed
}

// workspaceChangedSince reads a workspace's pages, database pages among
// them, made, changed or commented on since a moment (in milliseconds): all
// but the server's own.
func workspaceChangedSince(app core.App, workspaceID string, since int64) (workspaceMoveChanged, error) {
	changed := workspaceMoveChanged{Pages: []workspaceMoveChangedPage{}}
	at := `MAX(CAST(ROUND((julianday([[page]].[[updated]]) - 2440587.5) * 86400000) AS INTEGER),
		COALESCE((SELECT [[row]].[[updated]] FROM {{leafen_database_rows}} AS [[row]] WHERE [[row]].[[id]] = [[page]].[[id]]), 0),
		COALESCE((SELECT [[body]].[[updated]] FROM {{leafen_database_row_pages}} AS [[body]] WHERE [[body]].[[row_id]] = [[page]].[[id]]), 0),
		COALESCE((SELECT CAST(ROUND((julianday(MAX([[comment]].[[updated_at]])) - 2440587.5) * 86400000) AS INTEGER)
			FROM {{leafen_comments}} AS [[comment]] WHERE [[comment]].[[workspace_id]] = {:id} AND [[comment]].[[page_id]] = [[page]].[[id]]), 0))`
	from := `FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[workspace]] = {:id} AND [[page]].[[notion_import_staging]] = FALSE
		AND ` + workspaceArchiveTargetPageSQL("[[page]]") + ` AND ` + at + ` > {:since}`
	params := dbx.Params{"id": workspaceID, "since": since, "limit": workspaceMoveChangedTitles * 10}
	if err := app.DB().NewQuery(`SELECT COUNT(*) ` + from).Bind(params).Row(&changed.Count); err != nil || changed.Count == 0 {
		return changed, err
	}
	ownerID := ""
	if err := app.DB().NewQuery(`SELECT COALESCE(NULLIF([[workspace_owner]], ''), [[owner]]) FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
		Bind(params).Row(&ownerID); err != nil {
		return changed, err
	}
	pages := []workspaceMoveChangedPage{}
	if err := app.DB().NewQuery(`SELECT [[page]].[[id]], [[page]].[[title]] ` + from + ` ORDER BY ` + at + ` DESC LIMIT {:limit}`).
		Bind(params).All(&pages); err != nil {
		return changed, err
	}
	for _, page := range pages {
		if len(changed.Pages) == workspaceMoveChangedTitles {
			break
		}
		// One its owner doesn't open is counted, not named.
		if _, err := authorizePageBody(app, ownerID, page.ID, permissionWorkspaceRead); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return changed, err
		}
		changed.Pages = append(changed.Pages, page)
	}
	return changed, nil
}
