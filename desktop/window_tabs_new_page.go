//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"net/url"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A page just made, opened in a new tab (⌘N's or "새로"'s "새 페이지", a
// search for a new tab's), says so in its address (web/src/lib/desktopTabs.ts
// NEW_PAGE_WORD). Its tab takes the keyboard once its page holds what is
// typed for the page (Holding) and the typing has rested, not as the tab is
// chosen: till then the tab it was made in holds what is typed there, and
// the new tab's page takes that from it, then what was typed in its own,
// into the title (web/src/lib/newTabTyping.ts). Given the keyboard as it was
// chosen, the page started ahead took the keys before it had heard where it
// goes, and a page made afresh before it had a page at all: what was typed
// then went nowhere (the Windows VM, 2026-12-06: Enter on "새 페이지" and a
// title typed at once, every letter of it lost; on a page made afresh, a
// second ⌘N's, 1.3 s of typing). And a key typed as the keyboard went from
// one page to the other, in the 50 ms or so WebView2 took to give the new
// one the keys, reached neither (3 of 24 titles typed a key every 0.1 s lost
// a letter).

// keysAsk is when a tab's page takes the keyboard as its tab is chosen.
type keysAsk int

const (
	// keysAtChoice: as it is chosen, or as it shows.
	keysAtChoice keysAsk = iota
	// keysWhenHeld: a page just made, once it says it holds what is typed.
	keysWhenHeld
	// keysWhenRested: that page holds; once the typing rests (handKeys).
	keysWhenRested
)

const (
	// keysHandRest is how long no key nor pointer has moved before the
	// keyboard goes to a new page's tab; keysHandBeat how often that is
	// looked at meanwhile, and keysHandAtMost how long it is waited for —
	// keysStillComingAtMost while keys still reach the page holding them
	// (keysWait).
	keysHandRest          = 300 * time.Millisecond
	keysHandBeat          = 30 * time.Millisecond
	keysHandAtMost        = 5 * time.Second
	keysStillComingAtMost = 12 * time.Second
	// keysOnTheirWay is how long the page the keyboard left stays in view
	// for keys on their way to it (web lib/newTabTyping.ts).
	keysOnTheirWay = 500 * time.Millisecond
)

// newPageKeys is when the page of a tab opened at an address takes the
// keyboard: one of a page just made, once it holds what is typed for it.
func newPageKeys(path string) keysAsk {
	if parsed, err := url.Parse(path); err == nil && parsed.Query().Get("new") == "page" {
		return keysWhenHeld
	}
	return keysAtChoice
}

// Holding hears a tab's page, opened for a page just made, say it holds
// what is typed for that page: its tab takes the keyboard once the typing
// rests (handKeys).
func (*WindowTabs) Holding(ctx context.Context) {
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	if caller == nil {
		return
	}
	onMain(func() {
		frame, tab := desktopTabs.frameOf(caller)
		if frame == nil || tab == nil || tab.asksKeys != keysWhenHeld || tab.window == nil || tab.window.ID() != caller.ID() {
			return
		}
		tab.asksKeys = keysWhenRested
		spareWent(tab, tab.path)
		// The page it was made in, holding the keys till then, stays in view
		// under it as it shows: hidden, it would let them go to the strip.
		if opener := tab.opener; opener != nil && opener.window != nil {
			opener.awakeUntil = time.Now().Add(keysStillComingAtMost + keysOnTheirWay)
		}
		handKeys(frame, tab, &keysWait{since: time.Now()})
	})
}

// handKeys gives the keyboard to the tab of a page just made, holding what
// is typed for it, once the typing rests (keysWait) — if it was to have it
// as it was chosen and is the chosen tab still; the page it was made in
// rests a moment later.
func handKeys(frame *tabFrame, tab *appTab, wait *keysWait) {
	if tab.asksKeys != keysWhenRested {
		return
	}
	if frame.active == tab && tab.window != nil && tab.host == frame && wait.waits() {
		time.AfterFunc(keysHandBeat, func() { onMain(func() { handKeys(frame, tab, wait) }) })
		return
	}
	tab.asksKeys = keysAtChoice
	switch {
	case frame.active != tab || tab.window == nil || tab.host != frame || !frame.waitFocus:
	case frame.shown == tab:
		focusTabView(frame, tab)
	default:
		takeKeysTabView(frame, tab)
	}
	restOpener(tab)
}

// keepOpenerInView keeps the page a new page's tab is opened from, which
// holds what is typed till that tab takes the keyboard, in view under the
// tab's page from the moment it opens, and again as that page shows: hidden
// as it showed — the app not yet having heard it hold what is typed
// (Holding) — the page holding the keyboard let it fall to the window, and
// the keys typed meanwhile with it (the Windows VM, 2026-12-07: the window
// held the keyboard 1.2 s, and 30 keys of 52 typed at once went nowhere; a
// page made 15 s after its Ctrl+N showed past the first 12.5 s).
func keepOpenerInView(tab *appTab) {
	if opener := tab.opener; keysWaitRest && tab.asksKeys == keysWhenHeld && opener != nil && opener.window != nil {
		opener.awakeUntil = time.Now().Add(keysStillComingAtMost + keysOnTheirWay)
	}
}

// restOpener lets the page a new page's tab was opened from rest a moment
// after that tab took the keyboard: the keys on their way to it come first.
func restOpener(tab *appTab) {
	if opener := tab.opener; opener != nil && opener.window != nil {
		window := opener.window
		opener.awakeUntil = time.Now().Add(keysOnTheirWay)
		time.AfterFunc(keysOnTheirWay, func() { onMain(func() { desktopTabs.followRested(opener, window) }) })
	}
}

// keysWait is the keyboard waiting to go to another page once the typing
// rests, since a moment (waits).
type keysWait struct {
	since time.Time
	// rested says the last look found the typing rested (waits).
	rested bool
}

// keysWaitRest says the keyboard waits for the typing to rest before it
// goes to another page (waits): a Mac's goes at once.
const keysWaitRest = runtime.GOOS == "windows"

// waits says whether the keyboard waits still: till no key nor pointer has
// moved for keysHandRest, or keysHandAtMost after since — past that, while
// keys still reach the pages (keysComing), till they stop, or
// keysStillComingAtMost — and a look more once it has rested. Keys typed at
// once on a busy computer reached the page holding them for 4–5 s, and
// given away at the most as they came, the keyboard left those on their way
// behind (the Windows VM, 2026-12-07: 52 keys typed after a second quick
// Ctrl+N "새 페이지", 1 to 13 of them lost in 3 tries of 30). And what the
// window's thread was given as it was busy — a page's word of keys among
// it — comes to it before the look after (keysHandBeat on), so a rest seen
// just after it was busy is seen again first.
func (wait *keysWait) waits() bool {
	if !keysWaitRest {
		return false
	}
	elapsed := time.Since(wait.since)
	if !inputRested(keysHandRest) && (elapsed < keysHandAtMost || (elapsed < keysStillComingAtMost && keysComing(keysHandRest))) {
		wait.rested = false
		return true
	}
	if !wait.rested {
		wait.rested = true
		return true
	}
	return false
}

// keysOnShow says whether a tab's page takes the keyboard as it shows: not
// a page just made holding what is typed till the typing rests (handKeys);
// one that hasn't said it holds yet takes it once the typing rests
// (keysUnheld), on a Mac now.
func keysOnShow(frame *tabFrame, tab *appTab) bool {
	if tab.asksKeys == keysWhenHeld && keysWaitRest {
		keepOpenerInView(tab)
		keysUnheld(frame, tab, &keysWait{since: time.Now()})
		return false
	}
	if tab.asksKeys == keysWhenHeld {
		tab.asksKeys = keysAtChoice
	}
	return tab.asksKeys == keysAtChoice
}

// keysUnheld gives the keyboard to a page just made that shows before it
// has said it holds what is typed for it (Holding), once the typing rests
// (keysWait) — if it is the chosen tab and shows still; saying it meanwhile,
// it takes the keyboard as such a page does (handKeys). Its word comes
// through the busy window's thread too: on the Windows VM (2026-12-07) a
// page said it held 0.5 s before it showed, the app hadn't heard it, and
// the keyboard, given to the page as it showed, left two keys on their way
// to the tab it was made in (1 try of 50, 52 keys typed at once after two
// quick Ctrl+N).
func keysUnheld(frame *tabFrame, tab *appTab, wait *keysWait) {
	if tab.asksKeys != keysWhenHeld {
		return
	}
	if frame.active == tab && tab.window != nil && tab.host == frame && wait.waits() {
		time.AfterFunc(keysHandBeat, func() { onMain(func() { keysUnheld(frame, tab, wait) }) })
		return
	}
	tab.asksKeys = keysAtChoice
	if frame.active == tab && frame.shown == tab && tab.window != nil && tab.host == frame && !frame.keysOnStrip {
		focusTabView(frame, tab)
	}
	restOpener(tab)
}

// keysTab is the tab whose page takes the keys as its frame comes in front:
// the chosen one, or, while a page just made is still to take them
// (asksKeys), the page shown, which holds what is typed meanwhile — given
// to the new page as it came in front, what was typed went nowhere.
func keysTab(frame *tabFrame) *appTab {
	if tab := frame.active; tab != nil && tab.asksKeys != keysAtChoice && frame.shown != nil && frame.shown != tab {
		return frame.shown
	}
	return frame.active
}
