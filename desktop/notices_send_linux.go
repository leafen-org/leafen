//go:build linux && !android

package main

import (
	"html"
	"slices"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// The app sends a Linux desktop its notifications itself: Wails' (v3.1.0)
// don't say which app they are of, so the desktop drew them without
// Leafen's icon, and the token a press on one brings — what lets the window,
// or the browser, come in front — was lost.

const (
	noticesBusName = "org.freedesktop.Notifications"
	noticesBusPath = "/org/freedesktop/Notifications"
)

// sentNotices are the notifications up now, by the desktop's numbers for
// them, with what a press on each opens.
var sentNotices = struct {
	mu     sync.Mutex
	bus    *dbus.Conn
	markup bool
	opens  map[uint32]map[string]any
}{opens: map[uint32]map[string]any{}}

// noticesBus is the app's connection for its notifications, made by the
// first; it hears what becomes of them.
func noticesBus() (*dbus.Conn, error) {
	sent := &sentNotices
	if sent.bus != nil && sent.bus.Connected() {
		return sent.bus, nil
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	var can []string
	if bus.Object(noticesBusName, noticesBusPath).Call(noticesBusName+".GetCapabilities", 0).Store(&can) == nil {
		sent.markup = slices.Contains(can, "body-markup")
	}
	if err := bus.AddMatchSignal(dbus.WithMatchObjectPath(noticesBusPath), dbus.WithMatchInterface(noticesBusName)); err != nil {
		_ = bus.Close()
		return nil, err
	}
	signals := make(chan *dbus.Signal, 16)
	bus.Signal(signals)
	go hearNotices(signals)
	sent.bus = bus
	return bus, nil
}

// hearNotices opens what a pressed notification is of, with the token the
// desktop gives just before for coming in front.
func hearNotices(signals <-chan *dbus.Signal) {
	for signal := range signals {
		if len(signal.Body) < 2 {
			continue
		}
		number, ok := signal.Body[0].(uint32)
		if !ok {
			continue
		}
		sentNotices.mu.Lock()
		opens, ours := sentNotices.opens[number]
		if signal.Name == noticesBusName+".NotificationClosed" {
			delete(sentNotices.opens, number)
		}
		sentNotices.mu.Unlock()
		if !ours {
			continue
		}
		switch signal.Name {
		case noticesBusName + ".ActivationToken":
			if token, _ := signal.Body[1].(string); token != "" {
				frontTokenKept.Store(&token)
			}
		case noticesBusName + ".ActionInvoked":
			openNotice(opens)
		}
	}
}

// sendNotice shows a notice as the desktop's notification.
func sendNotice(_ *notifications.NotificationService, notice notifications.NotificationOptions) error {
	sentNotices.mu.Lock()
	defer sentNotices.mu.Unlock()
	bus, err := noticesBus()
	if err != nil {
		return err
	}
	body := notice.Body
	if sentNotices.markup {
		body = html.EscapeString(body)
	}
	var number uint32
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant(linuxApplicationID())}
	// A press on the notification itself is its "default" action.
	err = bus.Object(noticesBusName, noticesBusPath).Call(noticesBusName+".Notify", 0, "Leafen", uint32(0), linuxApplicationID(),
		notice.Title, body, []string{"default", ""}, hints, int32(-1)).Store(&number)
	if err != nil {
		return err
	}
	sentNotices.opens[number] = notice.Data
	return nil
}
