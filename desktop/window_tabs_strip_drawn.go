//go:build (darwin && !ios) || windows

package main

// stripDrawn hears a frame's strip say it has drawn what it was first told
// (tab_strip.js, after that frame): a Windows frame kept off the screen till
// then comes on it (window_tabs_windows_show.go).
func (t *windowTabs) stripDrawn(frame *tabFrame) {
	frame.stripDrawn = true
	uncoverFrame(frame)
}
