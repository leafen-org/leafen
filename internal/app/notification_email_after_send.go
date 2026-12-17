package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// What a mail server answered is written to the email's row as it answers,
// and that write holds on while the store is busy or unavailable — another
// program, a backup or a long write holding the write lock — trying again as
// the busy store's rule has a turn do (runnerTurnBusyDelay). Given up at
// once, the row still read as unsent and the email went again: with another
// program taking the write lock as the server answered, each person got the
// same email twice (NAS-class server). What a runner sends from its rows
// all keeps it: activity emails and web pushes (internal/delivery), digests,
// invitations, workspace adds, managed users' notices, Slack messages and
// webhooks.

// emailSettleHold is how long the write of a mail server's answer holds on,
// the time an activity email's claim keeps it.
const emailSettleHold = delivery.MailLease - runnerTurnBusyDelay

// holdSettleAfterSend makes settle, the write of a mail server's answer, and
// makes it again while the store is busy or unavailable, till `until`
// (delivery.HoldAfterSend).
func holdSettleAfterSend(ctx context.Context, app core.App, operation string, until time.Time, settle func() error) error {
	return delivery.HoldAfterSend(ctx, until, runnerTurnBusyDelay, storePassing,
		func(err error) { logRunnerTurnWait(app, operation, err) }, settle)
}
