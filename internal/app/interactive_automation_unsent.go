package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// What a button's run sends outside — an email, a webhook, a Slack message —
// goes out after its steps are saved, and its answer waits for the first try
// of each, so that it can say which step didn't go out and why (`unsent`),
// to an agent in words and to a screen by the reason, which it puts in the
// reader's language with the way to what mends it. Before, a button on a
// server that sends no email answered as one whose email had gone, and a
// webhook's failure named neither the step nor the reason.
//
// A webhook ends its run's turn (planInteractiveAutomationActionTurn), and
// one that doesn't go through ends the run: what a step before it made or
// opened stays, and no step after it runs. An email or a Slack message
// leaves the other steps as they are.
const (
	interactiveAutomationWebhookWait = databaseAutomationDeliveryRequestTimeout + 2*time.Second
	// An email's or a Slack message's first try is waited for as long as a mail
	// server is given to answer; one not tried by then is taken as sent.
	interactiveAutomationMessageWait = delivery.MailTimeout + time.Second
	interactiveAutomationUnsentPoll  = 50 * time.Millisecond
)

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

type interactiveAutomationOutsideDelivery struct {
	ActionID  string `db:"action_id"`
	Channel   string `db:"channel"`
	State     string `db:"state"`
	LastError string `db:"last_error"`
}

func (sent interactiveAutomationOutsideDelivery) waiting() bool {
	return sent.State == databaseAutomationDeliveryPending || sent.State == databaseAutomationDeliveryClaimed
}

// interactiveAutomationUnsent waits for the first try of what a run's turn
// sends outside and says the steps that didn't go out, in their order.
// actions are the turn's and those after it, the first of them the button's
// step begin, from 0.
func interactiveAutomationUnsent(
	ctx context.Context, app core.App, deliveryIDs []string, actions []interactiveAutomationAction, begin int,
) ([]interactiveAutomationUnsentStep, error) {
	if len(deliveryIDs) == 0 {
		return nil, nil
	}
	ids := make([]any, 0, len(deliveryIDs))
	for _, id := range deliveryIDs {
		ids = append(ids, id)
	}
	read := func() (rows []interactiveAutomationOutsideDelivery, err error) {
		err = app.DB().Select("action_id", "channel", "state", "last_error").From("leafen_database_automation_deliveries").
			Where(dbx.In("id", ids...)).AndWhere(dbx.NewExp("[[channel]] <> {:inbox}", dbx.Params{"inbox": databaseAutomationDeliveryNotification})).All(&rows)
		return rows, err
	}
	rows, err := read()
	if err != nil {
		return nil, err
	}
	// A server that sends no email is known without waiting for a try.
	emailOff := false
	if slices.ContainsFunc(rows, func(row interactiveAutomationOutsideDelivery) bool {
		return row.Channel == databaseAutomationDeliveryEmail
	}) {
		sends, err := databaseAutomationServerSendsEmail(app)
		if err != nil {
			return nil, err
		}
		emailOff = !sends
	}
	began := time.Now()
	awaited := func(row interactiveAutomationOutsideDelivery) bool {
		if !row.waiting() || row.Channel == databaseAutomationDeliveryEmail && emailOff {
			return false
		}
		wait := interactiveAutomationMessageWait
		if row.Channel == databaseAutomationDeliveryWebhook {
			wait = interactiveAutomationWebhookWait
		}
		return time.Since(began) < wait
	}
	for slices.ContainsFunc(rows, awaited) {
		select {
		case <-ctx.Done():
			return nil, nil
		case <-time.After(interactiveAutomationUnsentPoll):
		}
		if rows, err = read(); err != nil {
			return nil, err
		}
	}
	byAction := map[string]interactiveAutomationOutsideDelivery{}
	for _, row := range rows {
		if row.Channel == databaseAutomationDeliveryEmail && emailOff && row.State != databaseAutomationDeliverySucceeded {
			row.State, row.LastError = databaseAutomationDeliveryFailed, databaseAutomationPausedReasonEmailOff
		}
		if !row.waiting() && row.State != databaseAutomationDeliverySucceeded {
			byAction[row.ActionID] = row
		}
	}
	unsent := []interactiveAutomationUnsentStep{}
	for index, action := range actions {
		row, failed := byAction[action.ID]
		if !failed {
			continue
		}
		step := interactiveAutomationUnsentStep{Step: begin + index + 1, ActionID: action.ID, Type: action.Type,
			Retrying: row.State == databaseAutomationDeliveryRetrying, Stopped: row.Channel == databaseAutomationDeliveryWebhook}
		step.Reason, step.Status = interactiveAutomationUnsentReason(row.Channel, row.LastError)
		step.Message = interactiveAutomationUnsentWords(step, len(actions)-index-1)
		unsent = append(unsent, step)
	}
	return unsent, nil
}

// interactiveAutomationFailedWebhook is the step whose webhook ended the run, or "".
func interactiveAutomationFailedWebhook(unsent []interactiveAutomationUnsentStep) string {
	for _, step := range unsent {
		if step.Stopped {
			return step.ActionID
		}
	}
	return ""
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

// The errors a webhook's try keeps that say why it didn't go through.
const (
	databaseAutomationWebhookOutsideOff  = "webhook_outside_off"
	databaseAutomationWebhookNowhere     = "webhook_address_not_found"
	databaseAutomationWebhookTimedOut    = "webhook_timed_out"
	databaseAutomationWebhookUnreachable = "webhook_unreachable"
	databaseAutomationWebhookByWorkspace = "webhook_disabled_by_workspace"
)

// databaseAutomationWebhookUnreached is the error a webhook whose address
// didn't answer keeps. A name inside the server's own network is told as one
// that leads nowhere (givenAddresses).
func databaseAutomationWebhookUnreached(err error) string {
	timed := interface{ Timeout() bool }(nil)
	switch {
	case errors.Is(err, errOutwardConnectionsOff):
		return databaseAutomationWebhookOutsideOff
	case errors.Is(err, errOutboundNowhere):
		return databaseAutomationWebhookNowhere
	case errors.As(err, &timed) && timed.Timeout():
		return databaseAutomationWebhookTimedOut
	}
	return databaseAutomationWebhookUnreachable
}

// databaseAutomationWebhookAnswered is the error a webhook answered with
// another status than one that took it keeps, the status at its end.
func databaseAutomationWebhookAnswered(code string, status int) string {
	return code + "_" + strconv.Itoa(status)
}

var databaseAutomationWebhookStatus = regexp.MustCompile(`^webhook_provider_[a-z]+_([1-5][0-9]{2})$`)

// interactiveAutomationUnsentReason is why a step didn't go out, from the
// error its delivery keeps, with the status its webhook was answered.
func interactiveAutomationUnsentReason(channel, code string) (string, int) {
	if answered := databaseAutomationWebhookStatus.FindStringSubmatch(code); answered != nil {
		status, _ := strconv.Atoi(answered[1])
		return "webhook_refused", status
	}
	switch code {
	case databaseAutomationPausedReasonEmailOff:
		return "email_off", 0
	case databaseAutomationEmailUncertain:
		return "email_uncertain", 0
	case interactiveAutomationGuestMailOften:
		return "email_often", 0
	case databaseAutomationWebhookByWorkspace:
		return "webhook_off", 0
	case databaseAutomationWebhookNowhere, "webhook_target_invalid":
		return "webhook_address", 0
	case databaseAutomationWebhookTimedOut:
		return "webhook_timeout", 0
	case databaseAutomationWebhookUnreachable:
		return "webhook_unreachable", 0
	case databaseAutomationWebhookOutsideOff:
		return "outside_off", 0
	case "slack_connection_missing", "slack_configuration_invalid":
		return "slack_off", 0
	}
	switch channel {
	case databaseAutomationDeliveryEmail:
		return "email_failed", 0
	case databaseAutomationDeliveryWebhook:
		return "webhook_failed", 0
	case databaseAutomationDeliverySlack:
		return "slack_failed", 0
	}
	return "failed", 0
}

var interactiveAutomationUnsentReasonWords = map[string]string{
	"email_off": "This server doesn't send email yet, so the button's email step sent nothing. " +
		"An administrator sets up the server's mail in Server admin → Email delivery.",
	"email_failed":        "The server's mail server didn't answer or didn't take the email.",
	"email_uncertain":     "The connection broke as the email went out, so it may or may not have arrived. It isn't sent again.",
	"email_often":         "The button already sent guests' presses their 10 emails for this minute, so this one wasn't sent and won't be. Press it again in a minute.",
	"webhook_off":         "This workspace's settings don't let automations and buttons send webhooks, so nothing was sent.",
	"webhook_address":     "The server finds nothing public at the webhook's address, so nothing was sent.",
	"webhook_unreachable": "The server couldn't connect to the webhook's address.",
	"webhook_timeout":     "The webhook's address didn't answer in time.",
	"webhook_failed":      "The webhook couldn't be sent.",
	"slack_off":           "The Slack connection the step names is no longer on this server, so nothing was posted.",
	"slack_failed":        "Slack didn't take the message.",
	"outside_off": "This server's outside connections are off, so nothing was sent. " +
		"An administrator turns them on under Server admin → Access from outside → Outside connections.",
	"failed": "The step couldn't be sent.",
}

// interactiveAutomationUnsentWords says to whoever reads the answer itself
// why a step didn't go out, whether the server goes on trying, and what
// became of the steps after it.
func interactiveAutomationUnsentWords(step interactiveAutomationUnsentStep, after int) string {
	words := interactiveAutomationUnsentReasonWords[step.Reason]
	if step.Reason == "webhook_refused" {
		words = fmt.Sprintf("The webhook's address answered %d", step.Status)
		if name := http.StatusText(step.Status); name != "" {
			words += " " + name
		}
		words += ", so it wasn't taken."
	}
	if step.Retrying {
		words += " The server tries again by itself for a while, so don't press the button again for this."
	}
	if step.Stopped && after > 0 {
		words += " The run ended there: the steps after it didn't run."
	}
	return words
}
