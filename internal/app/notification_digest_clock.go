package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// A digest is due so long after the last (notificationDigestPeriod). One a
// clock that ran ahead sent has its next as far ahead as the clock had been
// once it was put back: it is brought back by whole periods, to its own time
// of day, and tells of the last period, as the one before it said nothing of
// it. One brought back by a clock that was only behind went at a later time
// already, and isn't sent again as that clock is put right.

// bringBackNotificationDigests brings the digests' next times within a period of now.
func bringBackNotificationDigests(app core.App, _, now time.Time) error {
	for _, kind := range []string{notificationDigestPageUpdates, notificationDigestWorkspace} {
		period := notificationDigestPeriod(kind)
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_notification_digests}} SET [[next_due_at]] = [[next_due_at]] - {:period} * (([[next_due_at]] - {:now} - 1) / {:period})
			WHERE [[kind]] = {:kind} AND [[next_due_at]] > {:ahead}
		`).Bind(dbx.Params{
			"kind": kind, "period": period.Milliseconds(), "now": now.UnixMilli(), "ahead": now.Add(period + clockback.Slack).UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// notificationDigestSince is from when a digest tells of the pages changed:
// the last one, or a period ago where that is still to come.
func notificationDigestSince(digest storedNotificationDigest, now time.Time) int64 {
	if clockback.Ahead(time.UnixMilli(digest.LastSentAt), now) {
		return now.Add(-notificationDigestPeriod(digest.Kind)).UnixMilli()
	}
	return digest.LastSentAt
}

// passOverNotificationDigest has a digest that was sent at its time or later
// already, and is late for it, wait for its next; false for one to be sent.
func passOverNotificationDigest(ctx context.Context, app core.App, digest storedNotificationDigest, now time.Time) (bool, error) {
	sent := time.UnixMilli(digest.LastSentAt)
	if !clockback.Passed(time.UnixMilli(digest.NextDueAt), sent, now) || clockback.Ahead(sent, now) {
		return false, nil
	}
	next := sent.Add(notificationDigestPeriod(digest.Kind))
	if !next.After(now) {
		return false, nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_notification_digests}} SET [[next_due_at]] = {:next} WHERE [[user_id]] = {:userId} AND [[kind]] = {:kind}`).
		WithContext(ctx).Bind(dbx.Params{"next": next.UnixMilli(), "userId": digest.UserID, "kind": digest.Kind}).Execute()
	return true, err
}
