package platform

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	sqlitelib "modernc.org/sqlite/lib"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/keptroom"
)

// The apps stop taking what is new before the server is short of disk space
// for its people: under the apps' line (the server's to say:
// account.Checks.AppsDiskLow) nothing new is kept of theirs — rows put in or
// changed by their SQL, files, what changes a kept room's document, what they
// set to do later, webhooks —, which answers disk_low, while everything still
// reads, and what is there can still be taken away, which is how room comes
// back. The platform's own notes of what it did go on, or it would do it twice.

// diskLow says the disk the server's data is on is under the apps' line.
func (service *Service) diskLow() bool {
	return service.checks.AppsDiskLow != nil && service.checks.AppsDiskLow(false)
}

// filesDiskLow says the disk stored files are on is, which may be another.
func (service *Service) filesDiskLow() bool {
	return service.checks.AppsDiskLow != nil && service.checks.AppsDiskLow(true)
}

// errDiskLow is something new not kept for it.
var errDiskLow = saysNo(reasonDiskLow, "The server is short of disk space: nothing new is kept until there is room, though everything still reads and can be deleted.")

// noRoom says whether what last failed did for a disk with no room left.
func (data *appData) noRoom() bool {
	code := sqlitelib.Xsqlite3_extended_errcode(data.tls, data.handle)
	return code&0xff == sqlitelib.SQLITE_FULL || code == sqlitelib.SQLITE_IOERR_SHMSIZE
}

// keepNote keeps one of the platform's own notes in platform.db. On a disk with
// no room at all the file's log is emptied first and the note tried once more:
// the room its earlier pages took is enough for the next few.
func (service *Service) keepNote(ctx context.Context, note func() error) error {
	err := note()
	if !keptroom.Full(err) {
		return err
	}
	if emptied, _ := keptroom.EmptyLog(ctx, filepath.Join(service.folder, FileName)); !emptied {
		return err
	}
	return note()
}

// errUnnoted is a run whose beginning couldn't be noted: it doesn't begin, as
// one that found no place doesn't, and waits. Run all the same, it was run
// again at each look, its end as little kept as its beginning.
var errUnnoted = fmt.Errorf("%w: its beginning couldn't be kept", errAppBusy)

// timesHeld is what the apps do at set times, held up by a disk with no room
// to note it on (queueDue), as the administrators are told of it.
type timesHeld struct {
	// since is the minute it began, zero while none is held up, and told says
	// the administrators heard of it, or that there is no one to tell.
	since time.Time
	told  bool
}

// holdTimes notes that what came due at a minute couldn't be kept for want of
// room, and tells the administrators: at once where the disk has the room for
// that, else at the looks after it, those once there is room too.
func (service *Service) holdTimes(ctx context.Context, held *timesHeld, minute time.Time) {
	if held.since.IsZero() {
		*held = timesHeld{since: minute}
		panicLog.Error("leafen apps: the disk has no room left, and what the apps do at set times waits for some", "service", Name, "since", stamp(minute))
	}
	service.tellTimesHeld(ctx, held)
}

// letTimesGo ends it, once what came due is kept again.
func (service *Service) letTimesGo(ctx context.Context, held *timesHeld) {
	if held.since.IsZero() {
		return
	}
	if service.tellTimesHeld(ctx, held); held.told {
		*held = timesHeld{}
	}
}

// tellTimesHeld tells them once a day: a disk that finds a little room and
// loses it again is full anew each minute. Mostly they hear of it once there is
// room, a full disk having none for the notice either, and its words say so.
func (service *Service) tellTimesHeld(ctx context.Context, held *timesHeld) {
	if held.told {
		return
	}
	if service.checks.TellAdministrators == nil {
		held.told = true
		return
	}
	held.told = service.checks.TellAdministrators(ctx, account.AppNotice{Kind: account.AppTimesHeld, Key: held.since.UTC().Format(time.DateOnly), Target: adminPage("")}) == nil
}
