package app

import "time"

// A page copy, a block move, a page's workspace move and a wiki change try a
// window that failed again, going forward or taking back what they did, and
// one rule says how long each try rests first (retryRest): each failure
// rests twice as long as the one before, from the jobs' own quarter second
// up to five minutes, and the turn its window failed in ends there
// (applyDurableJobTurn). A failure of a moment then passes before the next
// try: tried again a quarter second later, which the turn took at once, a
// block move's or a page copy's three attempts went within milliseconds of
// each other and undid the work. Going forward, a job keeps the attempts its
// kind has, then goes back (scheduleBlockMoveFailure,
// schedulePageDuplicationFailure, schedulePageWorkspaceMoveFailure,
// scheduleWikiMutationFailure); a move whose blocks are all there ends
// without its landing (block_move_landing_failure.go).
//
// Taking back what a job did — a page copy's cleanup, a block move's or a
// page's workspace move's way back, a wiki change's cleanup — is tried again
// the same way, but not without end: the twelfth failure ends it (about nine
// minutes in all), so a step that fails every time — a defect that panics
// there, a page it goes back to that is gone — holds neither the job runner
// nor the pages it holds. Tried again at once, it went on hundreds of times
// a second for as long as the server ran, each try logged, its pages closed
// to everyone. How each kind ends then is its own (giveUpBlockMoveRollback,
// giveUpPageDuplicationCleanup, giveUpWikiCleaning). A workspace move going
// back, and a block move whose database is still on the page it went to,
// never stop part way and go on at the longest rest
// (schedulePageWorkspaceMoveFailure, blockMoveDatabasePartsAway). A busy or
// unavailable store is no failure here and isn't counted (settleReadyJobTurn).
const (
	undoMostAttempts  = 12
	undoRetryRestMost = 5 * time.Minute
)

// retryRest is the rest after a failed window of a job going forward or
// back, its attempts counted from 0 (a way back counts its own from 0 as it
// begins).
func retryRest(attempt int) time.Duration {
	attempt = min(max(attempt, 0), 20)
	if rest := durableJobReadyDelay << attempt; rest < undoRetryRestMost {
		return rest
	}
	return undoRetryRestMost
}

// undoAttemptsSpent says the attempt that just failed was an undo's last.
func undoAttemptsSpent(attempt int) bool {
	return attempt+1 >= undoMostAttempts
}
