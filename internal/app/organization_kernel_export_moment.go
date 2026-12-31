package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's evidence export reads at one moment as a workspace's
// export does (workspace_export_moment.go), and is one of the few that do at
// once.

// ExportMoment is the one moment an export reads the database at.
type ExportMoment = workspaceExportMoment

// ErrExportMomentsTaken is as many exports reading as may: one more waits its
// turn (WaitForExportMoment).
var ErrExportMomentsTaken = errWorkspaceExportMomentsTaken

// ExportMomentAt is the moment the job's export reads at, opened now where it
// has none; nil where the server keeps no read snapshots.
func ExportMomentAt(app core.App, jobID string) (*ExportMoment, error) {
	return workspaceExportMomentsOf(app).at(app, jobID)
}

// LetExportMomentGo lets it go once the export is made, or can't be.
func LetExportMomentGo(app core.App, jobID string) { workspaceExportMomentsOf(app).release(jobID) }

// WaitForExportMoment has the job take its next turn a little later.
func (r *durableJobRunner) WaitForExportMoment(job storedJob) error {
	return r.waitWorkspaceExportMoment(job)
}

// App reads the database as it stood at the moment.
func (moment *workspaceExportMoment) App() core.App { return moment.app }

// Taken is when the moment was: all saved by then is in it.
func (moment *workspaceExportMoment) Taken() time.Time { return moment.taken }

// Over says the moment has gone, as it does when the server stops: what was
// read at it can't be gone on with.
func (moment *workspaceExportMoment) Over() bool {
	select {
	case <-moment.over:
		return true
	default:
		return false
	}
}
