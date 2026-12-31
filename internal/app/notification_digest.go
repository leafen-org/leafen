package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"leafen.org/leafen/internal/delivery"
)

// Page update and workspace digest emails. Once a day a person
// hears of the pages they follow or created that someone else changed since
// the last digest; once a week, of the pages most read in their workspaces.
// A workspace's owner may stop either for the workspace.
// Each person's first digest window starts when the server first sees them,
// so nobody receives their history. Digests use the administrator's SMTP,
// check again that each page can still be opened, and carry an unsubscribe
// link for that digest alone.

const (
	notificationDigestPageUpdates     = "page_updates"
	notificationDigestWorkspace       = "workspace"
	notificationDigestPageUpdateEvery = 24 * time.Hour
	notificationDigestWorkspaceEvery  = 7 * 24 * time.Hour
	notificationDigestTurnLimit       = 8
	notificationDigestBaselineLimit   = 200
	notificationDigestItemLimit       = 20
	notificationDigestPopularLimit    = 5
	notificationDigestRetryDelay      = time.Hour
	notificationDigestMaxAttempts     = 5
	notificationDigestIdleWait        = time.Hour
	notificationDigestRunnerStoreKey  = "leafenNotificationDigestRunner"
	notificationDigestAccountHookID   = "leafenNotificationDigestAccount"
	pocketBaseDateTimeLayout          = "2006-01-02 15:04:05.000Z"
)

type storedNotificationDigest struct {
	UserID     string `db:"user_id"`
	Kind       string `db:"kind"`
	LastSentAt int64  `db:"last_sent_at"`
	NextDueAt  int64  `db:"next_due_at"`
	Attempts   int    `db:"attempts"`
}

type notificationDigestItem struct {
	PageID string `db:"id"`
	Title  string `db:"title"`
	Editor string `db:"last_edited_by"`
	Views  int    `db:"views"`
	// NameKind is its page's kind, which names it while untitled.
	NameKind pageNameKind `db:"-"`
}

func notificationDigestPeriod(kind string) time.Duration {
	if kind == notificationDigestWorkspace {
		return notificationDigestWorkspaceEvery
	}
	return notificationDigestPageUpdateEvery
}

// collectPageUpdateDigest lists the pages a person follows or created that
// someone else changed since the last digest, in the workspaces that allow
// page update digests (workspace_email_digests.go), the last changed first:
// notificationDigestItemLimit of them, and one more when there are more, so
// the mail says it holds only the last changed (notificationDigestShown). It reads those pages
// alone, the ones they made by their maker (pageCreatorIndex) and the ones
// they follow by their follows, so a person's digest reads what they made and
// follow rather than every page of the server.
func collectPageUpdateDigest(ctx context.Context, app core.App, userID string, since int64) ([]notificationDigestItem, error) {
	return readableNotificationDigestItems(app, userID, notificationDigestItemLimit*2, notificationDigestItemLimit+1,
		func(offset, size int) ([]notificationDigestItem, error) {
			items := []notificationDigestItem{}
			err := app.DB().NewQuery(`
				SELECT [[page]].[[id]], [[page]].[[title]], [[page]].[[last_edited_by]], 0 AS [[views]]
				FROM {{leafen_pages}} AS [[page]]
				WHERE [[page]].[[id]] IN (
						SELECT [[id]] FROM {{leafen_pages}} INDEXED BY [[` + pageCreatorIndex + `]]
						WHERE [[created_by]] = {:userId} AND [[data_source_id]] = ''
						UNION ALL
						SELECT [[page_id]] FROM {{leafen_page_notification_preferences}} WHERE [[user_id]] = {:userId}
					)
					AND [[page]].[[in_trash]] = 0 AND trim([[page]].[[archived_at]]) = '' AND [[page]].[[data_source_id]] = ''
					AND [[page]].[[notion_import_staging]] = 0
					AND [[page]].[[updated]] > {:since}
					AND [[page]].[[last_edited_by]] != '' AND [[page]].[[last_edited_by]] != {:userId}
					AND [[page]].[[workspace]] NOT IN (
						SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[page_updates_digest_disabled]] = 1
					)
				ORDER BY [[page]].[[updated]] DESC, [[page]].[[id]] LIMIT {:limit} OFFSET {:offset}
			`).WithContext(ctx).Bind(dbx.Params{
				"userId": userID, "since": time.UnixMilli(since).UTC().Format(pocketBaseDateTimeLayout),
				"limit": size, "offset": offset,
			}).All(&items)
			return items, err
		})
}

// collectWorkspaceDigest lists the pages most read by members over the
// last week in the person's workspaces that allow the workspace digest
// (workspace_email_digests.go), a week of days on their clock, as the views
// fall on their viewers' days (page_analytics_clock.go).
func collectWorkspaceDigest(ctx context.Context, app core.App, userID string, now time.Time) ([]notificationDigestItem, error) {
	return readableNotificationDigestItems(app, userID, notificationDigestPopularLimit*4, notificationDigestPopularLimit,
		func(offset, size int) ([]notificationDigestItem, error) {
			items := []notificationDigestItem{}
			err := app.DB().NewQuery(`
				SELECT [[page]].[[id]], [[page]].[[title]], [[page]].[[last_edited_by]],
					SUM([[daily]].[[unique_member_views]]) AS [[views]]
				FROM {{leafen_page_analytics_daily}} AS [[daily]]
				JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[daily]].[[page_id]]
				WHERE [[daily]].[[day]] >= {:since} AND [[daily]].[[workspace_id]] IN (
						SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] = {:userId}
						UNION SELECT [[workspace_id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = {:userId}
					)
					AND [[daily]].[[workspace_id]] NOT IN (
						SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_digest_disabled]] = 1
					)
					AND [[page]].[[in_trash]] = 0 AND trim([[page]].[[archived_at]]) = '' AND [[page]].[[data_source_id]] = ''
				GROUP BY [[page]].[[id]]
				HAVING [[views]] > 0
				ORDER BY [[views]] DESC, [[page]].[[id]] LIMIT {:limit} OFFSET {:offset}
			`).WithContext(ctx).Bind(dbx.Params{
				"userId": userID, "since": pageAnalyticsDayOf(pageAnalyticsToday(app, userID, now).AddDate(0, 0, -7)),
				"limit": size, "offset": offset,
			}).All(&items)
			return items, err
		})
}

// readableNotificationDigestItems keeps, of the pages read gives a window at
// a time (from an offset, of a size), up to limit the person may read, in
// order: a fixed number read and then those closed to them left out, a
// digest could come out empty with pages they could read past them
// (fillWindows, 2026-11-23).
func readableNotificationDigestItems(
	app core.App, userID string, first, limit int, read func(offset, size int) ([]notificationDigestItem, error),
) ([]notificationDigestItem, error) {
	offset := 0
	readable, err := fillWindows(first, limit,
		func(size int, _ *notificationDigestItem) ([]notificationDigestItem, error) {
			items, err := read(offset, size)
			offset += len(items)
			return items, err
		},
		func(item *notificationDigestItem) (bool, error) {
			if _, err := authorizeCommentNotificationTarget(app, userID, item.PageID); err != nil {
				if isPermissionDenied(err) {
					return false, nil
				}
				return false, err
			}
			return true, nil
		})
	if err != nil {
		return nil, err
	}
	// Each title as the person reads it (page_name_mentions.go): a mention in
	// it closed to them in marks, which the email says "@찾을 수 없음"
	// (closedMentionsInTitle), as its notices' headlines do.
	titles := make(map[string]*string, len(readable))
	for index := range readable {
		titles[readable[index].PageID] = &readable[index].Title
	}
	pageTitlesAsRead(app, userID, titles, true)
	ids := make([]string, 0, len(readable))
	for _, item := range readable {
		ids = append(ids, item.PageID)
	}
	kinds, err := loadPageNameKinds(app, readerCloser(app, userID), ids)
	if err != nil {
		return nil, err
	}
	for index := range readable {
		readable[index].NameKind = kinds[readable[index].PageID]
	}
	return readable, nil
}

// buildNotificationDigestEmail writes one digest, as plain text and as a page
// (notification_digest_html.go).
func buildNotificationDigestEmail(
	settings storedAdministratorSettings,
	recipient, language, kind string,
	items []notificationDigestItem,
	editors map[string]string,
	origin, unsubscribe string,
) []byte {
	subject := "리펜 페이지 업데이트"
	if kind == notificationDigestWorkspace {
		subject = "리펜 워크스페이스 요약"
	}
	if language != accountLanguageKo {
		subject = "Page updates in Leafen"
		if kind == notificationDigestWorkspace {
			subject = "Your Leafen workspace digest"
		}
	}
	items, more := notificationDigestShown(kind, items)
	var body strings.Builder
	if more {
		body.WriteString(notificationDigestMoreWords(language) + "\r\n\r\n")
	}
	for _, item := range items {
		title := notificationEmailLine(closedMentionsInTitle(item.Title, language), notificationEmailTitleRunes)
		if title == "" {
			title = untitledNotificationPageTitleOf(language, item.NameKind)
		}
		body.WriteString(title + " — " + notificationDigestItemWords(language, kind, item, editors) + "\r\n")
		if origin != "" {
			body.WriteString("  " + origin + pagesPagePath(url.PathEscape(item.PageID)) + "\r\n")
		}
	}
	body.WriteString("\r\n--\r\n")
	note, stop := "Change email notifications in Settings → Notifications.", "Stop this digest"
	if language == accountLanguageKo {
		note, stop = "설정 → 알림에서 이메일 알림을 바꿀 수 있습니다.", "이 요약 받지 않기"
	}
	body.WriteString(note + "\r\n")
	if unsubscribe != "" {
		body.WriteString(stop + ": " + unsubscribe + "\r\n")
	}
	settingsLink := ""
	if origin != "" {
		settingsLink = origin + pagesSettingsAddress("section=notifications")
	}
	message := delivery.Mail{
		Subject: subject, Language: language, Plain: body.String(), Origin: origin,
		Body:      notificationDigestBody(language, kind, subject, items, more, editors, origin),
		FootLinks: []delivery.MailAction{{Label: notificationEmailSettingsLabel(language), URL: settingsLink}, {Label: stop, URL: unsubscribe}},
		FootNote:  note,
	}
	if unsubscribe != "" {
		message.Headers = []string{"List-Unsubscribe: <" + unsubscribe + ">", "List-Unsubscribe-Post: List-Unsubscribe=One-Click"}
	}
	return writeLeafenMail(settings, recipient, message)
}

func rescheduleNotificationDigest(
	ctx context.Context, app core.App, digest storedNotificationDigest, sent bool, now time.Time,
) error {
	lastSent, next, attempts := now.UnixMilli(), now.Add(notificationDigestPeriod(digest.Kind)).UnixMilli(), 0
	if !sent && digest.Attempts+1 < notificationDigestMaxAttempts {
		lastSent, next, attempts = digest.LastSentAt, now.Add(notificationDigestRetryDelay).UnixMilli(), digest.Attempts+1
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_notification_digests}}
		SET [[last_sent_at]] = {:lastSent}, [[next_due_at]] = {:next}, [[attempts]] = {:attempts}
		WHERE [[user_id]] = {:userId} AND [[kind]] = {:kind}
	`).WithContext(ctx).Bind(dbx.Params{
		"lastSent": lastSent, "next": next, "attempts": attempts, "userId": digest.UserID, "kind": digest.Kind,
	}).Execute()
	return err
}

// sendNotificationDigest sends one person's due digest, or moves its window
// on when they turned it off or nothing happened.
func sendNotificationDigest(
	ctx context.Context, app core.App, administrator storedAdministratorSettings,
	digest storedNotificationDigest, now time.Time,
) error {
	settings, err := loadNotificationSettings(app, digest.UserID)
	if err != nil {
		return err
	}
	user, userErr := app.FindRecordById("users", digest.UserID)
	wanted := (digest.Kind == notificationDigestPageUpdates && settings.EmailPageUpdates) ||
		(digest.Kind == notificationDigestWorkspace && settings.EmailDigest)
	// dropped read: unread, this digest waits for its next time, as one not wanted now
	if userErr != nil || strings.TrimSpace(user.Email()) == "" || !wanted {
		return rescheduleNotificationDigest(ctx, app, digest, true, now)
	}
	if active, err := accountMayAct(app, digest.UserID); err != nil {
		return err
	} else if !active {
		return rescheduleNotificationDigest(ctx, app, digest, true, now)
	}
	items := []notificationDigestItem{}
	if digest.Kind == notificationDigestWorkspace {
		items, err = collectWorkspaceDigest(ctx, app, digest.UserID, now)
	} else {
		items, err = collectPageUpdateDigest(ctx, app, digest.UserID, notificationDigestSince(digest, now))
	}
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return rescheduleNotificationDigest(ctx, app, digest, true, now)
	}
	editorItems := make([]storedNotificationEmailItem, 0, len(items))
	for _, item := range items {
		editorItems = append(editorItems, storedNotificationEmailItem{ActorID: item.Editor})
	}
	language, err := serverTextLanguage(app, digest.UserID, nil)
	if err != nil {
		return err
	}
	editors, err := loadNotificationEmailActors(app, digest.UserID, language, editorItems)
	if err != nil {
		return err
	}
	unsubscribe := ""
	if origin := othersLinkOrigin(); origin != "" {
		token, err := notificationEmailUnsubscribeToken(app, digest.UserID)
		if err != nil {
			return err
		}
		unsubscribe = origin + apiRoot + "/notification-email/unsubscribe?" +
			url.Values{"token": {token}, "kind": {digest.Kind}}.Encode()
	}
	password, err := decryptAdministratorSetting(app, administrator.SMTPPasswordCipher)
	if err != nil {
		return rescheduleNotificationDigest(ctx, app, digest, false, now)
	}
	message := buildNotificationDigestEmail(administrator, strings.TrimSpace(user.Email()), language, digest.Kind,
		items, editors, othersLinkOrigin(), unsubscribe)
	// Its window moves on right before the mail's end is sent, so nobody gets a digest twice however the
	// server ends (sendQueuedSMTP), and back only for one the mail server surely didn't take.
	outcome, sendErr := sendQueuedSMTP(ctx, administrator, password, strings.TrimSpace(user.Email()), message,
		func() error { return rescheduleNotificationDigest(ctx, app, digest, true, now) })
	switch outcome {
	case smtpDeliveryStopped:
		return sendErr
	case smtpDeliverySettledFailure:
		logNotificationEmailFailure(app, "digest-failed", sendErr)
		return holdSettleAfterSend(ctx, app, "notification.digest", now.Add(emailSettleHold), func() error {
			return rescheduleNotificationDigest(context.WithoutCancel(ctx), app, digest, false, now)
		})
	}
	return nil
}

type notificationDigestRunner struct {
	app      core.App
	wake     chan struct{}
	baseline notificationDigestBaseline

	runMu  sync.Mutex
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// newNotificationDigestRunner makes the runner and has each new account
// scheduled at its next turn.
func newNotificationDigestRunner(app core.App) *notificationDigestRunner {
	runner := &notificationDigestRunner{app: app, wake: make(chan struct{}, 1)}
	app.OnRecordAfterCreateSuccess("users").Bind(&hook.Handler[*core.RecordEvent]{
		Id: notificationDigestAccountHookID,
		Func: func(event *core.RecordEvent) error {
			runner.baseline.accountCreated(event.Record.Id)
			return event.Next()
		},
	})
	return runner
}

func (runner *notificationDigestRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	runner.done = make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "notification digest runner", runner.done, runner.run)
}

func (runner *notificationDigestRunner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel, done := runner.cancel, runner.done
	runner.cancel, runner.done = nil, nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("notification digest runner shutdown: %w", ctx.Err())
	}
}

func (runner *notificationDigestRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		// Its work waits while the server holds it (server_work_held.go).
		if !waitWhileServerWorkHeld(ctx, runner.app) {
			return
		}
		now := time.Now().UTC()
		more, err := runner.runTurn(ctx, now)
		wait := notificationDigestIdleWait
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			// A store busy or unavailable left the due digests due, and the
			// turn comes back after its wait (runner_turn_wait.go), not in an hour.
			if storePassing(err) {
				wait = runnerTurnBusyDelay
			}
			if !logRunnerTurnWait(runner.app, "notification.digest", err) {
				logNotificationEmailFailure(runner.app, "digest-turn", err)
			}
		} else if more {
			wait = time.Second
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-runner.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// runTurn schedules new people and sends a bounded number of due digests,
// reporting whether more are due. Without SMTP nothing is scheduled.
func (runner *notificationDigestRunner) runTurn(ctx context.Context, now time.Time) (bool, error) {
	runner.runMu.Lock()
	defer runner.runMu.Unlock()
	administrator, err := loadAdministratorSettings(runner.app)
	if err != nil {
		return false, err
	}
	if !notificationEmailConfigured(administrator) {
		runner.baseline.reset()
		return false, nil
	}
	if err := runner.baseline.advance(ctx, runner.app, now); err != nil {
		return false, err
	}
	due := []storedNotificationDigest{}
	if err := runner.app.DB().NewQuery(`
		SELECT [[user_id]], [[kind]], [[last_sent_at]], [[next_due_at]], [[attempts]] FROM {{leafen_notification_digests}}
		INDEXED BY [[idx_leafen_notification_digests_due]]
		WHERE [[next_due_at]] <= {:now} ORDER BY [[next_due_at]], [[user_id]], [[kind]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "limit": notificationDigestTurnLimit + 1}).All(&due); err != nil {
		return false, err
	}
	more := len(due) > notificationDigestTurnLimit
	if more {
		due = due[:notificationDigestTurnLimit]
	}
	turnErrors := []error{}
	for _, digest := range due {
		if err := ctx.Err(); err != nil {
			return more, errors.Join(append(turnErrors, err)...)
		}
		if err := guardedError(runner.app, "notification digest", func() error {
			if over, err := passOverNotificationDigest(ctx, runner.app, digest, now); err != nil || over {
				return err
			}
			return sendNotificationDigest(ctx, runner.app, administrator, digest, now)
		}); err != nil && !errors.Is(err, sql.ErrNoRows) {
			turnErrors = append(turnErrors, err)
		}
	}
	return more, errors.Join(turnErrors...)
}
