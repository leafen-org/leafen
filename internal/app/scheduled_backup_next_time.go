package app

import "time"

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
func scheduledBackupDueAt(schedule storedScheduledBackup) time.Time {
	own := time.UnixMilli(schedule.NextRunAt)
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
