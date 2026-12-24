package app

import "time"

// Every job ends, whatever its kind: what makes it try a turn again has a
// bound. A busy or unavailable store passes (sqlite_errors.go), so a job
// whose turn finds it so is tried again from where it was, its attempts
// untouched — for at most durableJobStoreRetryBudget of such turns one after
// another. Past it, the failure is the job's own, which its kind counts among
// its attempts or ends with, undoing what it began and letting go of what it
// holds: a turn that keeps finding the store busy while other work goes
// through is one too large for it, and waiting longer only keeps its holds.
// The bound runs from the server's start, so a job caught so before an
// upgrade is let go within it.

// durableJobStoreRetryBudget is how long a job's turns may find the store
// busy or unavailable one after another and still be tried again for it.
const durableJobStoreRetryBudget = time.Hour

// storeRetryLeft reports whether a job whose turn found the store busy or
// unavailable may be tried again for it, its run of such turns starting at
// the first; once the run has lasted durableJobStoreRetryBudget, it is
// forgotten and the failure goes to the job's kind.
func (r *durableJobRunner) storeRetryLeft(jobID string) bool {
	now := r.clock.now().UnixMilli()
	first, _ := r.storeRetries.LoadOrStore(jobID, now)
	if now-first.(int64) < durableJobStoreRetryBudget.Milliseconds() {
		return true
	}
	r.storeRetries.Delete(jobID)
	return false
}

// storeRetriesOver ends a job's run of turns that found the store busy:
// one went through, or the job is no longer waiting.
func (r *durableJobRunner) storeRetriesOver(jobID string) {
	r.storeRetries.Delete(jobID)
}
