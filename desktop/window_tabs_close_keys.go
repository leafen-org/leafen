//go:build (darwin && !ios) || windows

package main

import (
	"runtime"
	"strconv"
	"time"
)

// On Windows the keyboard goes from a tab closed to the tab shown in its
// place by WebView2 (moveKeysInto), which waits on the browser; on a busy
// computer that took half a second, and the keys typed meanwhile reached
// the page closing and went with it (the Windows VM, 2026-12-07: 52 keys
// typed at once 0.1 s after a Ctrl+W, the first 5–10 missing from the next
// tab's title in 3 tries of 35). Handed on from the page closing to the
// next one, the keys typed as the keyboard moved still went: in 2 tries of
// 11 the first 9 and 15 reached neither page, and once a key came to the
// next page ahead of those typed before it — WebView2 loses or reorders the
// keys on their way while the keyboard goes from one page to another, as it
// did for a new page's tab (window_tabs_new_page.go). So, as for that tab,
// the keyboard moves once the typing rests: as a shown tab closes, the tab
// shown in its place shows at once, but the closing page keeps the keyboard
// till no key nor pointer has moved for a moment (keysAfterClose), holding
// what is typed in it, and hands that, as the keyboard leaves it and the
// keys on their way to it have come, to the page shown next, which holds
// what is typed in it meanwhile and takes the two in turn (web
// lib/newTabTyping.ts): what was typed right after the close goes on where
// the person sees it, whole and in order, once the typing pauses. The
// closing page's going (letPageGo) waits for it. A Mac's keyboard goes at
// once.

// keysGoOnAtClose says a closed tab's page keeps the keyboard and hands on
// what is typed in it.
const keysGoOnAtClose = runtime.GOOS == "windows"

// showInPlace shows next in place of the shown tab shut closing; on
// Windows, the keyboard following once the typing rests (keysAfterClose).
func (t *windowTabs) showInPlace(frame *tabFrame, shut, next *appTab) {
	handing := handKeysOn(frame, shut, next)
	if handing {
		next.asksKeys = keysWhenRested
	}
	t.selectTab(frame, next)
	if handing {
		keysAfterClose(frame, next, &keysWait{since: time.Now()})
	}
}

// handKeysOn tells the page of the shown tab closing, and of the tab shown
// next, to hand on what is typed — before the next one shows (selectTab)
// and before the closing page is told it goes (dropTabWindow) — and says
// whether it did. Only a page in view with the keyboard hands on, to a
// page that is there to take it as it is chosen: one not made yet, still
// starting or just made takes the keys as it would. A page closed by its
// Ctrl+W holds what is typed from that key on, ahead of this word, which
// comes behind the keys typed meanwhile (app_keys_windows.go).
func handKeysOn(frame *tabFrame, shut, next *appTab) bool {
	if !keysGoOnAtClose || frame.keysOnStrip || shut == nil || next == nil || shut.window == nil || frame.shown != shut ||
		next.window == nil || next.host != frame || (next.starting == next.window && !next.startDrawn) || next.asksKeys != keysAtChoice {
		return false
	}
	token := strconv.Quote(strconv.FormatUint(uint64(shut.window.ID()), 10))
	next.window.ExecJS(`window.dispatchEvent(new CustomEvent("leafen:keys-from-closed-tab", { detail: ` + token + ` }))`)
	shut.window.ExecJS(`window.dispatchEvent(new CustomEvent("leafen:keys-to-next-tab", { detail: ` + token + ` }))`)
	return true
}

// keysAfterClose gives the keyboard to the tab shown in place of one closed
// once the typing rests (keysWait) — if it is the chosen tab and shows
// still; chosen away meanwhile, the tab chosen has taken it.
func keysAfterClose(frame *tabFrame, tab *appTab, wait *keysWait) {
	if tab.asksKeys != keysWhenRested {
		return
	}
	if frame.active == tab && tab.window != nil && tab.host == frame && wait.waits() {
		time.AfterFunc(keysHandBeat, func() { onMain(func() { keysAfterClose(frame, tab, wait) }) })
		return
	}
	tab.asksKeys = keysAtChoice
	if frame.active == tab && frame.shown == tab && tab.window != nil && tab.host == frame && !frame.keysOnStrip {
		focusTabView(frame, tab)
	}
}
