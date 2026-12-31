package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

const (
	notificationEmailDelay = 5 * time.Minute
	// The documents' mail to addresses, invitations and notices, keeps the
	// same limits as their activity mail's outbox (internal/delivery).
	notificationEmailRetention    = delivery.MailRetention
	notificationEmailCleanupLimit = delivery.CleanupLimit
)

type storedNotificationEmailItem struct {
	ID          string `db:"id"`
	Kind        string `db:"kind"`
	ActivityKey string `db:"activity_key"`
	PageID      string `db:"page_id"`
	ActorID     string `db:"actor_id"`
	// BlockID and CommentID name what it came from, which its reader reads
	// it by (notificationEmailItemsAsRead).
	BlockID   string `db:"block_id"`
	CommentID string `db:"comment_id"`
	Title     string `db:"title"`
	Preview   string `db:"preview"`
	// PreviewSpans is the preview with its mentions, when the line has them.
	PreviewSpans string `db:"preview_spans"`
	Target       string `db:"target"`
	OccurredAt   int64  `db:"occurred_at"`
	ReadAt       int64  `db:"read_at"`
	ArchivedAt   int64  `db:"archived_at"`
	// ActorConnection names the connection that wrote it, when one did
	// (noticeConnection).
	ActorConnection string `db:"actor_connection"`
	// NameKind is its page's kind, which names it while untitled
	// (notificationEmailItemsAsRead).
	NameKind pageNameKind `db:"-"`
	// Suggestion is a suggested edit's, when its comment begins one (notificationItemsSuggested).
	Suggestion *suggestionThreadFacts `db:"-"`
}

// enqueueNotificationEmails gives each new personal notification the email
// it becomes if its recipient has not seen it by the time it is due. Someone
// who asked for every email gets it at once.
func enqueueNotificationEmails(
	app core.App,
	projections []productNotificationProjection,
	now int64,
) error {
	settingsByUser := map[string]storedNotificationSettings{}
	// The mails are queued together, not a statement each (delivery.MailOutbox.Queue).
	items := []delivery.Queued{}
	for _, projection := range projections {
		if !personInboxTells(projection) {
			continue
		}
		// Someone opening a shared page is told in the inbox alone: activity
		// emails name comments, mentions, page invitations, reminders, access
		// requests and database property changes.
		if strings.HasPrefix(projection.ActivityKey, "page-share-access:") {
			continue
		}
		// Being added to a workspace has its own email (workspace_member_added_emails.go);
		// a page's permission line, not in the inbox, none: a share given emails its invitation.
		if strings.HasPrefix(projection.ActivityKey, workspaceMemberAddedActivityPrefix) {
			continue
		}
		settings, known := settingsByUser[projection.UserID]
		if !known {
			var err error
			if settings, err = loadNotificationSettings(app, projection.UserID); err != nil {
				return err
			}
			settingsByUser[projection.UserID] = settings
		}
		// A deadline someone must not miss is emailed at once, whatever
		// the person chose for activity emails (deadline_notices.go).
		deadline := deadlineNoticeOfActivity(projection.ActivityKey) != ""
		if !settings.EmailActivity && !deadline {
			continue
		}
		due := now + notificationEmailDelay.Milliseconds()
		if settings.EmailAlways || deadline {
			due = now
		}
		items = append(items, delivery.Queued{ID: projection.ID, Place: deliveryPlaceOf(projection), UserID: projection.UserID, Due: due})
	}
	if len(items) == 0 {
		return nil
	}
	if err := documentsDeliveryOf(app).mail.Queue(context.Background(), appStore{app: app}, now, items...); err != nil {
		return err
	}
	notifyNotificationEmailRunnerAfterCommit(app)
	return nil
}

// notificationEmailLetter is what a person's due activity emails come to as
// they go, as one mail (delivery.MailOutbox). A notification already read or
// archived, one whose page the person can no longer open, and everything
// after activity emails were turned off is dropped — but a deadline's notice
// is dropped only once it is acknowledged.
func notificationEmailLetter(
	ctx context.Context,
	app core.App,
	userID string,
	due []delivery.Queued,
	now time.Time,
) (delivery.Letter, error) {
	settings, err := loadNotificationSettings(app, userID)
	if err != nil {
		return delivery.Letter{}, err
	}
	ids := make([]string, len(due))
	for index, queued := range due {
		ids[index] = queued.ID
	}
	items, err := loadNotificationEmailItems(ctx, app, userID, ids)
	if err != nil {
		return delivery.Letter{}, err
	}
	letter := delivery.Letter{Skip: map[string]string{}}
	messageItems := []storedNotificationEmailItem{}
	for _, queued := range due {
		item, found := items[queued.ID]
		notice := deadlineNoticeOfActivity(item.ActivityKey)
		if !settings.EmailActivity && notice == "" {
			letter.Skip[queued.ID] = "email_activity_off"
			continue
		}
		seen := found && !settings.EmailAlways && (item.ReadAt != 0 || item.ArchivedAt != 0)
		if found && notice != "" {
			var acknowledged int
			if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_deadline_acknowledgements}} WHERE [[notice_id]] = {:id} AND [[user_id]] = {:userId}`).
				Bind(dbx.Params{"id": notice, "userId": userID}).Row(&acknowledged); err != nil {
				return delivery.Letter{}, err
			}
			seen = acknowledged > 0
		}
		if found && !seen {
			if authErr := authorizeStoredNotice(app, userID, notificationSubjectRef{ID: item.ID, PageID: item.PageID, Target: item.Target}); authErr != nil {
				if !isPermissionDenied(authErr) {
					return delivery.Letter{}, authErr
				}
				found = false
			}
		}
		if !found || seen {
			letter.Skip[queued.ID] = "seen_or_unavailable"
			continue
		}
		messageItems = append(messageItems, item)
	}
	letter.Write = func(context.Context) (delivery.Mail, error) {
		language, err := serverTextLanguage(app, userID, nil)
		if err != nil {
			return delivery.Mail{}, err
		}
		actors, err := loadNotificationEmailActors(app, userID, language, messageItems)
		if err != nil {
			return delivery.Mail{}, err
		}
		screens, location := personLanguageCode(app, userID, nil), accountLocation(app, userID)
		for index := range messageItems {
			item := &messageItems[index]
			item.Preview, item.PreviewSpans = notificationEmailLineAsItStands(app, *item, language, screens, location, now)
		}
		unsubscribe := ""
		if origin := othersLinkOrigin(); origin != "" {
			token, err := notificationEmailUnsubscribeToken(app, userID)
			if err != nil {
				return delivery.Mail{}, err
			}
			unsubscribe = origin + apiRoot + "/notification-email/unsubscribe?token=" + token
		}
		return notificationEmailMail(language, messageItems, actors, othersLinkOrigin(), unsubscribe, location), nil
	}
	return letter, nil
}

// loadNotificationEmailItems reads a person's notifications by ID, as their
// mails and pushes word them.
func loadNotificationEmailItems(
	ctx context.Context,
	app core.App,
	userID string,
	ids []string,
) (map[string]storedNotificationEmailItem, error) {
	params := dbx.Params{"userId": userID}
	placeholders := make([]string, 0, len(ids))
	for index, id := range ids {
		name := "id" + strconv.Itoa(index)
		params[name] = id
		placeholders = append(placeholders, "{:"+name+"}")
	}
	items := []storedNotificationEmailItem{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[kind]], [[activity_key]], [[page_id]], [[block_id]], [[comment_id]], [[actor_id]], [[title]], [[preview]],
			[[preview_spans]], [[target]], [[occurred_at]], [[read_at]], [[archived_at]], [[actor_connection]]
		FROM {{leafen_notifications}}
		WHERE [[user_id]] = {:userId} AND [[id]] IN (` + strings.Join(placeholders, ",") + `)
			AND ` + notificationShownSQL("") + `
	`).WithContext(ctx).Bind(params).All(&items); err != nil {
		return nil, err
	}
	notificationEmailItemsAsRead(app, userID, items)
	byID := make(map[string]storedNotificationEmailItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	return byID, nil
}

// loadNotificationEmailActors names the notices' actors as their reader reads
// them, in their language: a connection's comment's notice by the connection
// (notificationEmailItemActor).
func loadNotificationEmailActors(app core.App, readerID, language string, items []storedNotificationEmailItem) (map[string]string, error) {
	names := map[string]string{}
	commentIDs := make([]string, 0, len(items))
	for _, item := range items {
		if notificationFromComment(item.Kind, item.CommentID) {
			commentIDs = append(commentIDs, item.CommentID)
		}
	}
	for commentID, author := range notificationConnectionAuthors(app, commentIDs) {
		names[notificationConnectionActorKey(commentID)] = notificationConnectionAuthorWords(language, author)
	}
	for _, item := range items {
		if item.ActorID == "" {
			continue
		}
		if _, known := names[item.ActorID]; known {
			continue
		}
		actor, err := app.FindRecordById("users", item.ActorID)
		if err != nil { // dropped read: names in a mail only; unread, the actor goes unnamed
			names[item.ActorID] = ""
			continue
		}
		names[item.ActorID] = accountLabel(actor)
	}
	return names, nil
}

func notificationEmailConfigured(settings storedAdministratorSettings) bool {
	return settings.SMTPEnabled && settings.SMTPHost != "" && settings.SenderAddress != ""
}

func logNotificationEmailFailure(app core.App, stage string, cause error) {
	logDurableJobDiagnostic(
		app, errorCodeEmailDeliveryFailed, newDiagnosticReference(), "",
		"notification.email.send", stage, cause,
	)
}
