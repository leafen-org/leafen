package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// administratorBackupProgressOf is how far the job's file has got while it
// is made here, nil otherwise. A backup file shows its steps as a scheduled
// backup does (backup_progress.go): the data folder packed, written as a
// backup file, checked, and kept for download; each step counts its own bytes
// where they can be told.
func administratorBackupProgressOf(app core.App, jobID string) *administratorBackupProgress {
	progress := runningBackupProgress(app, backupFileProgressStoreKey)
	if progress == nil || progress.jobID != jobID {
		return nil
	}
	return progress.snapshot()
}
