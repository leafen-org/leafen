package app

import (
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// What was to go out of the server as a backup was made — a mail the mail
// server put off, a webhook its address didn't take, a message to Slack —
// waits in the data it brings back. It went once it could, as like as not, and
// what says so went with the rest: it went a second time, to whoever it was for
// outside, as the restored data opened (2026-12-30). So as the data takes its
// new history all of it stays unsent, settled as one that didn't go with
// restoredUnsent for its reason, and a person sends it again where its record
// has that. What ends inside the server, a notice in the inbox among it, comes
// all the same, late rather than never. The services' own do so in their files
// (internal/delivery's outboxes, and by account.DataHistory's OutsideSince).
//
// A restore taken back is no such data: it is the server's own, as it was just
// before, and what waits in it went nowhere while the other was open. It was
// let go of with the rest, a mail nobody was sent and nobody was told of. It
// goes on with all of it, as a standby that takes over does.

// restoredUnsent is why a thing that waited to go outside didn't: the data
// came back from a backup.
const restoredUnsent = "restored"

// What a queue sends, as the server's audit log counts it.
const (
	unsentMail    = "mail"
	unsentWebhook = "webhook"
	unsentSlack   = "slack"
	unsentPush    = "push"
)

// waitsOutside is a table of the data's whose rows wait to go outside: which
// do, and what settles one unsent ({:now}, {:why}).
type waitsOutside struct {
	kind, table, waits, settle string
}

var waitingOutside = []waitsOutside{
	{unsentMail, "leafen_database_automation_deliveries", "[[channel]] = 'email' AND [[state]] IN ('pending', 'retrying', 'claimed')", automationUnsentSettle},
	{unsentWebhook, "leafen_database_automation_deliveries", "[[channel]] = 'webhook' AND [[state]] IN ('pending', 'retrying', 'claimed')", automationUnsentSettle},
	{unsentSlack, "leafen_database_automation_deliveries", "[[channel]] = 'slack' AND [[state]] IN ('pending', 'retrying', 'claimed')", automationUnsentSettle},
	{unsentWebhook, "leafen_webhook_deliveries", "[[settled_at]] = 0", "[[state]] = 'failed', [[error_code]] = {:why}, [[settled_at]] = {:now}"},
	{unsentMail, "leafen_page_invite_emails", "[[status]] = 'pending'", "[[status]] = 'skipped', [[error_code]] = {:why}, [[updated_at]] = MAX([[updated_at]], {:now})"},
	{unsentMail, "leafen_workspace_invitations", "[[mail_status]] = 'pending'", "[[mail_status]] = 'skipped', [[mail_error]] = {:why}, [[updated_at]] = MAX([[updated_at]], {:now})"},
	{unsentMail, "leafen_workspace_membership_notifications", "[[mail_status]] = 'pending'", "[[mail_status]] = 'skipped', [[mail_error]] = {:why}"},
	{unsentMail, "leafen_managed_user_notices", "[[status]] = 'pending'", "[[status]] = 'skipped', [[error_code]] = {:why}, [[updated_at]] = MAX([[updated_at]], {:now})"},
	{unsentMail, "leafen_wiki_verification_email_deliveries", "[[status]] IN ('ready', 'claimed', 'retryable')",
		"[[status]] = 'cancelled', [[error_code]] = {:why}, [[lease_token]] = '', [[lease_until]] = 0, [[updated_at]] = MAX([[updated_at]], {:now})"},
	{unsentMail, "leafen_notification_emails", "[[status]] IN ('pending', 'claimed')",
		"[[status]] = 'skipped', [[error_code]] = {:why}, [[lease_token]] = '', [[lease_until]] = 0, [[settled_at]] = {:now}, [[updated_at]] = MAX([[updated_at]], {:now})"},
	{unsentPush, "leafen_web_push_deliveries", "[[status]] = 'pending'", "[[status]] = 'skipped', [[settled_at]] = {:now}, [[updated_at]] = MAX([[updated_at]], {:now})"},
	{unsentSlack, "leafen_slack_notification_deliveries", "[[status]] = 'pending'",
		"[[status]] = 'skipped', [[error_code]] = {:why}, [[settled_at]] = {:now}, [[updated_at]] = MAX([[updated_at]], {:now})"},
}

const automationUnsentSettle = "[[state]] = 'failed', [[last_error]] = {:why}, [[failed_at]] = {:now}, [[lease_token]] = '', [[lease_until]] = 0, [[updated]] = MAX([[updated]], {:now})"

// settleUnsent has what waited to go outside as the backup was made stay
// unsent, as the restored data takes its new history, and gives how many of
// each kind did.
func settleUnsent(tx core.App, now time.Time) (map[string]int, error) {
	// What was told by an event not yet given its deliveries is unsent too:
	// they are made for it first, so each has its record.
	if err := dispatchRestoredWebhookEvents(tx, now); err != nil {
		return nil, fmt.Errorf("leafen_webhook_events: %w", err)
	}
	unsent := map[string]int{}
	for _, each := range waitingOutside {
		result, err := tx.DB().NewQuery(`UPDATE {{` + each.table + `}} SET ` + each.settle + ` WHERE ` + each.waits).
			Bind(dbx.Params{"now": now.UnixMilli(), "why": restoredUnsent}).Execute()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", each.table, err)
		}
		settled, err := result.RowsAffected()
		if err != nil {
			return nil, errors.Join(fmt.Errorf("%s: its rows weren't counted", each.table), err)
		}
		if settled > 0 {
			unsent[each.kind] += int(settled)
		}
	}
	return unsent, nil
}

// restoredAutomationEvent says whether an event an automation runs for came
// before the data did from a backup: the run was yet to be as the backup was
// made, and is done, but what it sends outside went then.
func restoredAutomationEvent(app core.App, eventID string, now time.Time) (bool, error) {
	passed, err := dataCameBack(app, now, staysUnsentAfter)
	if err != nil || passed.IsZero() || eventID == "" {
		return false, err
	}
	created := int64(0)
	found, err := queryRow(app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_database_automation_events}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": eventID}), &created)
	return found && created <= passed.UnixMilli(), err
}

// staysUnsentAfter says whether what waited to go outside in data that took a
// new history so went since it was made.
func staysUnsentAfter(cause string) bool { return cause == dataEpochCauseRestore }

// dataRestoredAt is till when what waits in a service's outbox to go outside
// stays unsent (account.DataHistory's OutsideSince), "" being the documents'.
func dataRestoredAt(app core.App, service string, now time.Time) (time.Time, error) {
	history, err := dataRestores(app)
	return history.OutsideSince(service, func(at time.Time) bool { return clockback.Ahead(at, now) }), err
}
