//go:build windows

package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The unread count on Windows stands on a window's own taskbar button, put
// there on the window in front as the count is set: a window opened after
// it was last set — every window while the app had run with none, the
// menu bar asking alone — showed no count until it changed. Each window
// takes the count as it stands whenever it comes in front.
var taskbarUnread atomic.Int64

// keepTaskbarUnread notes the count the windows show.
func keepTaskbarUnread(count int) { taskbarUnread.Store(int64(count)) }

// showUnreadOnWindows has every window, open now or later, take the count
// as it comes in front.
func (n *DesktopNotices) showUnreadOnWindows() {
	app := application.Get()
	follow := func(window application.Window) {
		window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
			count := int(taskbarUnread.Load())
			if count <= 0 {
				_ = n.badge.RemoveBadge()
				return
			}
			_ = n.badge.SetBadge(unreadLabel(count))
		})
	}
	app.Window.OnCreate(follow)
	for _, window := range app.Window.GetAll() {
		follow(window)
	}
}
