//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"slices"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// noticesShownKept is how many notices shown are remembered, the newest, so
// one is shown once however its asks overlap.
const noticesShownKept = 200

// DesktopNotices shows the person's comments and mentions, and the other
// services' notices — a messenger's direct messages, mentions and thread
// replies, a drive's shares — as the system's notifications while the app
// runs, and the unread count on the app's icon (the Dock on macOS, the
// taskbar and the tray on Windows). The app has no push service: its menu
// bar asks the servers for what is new (notices_watch_desktop.go); clicking
// a notification opens its page, or its place in the service, in the
// person's browser, logged in, or in the app's window while it shows a
// service (browser_open_desktop.go).
type DesktopNotices struct {
	notifier *notifications.NotificationService
	badge    *dock.DockService
	window   *application.WebviewWindow
	// The menu bar starts asking once, and asks the system once a run.
	startOnce, allowAsked sync.Once
	// The last notification sent didn't go up: the menu bar leaves this
	// computer's browsers their pushes until one does (notices_watch_desktop.go).
	showFailing atomic.Bool

	// shown are the notices shown lately, oldest first.
	shownMu sync.Mutex
	shown   []string
}

func newDesktopNotices() *DesktopNotices {
	notices := &DesktopNotices{notifier: notifications.New(), badge: dock.New()}
	// Clicking a notification opens its page as its account
	// (browser_open_desktop.go).
	notices.notifier.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			return
		}
		openNotice(result.Response.UserInfo)
	})
	return notices
}

// openNotice opens what a pressed notification says it is of (show).
func openNotice(info map[string]any) {
	url, _ := info["url"].(string)
	profile, _ := info["profile"].(string)
	user, _ := info["user"].(string)
	if url != "" {
		openNoticePage(profile, user, url)
	}
}

// services are the system's notification and badge services, started with
// the app beside this one.
func (n *DesktopNotices) services() []application.Service {
	return []application.Service{application.NewService(n.notifier), application.NewService(n.badge)}
}

// Allowed says whether the system lets the app show notifications.
func (n *DesktopNotices) Allowed() (bool, error) {
	return n.notifier.CheckNotificationAuthorization()
}

// Allow asks the system to let the app show notifications; macOS asks the
// person once. A "no" the system replies to the ask is checked against its
// settings (noticesAllowedAfterNo): with two asks in flight at once it can
// say no to one though the person allowed.
func (n *DesktopNotices) Allow() (bool, error) {
	granted, err := n.notifier.RequestNotificationAuthorization()
	if err != nil || granted {
		return granted, err
	}
	return noticesAllowedAfterNo(), nil
}

// Quiet turns the person's notices from one account on a server off on this
// computer, or on again, as the window's Settings › Notifications does: the
// menu bar leaves them and their count out.
func (n *DesktopNotices) Quiet(profile, userID string, quiet bool) error {
	if _, err := profileAccount(profile); err != nil || userID == "" {
		return errCredentialProfile
	}
	menuBarSignIns.setQuiet(profile, userID, quiet)
	return nil
}

// KnowIdentities takes the server identities the window remembers, by
// origin: the menu bar asks such a server only over a connection showing it.
func (n *DesktopNotices) KnowIdentities(identities map[string]string) error {
	menuBarSignIns.knowIdentities(identities)
	return nil
}

// show shows one notification; clicking it opens address, its page on the
// profile's server.
func (n *DesktopNotices) show(notice phoneNotice, profile, user, address string) error {
	// Asks that overlap may both bring one: it shows once.
	if !n.firstShow(notice.ID) {
		return nil
	}
	// No thread: Windows turns one into a toast header, which shows the
	// toast as only "new notification".
	err := sendNotice(n.notifier, notifications.NotificationOptions{ID: notice.ID, Title: notice.Title, Body: notice.Body,
		Data: map[string]interface{}{"url": address, "profile": profile, "user": user}})
	n.showFailing.Store(err != nil)
	return err
}

// firstShow notes a notice as shown, and says whether it wasn't yet.
func (n *DesktopNotices) firstShow(id string) bool {
	n.shownMu.Lock()
	defer n.shownMu.Unlock()
	if slices.Contains(n.shown, id) {
		return false
	}
	n.shown = append(n.shown, id)
	if len(n.shown) > noticesShownKept {
		n.shown = n.shown[len(n.shown)-noticesShownKept:]
	}
	return true
}

// SetUnread shows the unread count on the app's icon, none at zero; on
// Windows the tray's icon has a dot meanwhile, as the taskbar shows the
// count only while a window is open, and a window opened later takes it
// (notices_taskbar_windows.go).
func (n *DesktopNotices) SetUnread(count int) error {
	showTrayUnread(count > 0)
	keepTaskbarUnread(count)
	if count <= 0 {
		return n.badge.RemoveBadge()
	}
	return n.badge.SetBadge(unreadLabel(count))
}

// unreadLabel is the count as the icon shows it.
func unreadLabel(count int) string {
	if count > 99 {
		return "99+"
	}
	return strconv.Itoa(count)
}
