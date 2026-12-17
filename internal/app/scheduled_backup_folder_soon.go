package app

import (
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the backup screens say of a backup folder is read from it as they ask.
// A folder whose disk hangs, as a network share's whose server went, answers
// nothing, and nothing ends the reading: the whole answer waited with it — the
// schedule, why its backups fail, the line at the top of the app — and each
// screen that asked again left one more waiting. A reading is waited for this
// long, one at a time for each thing read, and the rest is told without it;
// while one waits longer, nothing more is asked of its folder.
const backupFolderSoon = 3 * time.Second

// What a screen asks for by itself, as the backups there are to restore, is
// waited for as long as the folder goes on answering, however many it holds and
// however slow it is, and given up once it answered nothing for this long: a
// disk asleep has woken by then.
const backupFolderSilent = 20 * time.Second

type backupFolderRead struct{ what, folder string }

type backupFolderReading struct {
	backupFolderRead
	began time.Time
	// heard is when the folder last answered one waited for as long as it
	// does; nil for one read in one go.
	heard  *replicaPlaceHeard
	done   chan struct{}
	answer any
}

// quiet is how long the folder has answered nothing to it.
func (reading *backupFolderReading) quiet(now time.Time) time.Duration {
	if reading.heard == nil {
		return now.Sub(reading.began)
	}
	return now.Sub(reading.heard.silentSince(reading.began, now))
}

var backupFolderReadings = struct {
	sync.Mutex
	going map[*backupFolderReading]struct{}
}{going: map[*backupFolderReading]struct{}{}}

// begin starts read, unless the folder leaves another unanswered: nil then,
// and for how long.
func (reading *backupFolderReading) begin(app core.App, read func()) (*backupFolderReading, time.Duration) {
	readings := &backupFolderReadings
	readings.Lock()
	defer readings.Unlock()
	for other := range readings.going {
		if quiet := other.quiet(time.Now()); other.folder == reading.folder && quiet >= backupFolderSoon {
			return nil, quiet
		}
		if reading.heard == nil && other.heard == nil && other.backupFolderRead == reading.backupFolderRead {
			return other, 0
		}
	}
	reading.began, reading.done = time.Now(), make(chan struct{})
	readings.going[reading] = struct{}{}
	go func() {
		defer func() {
			readings.Lock()
			delete(readings.going, reading)
			readings.Unlock()
			close(reading.done)
		}()
		runGuarded(app, "backup folder read", read)
	}()
	return reading, 0
}

// readBackupFolderSoon answers what read finds in folder, or false where the
// folder doesn't answer in time; what names the thing read.
func readBackupFolderSoon[Answer any](what, folder string, read func() Answer) (Answer, bool) {
	var none Answer
	asked := &backupFolderReading{backupFolderRead: backupFolderRead{what, folder}}
	reading, _ := asked.begin(nil, func() { asked.answer = read() })
	if reading == nil {
		return none, false
	}
	wait := time.NewTimer(backupFolderSoon - time.Since(reading.began))
	defer wait.Stop()
	select {
	case <-reading.done:
		answer, found := reading.answer.(Answer)
		return answer, found
	case <-wait.C:
		return none, false
	}
}

// readBackupPlaceAnswering answers what read finds in a backup's place for
// someone who waits for it. One that is a folder is given up once it answers
// nothing, read left waiting there alone, so read answers no request itself;
// its stores are heard's (replicaPlaceHeard.over). A request to any other place
// ends by itself.
func readBackupPlaceAnswering[Answer any](app core.App, place storedScheduledBackup,
	read func(heard *replicaPlaceHeard) (Answer, error)) (Answer, error) {
	var none Answer
	heard := &replicaPlaceHeard{}
	if !place.inFolder() {
		return read(heard)
	}
	type told struct {
		answer Answer
		err    error
	}
	asked := &backupFolderReading{backupFolderRead: backupFolderRead{folder: place.Folder}, heard: heard}
	reading, quiet := asked.begin(app, func() {
		found := told{}
		found.err = guardedError(app, "backup folder read", func() (err error) {
			found.answer, err = read(heard)
			return err
		})
		asked.answer = found
	})
	if reading == nil {
		return none, backupPlaceStalled{quiet.Round(time.Second)}
	}
	look := time.NewTicker(time.Second)
	defer look.Stop()
	for {
		select {
		case <-reading.done:
			found, _ := reading.answer.(told)
			return found.answer, found.err
		case now := <-look.C:
			if reading.quiet(now) >= backupFolderSilent {
				return none, backupPlaceStalled{backupFolderSilent}
			}
		}
	}
}
