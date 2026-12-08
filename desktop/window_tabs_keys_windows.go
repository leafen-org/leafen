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
	procGetQueueStatus   = windows.NewLazySystemDLL("user32.dll").NewProc("GetQueueStatus")
	// inputWaitedAt is when keys or a press were last seen waiting for the
	// window that has them (inputRested), and keysWaitedAt keys alone
	// (keysComing).
	inputWaitedAt, keysWaitedAt time.Time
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
//
// Nor has any key or press waited for a while to reach the window that has
// it: a page's WebView2 windows are children of a frame of the window's
// thread, so Windows queues their input with the thread's own, and keys
// typed fast on a busy computer reach the page seconds after they were
// typed. Rested by the time they were typed, the window's thread made or
// let go a page as they came, and held them again (the Windows VM,
// 2026-12-07: 52 keys typed at once after a Ctrl+W still came in 1.5 s
// after the app took them to rest, and the tab closed was let go then).
// Past Windows' queue, keys wait in the page's browser on their way to it:
// the page tells when it takes them (pageKeysRested). Given to a new page's
// tab as they still came in, the keyboard lost those on their way between
// the two pages (4 and 9 of 52, the same VM: 3 tries of 20 with three quick
// Ctrl+N "새 페이지").
func inputRested(rest time.Duration) bool {
	if windowLoops > 0 || keysComing(rest) {
		return false
	}
	if waiting, _, _ := procGetQueueStatus.Call(queuedPress); waiting>>16 != 0 {
		inputWaitedAt = time.Now()
		return false
	}
	if time.Since(inputWaitedAt) < rest {
		return false
	}
	return time.Since(lastInputAt()) >= rest
}

// lastInputAt is when Windows last took a key or pointer input; now if it
// can't say.
func lastInputAt() time.Time {
	info := struct{ size, time uint32 }{size: 8}
	if ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return time.Now()
	}
	now, _, _ := procGetTickCount.Call()
	return time.Now().Add(-time.Duration(uint32(now)-info.time) * time.Millisecond)
}

const (
	queuedKey   = 0x0001 // QS_KEY
	queuedPress = 0x0004 // QS_MOUSEBUTTON
	// keysBacklogLag is how long after the last input a page's key comes
	// for the keys to be a backlog, and keysBacklogRest how long they are
	// waited for then (keysComing).
	keysBacklogLag  = 300 * time.Millisecond
	keysBacklogRest = 2 * time.Second
)

// keysComing says whether keys typed still reach the pages: a page took one
// within rest (pageKeysRested), or keys waited in Windows' queue for the
// window that has them. Those the app waits for before it gives the
// keyboard to another page, however long they take to come (keysWait).
//
// Keys a page takes well after the last was typed are a backlog draining,
// whose keys stop on their way for up to seconds at a time: those count as
// coming till none has come for keysBacklogRest. Given to the next tab in
// such a pause, the keyboard left two keys on their way behind (the Windows
// VM, 2026-12-07: 52 keys typed at once 0.1 s after a Ctrl+W, a pause of
// 1.7 s among them; of 77 such tries the longest pause in each passed 0.3 s
// in 40, 0.8 s in 15 and 2 s in 2). Keys taken as they are typed rest as
// before.
func keysComing(rest time.Duration) bool {
	if !pageKeysRested(rest) {
		return true
	}
	if took := time.Unix(0, pageKeyAt.Load()); took.Sub(lastInputAt()) > keysBacklogLag && !pageKeysRested(keysBacklogRest) {
		return true
	}
	if waiting, _, _ := procGetQueueStatus.Call(queuedKey); waiting>>16 != 0 {
		keysWaitedAt = time.Now()
		inputWaitedAt = keysWaitedAt
	}
	return time.Since(keysWaitedAt) < rest
}
