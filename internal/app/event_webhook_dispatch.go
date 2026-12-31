package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// eventWebhookEventRests are the events gone past a while, each having failed
// to be handed out (runner_item_rests.go).
func eventWebhookEventRests(app core.App) *itemRests {
	return runnerItemRests(app, "webhook events", eventWebhookFailureDelay)
}

// dispatchEventWebhookEvents hands due events to their subscriptions, each as
// a delivery, in order. One that fails rests while those after it go out: what
// of it reached a subscription already stands, and its next try hands it to
// the others.
func dispatchEventWebhookEvents(app core.App, now time.Time) error {
	rests := eventWebhookEventRests(app)
	return app.RunInTransaction(func(txApp core.App) error {
		events, params := []storedEventWebhookEvent{}, dbx.Params{"now": now.UnixMilli(), "limit": eventWebhookTurnBatch}
		if err := txApp.DB().NewQuery(`SELECT [[sequence]], [[id]], [[workspace_id]], [[type]], [[entity_id]],
				[[entity_type]], [[page_id]], [[authors_json]], [[data_json]], [[occurred_at]]
			FROM {{leafen_webhook_events}} WHERE [[dispatched]] = 0 AND [[dispatch_after]] <= {:now}` + rests.leavesOut("[[id]]", params, now) + `
			ORDER BY [[sequence]] LIMIT {:limit}`).Bind(params).All(&events); err != nil {
			return err
		}
		// An event still gathering its page's quick edits holds back the
		// workspace's events after it, so they go out in order.
		holds := []struct {
			WorkspaceID string `db:"workspace_id"`
			Sequence    int64  `db:"sequence"`
		}{}
		// An upload's expiry, told when it comes, holds back nothing.
		if err := txApp.DB().NewQuery(`SELECT [[workspace_id]], MIN([[sequence]]) AS [[sequence]] FROM {{leafen_webhook_events}}
			WHERE [[dispatched]] = 0 AND [[dispatch_after]] > {:now} AND [[type]] != {:expiry} GROUP BY [[workspace_id]]`).
			Bind(dbx.Params{"now": now.UnixMilli(), "expiry": eventWebhookFileUploadExpired}).All(&holds); err != nil {
			return err
		}
		held := map[string]int64{}
		for _, hold := range holds {
			held[hold.WorkspaceID] = hold.Sequence
		}
		subscriptions := map[string][]storedEventWebhookSubscription{}
		for _, event := range events {
			if first, holding := held[event.WorkspaceID]; holding && event.Sequence > first {
				continue
			}
			// A defect met in one is its failure alone (panic_guard.go).
			err := guardedError(app, "webhook event", func() error {
				return dispatchEventWebhookEvent(txApp, event, subscriptions, now)
			})
			if err == nil {
				rests.done(event.ID)
			} else if rests.failed(event.ID, err, now) {
				logDurableJobDiagnostic(app, errorCodeEventWebhookFailed, newDiagnosticReference(), "", "event-webhook.dispatch", event.Type, err)
			} else {
				return err
			}
		}
		return nil
	})
}

// dispatchRestoredWebhookEvents hands out what still waited to be as a backup
// was made, for the deliveries to be settled unsent with the others
// (settleUnsent): one that can't be is let go of, as it isn't to go either way.
// An upload's expiry, told when it comes, waits on.
func dispatchRestoredWebhookEvents(txApp core.App, now time.Time) error {
	events := []storedEventWebhookEvent{}
	if err := txApp.DB().NewQuery(`SELECT [[sequence]], [[id]], [[workspace_id]], [[type]], [[entity_id]],
			[[entity_type]], [[page_id]], [[authors_json]], [[data_json]], [[occurred_at]]
		FROM {{leafen_webhook_events}} WHERE [[dispatched]] = 0 AND ([[type]] != {:expiry} OR [[dispatch_after]] <= {:now}) ORDER BY [[sequence]]`).
		Bind(dbx.Params{"now": now.UnixMilli(), "expiry": eventWebhookFileUploadExpired}).All(&events); err != nil {
		return err
	}
	subscriptions := map[string][]storedEventWebhookSubscription{}
	for _, event := range events {
		err := guardedError(txApp, "webhook event", func() error {
			return dispatchEventWebhookEvent(txApp, event, subscriptions, now)
		})
		if err == nil {
			continue
		}
		txApp.Logger().Warn("leafen restore: an event a webhook waited for has no record of staying unsent", "type", event.Type, "error", err)
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_webhook_events}} SET [[dispatched]] = 1 WHERE [[sequence]] = {:sequence}`).
			Bind(dbx.Params{"sequence": event.Sequence}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// dispatchEventWebhookEvent makes an event's delivery for each subscription
// of its workspace that hears of it, the workspace's subscriptions read once
// a turn into subscriptions.
func dispatchEventWebhookEvent(
	txApp core.App, event storedEventWebhookEvent, subscriptions map[string][]storedEventWebhookSubscription, now time.Time,
) error {
	listed, loaded := subscriptions[event.WorkspaceID]
	if !loaded {
		if err := txApp.DB().NewQuery(`SELECT ` + eventWebhookSubscriptionColumns + `
			FROM {{leafen_webhook_subscriptions}} WHERE [[workspace_id]] = {:workspace} AND [[active]] = 1`).
			Bind(dbx.Params{"workspace": event.WorkspaceID}).All(&listed); err != nil {
			return err
		}
		subscriptions[event.WorkspaceID] = listed
	}
	for _, subscription := range listed {
		// One waiting for its verification token hears nothing yet.
		if subscription.VerifyState != "" {
			continue
		}
		types := []string{}
		if json.Unmarshal([]byte(subscription.EventTypesJSON), &types) != nil || !containsString(types, event.Type) {
			continue
		}
		var body []byte
		if subscription.Kind == notionWebhookKind {
			grant, visible := notionWebhookGrantMaySee(txApp, subscription, event.PageID)
			if !visible {
				continue
			}
			told, left, err := eventWebhookAsRead(txApp, grant.OwnerID, event)
			if err != nil {
				return err
			}
			if !left {
				continue
			}
			built, send, err := notionWebhookBody(txApp, subscription, grant, told)
			if err != nil || !send {
				continue
			}
			body = built
		} else {
			if !eventWebhookSubscriptionMaySee(txApp, subscription, event.PageID) {
				continue
			}
			told, left, err := eventWebhookAsRead(txApp, subscription.OwnerID, event)
			if err != nil {
				return err
			}
			if !left {
				continue
			}
			built, err := eventWebhookBody(subscription, told)
			if err != nil {
				return err
			}
			body = built
		}
		if err := insertEventWebhookDelivery(txApp, subscription.ID, event, body, now); err != nil {
			return err
		}
	}
	_, err := txApp.DB().NewQuery(`UPDATE {{leafen_webhook_events}} SET [[dispatched]] = 1 WHERE [[sequence]] = {:sequence}`).
		Bind(dbx.Params{"sequence": event.Sequence}).Execute()
	return err
}

func insertEventWebhookDelivery(app core.App, subscriptionID string, event storedEventWebhookEvent, body []byte, now time.Time) error {
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_webhook_deliveries}}
		([[id]], [[subscription_id]], [[event_id]], [[event_type]], [[entity_id]], [[sequence]], [[body_json]],
			[[state]], [[next_attempt_at]], [[created]])
		VALUES ({:id}, {:subscription}, {:event}, {:type}, {:entity}, {:sequence}, {:body}, {:state}, {:now}, {:now})`).
		Bind(dbx.Params{
			"id": eventWebhookID(), "subscription": subscriptionID, "event": event.ID, "type": event.Type,
			"entity": event.EntityID, "sequence": event.Sequence, "body": string(body),
			"state": eventWebhookDeliveryStatePending, "now": now.UnixMilli(),
		}).Execute()
	return err
}
