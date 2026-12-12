//go:build darwin && !ios

package main

// The Dock's count is the app's, not a window's: nothing to give a window
// that opens later.
func keepTaskbarUnread(int) {}

func (*DesktopNotices) showUnreadOnWindows() {}
