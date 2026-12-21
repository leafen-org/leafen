//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include <stdbool.h>

bool leafenCloseInFront(void *window);
void leafenAlsoOpensTab(void);
*/
import "C"

// The Mac's keys for the tabs: ⌃⌘, which no page, service or editor uses, and
// the two every app closes and opens with.
var tabKeys = []tabKey{
	{does: "new", keys: []string{"Ctrl+Cmd+T"}, pageFirst: []string{"Cmd+T"}},
	{does: "reopen", keys: []string{"Shift+Ctrl+Cmd+T"}},
	{does: "close", keys: []string{"Cmd+W"}},
	{does: "next", keys: []string{"Ctrl+Cmd+Right"}},
	{does: "previous", keys: []string{"Ctrl+Cmd+Left"}},
	{does: "1", keys: []string{"Ctrl+Cmd+1"}},
	{does: "2", keys: []string{"Ctrl+Cmd+2"}},
	{does: "3", keys: []string{"Ctrl+Cmd+3"}},
	{does: "4", keys: []string{"Ctrl+Cmd+4"}},
	{does: "5", keys: []string{"Ctrl+Cmd+5"}},
	{does: "6", keys: []string{"Ctrl+Cmd+6"}},
	{does: "7", keys: []string{"Ctrl+Cmd+7"}},
	{does: "8", keys: []string{"Ctrl+Cmd+8"}},
	{does: "9", keys: []string{"Ctrl+Cmd+9"}},
}

// tabKeyWords are the keys as a Mac's menu writes them.
var tabKeyWords = TabKeyWords{Close: "⌘W", Reopen: "⇧⌃⌘T"}

// tabKeyFor is the key the menu bar shows for what it does, the first of the
// table's.
func tabKeyFor(does string) string {
	for _, key := range tabKeys {
		if key.does == does && len(key.keys) > 0 {
			return key.keys[0]
		}
	}
	return ""
}

// tabItemPressed takes an item of the menu bar's for the tabs. Closing one
// closes what is in front where that isn't the app's window: a page's pop-up,
// the command search.
func tabItemPressed(does string) {
	window := links.appWindow()
	if window == nil {
		return
	}
	onMain(func() {
		if does == "close" && bool(C.leafenCloseInFront(window.NativeWindow())) {
			return
		}
		if !window.IsVisible() || window.IsMinimised() {
			showAppWindow(window)
		}
		tabKeyPressed(does)
	})
}

// alsoOpensTab has the menu bar, put in place anew, take ⌘T where the page
// shown let it by (the table's pageFirst), and ⌘P (leafenPrintShown).
func alsoOpensTab() { C.leafenAlsoOpensTab() }

// leafenPrintShown prints the page shown, for ⌘P where the page let it by, as
// a browser's ⌘P does: WebKit has no key of its own for printing, so ⌘P on a
// page that doesn't print by itself — a list of files — did nothing. A page
// that does takes the key first. The page's own print runs, so what it does
// before and after is as when it prints itself.
//
//export leafenPrintShown
func leafenPrintShown() {
	if window := links.appWindow(); window != nil {
		runShown(window, "window.print()")
	}
}
