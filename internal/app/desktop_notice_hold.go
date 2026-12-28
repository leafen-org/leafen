package app

import (
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The desktop app's menu bar asks for its notices over and over while it runs
// (desktop_notices.go), whether a window of it is open or none. Asked every
// twenty seconds, a message came to the icon's count, and one read elsewhere
// left it, up to twenty seconds late. So an ask may say how long it waits
// (wait, in seconds) and the count it has (unread): one with nothing new to
// say is held, and answered as something changes for the person
// (delivery.DesktopChanged) or once it has waited. An app asks as often as
// before while nothing happens, and what it asks costs the server the same one
// read. An answer to an ask that may wait says so (held), so an app asks an
// earlier server by the clock.

const (
	// desktopNoticeHoldMost is the longest an ask is held: a proxy's idle
	// minute, and the minute the app's mark for its computer holds
	// (desktop_notice_watches.go), are well past it.
	desktopNoticeHoldMost = 25 * time.Second
	// desktopNoticeSettle is how long after a change it is read: the write that
	// says so may still be on its way, and changes come together.
	desktopNoticeSettle = 250 * time.Millisecond
)

// noteDesktopNotices says that a person's inbox changed — something came to
// it, or was read, archived or brought back —, for their desktop apps' asks
// that wait. It may be said within the change's transaction.
func noteDesktopNotices(app core.App, userID string) {
	documentsDeliveryOf(app).server.DesktopChanged(userID)
}

// desktopNoticeHold is what an ask says of waiting.
type desktopNoticeHold struct {
	most time.Duration
	// unread is the count the app has, -1 where it says none.
	unread int
}

// desktopNoticeHoldOf reads it; none for an ask that doesn't wait.
func desktopNoticeHoldOf(wait, unread string) desktopNoticeHold {
	seconds, err := strconv.Atoi(wait)
	if err != nil || seconds <= 0 {
		return desktopNoticeHold{}
	}
	hold := desktopNoticeHold{most: min(time.Duration(seconds)*time.Second, desktopNoticeHoldMost), unread: -1}
	if count, err := strconv.Atoi(unread); err == nil && count >= 0 {
		hold.unread = count
	}
	return hold
}

// says whether an answer has something the app doesn't.
func (hold desktopNoticeHold) says(response desktopNoticesResponse) bool {
	return len(response.Notices) > 0 || response.UnreadCount != hold.unread
}

// errDesktopNoticesBusy says that an ask that waited had no turn of the server
// again to answer in (whileWaiting); it is answered busy (serverBusy).
var errDesktopNoticesBusy = errors.New("no turn to answer in")

// holdDesktopNotices answers an ask once it has something to say: read is what
// it reads. While it waits it holds none of the server's turns.
func holdDesktopNotices(event *core.RequestEvent, userID string, hold desktopNoticeHold,
	read func(now time.Time) (desktopNoticesResponse, error),
) (desktopNoticesResponse, error) {
	if hold.most <= 0 {
		return read(time.Now())
	}
	ctx := event.Request.Context()
	wait := documentsDeliveryOf(event.App).server.DesktopWait(userID)
	defer wait.Leave()
	most := time.NewTimer(hold.most)
	defer most.Stop()
	for {
		now := time.Now()
		response, err := read(now)
		response.Held = true
		if err != nil || hold.says(response) {
			return response, err
		}
		// What came a moment ago is told of only once it has waited unread
		// (webPushDelay): it is looked at again as it falls due.
		var due <-chan time.Time
		if at := wait.ChangedAt(); !at.IsZero() {
			if falls := at.Add(webPushDelay + desktopNoticeSettle).Sub(now); falls > 0 {
				timer := time.NewTimer(falls)
				defer timer.Stop()
				due = timer.C
			}
		}
		over := false
		if !whileWaiting(event.Request, func() {
			select {
			case <-ctx.Done():
				over = true
			case <-most.C:
				over = true
			case <-wait.Over:
				over = true
			case <-due:
			case <-wait.Changed:
				select {
				case <-ctx.Done():
					over = true
				case <-time.After(desktopNoticeSettle):
				}
				// Those that came together are read together.
				select {
				case <-wait.Changed:
				default:
				}
			}
		}) {
			return response, errDesktopNoticesBusy
		}
		if over {
			return response, nil
		}
	}
}
