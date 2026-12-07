//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"net/url"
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
	// looked at meanwhile, and keysHandAtMost how long it is waited for.
	keysHandRest   = 300 * time.Millisecond
	keysHandBeat   = 30 * time.Millisecond
	keysHandAtMost = 5 * time.Second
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
		// The page it was made in, holding the keys till then, stays in view
		// under it as it shows: hidden, it would let them go to the strip.
		if opener := tab.opener; opener != nil && opener.window != nil {
			opener.awakeUntil = time.Now().Add(keysHandAtMost + keysOnTheirWay)
		}
		handKeys(frame, tab, time.Now())
	})
}

// handKeys gives the keyboard to the tab of a page just made, holding what
// is typed for it, once no key nor pointer has moved for keysHandRest, or
// keysHandAtMost after since — if it was to have it as it was chosen and is
// the chosen tab still; the page it was made in rests a moment later.
func handKeys(frame *tabFrame, tab *appTab, since time.Time) {
	if tab.asksKeys != keysWhenRested {
		return
	}
	if frame.active == tab && tab.window != nil && tab.host == frame && !inputRested(keysHandRest) && time.Since(since) < keysHandAtMost {
		time.AfterFunc(keysHandBeat, func() { onMain(func() { handKeys(frame, tab, since) }) })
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
	if opener := tab.opener; opener != nil && opener.window != nil {
		window := opener.window
		opener.awakeUntil = time.Now().Add(keysOnTheirWay)
		time.AfterFunc(keysOnTheirWay, func() { onMain(func() { desktopTabs.followRested(opener, window) }) })
	}
}

// keysOnShow says whether a tab's page takes the keyboard as it shows: not
// a page just made holding what is typed till the typing rests (handKeys);
// one that never said it holds takes it now.
func keysOnShow(tab *appTab) bool {
	if tab.asksKeys == keysWhenHeld {
		tab.asksKeys = keysAtChoice
	}
	return tab.asksKeys == keysAtChoice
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
