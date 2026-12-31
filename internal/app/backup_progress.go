package app

import (
	"context"
	"io"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How far a long backup, restore or backup file has got as it runs (a first
// backup to S3 can run 46 minutes, its status saying only
// that it ran): its step, and the bytes and files done of all it has, for
// the status the screen and agents read. One backup or restore runs at a
// time (core.StoreKeyActiveBackup) and one backup file is made at a time, so
// each keeps one record in memory from its start to its end.
const (
	backupProgressStoreKey     = "leafenBackupProgress"
	backupFileProgressStoreKey = "leafenBackupFileProgress"
)

type backupProgress struct {
	mu   sync.Mutex
	view administratorBackupProgress
	// The backup file's job, for the job's status.
	jobID string
}

type backupProgressContextKey struct{}

// startBackupProgress begins the record a status reads under key, at the
// first step of its kind: the files for a backup, the database for a
// restore — opening the place counts as that step — and packing the data
// folder for a backup file.
func startBackupProgress(app core.App, key, kind, jobID string) *backupProgress {
	step := backupProgressStepDatabase
	switch kind {
	case backupProgressKindBackup:
		step = backupProgressStepFiles
	case backupProgressKindFile:
		step = backupProgressStepArchive
	}
	progress := &backupProgress{jobID: jobID, view: administratorBackupProgress{
		Kind: kind, Step: step, StartedAt: time.Now().UTC().Format(time.RFC3339),
	}}
	app.Store().Set(key, progress)
	return progress
}

// endBackupProgress takes the record away and answers it as it ended.
func endBackupProgress(app core.App, key string, progress *backupProgress) administratorBackupProgress {
	if current, ok := app.Store().Get(key).(*backupProgress); ok && current == progress {
		app.Store().Remove(key)
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.view.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	return progress.viewLocked()
}

// runningBackupProgress is the record of what runs under key, if any.
func runningBackupProgress(app core.App, key string) *backupProgress {
	progress, _ := app.Store().Get(key).(*backupProgress)
	return progress
}

func withBackupProgress(ctx context.Context, progress *backupProgress) context.Context {
	return context.WithValue(ctx, backupProgressContextKey{}, progress)
}

// backupProgressFrom is the record a backup writes to, or nil where none
// follows it (a server moving out, the command line).
func backupProgressFrom(ctx context.Context) *backupProgress {
	progress, _ := ctx.Value(backupProgressContextKey{}).(*backupProgress)
	return progress
}

// snapshot is the record as the status shows it now; nil for none.
func (progress *backupProgress) snapshot() *administratorBackupProgress {
	if progress == nil {
		return nil
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	view := progress.viewLocked()
	return &view
}

// viewLocked keeps the counts whole: content that grew as it was read counts
// in the total too. A step with no total known keeps none.
func (progress *backupProgress) viewLocked() administratorBackupProgress {
	view := progress.view
	if view.BytesTotal > 0 {
		view.BytesTotal = max(view.BytesTotal, view.BytesDone)
	}
	if view.FilesTotal > 0 {
		view.FilesTotal = max(view.FilesTotal, view.FilesDone)
	}
	return view
}

// step names the step it is at, with what that step has in all, which the
// totals gain.
func (progress *backupProgress) step(step string, bytes int64, files int) {
	if progress == nil {
		return
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.view.Step = step
	progress.view.BytesTotal += bytes
	progress.view.FilesTotal += files
}

// restart names a step counted on its own, from nothing done of what it
// has in all.
func (progress *backupProgress) restart(step string, bytes int64, files int) {
	progress.add(func(view *administratorBackupProgress) {
		view.Step, view.BytesTotal, view.FilesTotal, view.BytesDone, view.FilesDone = step, bytes, files, 0, 0
	})
}

// total adds to what there is in all, as it becomes known.
func (progress *backupProgress) total(bytes int64, files int) {
	progress.add(func(view *administratorBackupProgress) {
		view.BytesTotal += bytes
		view.FilesTotal += files
	})
}

// done adds what was gone through: read and sent, or found already there.
func (progress *backupProgress) done(bytes int64, files int) {
	progress.add(func(view *administratorBackupProgress) {
		view.BytesDone += bytes
		view.FilesDone += files
	})
}

// skipped counts a file gone from the data folder while the run went
// through it: done, and left out of the snapshot.
func (progress *backupProgress) skipped(bytes int64) {
	progress.add(func(view *administratorBackupProgress) {
		view.BytesDone += bytes
		view.FilesDone++
		view.FilesSkipped++
	})
}

// sent adds the content new at the place, which went over to it.
func (progress *backupProgress) sent(bytes int64) {
	progress.add(func(view *administratorBackupProgress) { view.BytesSent += bytes })
}

func (progress *backupProgress) add(change func(view *administratorBackupProgress)) {
	if progress == nil {
		return
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	change(&progress.view)
}

// reader counts what is read through it as done.
func (progress *backupProgress) reader(source io.Reader) io.Reader {
	if progress == nil {
		return source
	}
	return &backupProgressReader{source: source, progress: progress}
}

// writer counts what is written through it as done.
func (progress *backupProgress) writer(target io.Writer) io.Writer {
	if progress == nil {
		return target
	}
	return &backupProgressWriter{target: target, progress: progress}
}

type backupProgressReader struct {
	source   io.Reader
	progress *backupProgress
}

func (reader *backupProgressReader) Read(buffer []byte) (int, error) {
	read, err := reader.source.Read(buffer)
	reader.progress.done(int64(read), 0)
	return read, err
}

type backupProgressWriter struct {
	target   io.Writer
	progress *backupProgress
}

func (writer *backupProgressWriter) Write(buffer []byte) (int, error) {
	written, err := writer.target.Write(buffer)
	writer.progress.done(int64(written), 0)
	return written, err
}

// What the operations list tells agents of the progress the status gives.
func init() {
	const restoreProgress = "The backup is put together apart from the request: it answers once it is, or after 20 seconds with " +
		"schedule.progress (kind restore). Then follow GET /admin/backups/schedule with wait_seconds: progress while it goes; " +
		"after it, restorePending (the server starts again by itself where restoreRestart is automatic; where it is manual — the Leafen " +
		"app's own server — the answer's restoreNext says the step that finishes it, for the person) or lastRestore: " +
		"where it stopped, its errorCode, errorReason (what the place or the system said) and errorCause (that answer's common cause)."
	const fileProgress = "While the file is made, job.progress says its step — archive (packing the data: bytesDone " +
		"packed so far, no total), write, check, keep — and bytesDone of bytesTotal where a step has a total. A failed one has job.errorCode " +
		"and job.errorReason, what the system said."
	for id, note := range map[string]string{
		"GET /admin/backups/schedule": "While a backup or a restore runs, progress says how far it has got: kind (backup or restore), " +
			"step (files, database, finishing), bytesDone of bytesTotal and filesDone of filesTotal gone through, and bytesSent: " +
			"what went over to the place, new there. lastRun is the last backup as it ended: the step it got to (done when it " +
			"finished, with errorCode, errorReason — what the place or the system said — and errorCause, that answer's common cause, when it failed), what it went through " +
			"and sent, filesSkipped (files deleted while it ran, left out), triedAgain (times it went on after the place went away as it ran), snapshotsUnread (backups in the place whose server it " +
			"couldn't read, left as they are, snapshotsUnreadReason saying why), keysKeptAside (the backups' keys there were damaged: the file kept beside them, by this name, and this server's " +
			"written again — another server that backs up there is to make a backup too), startedAt and finishedAt; lastRestore a " +
			"restore that stopped after its request was answered.",
		"POST /admin/backups/schedule/run": "Starts a backup now: it answers 202 with backupStarted true (false while a restore runs, which it waits for). While one is already running nothing more starts: it answers " +
			"200 with alreadyRunning true and that run's schedule.progress — say it is already backing up. Turning backups on, " +
			"or sending them elsewhere, with PUT /admin/backups/schedule starts the first backup at once: its answer has backupStarted true.",
		"PUT /admin/backups/schedule": "A password, or clearPassword true, while one opens the backups already ends that one, so it asks its person first; " +
			"the rest of the schedule, and a first password, ask no one.",
		"POST /admin/backups/schedule/restore": restoreProgress,
		"POST /admin/backups/schedule/restore/undo": "Asks the next start to put back what the server held just before the last restore. " +
			"Where restoreRestart is automatic the server starts again by itself; where it is manual — the Leafen app's own server — " +
			"the answer's restoreNext says the step that finishes it, for the person.",
		"DELETE /admin/backups/schedule/restore/kept/{folder}": "Deletes for good what a takeover or a restore set aside, named by GET /admin/backups/schedule's restoreKept " +
			"(when, how large, until when it stays). What a takeover set aside may be the only copy of what the server it took over never had: say so before. " +
			"What was set aside under a legal hold (legalHold) stays until this, which answers 412 while any hold is in force on the server.",
		"POST /admin/backups/replica/restore": restoreProgress,
		"POST /admin/backups/schedule/restore/service": "Puts one service's data back alone from a snapshot that holds it (the snapshot list's services), " +
			"as the next start comes: the rest of the server's data stays. " + restoreProgress +
			" GET /admin/backups/schedule's services say each service's file as it opened at this start — maintenance, its reason's kind, " +
			"when it didn't — and its last restore alone.",
		"GET /admin/backups/current": fileProgress,
		"GET /admin/backups/{jobId}": fileProgress,
	} {
		nativeOperationNotes[nativeOperationShape(id)] = note
	}
}
