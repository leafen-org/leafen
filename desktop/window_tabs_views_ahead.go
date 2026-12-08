//go:build (darwin && !ios) || windows

package main

import (
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// On Windows a tab's page is a WebView2 the app's window thread makes and
// waits for (webview_start_windows.go), and every page's WebView2 window is
// a child of a frame of that thread: while the thread makes one, places it
// or shows it, the keys typed in the page shown wait with it, and Windows
// gave them on late, out of their order or not at all (the Windows VM,
// 2026-12-07: a page opening three pages behind it as 52 keys were typed at
// once held the thread 0.3–2.2 s at a time, and 4 of 51 titles came out of
// order, 3 short of keys; Notion's web app in Edge, the same keys and the
// same three tabs, 0 of 30; three quick ⌘N "새 페이지" with a title typed
// at once lost a ⌘N or the title in 2 of 5). So a tab's page is not made
// while keys are typed: the pages of tabs opened behind the shown one — a
// ⌘-pressed link, a page's window.open, thirteen at once — are made in
// turn, one at a time, once the keyboard and pointer have rested as for the
// page started ahead (spareInputRest) and the page made before has drawn its
// first screen (window_tabs_start.go); a new page's tab chosen with none
// started ahead is made once the keys rest so too (makeTyped); a tab chosen
// otherwise has its page made at once (selectTab). A Mac's pages start in
// views of the app's own, made at once.

// tabViewsInTurn says the pages of tabs opened behind are made in turn.
const tabViewsInTurn = runtime.GOOS == "windows"

const (
	// behindViewBeat is how often a page waiting to be made looks again.
	behindViewBeat = 100 * time.Millisecond
	// behindStartAtMost is how long the next page waits for a page starting
	// to draw its first screen: a page that never says so (a server away)
	// holds the rest no longer.
	behindStartAtMost = 5 * time.Second
)

var (
	// tabViewsBehind are the tabs opened behind whose pages wait to be made,
	// oldest first; behindLook says a look is planned, and behindHeldSince
	// since when a page starting has held them.
	tabViewsBehind  []*appTab
	behindLook      bool
	behindHeldSince time.Time
)

// openedView makes the page of a tab just opened, or plans it: the page
// started ahead goes to it (goSpare); one opened behind is made in turn;
// one chosen whose page is to hold what is typed for it — a page just made,
// ⌘N's "새 페이지", none started ahead — is made once the keys rest, the page
// it was opened from holding what is typed meanwhile
// (window_tabs_new_page.go); another chosen has its page made as it is
// chosen (selectTab).
func (t *windowTabs) openedView(frame *tabFrame, tab *appTab, spare, active bool) {
	if active {
		keepOpenerInView(tab)
	}
	switch {
	case spare:
		t.goSpare(frame, tab)
	case !frame.adopted:
	case !active:
		t.viewBehind(frame, tab)
	case tabViewsInTurn && tab.asksKeys == keysWhenHeld:
		tabViewsTyped[tab] = &typedView{since: time.Now()}
		t.lookTyped(frame, tab)
	}
}

// typedView is a chosen tab's page waiting for the keys to rest, since the
// press that opened it.
type typedView struct {
	since time.Time
}

// tabViewsTyped are the chosen tabs whose pages wait for the keys to rest
// (openedView); their pages are not made meanwhile (newTabWindow).
var tabViewsTyped = map[*appTab]*typedView{}

// tabViewTyped says a tab's page waits for the keys to rest.
func tabViewTyped(tab *appTab) bool { return tabViewsTyped[tab] != nil }

// lookTyped looks again a moment later.
func (t *windowTabs) lookTyped(frame *tabFrame, tab *appTab) {
	time.AfterFunc(keysHandBeat, func() { onMain(func() { t.makeTyped(frame, tab) }) })
}

// makeTyped makes the page of a chosen tab once the keyboard and pointer
// have rested as for the page started ahead (spareInputRest), or
// keysHandAtMost after the press that opened it. Made after a rest of
// keysHandRest, a second quick ⌘N's page was made in the pause before a
// third ⌘N, and its first load — Wails showing and hiding its web view, the
// app placing it — held the window's thread in the middle of the title
// typed after the third: its keys came out of their order or short (the
// Windows VM, 2026-12-07: 3 of 25 titles typed at once after three quick
// Ctrl+N; made after the longer rest, 20 of 20, and 12 of 12 after two).
// The page it was opened from holds what is typed meanwhile, so the new
// page showing later loses nothing. It shows as its choosing would have;
// chosen away meanwhile, it is made in turn.
func (t *windowTabs) makeTyped(frame *tabFrame, tab *appTab) {
	waiting := tabViewsTyped[tab]
	if waiting == nil {
		return
	}
	gone := t.quitting || tabsQuitting.Load() || tab.window != nil || !containsFrame(t.frames, frame) || frame.index(tab) < 0
	if !gone && frame.active == tab && time.Since(waiting.since) < keysHandAtMost && !inputRested(spareInputRest) {
		t.lookTyped(frame, tab)
		return
	}
	delete(tabViewsTyped, tab)
	switch {
	case gone:
	case frame.active != tab:
		t.viewBehind(frame, tab)
	default:
		if window := t.tabWindow(frame, tab); window != nil {
			t.showChosen(frame, !frame.keysOnStrip)
			titleWindow(frame)
		}
	}
}

// viewBehind makes the page of a tab opened behind the shown one: now on a
// Mac, in turn on Windows.
func (t *windowTabs) viewBehind(frame *tabFrame, tab *appTab) {
	if !tabViewsInTurn {
		t.tabWindow(frame, tab)
		return
	}
	tabViewsBehind = append(tabViewsBehind, tab)
	t.lookBehind()
}

// behindWaiting says whether pages opened behind wait to be made: the page
// started ahead waits for them (makeSpare).
func behindWaiting() bool { return len(tabViewsBehind) > 0 }

// lookBehind plans the next look at the pages waiting.
func (t *windowTabs) lookBehind() {
	if behindLook || len(tabViewsBehind) == 0 {
		return
	}
	behindLook = true
	time.AfterFunc(behindViewBeat, func() { onMain(t.makeBehind) })
}

// makeBehind makes the next page waiting, when the app is quiet: no page in
// its first start, the keyboard and pointer rested. A tab closed, or given
// its page meanwhile, waits no more.
func (t *windowTabs) makeBehind() {
	behindLook = false
	if t.quitting || tabsQuitting.Load() {
		tabViewsBehind = nil
		return
	}
	waiting := tabViewsBehind[:0]
	for _, tab := range tabViewsBehind {
		if tab.window == nil && t.frameHolding(tab) != nil {
			waiting = append(waiting, tab)
		}
	}
	clear(tabViewsBehind[len(waiting):])
	tabViewsBehind = waiting
	if len(waiting) == 0 {
		return
	}
	if t.pageStarting() {
		if behindHeldSince.IsZero() {
			behindHeldSince = time.Now()
		}
		if time.Since(behindHeldSince) < behindStartAtMost {
			t.lookBehind()
			return
		}
	}
	if !inputRested(spareInputRest) {
		t.lookBehind()
		return
	}
	behindHeldSince = time.Time{}
	tab := waiting[0]
	tabViewsBehind = waiting[1:]
	if frame := t.frameHolding(tab); frame != nil && frame.adopted {
		t.tabWindow(frame, tab)
	}
	t.lookBehind()
}

// frameHolding is the frame a tab is in, if any.
func (t *windowTabs) frameHolding(tab *appTab) *tabFrame {
	for _, frame := range t.frames {
		if frame.index(tab) >= 0 {
			return frame
		}
	}
	return nil
}

// pageStarting says whether a page — a tab's, the one started ahead — is in
// its first start, its first screen not drawn yet.
func (t *windowTabs) pageStarting() bool {
	for _, tab := range t.pageTabs() {
		if tab.window != nil && tab.starting == tab.window && !tab.startDrawn {
			return true
		}
	}
	return false
}

// A tab's page let go — its tab or window closed, the tab put away — goes
// at once: it hears that it goes and writes down what it has not sent
// (letPageGo). On a Mac its web view leaves its frame then, and its own
// window closes once the page has gone. On Windows that waits for the keys
// to rest too, as a page's making does: taking a WebView2 out of its frame
// (releaseTabView) waits on its browser, busy with the pages left, and held
// the window's thread 0.3–6.4 s, the keys typed meanwhile with it (the
// Windows VM, 2026-12-07: 52 keys typed 0.1 s after a Ctrl+W reached the
// page shown then out of their order or short in 6 tries of 10). Till then
// the page stays in its frame under the page shown, which covers it, and
// the views let go leave one at a time. A frame that closes takes its
// pages' web views out first, at once: it is out of the frames by then
// (leaveFrame).

// leavingView is a page let go whose web view waits to leave its frame,
// and whether the page has gone.
type leavingView struct {
	tab    *appTab
	window *application.WebviewWindow
	frame  *tabFrame
	gone   bool
}

var (
	// viewsLeaving are the pages let go whose web views wait to leave, oldest
	// first; leavingLook says a look is planned.
	viewsLeaving []*leavingView
	leavingLook  bool
)

// letViewGo has the page of a tab let go go, its web view leaving its frame
// and its own window closing as the note above says.
func (t *windowTabs) letViewGo(frame *tabFrame, tab *appTab, window *application.WebviewWindow) {
	if !tabViewsInTurn || frame == nil || !containsFrame(t.frames, frame) {
		t.viewsLeave(frame)
		releaseTabView(window)
		letPageGo(window, pageLeaveWait, func() { endTabWindow(tab, window) })
		return
	}
	leaving := &leavingView{tab: tab, window: window, frame: frame}
	viewsLeaving = append(viewsLeaving, leaving)
	letPageGo(window, pageLeaveWait, func() {
		leaving.gone = true
		t.lookLeaving()
	})
}

// endTabWindow closes the own window of a page let go.
func endTabWindow(tab *appTab, window *application.WebviewWindow) {
	tab.closing.Store(true)
	window.Close()
}

// viewsLeave takes the web views waiting to leave a frame closing out of it
// at once, before it goes; their windows close once their pages have gone.
func (t *windowTabs) viewsLeave(frame *tabFrame) {
	if frame == nil {
		return
	}
	waiting := viewsLeaving[:0]
	for _, leaving := range viewsLeaving {
		if leaving.frame != frame {
			waiting = append(waiting, leaving)
			continue
		}
		releaseTabView(leaving.window)
		leaving.frame = nil
		if leaving.gone {
			endTabWindow(leaving.tab, leaving.window)
		} else {
			waiting = append(waiting, leaving)
		}
	}
	clear(viewsLeaving[len(waiting):])
	viewsLeaving = waiting
}

// lookLeaving plans the next look at the web views waiting to leave.
func (t *windowTabs) lookLeaving() {
	if leavingLook || len(viewsLeaving) == 0 {
		return
	}
	leavingLook = true
	time.AfterFunc(behindViewBeat, func() { onMain(t.leaveRested) })
}

// leaveRested takes the oldest web view whose page has gone out of its
// frame and closes its window, once the keyboard and pointer rest; the app
// ending takes them all with it.
func (t *windowTabs) leaveRested() {
	leavingLook = false
	if t.quitting || tabsQuitting.Load() {
		return
	}
	at := -1
	for i, leaving := range viewsLeaving {
		if leaving.gone {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	if !inputRested(spareInputRest) {
		t.lookLeaving()
		return
	}
	leaving := viewsLeaving[at]
	viewsLeaving = append(viewsLeaving[:at], viewsLeaving[at+1:]...)
	if leaving.frame != nil {
		releaseTabView(leaving.window)
	}
	endTabWindow(leaving.tab, leaving.window)
	t.lookLeaving()
}
