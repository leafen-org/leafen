//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include <stdlib.h>

void leafenEditInFront(void *window, const char *command);
*/
import "C"

import (
	"context"
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The menu bar's items for the page the window shows (service_window.go):
// loading it again, going back and forward, its zoom, its sidebar and its
// PDF, and undoing, redoing and choosing all as its own keys do. Those the
// page does itself are asked of it by an event
// (web/src/lib/desktopMenuCommands.ts, desktopMenuKeys.ts).
const (
	toggleSidebarEvent = "leafen:toggle-sidebar"
	exportPageEvent    = "leafen:export-page"
	undoEvent          = "leafen:undo"
	redoEvent          = "leafen:redo"
	selectAllEvent     = "leafen:select-all"
)

// The page's zoom steps by 0.1 between these, as a browser's does.
const (
	zoomStepSize = 0.1
	zoomLeast    = 0.5
	zoomMost     = 4.9
)

// nextZoom is the zoom a step in (change > 0), out (< 0) or back (0) leads to,
// kept to tenths.
func nextZoom(now float64, change int) float64 {
	if now <= 0 {
		now = 1
	}
	switch {
	case change > 0:
		now += zoomStepSize
	case change < 0:
		now -= zoomStepSize
	default:
		return 1
	}
	return math.Round(min(zoomMost, max(zoomLeast, now))*10) / 10
}

// serviceShown has the menu bar's items for a service's screen follow whether
// the window shows one; on the main thread. With tabs, those for the pages
// alone (pagesItems) follow whether the tab shown is one of theirs.
func (background *Background) serviceShown(shown bool) {
	id, own := tabs.shownOwn()
	for _, item := range background.pageItems {
		item.SetEnabled(shown)
	}
	for _, item := range background.pagesItems {
		item.SetEnabled(shown && (!windowHasTabs || id != "" && own))
	}
}

// asks is an item that asks the window's page for what it is for.
func asks(event string) func(*application.Context) {
	return func(*application.Context) { askWindow(event) }
}

// edits is an item of 편집 the page in front does as its own key does: the
// app window's or the command search's. Where neither is in front — a site's
// page in a pop-up, a save panel's name — it is AppKit's own command, for
// what has the focus there; so it is for a server's page in a tab
// (window_tabs.go), which hears none of the app's events.
func edits(event, command string) func(*application.Context) {
	return func(*application.Context) {
		window := application.Get().Window.Current()
		if app := links.appWindow(); app != nil && (window == nil || window == app) {
			if id, own := tabs.shownOwn(); !own {
				onMain(func() { editShownPage(app, command) })
				return
			} else if id != "" {
				tellTab(app, id, event, app.Name())
				return
			}
		}
		if window != nil {
			application.Get().Event.Emit(event, window.Name())
			return
		}
		onMain(func() { editInFront(nil, command) })
	}
}

// editInFront sends an editing command to a window's page, or, for none, to
// what has the focus in the app; on the main thread.
func editInFront(native unsafe.Pointer, command string) {
	name := C.CString(command)
	defer C.free(unsafe.Pointer(name))
	C.leafenEditInFront(native, name)
}

// PageKeys is what the page asks for a key of the menu bar's it leaves.
type PageKeys struct{}

// SelectAll chooses all of what has the focus in the asking page, a frame in
// it included, which the page can't reach into.
func (*PageKeys) SelectAll(ctx context.Context) {
	window, _ := ctx.Value(application.WindowKey).(application.Window)
	if window == nil {
		return
	}
	onMain(func() {
		if native := window.NativeWindow(); native != nil {
			editInFront(native, "selectAll:")
		}
	})
}

// onWindow is an item that does something to the app's window.
func (background *Background) onWindow(do func(window *application.WebviewWindow)) func(*application.Context) {
	return func(*application.Context) {
		if window := background.window; window != nil {
			do(window)
		}
	}
}

// zoomPage steps the window's page's zoom in, out or back.
func (background *Background) zoomPage(change int) func(*application.Context) {
	return background.onWindow(func(window *application.WebviewWindow) {
		onMain(func() {
			setPageZoom(window, nextZoom(pageZoom(window), change))
		})
	})
}

// pageItem adds an item for a service's screen alone, grayed out on the
// start screen.
func (background *Background) pageItem(menu *application.Menu, words string, do func(*application.Context)) *application.MenuItem {
	item := menu.Add(words).SetEnabled(serviceBar.showsService()).OnClick(do)
	background.pageItems = append(background.pageItems, item)
	return item
}

// pagesItem adds an item the pages alone do: their sidebar, their printing.
func (background *Background) pagesItem(menu *application.Menu, words, event string) *application.MenuItem {
	item := menu.Add(words).SetEnabled(false).OnClick(asks(event))
	background.pagesItems = append(background.pagesItems, item)
	return item
}

// viewMenu is 보기: the page loaded again, the web inspector, its sidebar,
// its zoom and the whole screen.
func (background *Background) viewMenu(menu *application.Menu, words shellWords) {
	menu.Add(words.say("menu.view.reload")).SetAccelerator("CmdOrCtrl+r").OnClick(background.onWindow(reloadPage))
	menu.Add(words.say("menu.view.forceReload")).SetAccelerator("CmdOrCtrl+Shift+r").
		OnClick(background.onWindow(loadShownAgain))
	menu.Add(words.say("menu.view.developerTools")).SetAccelerator("CmdOrCtrl+Alt+i").OnClick(background.onWindow(toggleDevTools))
	menu.AddSeparator()
	// The page's own ⌘\ answers first.
	background.pagesItem(menu, words.say("menu.view.sidebar"), toggleSidebarEvent).SetAccelerator("CmdOrCtrl+\\")
	menu.AddSeparator()
	menu.Add(words.say("menu.view.zoomIn")).SetAccelerator("CmdOrCtrl+plus").OnClick(background.zoomPage(1))
	menu.Add(words.say("menu.view.zoomOut")).SetAccelerator("CmdOrCtrl+-").OnClick(background.zoomPage(-1))
	menu.Add(words.say("menu.view.actualSize")).SetAccelerator("CmdOrCtrl+0").OnClick(background.zoomPage(0))
	menu.AddRole(application.ToggleFullscreen)
	if item := menu.FindByRole(application.ToggleFullscreen); item != nil {
		item.SetLabel(words.say("menu.view.fullScreen"))
	}
}

// historyMenu is 기록: the window's way back and forward, its start screen
// among the places it has been.
func (background *Background) historyMenu(menu *application.Menu, words shellWords) {
	menu.Add(words.say("menu.history.back")).SetAccelerator("CmdOrCtrl+[").
		OnClick(background.onWindow(func(window *application.WebviewWindow) { runShown(window, "history.back()") }))
	menu.Add(words.say("menu.history.forward")).SetAccelerator("CmdOrCtrl+]").
		OnClick(background.onWindow(func(window *application.WebviewWindow) { runShown(window, "history.forward()") }))
}
