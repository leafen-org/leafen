package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// goOnByClockPutBack has what waits by the server's clock go on once that ran
// ahead, was put back and stayed so (internal/clockback), counted from the first
// minute it said: what comes again at set times — a database's automations, the
// templates that repeat and the digests —, the work of the data's own that waits
// (clock_back_waiting.go), and the mails and pushes of the documents and of every
// service (delivery.Server.ClockPutBack).
//
// A service with work of its own at set times finds the clock by itself, where
// it looks at that work: the apps' schedules, the messenger's reminders.
func goOnByClockPutBack(app core.App, from, now time.Time) error {
	for _, goOn := range []func(core.App, time.Time, time.Time) error{
		bringBackDatabaseAutomationSchedules, bringBackDatabaseTemplateRepeats, bringBackNotificationDigests, bringBackWaitingWork,
	} {
		if err := goOn(app, from, now); err != nil {
			return err
		}
	}
	documentsDeliveryOf(app).server.ClockPutBack()
	return nil
}
