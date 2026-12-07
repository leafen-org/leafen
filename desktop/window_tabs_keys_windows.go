//go:build windows

package main

import (
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// keysLeftOnStrip says the frame's strip held the keys as its window last
// went behind — minimized, or another window in front — and no page has
// taken them as it comes forward (a press on a page that brought it forward
// gives them to that page), so they go back to the part that had them, as
// Notion's tab bar's button keeps them (its Windows app: a held "앞으로" had
// them again, a letter ringing it).
func keysLeftOnStrip(frame *tabFrame) bool {
	hwnd := hwndOf(frame.window)
	chrome := frameChromes[hwnd]
	view := viewWithKeys(hwnd)
	return chrome != nil && chrome.stripKeys && (view == 0 || isStripView(hwnd, view))
}

// moveKeysInto gives the keyboard to a web view in the frame — its strip's
// or a page's — while the frame is the window in front, and else leaves it.
// WebView2 handing its view the keys brings that view's window in front:
// a frame's focus told late, once another window had come in front, took
// it back, and the other's late focus took it back again, without end —
// two windows asked for at once (Ctrl+Shift+N twice), or the screen
// changing under two windows. The app's thread did little else, so neither
// window drew its buttons or its page, a close went unanswered and the
// app's other windows stood still (the Windows VM, 2026-12-06).
func moveKeysInto(frame *tabFrame, controller *comObject) {
	if hwnd := hwndOf(frame.window); controller == nil || hwnd == 0 || w32.GetForegroundWindow() != hwnd {
		return
	}
	controller.call(controllerMoveFocus, 0)
}

// noteKeysAtStart notes, as a page's web view is made in the window in
// front, whether the strip has the keys (keysAfterFirstLoad).
func noteKeysAtStart(frame *tabFrame, made *appTab) {
	hwnd := hwndOf(frame.window)
	if hwnd == 0 || w32.GetForegroundWindow() != hwnd {
		return
	}
	view := viewWithKeys(hwnd)
	if view == 0 {
		return
	}
	for tab := range keysAtStart {
		if tab.window == nil {
			delete(keysAtStart, tab)
		}
	}
	keysAtStart[made] = isStripView(hwnd, view)
}

// keysAtStart says, by tab, whether the strip had the keys as its page's web
// view was made in the window in front (noteKeysAtStart).
var keysAtStart = map[*appTab]bool{}

// keysAfterFirstLoad gives the keys back as a page's web view is hidden at
// its first load (Wails hides a hidden window's view then, and shows it
// again): a view holding them then — the chosen page starting under the
// shown one is given them (showChosen) — leaves them to the frame, whose
// strip takes them. While a page's web view still took the keys as it was
// made (tabWindowOptions), what a person typed meanwhile went to the strip,
// and a Ctrl+W pressed then closed two tabs (seen 2026-12-06 on the Windows
// VM). They go to the chosen page starting, which takes what is typed, or
// else to the shown page — unless the strip had them as the view was made.
// A page just made that doesn't hold what is typed for it yet gives them to
// the shown page (window_tabs_new_page.go).
func keysAfterFirstLoad(frame *tabFrame, tab *appTab) {
	onStrip, made := keysAtStart[tab]
	delete(keysAtStart, tab)
	hwnd := hwndOf(frame.window)
	if !made || onStrip || frame.shown == tab || hwnd == 0 || w32.GetForegroundWindow() != hwnd {
		return
	}
	if view := viewWithKeys(hwnd); view != tabViewChild(tab.window) && !isStripView(hwnd, view) {
		return
	}
	switch {
	case frame.active == tab && tab.asksKeys == keysAtChoice:
		if frame.waitFocus {
			takeKeysTabView(frame, tab)
		}
	case frame.shown != nil:
		focusTabView(frame, frame.shown)
	}
}

// spareInputRest is how long the person has left the keyboard and pointer
// before the page started ahead is made: the window's thread makes a web
// view for up to seconds on a slow computer, and what is typed or pressed
// meanwhile waits for it, an open menu's presses too (inputRested).
const spareInputRest = 1500 * time.Millisecond

var (
	procGetLastInputInfo = windows.NewLazySystemDLL("user32.dll").NewProc("GetLastInputInfo")
	procGetTickCount     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
	// windowLoops counts a frame's menu, or its move or resize by the
	// pointer, open now: Windows' own loop runs the window's thread till it
	// ends (windowLoop).
	windowLoops int
)

// windowLoop notes a frame's menu or move or resize beginning or ending.
func windowLoop(begins bool) {
	if begins {
		windowLoops++
	} else if windowLoops > 0 {
		windowLoops--
	}
}

// inputRested says whether no key or pointer input has come for a while,
// and no menu or move or resize is open: a web view made meanwhile holds
// the window's thread, and with it Windows' loop, till it starts — the app's
// menu stood open, its presses unheard, while the page started ahead was
// made (the Windows VM, 2026-12-06).
func inputRested(rest time.Duration) bool {
	if windowLoops > 0 {
		return false
	}
	info := struct{ size, time uint32 }{size: 8}
	if ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return true
	}
	now, _, _ := procGetTickCount.Call()
	return time.Duration(uint32(now)-info.time)*time.Millisecond >= rest
}
