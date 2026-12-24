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
	// that server is, that it may not have heard the workspace is here, and
	// that its owner goes on with it there.
	From      string `json:"from,omitempty"`
	Unheard   bool   `json:"unheard,omitzero"`
	KeptThere bool   `json:"keptThere,omitzero"`
	// Shown says its pages are shown here; Changed is what changed here
	// since, told to the old server alone.
	Shown   bool                  `json:"shown,omitzero"`
	Changed *workspaceMoveChanged `json:"changed,omitempty"`
}

func (in *workspaceMoveIn) project(app core.App, readerID, workspaceID string, slot *workspaceMoveInSlot) workspaceMoveInStatus {
	if slot == nil {
		// Whether the workspace is empty, which alone takes a workspace moved here.
		status := workspaceMoveInStatus{State: "none"}
		status.Pages, status.Files, status.Comments = workspaceMoveContentsShown(app, workspaceID)
		status.Undoing = workspaceMoveUndoing(app, workspaceID)
		if status.Pages > 0 {
			status.Moved = readWorkspaceMovedSummary(app, readerID, workspaceID)
		}
		return status
	}
	status := workspaceMoveInStatus{State: slot.state, ExpiresAt: time.UnixMilli(slot.code.Expires).UTC().Format(time.RFC3339), JobID: slot.jobID,
		Unasked: slot.heldSince.Load() != 0}
	if slot.state == workspaceMoveInWaiting {
		status.Code = slot.encoded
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
	status.Pages, status.Files, status.Comments = workspaceMoveContentsShown(app, slot.workspaceID)
	if status.JobStatus == durableJobStatusCompleted {
		status.Moved = readWorkspaceMovedSummary(app, readerID, slot.workspaceID)
	}
	return status
}
