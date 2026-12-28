package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// tellSignInNews tells the services that keep a record of their people's
// logins of one: somebody logged in, was refused, or logged out. They hear who
// and when, never from where, which the server's own login records keep. Told
// once the change is saved, apart from the login, which never waits on it. One
// refused is told of an account that was named rightly alone; what was typed
// for no account is nobody's.
func tellSignInNews(app core.App, userID string, news account.SignInNews) {
	if userID == "" {
		return
	}
	at := time.Now()
	tell := func() {
		for _, service := range servicesOn() {
			if service.SignInNews == nil {
				continue
			}
			go runGuarded(app, service.Name+" login news", func() {
				ctx, done := context.WithTimeout(context.Background(), time.Minute)
				defer done()
				service.SignInNews(ctx, userID, news, at)
			})
		}
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				tell()
			}
			return nil
		})
		return
	}
	tell()
}

// signInNewsOf is what a login attempt is to the services, "" for one they
// don't hear of: a first step the second still follows; an app password, which
// signs a mail or calendar app in again each time it asks; somebody signing up
// with an address an account has, which is no login; and one refused while the
// account waits out wrong passwords, which nothing was looked at of. Whoever
// knows an address sends the last two as fast as the server answers, and what
// the services keep of logins isn't cleared.
func signInNewsOf(attempt authAuditAttempt) account.SignInNews {
	switch {
	case attempt.Method == authAuditMethodAppPassword:
		return ""
	case attempt.Outcome == authAuditOutcomeFailure && (attempt.Method == authAuditMethodPasswordSignup ||
		attempt.ReasonCode == errorCodePasswordWait || attempt.ReasonCode == errorCodePersonCheckWait):
		return ""
	case attempt.Outcome == authAuditOutcomeFailure:
		return account.SignInRefused
	case attempt.Phase == authAuditPhaseVerify:
		return account.SignedIn
	}
	return ""
}
