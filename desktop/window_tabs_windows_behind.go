//go:build windows

package main

import (
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// A tab's page in view behind the shown one, as a Mac app's
// (window_tabs_start.go): its WebView2 shows in the frame under the shown
// tab's, which covers it — the frame's children's order puts it below — so
// it draws as it starts, as a shown one does, and says when its first
// screen is drawn. Hidden (IsVisible false), a page draws no frames, and a
// chosen tab's page starting would never say it.

// tabViewChildren is each tab window's WebView2's own window, by the tab
// window's ID: the one it goes into its frame with.
var tabViewChildren = map[uint]w32.HWND{}

// tabViewChild is the window a tab's WebView2 draws in, found as WebView2
// made it in the tab's own window, before it goes into a frame — and again
// for a WebView2 Wails made anew.
func tabViewChild(window *application.WebviewWindow) w32.HWND {
	if window == nil {
		return 0
	}
	if child := tabViewChildren[window.ID()]; child != 0 && w32.IsWindow(child) {
		return child
	}
	own := hwndOf(window)
	if own == 0 {
		return 0
	}
	for child := w32.GetWindow(own, w32.GW_CHILD); child != 0; child = w32.GetWindow(child, w32.GW_HWNDNEXT) {
		if strings.HasPrefix(w32.GetClassName(child), "Chrome_WidgetWin") {
			tabViewChildren[window.ID()] = child
			return child
		}
	}
	return 0
}

// inViewBehind says whether a tab's page is kept in view behind the shown
// one: starting, or following a step passed in the shown one.
func inViewBehind(tab *appTab) bool {
	return tab.window != nil && (tab.starting == tab.window || time.Now().Before(tab.awakeUntil))
}

// keepBehind shows a tab's WebView2 in its frame under the frame's other
// children: the shown tab's page and the strip stay over it.
func keepBehind(tab *appTab) {
	showTabWebView(tab, true)
	if child := tabViewChild(tab.window); child != 0 {
		w32.SetWindowPos(child, w32.HWND_BOTTOM, 0, 0, 0, 0, w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOACTIVATE)
	}
}

// A pressed tab's page hidden till then goes over the page over the frame at
// once, and that page stays shown under it till the new one has drawn
// (Painted) or riseAtMost has passed; then it hides. Hidden at once, the
// frame stood a frame blank in the pages' ground between the two — the new
// WebView2 had nothing drawn till its page drew again (the Windows VM: 5 of
// 24 presses at 100%, 4 of 24 and 2 of 20 at 150%; with the page before it
// kept under it, 0 of 24 at 100% and 0 of 72 at 150%, its page drawn about
// as soon).
const riseAtMost = 250 * time.Millisecond

// pageOver is the page over the frame that tab's page goes over: the one
// shown before, or the one still shown under another put over it; none
// when tab's page is in view already (it draws).
func pageOver(frame *tabFrame, tab *appTab) *appTab {
	over := frame.shown
	if frame.rising != nil && frame.leaving != nil {
		over = frame.leaving
	}
	if over == nil || over == tab || over.host != frame || over.window == nil || inViewBehind(tab) {
		return nil
	}
	if child := tabViewChild(tab.window); child == 0 || w32.IsWindowVisible(child) {
		return nil
	}
	return over
}

// riseShown hides the page kept under the frame's shown page once that one
// has drawn, or riseAtMost after its press.
func riseShown(frame *tabFrame, tab *appTab) {
	if frame.rising != tab {
		return
	}
	leaving := frame.leaving
	frame.rising, frame.leaving = nil, nil
	if frame.shown != tab || tab.window == nil || tab.host != frame {
		return
	}
	raiseTabView(frame, tab)
	if leaving != nil && leaving != frame.shown && leaving.window != nil && leaving.host == frame {
		if inViewBehind(leaving) {
			keepBehind(leaving)
		} else {
			showTabWebView(leaving, false)
		}
	}
}

// tabPagePainted hears a tab's page say it has drawn since it came into
// view (WindowTabs.Painted): the page kept under it hides now.
func tabPagePainted(window application.Window) {
	for _, frame := range desktopTabs.frames {
		if tab := frame.rising; tab != nil && tab.window != nil && tab.window.ID() == window.ID() {
			riseShown(frame, tab)
			return
		}
	}
}

// raiseTabView puts the frame's shown page over its other pages, under the
// strip.
func raiseTabView(frame *tabFrame, tab *appTab) {
	child, hwnd := tabViewChild(tab.window), hwndOf(frame.window)
	if child == 0 || hwnd == 0 {
		return
	}
	after := w32.HWND_TOP
	if strip := stripViews[hwnd]; strip != 0 && w32.IsWindow(strip) {
		after = strip
	}
	w32.SetWindowPos(child, after, 0, 0, 0, 0, w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOACTIVATE)
}

// placeTabWebView shows or hides a tab's WebView2 in its frame as its tab
// is: shown in front if it is the frame's shown tab, in view behind as it
// starts, else hidden — all hidden in a frame hidden itself (shown false).
// The page kept under the shown one till it has drawn stays shown
// (riseShown).
func placeTabWebView(frame *tabFrame, tab *appTab, shown bool) {
	switch {
	case shown && (frame.shown == tab || frame.rising != nil && frame.leaving == tab):
		showTabWebView(tab, true)
	case shown && inViewBehind(tab):
		keepBehind(tab)
	default:
		showTabWebView(tab, false)
	}
}

// wakeTabPage keeps a tab's page — the spare's too — in view behind the
// shown one as it starts.
func wakeTabPage(window *application.WebviewWindow) {
	if tab := desktopTabs.tabOfWindow(window); tab != nil && tab.host != nil && tab.host.shown != tab {
		keepBehind(tab)
	}
}

// restTabPage ends that: a page not shown is hidden again — but one kept
// under the shown page till it has drawn (riseShown).
func restTabPage(window *application.WebviewWindow) {
	if tab := desktopTabs.tabOfWindow(window); tab != nil && tab.host != nil && tab.host.shown != tab &&
		!(tab.host.rising != nil && tab.host.leaving == tab) {
		showTabWebView(tab, false)
	}
}

// takeKeysTabView gives the keyboard to the chosen tab's page starting in
// view under the shown one (showChosen): what is typed meanwhile goes to it,
// not into the page about to go.
func takeKeysTabView(frame *tabFrame, tab *appTab) {
	if tab.window == nil || tab.host != frame {
		return
	}
	if own := tabViewChild(tab.window); own != 0 && viewWithKeys(hwndOf(frame.window)) == own {
		return
	}
	moveKeysInto(frame, controllerOf(tab.window))
}
