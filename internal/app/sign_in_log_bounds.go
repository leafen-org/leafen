package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whoever reaches the server writes to its sign-in log without being logged
// in: each try at a way in that signs nobody in leaves a line, and nothing
// clears the log. How many it takes is decided here, for every such way
// (recordSignInTry) and for wrong app passwords (app_password_sign_in_log.go):
//
//   - A wrong password or 2-step code tried at an account is always written.
//     The account's own count keeps those few: past five it waits
//     (person_check_count.go).
//   - A try refused with nothing looked at — the account waits, the address
//     has an account already, the code or the answer isn't one of the
//     server's — is written as it first comes and then no oftener than
//     signInTryRepeat, for the same refusal from the same place about the same
//     account or named address; about neither, for the same program there.
//   - Of all but the first kind the log takes signInLinesTaken from one place
//     in appPasswordFailureWindow, whatever names are made up. The tries past
//     them are refused as before, and the server's log is told once.
//
// A sign-in is always written, as an account's lines of the first kind are:
// what one place sends in keeps none of them out. A password tried at an
// address no account has is one of the second kind, and takes as long past the
// lines the log takes as one at an account, or the time would tell which
// addresses have one (sign_in_no_account.go).

const (
	// signInLinesTaken is how many lines of tries that signed nobody in the
	// log takes from one place in appPasswordFailureWindow.
	signInLinesTaken = 10 * appPasswordFailuresPermitted

	// signInTryRepeat is how long the same refused try isn't written again
	// after its line.
	signInTryRepeat = appPasswordSignInRepeat
)

// The lines written from one place — an address, an IPv6 one by its /64, as
// the request limits count one — and, behind a hidden address
// (requestAddressHidden) or past a container's gateway or a loopback
// (requestLimitShare), from all the people there; the places whose lines past
// the count the server's log was told of; and the refused tries written in the
// last signInTryRepeat (signInTrySame).
var (
	signInLines       = newRequestWindowLimiter(signInLinesTaken, appPasswordFailureWindow)
	signInLinesHidden = newRequestWindowLimiter(signInLinesTaken*requestLimitHiddenShare, appPasswordFailureWindow)
	signInLinesUntold = newRequestWindowLimiter(1, appPasswordFailureWindow)
	signInTriesLately = newRequestWindowLimiter(1, signInTryRepeat)
)

// recordSignInTry writes a try at a way in that signed nobody in, unless the
// log takes no more like it from there; the answer is the same either way.
func recordSignInTry(app core.App, request *http.Request, attempt authAuditAttempt) (string, error) {
	compared := signInTryCompared(attempt)
	if compared && attempt.OwnerID != "" {
		return recordAuthAttempt(app, attempt)
	}
	now, same := time.Now(), ""
	if !compared && attempt.Outcome == authAuditOutcomeFailure {
		same = signInTrySame(request, attempt)
		if first, _ := signInTriesLately.admit(same, now); !first {
			return attempt.DiagnosticReference, nil
		}
	}
	reference, err := attempt.DiagnosticReference, error(nil)
	taken := signInLogTakes(app, request, now)
	switch {
	case taken:
		reference, err = recordAuthAttempt(app, attempt)
	case compared:
		writeAuthAttemptAndLetGo(app, attempt)
	}
	if same != "" && (!taken || err != nil) {
		signInTriesLately.forget(same)
	}
	return reference, err
}

var errAuthAttemptLetGo = errors.New("leafen: a login try's line is let go")

// writeAuthAttemptAndLetGo does the work of a line and keeps none.
func writeAuthAttemptAndLetGo(app core.App, attempt authAuditAttempt) {
	err := app.RunInTransaction(func(txApp core.App) error {
		if _, err := recordAuthAttemptInTransaction(txApp, attempt); err != nil {
			return err
		}
		return errAuthAttemptLetGo
	})
	if err != nil && !errors.Is(err, errAuthAttemptLetGo) {
		app.Logger().Warn("leafen: a refused login's line failed", "error", err)
	}
}

// signInTryCompared is whether what was given was compared with what an
// account has: a password, or a 2-step code, that nothing kept from being
// looked at — a wait, a request that doesn't read, a login that isn't waiting
// for its code any more, a code this server can't check.
func signInTryCompared(attempt authAuditAttempt) bool {
	switch attempt.ReasonCode {
	case errorCodePasswordWait, errorCodePersonCheckWait, errorCodeInvalidInput, errorCodeMFAChallengeInvalid, errorCodeMFASecretUnreadable:
		return false
	}
	switch attempt.Method {
	case authAuditMethodPasswordSignin, authAuditMethodMFATOTP, authAuditMethodMFARecovery:
		return attempt.Outcome == authAuditOutcomeFailure
	}
	return false
}

// signInTrySame is what makes two refused tries the same: where they came
// from, the refusal, and the account they are about or, where it has none, the
// address they named; about neither, the program, the sender's to make up as
// the address is. The program is no part of an account's, whose own log its
// lines would fill, nor of a named address's: written each time there alone,
// it would tell that no account has it.
func signInTrySame(request *http.Request, attempt authAuditAttempt) string {
	about := []string{attempt.OwnerID}
	switch {
	case attempt.OwnerID != "":
	case attempt.TargetEmail != "":
		about = []string{"", attempt.TargetEmail}
	default:
		about = []string{"", "", attempt.Metadata.UserAgent}
	}
	return strings.Join(append([]string{requestLimitAddress(requestClientAddress(request)), attempt.Method, attempt.Phase, attempt.ReasonCode}, about...),
		appPasswordSignInPairSplitter)
}

// signInLogTakes is whether the sign-in log takes another line of a try that
// signed nobody in from where a request comes from. The first one it doesn't
// take is told to the server's log, once a window.
func signInLogTakes(app core.App, request *http.Request, now time.Time) bool {
	lines, address, share := signInLines, requestLimitAddress(requestClientAddress(request)), requestLimitShare(request)
	if requestAddressHidden(request) {
		lines, share = signInLinesHidden, ""
	}
	taken, _ := lines.admit(address, now)
	// Past a container's gateway or a loopback, with all the people named there too.
	if taken && share != "" {
		if taken, _ = signInLinesHidden.admit(share, now); !taken {
			lines.refund(address)
			lines, address = signInLinesHidden, share
		}
	}
	if !taken {
		if first, _ := signInLinesUntold.admit(address, now); first {
			app.Logger().Warn("leafen: more refused logins from one address than the sign-in log takes; the rest are refused without a line each",
				"address", address, "lines", lines.limit, "window", appPasswordFailureWindow.String())
		}
	}
	return taken
}
