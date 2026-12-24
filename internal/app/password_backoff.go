package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Password sign-in slows down per account: five wrong passwords or codes to
// one account within fifteen minutes, from any address, and its next waits a
// minute, answered at once without hashing; each wrong one after a wait
// doubles it — 2, 4, 8 minutes — up to 15. It never locks: an attacker
// can't keep the owner out for longer than the cap by guessing, and the
// owner can still come in by a signed-in device's code, a passkey or SSO,
// which never wait. At the cap a guesser gets four tries an hour. Logging
// in starts the count over, and so does a quiet quarter hour. What is
// counted, and how many at once, is person_check_count.go's.

const (
	passwordBackoffWindow    = 15 * time.Minute
	passwordBackoffThreshold = 5
	passwordBackoffFirst     = time.Minute
	passwordBackoffCap       = 15 * time.Minute
)

type storedPasswordBackoff struct {
	Failures    int   `db:"failures"`
	WindowStart int64 `db:"window_start"`
	Level       int   `db:"level"`
	WaitUntil   int64 `db:"wait_until"`
	LastFailure int64 `db:"last_failure"`
}

func loadPasswordBackoff(app core.App, userID string) (storedPasswordBackoff, error) {
	var stored storedPasswordBackoff
	err := app.DB().NewQuery(`
		SELECT [[failures]], [[window_start]], [[level]], [[wait_until]], [[last_failure]]
		FROM {{leafen_password_backoff}} WHERE [[user_id]] = {:userId}
	`).Bind(dbx.Params{"userId": userID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return storedPasswordBackoff{}, nil
	}
	return stored, err
}

// left is how long the account waits now; zero or less when it doesn't.
func (stored storedPasswordBackoff) left(now time.Time) time.Duration {
	return time.UnixMilli(stored.WaitUntil).Sub(now)
}

// quiet is a count whose last wrong password is a quarter hour past, with no
// wait left: the next one starts it over.
func (stored storedPasswordBackoff) quiet(now time.Time) bool {
	at := now.UnixMilli()
	return stored.LastFailure > 0 && at-stored.LastFailure > passwordBackoffWindow.Milliseconds() && at >= stored.WaitUntil
}

// failed is the count after another wrong password or code, which starts or
// lengthens its wait.
func (stored storedPasswordBackoff) failed(now time.Time) storedPasswordBackoff {
	at := now.UnixMilli()
	// A quiet quarter hour past any wait starts over.
	if stored.quiet(now) {
		stored = storedPasswordBackoff{}
	}
	if stored.Level > 0 {
		// Waited before: each wrong password after it doubles the wait.
		stored.Level++
		stored.WaitUntil = at + passwordBackoffFor(stored.Level).Milliseconds()
	} else {
		if stored.WindowStart == 0 || at-stored.WindowStart > passwordBackoffWindow.Milliseconds() {
			stored.Failures, stored.WindowStart = 0, at
		}
		stored.Failures++
		if stored.Failures >= passwordBackoffThreshold {
			stored.Level, stored.Failures = 1, 0
			stored.WaitUntil = at + passwordBackoffFor(1).Milliseconds()
		}
	}
	stored.LastFailure = at
	return stored
}

// passwordBackoffFor is the wait the backoff's level gives.
func passwordBackoffFor(level int) time.Duration {
	wait := passwordBackoffFirst
	for step := 1; step < level && wait < passwordBackoffCap; step++ {
		wait *= 2
	}
	return min(wait, passwordBackoffCap)
}

// notePasswordFailure counts a wrong password or code to an account and
// starts or lengthens its wait.
func notePasswordFailure(app core.App, userID string, now time.Time) error {
	return app.RunInTransaction(func(txApp core.App) error {
		stored, err := loadPasswordBackoff(txApp, userID)
		if err != nil {
			return err
		}
		stored = stored.failed(now)
		_, err = txApp.DB().NewQuery(`
			INSERT INTO {{leafen_password_backoff}}
				([[user_id]], [[failures]], [[window_start]], [[level]], [[wait_until]], [[last_failure]])
			VALUES ({:userId}, {:failures}, {:windowStart}, {:level}, {:waitUntil}, {:lastFailure})
			ON CONFLICT ([[user_id]]) DO UPDATE SET [[failures]] = excluded.[[failures]],
				[[window_start]] = excluded.[[window_start]], [[level]] = excluded.[[level]],
				[[wait_until]] = excluded.[[wait_until]], [[last_failure]] = excluded.[[last_failure]]
		`).Bind(dbx.Params{"userId": userID, "failures": stored.Failures, "windowStart": stored.WindowStart,
			"level": stored.Level, "waitUntil": stored.WaitUntil, "lastFailure": stored.LastFailure}).Execute()
		return err
	})
}

// clearPasswordBackoff starts an account's count over once its person is proven.
func clearPasswordBackoff(app core.App, userID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_password_backoff}} WHERE [[user_id]] = {:userId}`).
		Bind(dbx.Params{"userId": userID}).Execute()
	return err
}
