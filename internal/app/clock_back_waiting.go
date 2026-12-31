package app

import (
	"fmt"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// Work of the data's own that isn't done at once has the time it goes on at
// beside it: a job between two of its turns, a notice or a webhook tried again
// in a minute, a login held off after wrong passwords. Written down by a clock
// that ran ahead, that time lay as far ahead as the clock had been once it was
// put back — the copy of a page stopped halfway for ten days (2026-12-29). A
// table that keeps such a time is named here, with how long its work waits at
// most, or with when each wait began; one that keeps a time someone chose, or
// that something ends at, isn't.

// waitingWork is a table whose rows wait for a time.
type waitingWork struct {
	table, next string
	// waits is which of its rows do.
	waits string
	// since is when a row's wait began, as the table keeps it: brought back, it waits as long again.
	since string
	// longest is the longest a row waits, where the table doesn't say since when; and made is when the row was,
	// which says it of its first wait.
	longest time.Duration
	made    string
	// least is a time the next is never before, "" for none.
	least string
	// whole has a row wait its longest again: it holds someone off.
	whole bool
}

var waitingWorks = []waitingWork{
	{table: "leafen_jobs", next: "not_before", waits: "[[status]] = 'queued'", since: "updated"},
	{table: "leafen_database_mutation_jobs", next: "not_before", waits: "[[status]] = 'pending'", since: "updated_at"},
	{table: "leafen_database_relation_pair_work", next: "not_before", waits: "[[status]] = 'pending'", since: "updated_at"},
	{table: "leafen_file_manual_cleanup_jobs", next: "not_before", waits: "[[status]] = 'running'", since: "updated_at"},
	{table: "leafen_file_uploads", next: "notion_import_next_at", waits: "[[notion_import_next_at]] > 0", since: "updated_at"},
	{table: "leafen_enterprise_retention_work", next: "next_attempt_at", waits: "[[status]] IN ('ready', 'backlog', 'retry')", since: "updated_at"},

	{table: "leafen_notification_events", next: "materialization_next_attempt_at", waits: "[[status]] = 'pending'", since: "updated_at"},
	{table: "leafen_notification_events", next: "delivery_next_attempt_at", waits: "[[status]] IN ('delivering', 'retrying')", since: "updated_at"},
	{table: "leafen_notification_deliveries", next: "next_attempt_at", waits: "[[status]] IN ('pending', 'retrying')", since: "updated_at"},
	{table: "leafen_database_row_notification_fanouts", next: "next_attempt_at", waits: "1", since: "updated_at"},
	{table: "leafen_slack_notification_deliveries", next: "next_attempt_at", waits: "[[status]] = 'pending'", since: "updated_at"},
	{table: "leafen_database_automation_deliveries", next: "next_attempt_at", waits: "[[state]] IN ('pending', 'retrying')", since: "updated"},
	{table: "leafen_database_automation_deliveries", next: "lease_until", waits: "[[state]] = 'claimed'", since: "updated"},
	{table: "leafen_wiki_verification_queue", next: "next_attempt_at", waits: "[[status]] = 'ready'", since: "updated_at", least: "due_at"},
	{table: "leafen_wiki_verification_queue", next: "lease_until", waits: "[[status]] = 'claimed'", since: "updated_at"},
	{table: "leafen_wiki_verification_email_deliveries", next: "next_attempt_at", waits: "[[status]] IN ('ready', 'retryable')", since: "updated_at"},
	{table: "leafen_wiki_verification_email_deliveries", next: "lease_until", waits: "[[status]] = 'claimed'", since: "updated_at"},

	// An invitation in its inviter's line waits a day at most (invitation_mail_line.go).
	{table: "leafen_page_invite_emails", next: "next_attempt_at", waits: "[[status]] = 'pending'", longest: 24 * time.Hour, made: "created_at"},
	{table: "leafen_workspace_invitations", next: "mail_next_at", waits: "[[mail_status]] = 'pending'", longest: 24 * time.Hour, made: "created_at"},
	{table: "leafen_workspace_membership_notifications", next: "mail_next_at", waits: "[[mail_status]] = 'pending'", longest: 24 * time.Hour, made: "created"},

	{table: "leafen_webhook_events", next: "dispatch_after", waits: "[[dispatched]] = 0", longest: 2 * eventWebhookAggregateMillis * time.Millisecond, made: "occurred_at"},
	{table: "leafen_webhook_deliveries", next: "next_attempt_at", waits: "[[settled_at]] = 0", longest: slices.Max(eventWebhookRetryWaits), made: "created"},
	{table: "leafen_platform_app_events", next: "next_attempt_at", waits: "[[status]] = 'waiting'", longest: platformAppEventRetryBase << platformAppEventTries, made: "received_at"},
	{table: "leafen_ygo_documents", next: "next_attempt_at", waits: "[[compaction_status]] = 'pending'", longest: time.Hour},
	{table: "leafen_ygo_structural_documents", next: "next_attempt_at", waits: "[[compaction_status]] = 'pending'", longest: time.Hour},
	{table: "leafen_page_trash_retention_waits", next: "retry_at", waits: "1", longest: pageTrashRetentionHoldRetry},
	{table: "leafen_page_deletion_holds", next: "retry_at", waits: "1", longest: pageTrashRetentionHoldRetry},
	{table: "leafen_password_backoff", next: "wait_until", waits: "1", longest: passwordBackoffCap, whole: true},
}

// bringBackWaitingWork has the work that waits go on as long from now as it was
// to wait, or at once where that isn't known.
func bringBackWaitingWork(app core.App, _, now time.Time) error {
	if err := app.RunInTransaction(func(tx core.App) error {
		for _, work := range waitingWorks {
			statement, params := work.broughtBackSQL(now)
			if _, err := tx.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return fmt.Errorf("%s.%s: %w", work.table, work.next, err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	// Those whose runner sleeps until its next, however far that lay.
	for _, wake := range []func(core.App){
		notifyDatabaseMutationDeletionAfterCommit, notifyDatabaseRelationPairAfterCommit, notifyProductFileManualCleanupAfterCommit,
		notifyNotionFileUploadImportAfterCommit, notifyCommentNotificationMaterializationAfterCommit, notifyEventWebhookRunnerAfterCommit,
		notifyYgoCompactionAfterCommit, notifySlackNotificationRunnerAfterCommit, notifyWikiVerificationAfterCommit,
	} {
		wake(app)
	}
	return nil
}

// broughtBackSQL has the table's rows that wait past where a clock that is right
// would have put them wait from now on.
func (work waitingWork) broughtBackSQL(now time.Time) (string, dbx.Params) {
	next, ahead := "[["+work.next+"]]", now.Add(clockback.Slack)
	update, waits := "UPDATE {{"+work.table+"}} SET "+next+" = ", " WHERE "+work.waits+" AND "+next
	if work.since != "" {
		since := "[[" + work.since + "]]"
		to := "{:now} + MAX(0, " + next + " - " + since + ")"
		if work.least != "" {
			to = "MAX([[" + work.least + "]], " + to + ")"
		}
		return update + "MIN(" + next + ", " + to + "), " + since + " = {:now}" + waits + " > {:now} AND " + since + " > {:ahead}",
			dbx.Params{"now": now.UnixMilli(), "ahead": ahead.UnixMilli()}
	}
	to, far := now, ahead.Add(work.longest)
	if work.whole {
		to = now.Add(work.longest)
	}
	if work.made == "" {
		return update + "{:to}" + waits + " > {:far}", dbx.Params{"to": to.UnixMilli(), "far": far.UnixMilli()}
	}
	// Its first wait is over once its next is before it was made: another start moves it no more.
	made := "[[" + work.made + "]]"
	first := made + " > {:ahead} AND " + next + " >= " + made
	return update + "CASE WHEN " + first + " THEN {:now} + MIN({:longest}, " + next + " - " + made + ") ELSE {:to} END" +
		waits + " > {:ahead} AND (" + next + " > {:far} OR (" + first + "))", dbx.Params{
		"now": now.UnixMilli(), "to": to.UnixMilli(), "ahead": ahead.UnixMilli(), "far": far.UnixMilli(), "longest": work.longest.Milliseconds(),
	}
}
