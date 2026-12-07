//go:build (darwin && !ios) || windows

package main

import (
	"runtime"
	"time"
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
// started ahead is made once the typing rests (makeTyped); a tab chosen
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

// typedView is a chosen tab's page waiting for the keys to rest: since the
// press that opened it, and whether keys or the pointer moved after it.
type typedView struct {
	since  time.Time
	typing bool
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

// makeTyped makes the page of a chosen tab once the keys rest: keysHandRest
// after the press that opened it when nothing came after it, else once the
// typing has rested as for the page started ahead (spareInputRest) — a
// second ⌘N's page made in the typing's first pause held the window's thread
// as the third ⌘N came — or keysHandAtMost after the press. It shows as its
// choosing would have; chosen away meanwhile, it is made in turn.
func (t *windowTabs) makeTyped(frame *tabFrame, tab *appTab) {
	waiting := tabViewsTyped[tab]
	if waiting == nil {
		return
	}
	gone := t.quitting || tabsQuitting.Load() || tab.window != nil || !containsFrame(t.frames, frame) || frame.index(tab) < 0
	if !gone && frame.active == tab && time.Since(waiting.since) < keysHandAtMost && !typingRested(waiting) {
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

// typingRested says whether the keys rest for a page waiting: input within
// keysHandRest of a look past that time came after the press, so the
// typing goes on and spareInputRest is waited for.
func typingRested(waiting *typedView) bool {
	if time.Since(waiting.since) < keysHandRest {
		return false
	}
	if !waiting.typing && inputRested(keysHandRest) {
		return true
	}
	waiting.typing = true
	return inputRested(spareInputRest)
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
