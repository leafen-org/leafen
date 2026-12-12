package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A button's webhook that does not go through makes its press say the run
// failed: "버튼 실행에 실패했습니다." in place of what it made and changed,
// about a second after the press, the webhook first, between or last. The
// run stops at that webhook: what a step before it made or opened stays,
// and no step after it runs, as a webhook ends its run's turn
// (planInteractiveAutomationActionTurn) and the next turn waits for it. The
// turn's answer waits for its webhook's first try, as long as one try may
// take; one not tried by then is taken as sent.
const interactiveAutomationWebhookWait = databaseAutomationDeliveryRequestTimeout + 2*time.Second

const interactiveAutomationWebhookPoll = 50 * time.Millisecond

// interactiveAutomationOutcomeActions names the step each of a run's
// outcomes came from, in order: each opening step from the first the run
// planned gives one (interactiveAutomationPlan's Outcomes).
func interactiveAutomationOutcomeActions(actions []interactiveAutomationAction, count int) []string {
	ids := make([]string, 0, count)
	for _, action := range actions {
		if len(ids) == count {
			break
		}
		switch action.Type {
		case interactiveAutomationActionOpenPage, interactiveAutomationActionOpenForm, interactiveAutomationActionOpenUrl:
			ids = append(ids, action.ID)
		}
	}
	return ids
}

// interactiveAutomationFailedWebhook waits for the first try of the webhooks
// among a run's deliveries and names the first of its steps whose webhook
// did not go through, or none.
func interactiveAutomationFailedWebhook(
	ctx context.Context, app core.App, deliveryIDs []string, actions []interactiveAutomationAction,
) (string, error) {
	if len(deliveryIDs) == 0 {
		return "", nil
	}
	ids := make([]any, 0, len(deliveryIDs))
	for _, id := range deliveryIDs {
		ids = append(ids, id)
	}
	deadline := time.Now().Add(interactiveAutomationWebhookWait)
	for {
		var rows []struct {
			ActionID string `db:"action_id"`
			State    string `db:"state"`
		}
		err := app.DB().Select("action_id", "state").From("leafen_database_automation_deliveries").
			Where(dbx.In("id", ids...)).AndWhere(dbx.HashExp{"channel": databaseAutomationDeliveryWebhook}).All(&rows)
		if err != nil {
			return "", err
		}
		failed, waiting := map[string]bool{}, false
		for _, row := range rows {
			switch row.State {
			case databaseAutomationDeliveryPending, databaseAutomationDeliveryClaimed:
				waiting = true
			case databaseAutomationDeliveryRetrying, databaseAutomationDeliveryFailed, databaseAutomationDeliveryStale:
				failed[row.ActionID] = true
			}
		}
		if !waiting || !time.Now().Before(deadline) {
			for _, action := range actions {
				if failed[action.ID] {
					return action.ID, nil
				}
			}
			return "", nil
		}
		select {
		case <-ctx.Done():
			return "", nil
		case <-time.After(interactiveAutomationWebhookPoll):
		}
	}
}

// interactiveAutomationOutcomesBefore keeps the outcomes of the steps before
// the one named, which a run that failed there still opens.
func interactiveAutomationOutcomesBefore(
	outcomes []interactiveAutomationOutcome, outcomeActions []string, actions []interactiveAutomationAction, failedActionID string,
) []interactiveAutomationOutcome {
	order := map[string]int{}
	for index, action := range actions {
		order[action.ID] = index
	}
	stop, known := order[failedActionID]
	if !known || len(outcomeActions) != len(outcomes) {
		return outcomes
	}
	kept := make([]interactiveAutomationOutcome, 0, len(outcomes))
	for index, outcome := range outcomes {
		if at, ok := order[outcomeActions[index]]; ok && at < stop {
			kept = append(kept, outcome)
		}
	}
	return kept
}
