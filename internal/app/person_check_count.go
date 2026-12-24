package app

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// What a person gives to prove it is them — at the login form their password
// and then a 2-step or recovery code, signed in those again or the server's
// name where that is all there is — is counted by their account, in one
// count (password_backoff.go): five wrong ones within fifteen minutes and
// the next waits a minute, then longer. So whoever holds a sign-in of the
// account's, or its password, guesses no faster at one than at another, and
// guessing at one slows the others. A right one starts the count over, but
// for the password of an account whose 2-step code is asked next: whoever
// guesses codes has the password, and logging in again would give them five
// more each time (thirty in six rounds, all checked). A passkey's prompt is
// neither counted nor waits: nothing of it can be guessed, and it is the
// person's way on meanwhile.

const personCheckLockNamespace = "person-check"

// personCheckWait is a check not made: the account's wrong ones lately leave
// it this long to wait.
type personCheckWait struct{ left time.Duration }

func (wait personCheckWait) Error() string {
	return countwords.Sprintf("%s: %d seconds left", errorCodePersonCheckWait, wait.seconds())
}

func (wait personCheckWait) seconds() int { return max(1, int(math.Ceil(wait.left.Seconds()))) }

func (wait personCheckWait) message() string {
	return countwords.Sprintf("Too many wrong passwords or codes for this account: try again in %d seconds.", wait.seconds())
}

// personCheckWrongs are the refusals that say what was given is wrong.
var personCheckWrongs = []error{errLoginCredentials, errPersonCheckRefused, errMFACodeInvalid, errMFARecoveryCodeInvalid,
	errMFAPasswordInvalid, errAccountPasswordCredentials, errReauthNameMismatch, errServerResetNameMismatch}

// personCheckWrong says a check's refusal is that what was given is wrong.
func personCheckWrong(err error) bool {
	return slices.ContainsFunc(personCheckWrongs, func(wrong error) bool { return errors.Is(err, wrong) })
}

// personCheckWaiting is an account's wait now, as the refusal of a check, or nil.
func personCheckWaiting(app core.App, userID string) error {
	_, err := personCheckCount(app, userID)
	return err
}

// personCheckCount is what an account has counted, or its wait now as the
// refusal of a check.
func personCheckCount(app core.App, userID string) (storedPasswordBackoff, error) {
	stored, err := loadPasswordBackoff(app, userID)
	if err != nil {
		return stored, err
	}
	if left := stored.left(time.Now()); left > 0 {
		return stored, personCheckWait{left: left}
	}
	return stored, nil
}

// countedPersonCheck makes one check of what an account's person gave, with
// what hangs on it, unless the account waits; a right one proves the person.
func countedPersonCheck(app core.App, userID string, check func() error) error {
	return countedCheck(app, userID, func() (bool, error) {
		err := check()
		return err == nil, err
	})
}

// countedCheck is countedPersonCheck for a check that a right answer may
// leave unfinished: check says whether the person is proven, and only then
// does the count start over. An account's checks go one at a time, so many
// sent at once are counted as they would be one after another; check runs in
// no transaction, as the count is written beside it.
func countedCheck(app core.App, userID string, check func() (proven bool, err error)) error {
	defer acquireProductOperationLock(personCheckLockNamespace, userID)()
	stored, err := personCheckCount(app, userID)
	if err != nil {
		return err
	}
	proven, err := check()
	counted := error(nil)
	if proven && stored != (storedPasswordBackoff{}) {
		counted = clearPasswordBackoff(app, userID)
	}
	if personCheckWrong(err) {
		counted = notePasswordFailure(app, userID, time.Now())
	}
	if counted != nil {
		app.Logger().Warn("leafen: a check that it is the person went uncounted", "error", counted)
	}
	return err
}

// answerPersonCheckWait answers a check refused for the account's wait with
// how long it is, and one whose 2-step code this server can't check, its
// settings key not opening the code's secret, with why and what is left;
// false for any other refusal.
func answerPersonCheckWait(event *core.RequestEvent, err error) (bool, error) {
	if errors.Is(err, errMFASecretUnreadable) {
		return true, apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeMFASecretUnreadable, mfaSecretUnreadableWords(), err)
	}
	wait := personCheckWait{}
	if !errors.As(err, &wait) {
		return false, nil
	}
	event.Response.Header().Set("Retry-After", strconv.Itoa(wait.seconds()))
	return true, apiError(event, http.StatusTooManyRequests, errorCodePersonCheckWait, wait.message())
}
