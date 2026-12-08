//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The Windows app's command search window keeps its page drawing while it
// is hidden, as Notion's keeps its search window's page running, so that it
// comes up with its search drawn (its page holds the search open meanwhile,
// web/src/lib/quickSearchWindow.ts). Wails' Hide tells the window's WebView2
// it is hidden too: its page then stops drawing, and shown again the view
// came up white, then empty, the search drawn 0.5–1.1 s after the press
// (the Windows VM, 2026-12-07). So the window alone is hidden and shown, its
// view left shown.

// searchHeldWhileAway: the page holds its search open while the window is
// away, said drawn again each time before the window may show.
const searchHeldWhileAway = true

// keepPageRunning keeps the window's view shown while the window is hidden:
// Wails hides it as a hidden window's page first loads, and again when the
// page loads anew after its process ended. A view so loaded has its size
// given anew as the window first shows after (viewToSize).
func keepPageRunning(window *application.WebviewWindow) {
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		onMain(func() {
			keepViewShown(window)
			viewToSize = window
		})
	})
}

// viewToSize is the command search window whose view loaded while the window
// was hidden and has not shown since.
//
// Such a view at times never came on the screen: its page went on — the
// search open, the keys in it, what was typed taken in, its frames down to
// two a second — while the window showed only its ground, at every show
// till the app started again, Esc not reaching it (the Windows VM,
// 2026-12-07: about 1 start in 10, 3 of 4 times command search was turned
// off and on). Given its size anew once its window had shown, it drew at
// once, and at every show after. Its view hidden and shown again, as Wails
// has a view draw as its window shows, it drew too, but the view took up to
// 0.5 s to answer, against 0.04 s. The app's other windows hide their views
// with them, and show them again as they show.
var viewToSize *application.WebviewWindow

// sizeViewAnew gives the window's view its size anew: a pixel shorter, then
// its own.
func sizeViewAnew(window *application.WebviewWindow) {
	controller := controllerOf(window)
	if controller == nil {
		return
	}
	bounds := viewBounds(controller)
	shorter := bounds
	shorter.Bottom--
	putBounds(controller, shorter)
	putBounds(controller, bounds)
}

// keepViewShown shows the window's WebView2 unless it is: a controller's
// call waits on its browser, what it says of itself it answers at once
// (window_tabs_windows.go).
func keepViewShown(window *application.WebviewWindow) {
	controller := controllerOf(window)
	if controller == nil {
		return
	}
	var shown int32
	controller.call(controllerGetIsVisible, uintptr(unsafe.Pointer(&shown)))
	if shown == 0 {
		controller.call(controllerPutIsVisible, 1)
	}
}

// makeQuickSearchWindow makes the window, hidden, activating nothing.
//
// Wails gives a frameless window it makes its frame with a move that
// activates it — hidden as it is — and an activated window's web view takes
// the keys: so made ahead while the person typed in a frame, the window
// took the front and the keys from it, and what was typed till they pressed
// the frame again went into its hidden search (the Windows VM, 2026-12-08:
// at every start, the letters typed after it gone; WS_EX_NOACTIVATE did not
// stop that move, nor did taking the activation out of the move as it was
// heard). Given back the front at once, the keys went back to the frame's
// page late, or to its strip. So no window is activated while it is made:
// the frame keeps the front and the keys, the window's page loads behind,
// and it is activated as it shows (showQuickSearchWindow).
func makeQuickSearchWindow(options application.WebviewWindowOptions) *application.WebviewWindow {
	hook, _, _ := procSetWindowsHookEx.Call(whCBT, refuseActivation, 0, uintptr(windows.GetCurrentThreadId()))
	if hook != 0 {
		defer procUnhookWindowsHookEx.Call(hook)
	}
	return application.Get().Window.NewWithOptions(options)
}

const (
	whCBT        = 5 // WH_CBT
	hcbtActivate = 5 // HCBT_ACTIVATE
)

var (
	procSetWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	// refuseActivation, a thread's CBT hook, refuses every window's activation.
	refuseActivation = syscall.NewCallback(func(code, wParam, lParam uintptr) uintptr {
		if int32(code) == hcbtActivate {
			return 1
		}
		next, _, _ := procCallNextHookEx.Call(0, code, wParam, lParam)
		return next
	})
)

// hideQuickSearchWindow hides the window alone.
func hideQuickSearchWindow(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if hwnd == 0 {
		window.Hide()
		return
	}
	w32.ShowWindow(hwnd, w32.SW_HIDE)
}

// showQuickSearchWindow shows the window, has its view draw at once — one
// loaded while the window was hidden given its size anew (viewToSize) — and
// gives its view the keys once.
//
// The hidden window kept nothing of what its view had drawn, which the view
// draws again only when told or when its page changes — the window came up
// empty, its search drawn behind it, until something on the page moved
// (the same VM: told and waited on, it drew 45–66 ms after the press; told
// without waiting, 25–740 ms).
//
// Wails hands a window's WebView2 the keys as the window is activated, again
// as the window itself takes the focus, and a third time on Focus: each a
// WebView2 MoveFocus that waits on the browser, busy drawing the window it
// has just shown, while the app's thread does nothing else — showing held
// it 0.2–1.3 s on the same VM, and the tray, the shortcut and presses on the
// app's other windows waited. Wails leaves a disabled window's view alone,
// so the window is shown disabled and its view given the keys once after
// (held 0.06–0.2 s). What is typed meanwhile waits in the queue and reaches
// the search.
func showQuickSearchWindow(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if hwnd == 0 {
		window.Show()
		window.Focus()
		return
	}
	keepViewShown(window)
	w32.EnableWindow(hwnd, false)
	w32.ShowWindow(hwnd, w32.SW_SHOW)
	w32.EnableWindow(hwnd, true)
	// RDW_INVALIDATE | RDW_ALLCHILDREN | RDW_UPDATENOW: its view's windows paint now.
	w32.RedrawWindow(hwnd, nil, 0, 0x0001|0x0080|0x0100)
	if viewToSize == window {
		viewToSize = nil
		sizeViewAnew(window)
	}
	window.Focus()
}
