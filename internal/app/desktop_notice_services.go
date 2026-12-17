package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// The services' notices on the desktop apps. A service beside the pages —
// the messenger's direct messages, mentions and replies in a person's
// threads, the drive's shares and comments, an installed app's notices —
// tells people things by the server's delivery, in pushes of its outboxes
// (delivery_wiring.go). The desktop app's menu bar, which takes no push,
// asks for them with the pages' notices (desktop_notices.go, ?services=1,
// in the first ask of each round): the delivery reads each person's pushes
// back from every service's outbox at one place, worded as each service words them
// now and by its rules — one read, muted or paused meanwhile, or no longer
// the person's, doesn't come — and they join the pages' notices in one list,
// each opening its place in the service; and what waits unread in each
// service, as its own screens badge it, joins the count on the app's icon.
// While the app asks so, and long after its last ask, as its computer may
// sleep (desktop_notice_service_asks.go), the services queue their pushes for
// the person as for a device of theirs; while it asks, that computer's
// browsers are left them (desktop_notice_watches.go).

// desktopNoticeServicesWatch is the name the services' notices are noted
// under among the workspaces a computer's app asks for: no workspace has it.
const desktopNoticeServicesWatch = ""

// desktopApps are the person's desktop apps as the delivery asks of them.
type desktopApps struct{ app core.App }

func (apps desktopApps) AskedAt(userID string) time.Time {
	return desktopServiceAsksOf(apps.app).askedAt(userID)
}

func (apps desktopApps) ShowsOn(userID, computer string, now time.Time) bool {
	return desktopNoticeWatchesOf(apps.app).showsHere(userID, computer, desktopNoticeServicesWatch, now)
}

// desktopServiceUnread is how many of the person's notices wait unread in
// the other services now.
func desktopServiceUnread(ctx context.Context, app core.App, userID string) (int, error) {
	return documentsDeliveryOf(app).server.DesktopUnread(ctx, userID)
}

// desktopServiceNotices are the person's services' notices that came after
// and up to through, still going: the newest desktopNoticeLimit, and one
// more notice telling how many more came, which opens the newest of those.
func desktopServiceNotices(ctx context.Context, app core.App, userID, language string, after, through int64, now time.Time) ([]desktopNotice, error) {
	pushes, err := documentsDeliveryOf(app).server.DesktopPushes(ctx, userID, after, through, now)
	if err != nil {
		return nil, err
	}
	notices := []desktopNotice{}
	for index, push := range pushes {
		if index == desktopNoticeLimit {
			notices = append(notices, desktopServicesMore(language, len(pushes)-index, push))
			break
		}
		notices = append(notices, desktopNotice{
			ID: push.ID, Title: push.Push.Title, Body: push.Push.Body, URL: push.Push.URL, OccurredAt: push.At,
		})
	}
	return notices, nil
}

// desktopServicesMore tells of count more of the services' notices, as the
// pages' are told (desktopNoticesMore), with where the newest of them came
// from: a press opens it.
func desktopServicesMore(language string, count int, newest delivery.DesktopPush) desktopNotice {
	notice := desktopNoticesMore(language, desktopNoticesPast{
		count: min(count, desktopNoticeMoreMost+1), newest: storedNotificationEmailItem{ID: newest.ID, OccurredAt: newest.At},
	})
	notice.Body, notice.URL = newest.Push.Title, newest.Push.URL
	return notice
}
