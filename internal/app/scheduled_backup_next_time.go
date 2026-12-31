package app

import (
	"time"

	"leafen.org/leafen/internal/clockback"
)

// A scheduled backup keeps two times apart: its own, the time it runs at
// every interval (next_run_at), and, after a run that failed, a try again an
// hour on, which goes by the run's end (last_finished_at). A run that worked
// takes the second away and leaves the first where the schedule holds it:
// kept together in one time, a backup asked for that worked after two failed
// kept the hour's try as the next one, and every day's backup moved to that
// hour (2026-12-09: 2:07 became 3:12). The same for every place a backup
// goes, a folder, WebDAV or S3.

// scheduledBackupDueAt is when the next backup is due: the schedule's own
// time, or sooner the try again after a run that failed. A backup kept from
// a place off this machine for want of protection is no run that failed: it
// waits for its protection (refuseUnsealed).
func scheduledBackupDueAt(schedule storedScheduledBackup, now time.Time) time.Time {
	own := time.UnixMilli(scheduledBackupOwnTime(schedule, now))
	if schedule.LastErrorCode == "" || schedule.LastErrorCode == errorCodeBackupProtectionRequired ||
		schedule.LastFinishedAt <= 0 {
		return own
	}
	again := time.UnixMilli(schedule.LastFinishedAt).Add(scheduledBackupRetryWait(schedule.IntervalHours))
	if again.Before(own) {
		return again
	}
	return own
}

// scheduledBackupOwnTime is the schedule's own time as the clock stands now. It
// is never more than an interval away as it is set: one that is was set by a
// clock that ran ahead and was put back since, and is brought back by whole
// intervals, at the same time of day. Left as it was, a server whose clock had
// been ten days ahead made no backup for ten days, and said nothing (2026-12-29).
// A clock that may be the wrong one itself changes nothing (scheduledBackupClockUnsure).
func scheduledBackupOwnTime(schedule storedScheduledBackup, now time.Time) int64 {
	interval := (time.Duration(max(schedule.IntervalHours, 1)) * time.Hour).Milliseconds()
	over := schedule.NextRunAt - now.UnixMilli() - interval
	if schedule.NextRunAt <= 0 || over <= clockback.Slack.Milliseconds() || scheduledBackupClockUnsure(now) {
		return schedule.NextRunAt
	}
	return schedule.NextRunAt - (over+interval-1)/interval*interval
}

// scheduledBackupClockUnsure says whether the clock may be behind the time it is,
// so that what is still to come by it needn't have been made by one that ran
// ahead: it says a moment from before this program was made, or the server just
// started, and a device that keeps no time while it is off starts days behind
// until the network puts its clock right.
func scheduledBackupClockUnsure(now time.Time) bool {
	return now.Before(serverProgramMadeAt()) || time.Since(serverBuildState.startedAt) < clockback.Stays
}

// scheduledBackupRetryWait is how long a failed run waits to try again: an
// hour, or the interval where that is shorter.
func scheduledBackupRetryWait(intervalHours int) time.Duration {
	return min(scheduledBackupRetryDelay, time.Duration(intervalHours)*time.Hour)
}

// scheduledBackupOwnTimeAfter is the schedule's own time after a run that
// started at `started`: the time it held, when still to come (a backup asked
// for, or a try again, between two of its own), else moved on by whole
// intervals past the run; none yet (backups just turned on), an interval
// after the run.
func scheduledBackupOwnTimeAfter(own int64, intervalHours int, started time.Time) time.Time {
	interval := time.Duration(max(intervalHours, 1)) * time.Hour
	if own <= 0 {
		return started.Add(interval)
	}
	next := time.UnixMilli(own)
	if next.After(started) {
		return next
	}
	return next.Add((started.Sub(next)/interval + 1) * interval)
}
