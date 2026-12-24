package app

import (
	"encoding/json"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A moved workspace takes changes in one place only. The old server's takes
// none from the start of the move until the new server says it has it, or
// that it doesn't; a server out of the other's reach can tell it neither.
// So the new server shows the pages only while the old one still waits for
// them, which it knows by being asked how the move goes: the old server asks
// every two seconds. Not asked, it keeps what it brought in unseen, and goes
// on when it is asked again.
//
// The old server, given no answer, keeps its workspace as it is, reading
// only, and only looks from then on (workspaceMoveLookAfter), which doesn't
// count as asking. Long before its owner may say the workspace isn't there
// and take changes here again (workspaceMoveUnheardAfter,
// workspace_move_unheard.go), the new server hasn't been asked for longer
// than it waits to be (workspaceMoveAwaitedWithin), so it shows nothing
// that wasn't shown by then. What was shown just before the servers lost
// each other neither of them can tell: that is what the owner is asked.
// While the new server answers, the old one waits for it however long it
// takes: bringing a workspace in always ends (workspace_import_failure.go).

var (
	// workspaceMoveAwaitedWithin is how lately the old server must have asked.
	workspaceMoveAwaitedWithin = 2 * time.Minute
	// workspaceMoveLookAfter is how long without an answer the old server
	// goes on asking before it only looks.
	workspaceMoveLookAfter = time.Minute
	// workspaceMoveHeldFor is how long the new server keeps a workspace no one
	// asks for; then the move fails and leaves nothing there.
	workspaceMoveHeldFor = 7 * 24 * time.Hour
	// workspaceMoveHeldLook is how often it looks whether it is asked again.
	workspaceMoveHeldLook = 2 * time.Second
)

// workspaceImportMoveUnasked is why such an import waits
// (workspaceImportHeldError).
const workspaceImportMoveUnasked = "workspace_move_unasked"

// asked notes that the old server asks how the move goes.
func (slot *workspaceMoveInSlot) asked(event *core.RequestEvent) {
	if event == nil || !event.Request.URL.Query().Has(workspaceMoveLook) {
		slot.askedAt.Store(time.Now().UnixMilli())
		slot.heldSince.Store(0)
	}
}

// workspaceMoveAwaited lets a moved workspace's import show its pages while
// the old server waits for them. One no longer asked for waits (a held
// import); one whose move was closed here, or that no one asked for in
// workspaceMoveHeldFor, fails.
func workspaceMoveAwaited(app core.App, job storedJob) error {
	in, ok := app.Store().Get(workspaceMoveInStoreKey).(*workspaceMoveIn)
	if !ok {
		return nil
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	slot := in.slots[job.WorkspaceID]
	if slot == nil || slot.jobID != job.ID && slot.jobID != "" {
		return &workspaceImportFailureError{code: errorCodeWorkspaceMoveFailed}
	}
	now := time.Now().UnixMilli()
	// One whose owner goes on with it on the old server isn't asked for again.
	if !slot.kept.Load() && now-slot.askedAt.Load() <= workspaceMoveAwaitedWithin.Milliseconds() {
		return nil
	}
	slot.heldSince.CompareAndSwap(0, now)
	if now-slot.heldSince.Load() > workspaceMoveHeldFor.Milliseconds() {
		return &workspaceImportFailureError{code: errorCodeWorkspaceMoveFailed}
	}
	return workspaceImportParentHeld(workspaceImportMoveUnasked)
}

func (in *workspaceMoveIn) close(event *core.RequestEvent) error {
	authorization, ok := in.owned(event)
	if !ok {
		return nil
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if slot := in.current(authorization.WorkspaceID); slot != nil {
		if keeps, err := in.keepsImporting(slot); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't close the move.", err)
		} else if keeps {
			return event.JSON(http.StatusOK, in.project(event.App, authorization.PrincipalID, authorization.WorkspaceID, slot))
		}
		in.drop(slot)
	}
	return event.JSON(http.StatusOK, in.project(event.App, authorization.PrincipalID, authorization.WorkspaceID, nil))
}

// workspaceMoveUndoing says whether what a canceled import brought is still
// being taken out of a workspace no move is open to.
func workspaceMoveUndoing(app core.App, workspaceID string) bool {
	undoing := false
	// dropped read: a status's words only; unread, the next look says it
	_ = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_archive_import_targets}} AS [[target]]
		JOIN {{leafen_jobs}} AS [[job]] ON [[job]].[[id]] = [[target]].[[job_id]]
		WHERE [[target]].[[workspace_id]] = {:workspace} AND [[job]].[[status]] = 'queued'
			AND json_extract([[job]].[[payload_json]], '$.cancelRequested'))`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&undoing)
	return undoing
}

// keepsImporting stops the import of a move its owner closes, and says
// whether the move stays open all the same: its pages are in already, and the
// old server has yet to hear so.
func (in *workspaceMoveIn) keepsImporting(slot *workspaceMoveInSlot) (bool, error) {
	if slot.state != workspaceMoveInImporting || slot.jobID == "" {
		return false, nil
	}
	keeps := false
	err := in.app.RunInTransaction(func(txApp core.App) error {
		job, err := loadStoredJob(txApp, slot.jobID, slot.ownerID)
		if err != nil {
			return refusedUnlessStorage(nil, err)
		}
		if job.Status == durableJobStatusCompleted {
			keeps = !slot.heardThere()
			return nil
		}
		if job.Status != durableJobStatusQueued {
			return nil
		}
		payload, err := decodeWorkspaceImportPayload(job)
		if err != nil {
			return err
		}
		if payload.Phase == workspaceImportPhasePublishCleanup {
			keeps = true
			return nil
		}
		payload.CancelRequested = true
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload}, [[not_before]] = {:now}, [[updated]] = {:now}
			WHERE [[id]] = {:id} AND [[status]] = 'queued'`).
			Bind(dbx.Params{"id": job.ID, "payload": string(encoded), "now": now}).Execute()
		return err
	})
	in.jobs.notify()
	return keeps, err
}
