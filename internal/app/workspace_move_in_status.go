package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceMoveInStatus is what the receiving side shows its owner and tells
// the old server.
type workspaceMoveInStatus struct {
	State     string `json:"state"`
	Code      string `json:"code,omitempty"`
	ExpiresAt string `json:"expiresAt,omitempty"`
	JobID     string `json:"jobId,omitempty"`
	JobStatus string `json:"jobStatus,omitempty"`
	ErrorCode string `json:"errorCode,omitempty"`
	Pages     int    `json:"pages"`
	Files     int    `json:"files"`
	Comments  int    `json:"comments"`
	// Moved is, once a moved workspace is in, who to invite and what to turn
	// public again (workspace_move_access.go).
	Moved *workspaceMovedSummary `json:"moved,omitempty"`
	// Arrived is told to the old server alone (workspace_move_bodies.go).
	Arrived *workspaceMoveArrived `json:"arrived,omitempty"`
	// Unasked is a workspace that is here, unseen, until the old server asks
	// for it again (workspace_move_awaited.go).
	Unasked bool `json:"unasked,omitzero"`
	// Undoing is a workspace a closed move is still taken out of: it takes
	// another once it is empty.
	Undoing bool `json:"undoing,omitzero"`
	// What the old server knows of it (workspace_move_in_heard.go): where
	// that server is, that it may not have heard the workspace is here, that
	// its owner goes on with it there, and that it does as less arrived here
	// than it sent.
	// Comes says the old server is finishing what goes on in the workspace
	// before it sends it.
	Comes     bool   `json:"comes,omitzero"`
	From      string `json:"from,omitempty"`
	Unheard   bool   `json:"unheard,omitzero"`
	KeptThere bool   `json:"keptThere,omitzero"`
	Short     bool   `json:"short,omitzero"`
	// Shown says its pages are shown here; Changed is what changed here
	// since, told to the old server alone.
	Shown   bool                  `json:"shown,omitzero"`
	Changed *workspaceMoveChanged `json:"changed,omitempty"`
}

func (status *workspaceMoveInStatus) take(counts workspaceMoveCounts) {
	status.Pages, status.Files, status.Comments = counts.Pages, counts.Files, counts.Comments
}

func (in *workspaceMoveIn) project(app core.App, readerID, workspaceID string, slot *workspaceMoveInSlot) workspaceMoveInStatus {
	if slot == nil {
		// Whether the workspace is empty, which alone takes a workspace moved here.
		status := workspaceMoveInStatus{State: "none"}
		status.take(workspaceMoveContentsShown(app, workspaceID))
		status.Undoing = workspaceMoveUndoing(app, workspaceID)
		if status.Pages > 0 {
			status.Moved = readWorkspaceMovedSummary(app, readerID, workspaceID)
		}
		return status
	}
	status := workspaceMoveInStatus{State: slot.state, ExpiresAt: time.UnixMilli(slot.expires()).UTC().Format(time.RFC3339), JobID: slot.jobID,
		Unasked: slot.heldSince.Load() != 0}
	if slot.state == workspaceMoveInWaiting {
		status.Code, status.Comes = slot.encoded, time.Since(time.UnixMilli(slot.comesAt.Load())) < 3*workspaceMoveWaitSaid
	}
	if slot.jobID != "" {
		// dropped read: a status's words only; unread, the job's state isn't added this time
		if job, err := loadStoredJob(app, slot.jobID, slot.ownerID); err == nil {
			status.JobStatus, status.ErrorCode = job.Status, job.ErrorCode
			slot.sayHeard(&status, job)
			// A move that failed leaves nothing it made.
			if workspaceMoveJobFailed(job.Status) {
				serverBackgroundOf(app).behind("failed workspace move", func() { in.undoFailed(app, slot) })
			}
		}
	}
	status.take(workspaceMoveContentsShown(app, slot.workspaceID))
	if status.JobStatus == durableJobStatusCompleted {
		status.Moved = readWorkspaceMovedSummary(app, readerID, slot.workspaceID)
	}
	return status
}
