//go:build windows

package main

import (
	"runtime"
	"strconv"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The Windows app's command search key, Ctrl+Shift+K as Notion's Windows
// app's or the one chosen: RegisterHotKey on a thread of its own, whose
// message loop hears the key while another app is in front; a change of key
// is posted to that thread, which alone may give the key back
// (command_search_desktop.go). The app's search window comes up on the
// screen under the pointer (quick_search_place.go).

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procPeekMessageW       = user32.NewProc("PeekMessageW")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
)

const (
	wmHotKey           = 0x0312
	wmCommandSearchKey = 0x8000 + 0x4C // WM_APP + 'L'
	modAlt             = 0x0001
	modControl         = 0x0002
	modShift           = 0x0004
	modNoRepeat        = 0x4000
	commandSearchID    = 0x4C66 // 'Lf'
)

// hotKeyCodes are the keys' virtual-key codes, by the names Notion's setting
// writes them with.
var hotKeyCodes = map[string]int{
	"space": 0x20, "return": 0x0D, "backspace": 0x08, "delete": 0x2E,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28,
	";": 0xBA, "=": 0xBB, ",": 0xBC, "-": 0xBD, ".": 0xBE, "/": 0xBF, "`": 0xC0,
	"[": 0xDB, "\\": 0xDC, "]": 0xDD, "'": 0xDE,
}

func init() {
	for c := 'a'; c <= 'z'; c++ {
		hotKeyCodes[string(c)] = int('A' + (c - 'a'))
	}
	for c := '0'; c <= '9'; c++ {
		hotKeyCodes[string(c)] = int(c)
	}
	for n := 1; n <= 12; n++ {
		hotKeyCodes["f"+strconv.Itoa(n)] = 0x6F + n
	}
}

// commandSearchThread is the thread holding the key, started with the first
// key taken.
var commandSearchThread struct {
	once    sync.Once
	id      uint32
	ready   chan struct{}
	mu      sync.Mutex
	want    hotKey
	on      bool
	answers chan bool
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// setCommandSearchKey takes the key for the app, or gives it back; false
// when the system refused it (another app holds it).
func setCommandSearchKey(key hotKey, on bool) bool {
	thread := &commandSearchThread
	thread.once.Do(func() {
		thread.ready = make(chan struct{})
		thread.answers = make(chan bool, 1)
		go holdCommandSearchKey()
		<-thread.ready
	})
	thread.mu.Lock()
	defer thread.mu.Unlock()
	thread.want, thread.on = key, on
	if ok, _, _ := procPostThreadMessageW.Call(uintptr(thread.id), wmCommandSearchKey, 0, 0); ok == 0 {
		return false
	}
	return <-thread.answers
}

// holdCommandSearchKey runs the key's thread: it takes and gives back the
// key as asked and hears it pressed.
func holdCommandSearchKey() {
	runtime.LockOSThread()
	thread := &commandSearchThread
	thread.id = windows.GetCurrentThreadId()
	var msg winMsg
	// The thread's message queue is made by its first look at it.
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	close(thread.ready)
	var held hotKey
	holding := false
	register := func(key hotKey) bool {
		modifiers := uintptr(modNoRepeat)
		if key.control {
			modifiers |= modControl
		}
		if key.option {
			modifiers |= modAlt
		}
		if key.shift {
			modifiers |= modShift
		}
		ok, _, _ := procRegisterHotKey.Call(0, commandSearchID, modifiers, uintptr(hotKeyCodes[key.key]))
		return ok != 0
	}
	for {
		got, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(got) <= 0 {
			return
		}
		switch msg.message {
		case wmHotKey:
			if msg.wParam == commandSearchID {
				go commandSearchPressed(false)
			}
		case wmCommandSearchKey:
			want, on := thread.want, thread.on
			if holding {
				procUnregisterHotKey.Call(0, commandSearchID)
				holding = false
			}
			taken := true
			if on {
				if register(want) {
					held, holding = want, true
				} else {
					taken = false
					if held.key != "" && register(held) {
						holding = true
					}
				}
			}
			thread.answers <- taken
		}
	}
}

// pointerScreen reads the screen under the pointer, in pixels: its work
// area is both its middle and its room, as Windows puts its own windows in
// the middle of the work area.
func pointerScreen(window *application.WebviewWindow) (screenUnderPointer, bool) {
	hwnd := hwndOf(window)
	x, y, ok := w32.GetCursorPos()
	if hwnd == 0 || !ok {
		return screenUnderPointer{}, false
	}
	monitor := w32.MonitorFromPoint(x, y, w32.MONITOR_DEFAULTTONEAREST)
	info := w32.MONITORINFO{CbSize: uint32(unsafe.Sizeof(w32.MONITORINFO{}))}
	if !w32.GetMonitorInfo(monitor, &info) {
		return screenUnderPointer{}, false
	}
	work := boxOf(info.RcWork)
	frame := boxOf(*w32.GetWindowRect(hwnd))
	// A window hidden while the screen's scale changed, or on a screen of
	// another scale, keeps its old scale till it moves, then takes the new
	// one and Wails sizes it anew by it: placed so, it came out 68–120 px
	// taller than its place (the Windows VM, 150% to 100%). So it is moved
	// onto that screen first, to be placed at its scale; its height then
	// says nothing of the person's.
	var dpiX, dpiY w32.UINT
	if w32.HasGetDPIForMonitorFunc() && w32.GetDPIForMonitor(monitor, w32.MDT_EFFECTIVE_DPI, &dpiX, &dpiY) == 0 && dpiX > 0 &&
		w32.GetDpiForWindow(hwnd) != dpiX {
		x := work.x
		if frame.x == x && frame.y == work.y {
			x++
		}
		w32.SetWindowPos(hwnd, 0, x, work.y, 0, 0, w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
		frame.height = 0
	}
	return screenUnderPointer{middle: work, work: work, scale: dpiScale(hwnd), height: frame.height}, true
}

// boxOf is a RECT as a screenBox.
func boxOf(rect w32.RECT) screenBox {
	return screenBox{int(rect.Left), int(rect.Top), int(rect.Right - rect.Left), int(rect.Bottom - rect.Top)}
}

// placeWindow puts the window at place, not activating it.
func placeWindow(window *application.WebviewWindow, place screenBox) {
	if hwnd := hwndOf(window); hwnd != 0 {
		w32.SetWindowPos(hwnd, 0, place.x, place.y, place.width, place.height, w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
	}
}

// bringAppForward: a window's Focus brings it forward on Windows.
func bringAppForward() {}
