package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// A new personal notification becomes a desktop push when it is still unread
// ten seconds later: the documents queue it in their push outbox, and the
// server's delivery sends it to each of the person's subscribed browsers
// (internal/delivery), asking here once more as it falls due whether it
// still goes and how it reads.

const (
	webPushDelay          = 10 * time.Second
	webPushRequestTimeout = 10 * time.Second
)

// enqueueWebPushDeliveries gives each new personal notification the push it
// becomes, for people who turned push on in some browser or have the
// documents' phone app.
func enqueueWebPushDeliveries(app core.App, projections []productNotificationProjection, now int64) error {
	deliveries := documentsDeliveryOf(app)
	store := appStore{app: app}
	subscribed := map[string]bool{}
	// The pushes are queued together, not a statement each (delivery.PushOutbox.Queue).
	items := []delivery.Queued{}
	for _, projection := range projections {
		if !personInboxTells(projection) {
			continue
		}
		has, known := subscribed[projection.UserID]
		if !known {
			var err error
			if has, err = deliveries.push.Subscribed(context.Background(), store, projection.UserID); err != nil {
				return err
			}
			subscribed[projection.UserID] = has
		}
		if !has {
			continue
		}
		items = append(items, delivery.Queued{
			ID: projection.ID, Place: deliveryPlaceOf(projection), UserID: projection.UserID,
			Due: now + webPushDelay.Milliseconds(),
		})
	}
	if len(items) == 0 {
		return nil
	}
	if err := deliveries.push.Queue(context.Background(), store, now, items...); err != nil {
		return err
	}
	wakeAfterCommit(app, deliveries.push.Wake)
	return nil
}

// webPushOf is the push a queued notification becomes as it falls due: none
// when it was read or archived meanwhile, or its person can no longer open
// its page.
func webPushOf(ctx context.Context, app core.App, queued delivery.Queued) (delivery.Push, bool, error) {
	items, err := loadNotificationEmailItems(ctx, app, queued.UserID, []string{queued.ID})
	if err != nil {
		return delivery.Push{}, false, err
	}
	item, found := items[queued.ID]
	if !found || item.ReadAt > 0 || item.ArchivedAt > 0 {
		return delivery.Push{}, false, nil
	}
	if err := authorizeStoredNotice(app, queued.UserID, notificationSubjectRef{ID: item.ID, PageID: item.PageID, Target: item.Target}); err != nil {
		if isPermissionDenied(err) {
			return delivery.Push{}, false, nil
		}
		return delivery.Push{}, false, err
	}
	push, err := webPushNotificationPayload(app, queued.UserID, item)
	if err == nil {
		push, err = leftToServicePhone(ctx, app, queued.UserID, item.ActivityKey, push)
	}
	return push, err == nil, err
}

// webPushNotificationPayload words a push as its email would be headed, in
// the person's language, with the notification's preview and link.
func webPushNotificationPayload(app core.App, userID string, item storedNotificationEmailItem) (delivery.Push, error) {
	language, err := serverTextLanguage(app, userID, nil)
	if err != nil {
		return delivery.Push{}, err
	}
	actors, err := loadNotificationEmailActors(app, userID, language, []storedNotificationEmailItem{item})
	if err != nil {
		return delivery.Push{}, err
	}
	item = notificationItemSuggested(app, userID, item)
	return delivery.Push{
		Title: notificationEmailHeadline(language, item, notificationEmailItemActor(language, actors, item)),
		Body:  noticeBody(item, language, personLanguageCode(app, userID, nil), accountLocation(app, userID), time.Now()),
		URL:   pagesAddressForPush(item.Target), Tag: item.ID,
	}, nil
}

// noticeBody is a notice's line under its title, in a push and in the desktop
// app's notice alike: a notice of Leafen's own in the words its mail has.
func noticeBody(item storedNotificationEmailItem, language, screens string, location *time.Location, now time.Time) string {
	line := notificationLineAsItStands(item.Preview, item.PreviewSpans, language, screens, location, now)
	if item.Kind == "system" {
		line = systemNoticeLine(language, item.ActivityKey, line)
	}
	return inviteMessageQuoted(item.Kind, notificationEmailLine(line, notificationEmailPreviewRunes))
}

// wakeAfterCommit calls wake once the transaction app writes in commits, at
// once outside one.
func wakeAfterCommit(app core.App, wake func()) {
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				wake()
			}
			return nil
		})
		return
	}
	wake()
}
