//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The window with tabs, for the rest of the app: what opens goes to a tab
// (openAsTab), and what the app does for "the window's page" — the menu bar's
// commands, its events — is for the page shown, a tab's or the window's own.

var tabsDressed sync.Once

// dressForTabs lays the window out for its tabs, once, before it first shows;
// on the main thread.
func dressForTabs(window *application.WebviewWindow) {
	if windowHasTabs && window.NativeWindow() != nil {
		tabsDressed.Do(func() { dressTabWindow(window) })
	}
}

// openAsTab opens a place of a server's as a tab of the app's window, brought
// forward, and says whether the window takes it: a notice pressed, the command
// search's pick, a link the app was handed.
func openAsTab(profile, user, address string) bool {
	window := links.appWindow()
	if !windowHasTabs || window == nil {
		return false
	}
	tabs.ask(TabOpen{Address: addressNow(profile, address), From: "app", Profile: profile, User: user})
	showWindowForLink(window)
	return true
}

// shownOwn is the tab shown: its id, "" for the window's own page, and
// whether its page is the app's own.
func (t *windowTabs) shownOwn() (id string, own bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tab := t.open[t.shown]; tab != nil {
		return t.shown, tab.place.Own
	}
	return "", true
}

// runShown runs a script in the page shown.
func runShown(window *application.WebviewWindow, script string) {
	if id, _ := tabs.shownOwn(); id != "" {
		onMain(func() { tabViewRun(window, id, script) })
		return
	}
	window.ExecJS(script)
}

// tellTab tells one of the app's own pages in a tab an event of the app's, as
// Wails tells the window's own page.
func tellTab(window *application.WebviewWindow, id, event string, data any) {
	said, err := json.Marshal(map[string]any{"name": event, "data": data})
	if err != nil {
		return
	}
	onMain(func() { tabViewRun(window, id, "window._wails?.dispatchWailsEvent?.("+string(said)+")") })
}

// tellShown tells the page shown an event that names the window, and says
// whether that is a page of the app's own: a server's hears none.
func tellShown(event string) bool {
	window := links.appWindow()
	if window == nil {
		return false
	}
	id, own := tabs.shownOwn()
	switch {
	case !own:
		return false
	case id != "":
		tellTab(window, id, event, window.Name())
	default:
		application.Get().Event.Emit(event, window.Name())
	}
	return true
}

// openVisitPlaceOnWeb opens an address of a server's in the browser, signed
// in as the account there, as a notice's page opens.
func openVisitPlaceOnWeb(profile, user, address string) {
	ctx, cancel := context.WithTimeout(context.Background(), noticeOpenWait)
	defer cancel()
	openPlaceOnWeb(ctx, profile, user, address)
}

// tellPages tells every page of the app's own an event: its windows' and
// those in tabs.
func tellPages(event string, data any) {
	app := application.Get()
	if app == nil {
		return
	}
	app.Event.Emit(event, data)
	window := links.appWindow()
	if !windowHasTabs || window == nil {
		return
	}
	tabs.mu.Lock()
	ids := []string{}
	for id, tab := range tabs.open {
		if tab.place.Own {
			ids = append(ids, id)
		}
	}
	tabs.mu.Unlock()
	for _, id := range ids {
		tellTab(window, id, event, data)
	}
}

// shownInWindow says whether the window shows a service, an app or one of the
// pages, not its start screen.
func shownInWindow() bool {
	if windowHasTabs {
		id, _ := tabs.shownOwn()
		return id != ""
	}
	return serviceBar.showsService()
}

// openShownOnWeb opens the place shown in this computer's browser, for the
// menu's item.
func openShownOnWeb() {
	window := links.appWindow()
	if window == nil {
		return
	}
	if !windowHasTabs {
		pressBar(barOpenOnWeb)
		return
	}
	if id, _ := tabs.shownOwn(); id != "" {
		go tabs.openOnWeb(window, TabPlace{ID: id})
	}
}
