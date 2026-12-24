package app

import (
	"context"
	"sort"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// A verification's reminder goes out through the server's own mail, the one
// an administrator sets up in Server admin → Email delivery for the
// inbox's emails and invitations (notificationEmailConfigured), worded as its
// inbox notice's email is (buildNotificationEmail). A server whose mail isn't
// set up sends none: the reminder settles as skipped and the inbox notice
// stays.

const (
	wikiVerificationEmailClaimLimit     = 8
	wikiVerificationEmailConcurrency    = 4
	wikiVerificationEmailMaxAttempts    = 5
	wikiVerificationEmailRequestTimeout = 10 * time.Second

	wikiVerificationEmailReady     = "ready"
	wikiVerificationEmailClaimed   = "claimed"
	wikiVerificationEmailRetryable = "retryable"
	wikiVerificationEmailSent      = "sent"
	wikiVerificationEmailSkipped   = "skipped"
	wikiVerificationEmailFailed    = "failed"
)

// wikiVerificationEmailPayload is a reminder's recipient: their address as
// it was queued, their account, and their inbox notice of the end, which the
// email words.
type wikiVerificationEmailPayload struct {
	RecipientEmail string
	UserID         string
	NoticeID       string
}

type wikiVerificationEmailResult struct {
	State      string
	ProviderID string
	ErrorCode  string
}

// wikiVerificationEmailStopped is the error code of a mail that stopped short
// of its end, as the server is stopping.
const wikiVerificationEmailStopped = "stopped_short"

type wikiVerificationEmailProvider interface {
	Deliver(context.Context, wikiVerificationEmailPayload, string) wikiVerificationEmailResult
}

// serverWikiVerificationEmail sends a reminder with the server's mail
// settings as they are at the send.
type serverWikiVerificationEmail struct{ app core.App }

func (sender serverWikiVerificationEmail) Deliver(
	ctx context.Context,
	payload wikiVerificationEmailPayload,
	deliveryID string,
) wikiVerificationEmailResult {
	// A read that failed is tried again at the next turn, its cause in the log.
	unread := func(code string, err error) wikiVerificationEmailResult {
		logNotificationEmailFailure(sender.app, "wiki-verification-"+code, err)
		return wikiVerificationEmailResult{State: wikiVerificationEmailRetryable, ErrorCode: code}
	}
	settings, err := loadAdministratorSettings(sender.app)
	if err != nil {
		return unread("settings_unreadable", err)
	}
	if !notificationEmailConfigured(settings) {
		return wikiVerificationEmailResult{State: wikiVerificationEmailSkipped, ErrorCode: "email_unavailable"}
	}
	password, err := decryptAdministratorSetting(sender.app, settings.SMTPPasswordCipher)
	if err != nil {
		return unread("smtp_settings_unreadable", err)
	}
	items, err := loadNotificationEmailItems(ctx, sender.app, payload.UserID, []string{payload.NoticeID})
	if err != nil {
		return unread("notice_unreadable", err)
	}
	item, found := items[payload.NoticeID]
	if !found {
		return wikiVerificationEmailResult{State: wikiVerificationEmailSkipped, ErrorCode: "notice_unavailable"}
	}
	// Its headline says what happened; the stored line is the inbox's key.
	item.Preview = ""
	language, err := serverTextLanguage(sender.app, payload.UserID, nil)
	if err != nil {
		return unread("recipient_unreadable", err)
	}
	message := buildNotificationEmail(settings, payload.RecipientEmail, language,
		[]storedNotificationEmailItem{item}, nil, othersLinkOrigin(), "", accountLocation(sender.app, payload.UserID))
	outcome, sendErr := sendQueuedSMTP(ctx, settings, password, payload.RecipientEmail, message, func() error {
		_, err := sender.app.DB().NewQuery(`UPDATE {{leafen_wiki_verification_email_deliveries}} SET [[error_code]]={:ending} WHERE [[id]]={:id}`).
			WithContext(ctx).Bind(dbx.Params{"ending": delivery.MailEnding, "id": deliveryID}).Execute()
		return err
	})
	switch outcome {
	case smtpDeliveryStopped:
		return wikiVerificationEmailResult{State: wikiVerificationEmailRetryable, ErrorCode: wikiVerificationEmailStopped}
	case smtpDeliveryAccepted:
		return wikiVerificationEmailResult{State: wikiVerificationEmailSent, ProviderID: "smtp:" + deliveryID}
	case smtpDeliveryUncertain:
		// The mail server may have taken it: sending it again could send it twice.
		logNotificationEmailFailure(sender.app, "wiki-verification-uncertain", sendErr)
		return wikiVerificationEmailResult{State: wikiVerificationEmailFailed, ErrorCode: delivery.MailUncertain}
	default:
		logNotificationEmailFailure(sender.app, "wiki-verification-failed", sendErr)
		return wikiVerificationEmailResult{State: wikiVerificationEmailRetryable, ErrorCode: "delivery_failed"}
	}
}

type storedWikiVerificationEmailDelivery struct {
	ID             string `db:"id"`
	PageID         string `db:"page_id"`
	DataSourceID   string `db:"data_source_id"`
	Generation     int    `db:"generation"`
	WorkspaceID    string `db:"workspace_id"`
	UserID         string `db:"user_id"`
	RecipientEmail string `db:"recipient_email"`
	PageTitle      string `db:"page_title"`
	Status         string `db:"status"`
	Attempts       int    `db:"attempts"`
	NextAttemptAt  int64  `db:"next_attempt_at"`
	LeaseToken     string `db:"lease_token"`
}

type wikiVerificationQueueKey struct {
	PageID       string
	DataSourceID string
	Generation   int
}

func claimWikiVerificationEmailDeliveries(
	ctx context.Context,
	app core.App,
	now time.Time,
) ([]storedWikiVerificationEmailDelivery, bool, error) {
	claimed := []storedWikiVerificationEmailDelivery{}
	hasMore := false
	err := app.RunInTransaction(func(txApp core.App) error {
		if err := settleWikiVerificationEmailsEnded(ctx, txApp, now); err != nil {
			return err
		}
		released, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_wiki_verification_email_deliveries}}
			SET [[status]]='retryable',[[lease_token]]='',[[lease_until]]=0,
				[[next_attempt_at]]=MIN([[next_attempt_at]],{:now}),[[updated_at]]={:now}
			WHERE [[rowid]] IN (
				SELECT [[rowid]] FROM {{leafen_wiki_verification_email_deliveries}}
				INDEXED BY [[idx_leafen_wiki_verification_email_claimed]]
				WHERE [[status]]='claimed' AND [[lease_until]] <= {:now}
				ORDER BY [[lease_until]],[[id]] LIMIT {:limit}
			)
		`).WithContext(ctx).Bind(dbx.Params{
			"now": now.UnixMilli(), "limit": wikiVerificationEmailClaimLimit,
		}).Execute()
		if err != nil {
			return err
		}
		releasedCount, err := released.RowsAffected()
		if err != nil {
			return err
		}
		hasMore = releasedCount == wikiVerificationEmailClaimLimit
		candidates := []storedWikiVerificationEmailDelivery{}
		for _, status := range []string{wikiVerificationEmailReady, wikiVerificationEmailRetryable} {
			statusCandidates := []storedWikiVerificationEmailDelivery{}
			if err := txApp.DB().NewQuery(`
				SELECT [[id]],[[page_id]],[[data_source_id]],[[generation]],[[workspace_id]],[[user_id]],
					[[recipient_email]],[[page_title]],[[status]],[[attempts]],[[next_attempt_at]],
					'' AS [[lease_token]]
				FROM {{leafen_wiki_verification_email_deliveries}}
				INDEXED BY [[idx_leafen_wiki_verification_email_ready]]
				WHERE [[status]]={:status} AND [[next_attempt_at]] <= {:now}
				ORDER BY [[next_attempt_at]],[[id]] LIMIT {:limit}
			`).WithContext(ctx).Bind(dbx.Params{
				"status": status, "now": now.UnixMilli(),
				"limit": wikiVerificationEmailClaimLimit + 1,
			}).All(&statusCandidates); err != nil {
				return err
			}
			candidates = append(candidates, statusCandidates...)
		}
		sort.Slice(candidates, func(left, right int) bool {
			if candidates[left].NextAttemptAt != candidates[right].NextAttemptAt {
				return candidates[left].NextAttemptAt < candidates[right].NextAttemptAt
			}
			return candidates[left].ID < candidates[right].ID
		})
		candidateMore := len(candidates) > wikiVerificationEmailClaimLimit
		hasMore = hasMore || candidateMore
		if candidateMore {
			candidates = candidates[:wikiVerificationEmailClaimLimit]
		}
		for _, candidate := range candidates {
			token := core.GenerateDefaultRandomId()
			result, err := txApp.DB().NewQuery(`
				UPDATE {{leafen_wiki_verification_email_deliveries}}
				SET [[status]]='claimed',[[lease_token]]={:token},[[lease_until]]={:leaseUntil},
					[[updated_at]]={:now}
				WHERE [[id]]={:id} AND [[status]]={:status}
					AND [[attempts]]={:attempts} AND [[next_attempt_at]] <= {:now}
			`).WithContext(ctx).Bind(dbx.Params{
				"token": token, "leaseUntil": now.Add(wikiVerificationLeaseDuration).UnixMilli(),
				"now": now.UnixMilli(), "id": candidate.ID, "status": candidate.Status,
				"attempts": candidate.Attempts,
			}).Execute()
			if err != nil {
				return err
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if rows == 1 {
				candidate.LeaseToken = token
				claimed = append(claimed, candidate)
			}
		}
		return nil
	})
	return claimed, hasMore, err
}

// settleWikiVerificationEmailsEnded settles the claims that lapsed as their
// mail's end was sent, the server gone: the mail server may have them, so
// they never go again (sendQueuedSMTP).
func settleWikiVerificationEmailsEnded(ctx context.Context, app core.App, now time.Time) error {
	ended := []storedWikiVerificationEmailDelivery{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[page_id]],[[data_source_id]],[[generation]] FROM {{leafen_wiki_verification_email_deliveries}}
		INDEXED BY [[idx_leafen_wiki_verification_email_claimed]]
		WHERE [[status]]='claimed' AND [[lease_until]] <= {:now} AND [[error_code]]={:ending}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "ending": delivery.MailEnding}).All(&ended); err != nil {
		return err
	}
	for _, each := range ended {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_wiki_verification_email_deliveries}}
			SET [[status]]='failed',[[attempts]]=[[attempts]]+1,[[next_attempt_at]]=0,[[lease_token]]='',
				[[lease_until]]=0,[[error_code]]={:uncertain},[[updated_at]]={:now}
			WHERE [[id]]={:id}
		`).WithContext(ctx).Bind(dbx.Params{"uncertain": delivery.MailUncertain, "now": now.UnixMilli(), "id": each.ID}).Execute(); err != nil {
			return err
		}
		if err := settleWikiVerificationQueueDelivery(ctx, app, each, now); err != nil {
			return err
		}
	}
	return nil
}

// holdWikiVerificationEmailsToInactive keeps back the emails to an account
// that may not act — being deleted, deleted or suspended — as its other
// emails are (sendNotificationEmailBatch): they settle as skipped, and the
// rest go. The address each was queued with is never used for them.
func holdWikiVerificationEmailsToInactive(
	app core.App,
	deliveries []storedWikiVerificationEmailDelivery,
) ([]storedWikiVerificationEmailDelivery, map[string]wikiVerificationEmailResult, error) {
	sending := make([]storedWikiVerificationEmailDelivery, 0, len(deliveries))
	results := map[string]wikiVerificationEmailResult{}
	mayAct := map[string]bool{}
	for _, delivery := range deliveries {
		active, known := mayAct[delivery.UserID]
		if !known {
			var err error
			if active, err = accountMayAct(app, delivery.UserID); err != nil {
				// None goes this turn; each is tried again later.
				for _, each := range deliveries {
					results[each.ID] = wikiVerificationEmailResult{State: wikiVerificationEmailRetryable, ErrorCode: "recipient_unreadable"}
				}
				return nil, results, err
			}
			mayAct[delivery.UserID] = active
		}
		if active {
			sending = append(sending, delivery)
		} else {
			results[delivery.ID] = wikiVerificationEmailResult{State: wikiVerificationEmailSkipped, ErrorCode: "recipient_inactive"}
		}
	}
	return sending, results, nil
}

func deliverWikiVerificationEmails(
	ctx context.Context,
	app core.App,
	deliveries []storedWikiVerificationEmailDelivery,
	provider wikiVerificationEmailProvider,
) map[string]wikiVerificationEmailResult {
	results := map[string]wikiVerificationEmailResult{}
	var mu sync.Mutex
	var wait sync.WaitGroup
	semaphore := make(chan struct{}, wikiVerificationEmailConcurrency)
	for _, delivery := range deliveries {
		delivery := delivery
		wait.Add(1)
		go func() {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			result := wikiVerificationEmailResult{State: wikiVerificationEmailSkipped}
			if provider != nil {
				requestCtx, cancel := context.WithTimeout(ctx, wikiVerificationEmailRequestTimeout)
				// A defect in one mail fails it alone; it may have gone out,
				// so it isn't sent again (panic_guard.go).
				if guardedError(app, "wiki verification email", func() error {
					result = provider.Deliver(requestCtx, wikiVerificationEmailPayload{
						RecipientEmail: delivery.RecipientEmail,
						UserID:         delivery.UserID,
						NoticeID: wikiVerificationNoticeID(
							wikiVerificationSubject(delivery.PageID, delivery.DataSourceID), delivery.Generation, delivery.UserID,
						),
					}, delivery.ID)
					return nil
				}) != nil {
					result = wikiVerificationEmailResult{State: wikiVerificationEmailFailed, ErrorCode: "delivery_uncertain"}
				}
				cancel()
			}
			mu.Lock()
			results[delivery.ID] = normalizeWikiVerificationEmailResult(result)
			mu.Unlock()
		}()
	}
	wait.Wait()
	return results
}

func settleWikiVerificationEmailDeliveries(
	ctx context.Context,
	app core.App,
	deliveries []storedWikiVerificationEmailDelivery,
	results map[string]wikiVerificationEmailResult,
	now time.Time,
) (wikiVerificationTurn, error) {
	turn := wikiVerificationTurn{}
	err := app.RunInTransaction(func(txApp core.App) error {
		queueKeys := map[wikiVerificationQueueKey]storedWikiVerificationEmailDelivery{}
		for _, delivery := range deliveries {
			result := results[delivery.ID]
			status := result.State
			attempts := delivery.Attempts + 1
			nextAttemptAt := int64(0)
			sentAt := int64(0)
			if status == wikiVerificationEmailRetryable && result.ErrorCode == wikiVerificationEmailStopped {
				// It goes again as it stood, no try spent.
				attempts, nextAttemptAt = delivery.Attempts, now.UnixMilli()
			} else if status == wikiVerificationEmailRetryable && attempts < wikiVerificationEmailMaxAttempts {
				nextAttemptAt = now.Add(wikiVerificationEmailRetryDelay(attempts)).UnixMilli()
			} else if status == wikiVerificationEmailRetryable {
				status = wikiVerificationEmailFailed
				result.ErrorCode = "retry_exhausted"
			} else if status == wikiVerificationEmailSent {
				sentAt = now.UnixMilli()
			}
			settled, err := txApp.DB().NewQuery(`
				UPDATE {{leafen_wiki_verification_email_deliveries}}
				SET [[status]]={:status},[[attempts]]={:attempts},[[next_attempt_at]]={:nextAttemptAt},
					[[lease_token]]='',[[lease_until]]=0,[[error_code]]={:errorCode},
					[[provider_id]]={:providerId},[[sent_at]]={:sentAt},[[updated_at]]={:now}
				WHERE [[id]]={:id} AND [[status]]='claimed' AND [[lease_token]]={:token}
			`).WithContext(ctx).Bind(dbx.Params{
				"status": status, "attempts": attempts, "nextAttemptAt": nextAttemptAt,
				"errorCode": result.ErrorCode, "providerId": result.ProviderID,
				"sentAt": sentAt, "now": now.UnixMilli(), "id": delivery.ID,
				"token": delivery.LeaseToken,
			}).Execute()
			if err != nil {
				return err
			}
			changed, err := settled.RowsAffected()
			if err != nil {
				return err
			}
			if changed == 1 {
				switch status {
				case wikiVerificationEmailRetryable:
					turn.Retried++
				case wikiVerificationEmailSent:
					turn.Emails++
				case wikiVerificationEmailFailed:
					turn.Failed++
				}
				queueKeys[wikiVerificationQueueKey{
					PageID: delivery.PageID, DataSourceID: delivery.DataSourceID, Generation: delivery.Generation,
				}] = delivery
			}
		}
		for _, delivery := range queueKeys {
			if err := settleWikiVerificationQueueDelivery(ctx, txApp, delivery, now); err != nil {
				return err
			}
		}
		return nil
	})
	return turn, err
}

func settleWikiVerificationQueueDelivery(
	ctx context.Context,
	app core.App,
	delivery storedWikiVerificationEmailDelivery,
	now time.Time,
) error {
	var pending, failed int
	if err := app.DB().NewQuery(`
		SELECT
			SUM(CASE WHEN [[status]] IN ('ready','claimed','retryable') THEN 1 ELSE 0 END),
			SUM(CASE WHEN [[status]]='failed' THEN 1 ELSE 0 END)
		FROM {{leafen_wiki_verification_email_deliveries}}
		WHERE [[page_id]]={:pageId} AND [[data_source_id]]={:dataSourceId} AND [[generation]]={:generation}
	`).WithContext(ctx).Bind(dbx.Params{
		"pageId": delivery.PageID, "dataSourceId": delivery.DataSourceID, "generation": delivery.Generation,
	}).Row(&pending, &failed); err != nil {
		return err
	}
	status := wikiVerificationQueueCompleted
	errorCode := ""
	completedAt := now.UnixMilli()
	if failed > 0 {
		status = wikiVerificationQueueFailed
		errorCode = "email_delivery_failed"
	} else if pending > 0 {
		status = wikiVerificationQueueDelivering
		completedAt = 0
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_wiki_verification_queue}}
		SET [[status]]={:status},[[error_code]]={:errorCode},
			[[completed_at]]={:completedAt},[[updated_at]]={:now}
		WHERE [[page_id]]={:pageId} AND [[data_source_id]]={:dataSourceId} AND [[generation]]={:generation}
			AND [[status]]='delivering'
	`).WithContext(ctx).Bind(dbx.Params{
		"status": status, "errorCode": errorCode, "completedAt": completedAt,
		"now": now.UnixMilli(), "pageId": delivery.PageID, "dataSourceId": delivery.DataSourceID,
		"generation": delivery.Generation,
	}).Execute()
	return err
}

func normalizeWikiVerificationEmailResult(result wikiVerificationEmailResult) wikiVerificationEmailResult {
	switch result.State {
	case wikiVerificationEmailSent, wikiVerificationEmailRetryable,
		wikiVerificationEmailSkipped, wikiVerificationEmailFailed:
	default:
		return wikiVerificationEmailResult{State: wikiVerificationEmailFailed, ErrorCode: "provider_result_invalid"}
	}
	result.ProviderID = boundedDatabaseAutomationProviderID(result.ProviderID)
	result.ErrorCode = databaseAutomationDeliveryErrorCode.FindString(result.ErrorCode)
	if result.State != wikiVerificationEmailSent && result.State != wikiVerificationEmailSkipped && result.ErrorCode == "" {
		result.ErrorCode = "provider_failure"
	}
	return result
}

func wikiVerificationEmailRetryDelay(attempt int) time.Duration {
	delay := time.Minute
	for current := 1; current < attempt && delay < time.Hour; current++ {
		delay *= 2
	}
	if delay > time.Hour {
		return time.Hour
	}
	return delay
}
