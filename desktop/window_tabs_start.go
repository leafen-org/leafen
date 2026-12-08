//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A tab's page starts in view: its web view, behind the shown tab's, is not
// hidden (wakeTabPage) until its page says its first screen is drawn whole,
// and a little after; then it is hidden as any tab's not shown. A page opened
// behind the shown one — a ⌘-pressed link, thirteen at once — is so ready by
// the time it is chosen, as a tab opened behind in Notion's app is (its tabs
// can start unthrottled: the prewarmed tab, temporarilyDisableBackgroundThrottling;
// its page tells the app its initial-page-render-completed as this one says
// drawn); hidden from the start, it read its first requests and waited until
// shown (2026-11-13).

const (
	// tabStartSettles is how long a page stays in view once its first screen
	// is drawn, for the reads its page's body may still make.
	tabStartSettles = 3 * time.Second
	// tabStartAtMost is the longest a page stays in view as it starts.
	tabStartAtMost = time.Minute
)

// startAwake keeps a tab's new page in view as it starts — the spare page
// too, and again as a new tab takes it (window_tabs_spare.go).
func (t *windowTabs) startAwake(tab *appTab, window *application.WebviewWindow) {
	tab.starting, tab.startDrawn = window, false
	tab.startRound++
	round := tab.startRound
	wakeTabPage(window)
	time.AfterFunc(tabStartAtMost, func() { onMain(func() { t.started(tab, window, round) }) })
}

// tabShowAtMost is the longest a chosen tab's page starting keeps the page
// shown before it in front (showChosen): past it, it shows as far as it has
// come.
const tabShowAtMost = 5 * time.Second

// showChosen shows the frame's chosen tab's page, with the keyboard when
// focus says. A page still starting in the frame — a new tab's, a tab's
// brought back from the last time or put away — shows once it has drawn its
// first screen (drawn): till then the page shown before it stays in front,
// and the chosen one, in view under it, takes the keyboard — a page just
// made once it holds what is typed for it (Holding). Notion's app
// opens a new tab on a page already drawn behind the shown one (its
// prewarmed tab). Shown at once, the window stood empty in the page's color
// 1.1–1.3 s on a Mac and went white, black and white again on Windows
// before the page came, about 3 s (seen 2026-12-05).
func (t *windowTabs) showChosen(frame *tabFrame, focus bool) {
	tab := frame.active
	if tab == nil || tab.window == nil {
		return
	}
	if keep := frame.shown; keep != nil && keep != tab && keep.window != nil && keep.host == frame && frame.index(keep) >= 0 &&
		tab.host == frame && tab.starting == tab.window && !tab.startDrawn {
		frame.waitFocus = focus
		if focus && tab.asksKeys == keysAtChoice {
			takeKeysTabView(frame, tab)
		}
		window := tab.window
		time.AfterFunc(tabShowAtMost, func() {
			onMain(func() {
				if frame.active == tab && tab.window == window && tab.host == frame && frame.shown != tab {
					if t.spareGoneAstray(tab) {
						return
					}
					t.showNow(frame, tab, frame.waitFocus)
				}
			})
		})
		return
	}
	t.showNow(frame, tab, focus)
}

// showNow shows a tab's page in its frame, in front of the rest — a page
// just made with the keyboard once the typing rests (keysOnShow).
func (t *windowTabs) showNow(frame *tabFrame, tab *appTab, focus bool) {
	showTabView(frame, tab, focus && keysOnShow(frame, tab))
	frame.shown = tab
}

// viewLeft is a tab's page leaving its frame (closed, put away, moved): a
// frame that kept it in front while its chosen tab's page starts shows the
// chosen one now, as far as it has come.
func (t *windowTabs) viewLeft(frame *tabFrame, tab *appTab) {
	if frame == nil || frame.shown != tab {
		return
	}
	frame.shown = nil
	if chosen := frame.active; chosen != nil && chosen != tab && chosen.window != nil && chosen.host == frame {
		t.showNow(frame, chosen, !frame.keysOnStrip)
	}
}

// drawn hears a tab's page say its first screen is drawn: the chosen tab
// of its frame shows now (showChosen).
func (t *windowTabs) drawn(tab *appTab) {
	if hold := tab.reloading; hold != nil && hold.loaded {
		tab.reloading = nil
		if press := tab.pressDrawn; press != nil {
			tab.pressDrawn = nil
			press()
		}
	}
	window := tab.starting
	if window == nil || tab.startDrawn {
		return
	}
	tab.startDrawn = true
	if frame := tab.host; frame != nil && frame.active == tab && frame.shown != tab && tab.window == window {
		t.showNow(frame, tab, frame.waitFocus)
	}
	round := tab.startRound
	time.AfterFunc(tabStartSettles, func() { onMain(func() { t.started(tab, window, round) }) })
	if tab != t.spare {
		t.planSpare()
	}
	if press := tab.pressDrawn; press != nil {
		tab.pressDrawn = nil
		press()
	}
	if ring := tab.ringDrawn; !ring.none() {
		tab.ringDrawn = stripRing{}
		if frame := tab.host; frame != nil && frame.active == tab {
			ringStrip(frame, ring)
		}
	}
}

// started ends a tab's page's start, once.
func (t *windowTabs) started(tab *appTab, window *application.WebviewWindow, round int) {
	if tab.starting != window || tab.startRound != round {
		return
	}
	tab.starting, tab.startDrawn = nil, false
	if tab.reloading == nil {
		tab.pressDrawn = nil
	}
	// Kept in view to follow a step still, it rests when that ends (followRested).
	if tab.window == window && !time.Now().Before(tab.awakeUntil) {
		restTabPage(window)
	}
}

// tabFollowAwake is how long the pages behind the shown tab stay in view once
// a step they follow passed in it.
const tabFollowAwake = 6 * time.Second

// WakeBehind keeps the pages of the tabs behind the shown one in view a
// moment, as a page starting is: a step of the first run passed in the shown
// tab, which those tabs follow (web/src/lib/desktopTabs.ts wakeTabsBehind).
// Hidden, a page's timers and its requests to the app wait for seconds at a
// time, and a tab behind followed each step 1–16 s after the one in front
// (2026-11-14); in view, as soon as it hears. Only the shown tab's page asks.
func (*WindowTabs) WakeBehind(ctx context.Context) {
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	if caller == nil {
		return
	}
	onMain(func() {
		frame, tab := desktopTabs.frameOf(caller)
		if frame == nil || tab == nil || tab != frame.active || tab.window == nil || tab.window.ID() != caller.ID() {
			return
		}
		desktopTabs.wakeBehind()
	})
}

// wakeBehind keeps every loaded page not shown in view for tabFollowAwake.
func (t *windowTabs) wakeBehind() {
	until := time.Now().Add(tabFollowAwake)
	for _, tab := range t.allTabs() {
		window := tab.window
		if window == nil || tab.host == nil || tab.host.active == tab {
			continue
		}
		tab.awakeUntil = until
		wakeTabPage(window)
		time.AfterFunc(tabFollowAwake, func() { onMain(func() { t.followRested(tab, window) }) })
	}
}

// followRested hides a page kept in view to follow once its time is up,
// unless it is starting still or another step woke it since.
func (t *windowTabs) followRested(tab *appTab, window *application.WebviewWindow) {
	if tab.window != window || tab.starting == window || time.Now().Before(tab.awakeUntil) {
		return
	}
	restTabPage(window)
}

// forPage does what a press on the strip's sidebar part — its sidebar
// button, the inbox, "새로" — asks of the shown tab's page, or, while that
// page is starting, waits to be made (window_tabs_views_ahead.go) or is
// reloaded by the app (holdThroughReload), once it has drawn its first screen: the strip draws that part from the start, with
// the sidebar its tab kept (window_tabs_kept.go), and a page still starting
// has nothing yet to hear it with. The last press made meanwhile is the one
// done.
func forPage(tab *appTab, press func()) {
	if tab.starting == tab.window && tab.window != nil && !tab.startDrawn || tabViewTyped(tab) || tab.reloading != nil {
		tab.pressDrawn = press
		return
	}
	press()
}

// reloadHold is a tab's page being reloaded by the app: loaded once the new
// page has come in its place.
type reloadHold struct{ loaded bool }

// reloadHoldAtMost is the longest a press waits for a reloaded page.
const reloadHoldAtMost = time.Minute

// holdThroughReload keeps the strip's sidebar presses for a tab's page while
// the app reloads it (보기 › 다시 불러오기, ⌘R/Ctrl+R) till the new page has
// loaded and drawn its first screen, as a starting page's: the strip keeps
// drawing its sidebar part meanwhile, and a press then went to the page
// going, or to the new one before it could hear it, and was lost (2026-12-07,
// the Windows app: "새로" pressed 200 ms after Ctrl+R opened no menu, 3 of 3;
// as it starts, held so, the menu came each time). Only a first screen drawn
// after the new page loaded counts: the page going still tells it has one.
func holdThroughReload(tab *appTab) {
	window := tab.window
	if window == nil {
		return
	}
	hold := &reloadHold{}
	tab.reloading = hold
	var once sync.Once
	var stop func()
	stop = window.OnWindowEvent(pageLoadedEvent, func(*application.WindowEvent) {
		once.Do(func() {
			onMain(func() {
				if stop != nil {
					stop()
				}
				hold.loaded = true
			})
		})
	})
	time.AfterFunc(reloadHoldAtMost, func() {
		onMain(func() {
			if tab.reloading == hold {
				tab.reloading, tab.pressDrawn = nil, nil
			}
		})
	})
}
