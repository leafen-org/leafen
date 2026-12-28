package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A person's account preferences — their language, and the display ones
// (the week's first day, dates, numbers, the time zone) — follow a change
// made elsewhere into their open screens: by their agent (its own request,
// leafen_call or `leafen setup language`), on another device or in another
// tab. The person's change sockets say {"account":true}
// (workspace_change_socket.go), and so does the socket every other screen of
// theirs holds, to those that hear of it (person_open_tell.go) — the start
// screen, a service's; and their open screens read them again
// (accountPreferencesEvents.ts, shared-web/src/accountLanguage.ts): a
// language other than the page's moves the page to it. (2026-11-29: an agent
// set its person's language, and their open app kept the old one until they
// reloaded it.)

// noteAccountPreferencesChanged marks, once the change commits (at once
// outside a transaction), the waits of the person's change sockets on every
// server watch — they say so within about a second —, and tells their other
// open screens.
func noteAccountPreferencesChanged(app core.App, userID string) {
	if app == nil || userID == "" {
		return
	}
	note := func() {
		markWaiters(func(waiter *workspacePageListWaiter) {
			if waiter.userID == userID {
				waiter.account = true
			}
		})
		TellScreens(accountScreensHear, []string{userID})
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				note()
			}
			return nil
		})
		return
	}
	note()
}
