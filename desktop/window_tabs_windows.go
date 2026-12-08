//go:build windows

package main

import (
	"reflect"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// The Windows app's windows hold tabs as the Mac app's do (window_tabs.go),
// as Notion's Windows app's do (7.42.3, the same tab code as its Mac app's):
// a window is a frame whose own web view is the strip of tabs along its
// top, in its title bar, with the window's own buttons beside it
// (window_tabs_windows_frame.go); each tab is a whole page of the app in a
// WebView2 of its own, made in a window that never shows, and shown in the
// frame under the strip. A WebView2 moves to another window by WebView2's
// own way (its controller's ParentWindow), and is placed and shown there.
// Each runs on the main thread, where the tabs live.

const (
	// stripPlatform tells the strip whose window it is in (tab_strip.js).
	stripPlatform = "windows"
	// pageKeepsHistory: WebView2 lists no history to the app, so a tab's
	// page lists its own (web/src/lib/desktopTabPage.ts).
	pageKeepsHistory = true
	// focusGivesStripKeys: Wails focuses a window by giving its own web
	// view — a frame's is the strip — the keys, so a frame brought forward
	// has them from the app (focusFrame, window_tabs_windows_activate.go).
	focusGivesStripKeys = true
)

// Places in the COM method tables of WebView2.h.
const (
	controllerGetIsVisible        = 3
	controllerPutIsVisible        = 4
	controllerGetBounds           = 5
	controllerPutBounds           = 6
	controllerMoveFocus           = 12
	controllerGetParentWindow     = 21
	controllerPutParentWindow     = 22
	controllerNotifyParentChanged = 23
	webViewGetCanGoBack           = 38
	webViewGetCanGoForward        = 39
	webViewGoBack                 = 40
	webViewGoForward              = 41
)

// frameOptions are a frame's: an app window whose page is the strip, its
// title bar given to the strip (window_tabs_windows_frame.go), and the
// app's keys (app_menu_windows.go).
func frameOptions() application.WebviewWindowOptions {
	options := appWindowOptions(stripPage)
	options.Hidden = true
	options.KeyBindings = tabKeyBindings()
	return options
}

// tabWindowOptions are a tab's own window's, which never shows, nor in the
// taskbar; its page's keys are the app's.
//
// Nor is it resizable: Wails' page script makes a resizable window's page
// edges (5px in, corners 15px) start sizing the window the page is in, and
// a tab's page is in its own window, not the frame it shows in. A press
// there sized the hidden window, whose new size Wails gave the page, drawn
// from the frame's corner over the strip with the rest of the frame left
// empty; let go before the posted press arrived, the size went on following
// the pointer till the next press, and the page, its press never let go,
// kept a database view's box choosing as it went (the Windows VM at 100%,
// 175% and 200%, 2026-12-04). The frame's own edges size the window, as
// Notion's Windows app's do (no sizing edge inside its page).
//
// Nor is it put in the middle of the screen, as Wails puts a window it
// makes: it does so last, with a move that activates the window — hidden
// as it is — and Wails gives an activated window's web view the keyboard.
// So each page made afresh took the keys from the page typed in, and what
// was typed till the app gave them back went nowhere or came late (the
// Windows VM, 2026-12-07: a title typed right after a second Ctrl+N's "새
// 페이지", no page started ahead, lost its first letters in 2 tries of 3).
// Put at its own place, which Wails sets without activating it, it stays
// behind and the keys stay with the page they were in.
func tabWindowOptions(path string) application.WebviewWindowOptions {
	options := appWindowOptions(path)
	options.Hidden = true
	options.Windows.HiddenOnTaskbar = true
	options.DisableResize = true
	options.KeyBindings = tabKeyBindings()
	options.InitialPosition = application.WindowXY
	return options
}

// watchFrame calls ready once the frame's strip page has loaded, and
// fullscreen as the frame enters or leaves full screen; the app's keys
// pressed on the strip are the app's alone (answerAppKeys).
func watchFrame(window *application.WebviewWindow, ready func(), fullscreen func(bool)) {
	window.RegisterHook(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) { ready() })
	answerAppKeys(window, tabKeyBindings())
	window.OnWindowEvent(events.Windows.WindowFullscreen, func(*application.WindowEvent) { fullscreen(true) })
	window.OnWindowEvent(events.Windows.WindowUnFullscreen, func(*application.WindowEvent) { fullscreen(false) })
	// A window hidden in the background hides its tabs' pages too, and
	// shown again shows its shown tab's: the page then knows it was away and
	// asks what changed meanwhile. Left in view while hidden all night, a
	// page showed a page as it was the evening before (2026-12-02).
	window.OnWindowEvent(events.Windows.WindowHide, func(*application.WindowEvent) { onMain(func() { frameTabViewsShown(window, false) }) })
	window.OnWindowEvent(events.Windows.WindowShow, func(*application.WindowEvent) { onMain(func() { frameTabViewsShown(window, true) }) })
}

// frameTabViewsShown hides a frame's tab views, or shows its shown tab's.
func frameTabViewsShown(window *application.WebviewWindow, shown bool) {
	for _, frame := range desktopTabs.frames {
		if frame.window != window {
			continue
		}
		for _, tab := range desktopTabs.pageTabs() {
			if tab.host == frame && tab.window != nil {
				placeTabWebView(frame, tab, shown)
			}
		}
	}
}

// adoptFrameView gives the frame's title bar to the strip and the window's
// buttons (window_tabs_windows_frame.go); it says how far in the strip's
// first button starts, Notion's 12.
func adoptFrameView(frame *application.WebviewWindow) int {
	takeTitleBar(frame)
	// Again at the zoom's strip height (window_tabs_zoom.go): the strip, the
	// pages under it and the buttons, as tall as Notion's titleBarOverlay.
	if hwnd := hwndOf(frame); hwnd != 0 {
		placeFrameViews(hwnd)
		paintFrameChrome(frame)
	}
	return 12
}

// wailsChromiumPart finds a part of a window's WebView2 where Wails keeps
// it, unexported (v3.0.0-beta.27 to v3.1.0: WebviewWindow.impl.chromium.<field>), as
// Wails offers no way to it, with its holder (the chromium, made anew with
// a new WebView2); nil when the window has none yet or Wails keeps it
// elsewhere. new_window_windows.go finds the web view this way too.
func wailsChromiumPart(window *application.WebviewWindow, field, kind string) (holder unsafe.Pointer, part *comObject) {
	if window == nil {
		return nil, nil
	}
	value := reflect.ValueOf(window).Elem().FieldByName("impl")
	for _, name := range []string{"chromium", field} {
		if value.Kind() == reflect.Interface {
			value = value.Elem()
		}
		if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
			return nil, nil
		}
		holder = value.UnsafePointer()
		value = value.Elem().FieldByName(name)
	}
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Type().String() != kind {
		return nil, nil
	}
	return holder, (*comObject)(value.UnsafePointer())
}

// controllerOf is a window's WebView2 controller, which places it.
func controllerOf(window *application.WebviewWindow) *comObject {
	_, controller := wailsChromiumPart(window, "controller", "*edge.ICoreWebView2Controller")
	return controller
}

// call calls the method at place; what a pointer given as one of args
// points to stays where it is through the call.
//
//go:uintptrescapes
func (object *comObject) call(place int, args ...uintptr) uintptr {
	result, _, _ := syscall.SyscallN(object.method(place), append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)...)
	return result
}

// putBounds places a WebView2 in its window: a RECT goes by value, in two
// registers on arm64 and by its address on amd64 (as Wails' own SetSize).
func putBounds(controller *comObject, rect w32.RECT) {
	if runtime.GOARCH == "arm64" {
		words := (*[2]uintptr)(unsafe.Pointer(&rect))
		controller.call(controllerPutBounds, words[0], words[1])
		return
	}
	controller.call(controllerPutBounds, uintptr(unsafe.Pointer(&rect)))
}

func hwndOf(window *application.WebviewWindow) w32.HWND {
	if window == nil {
		return 0
	}
	return w32.HWND(uintptr(window.NativeWindow()))
}

// dpiScale is the window's pixels per CSS pixel.
func dpiScale(hwnd w32.HWND) float64 {
	if dpi := w32.GetDpiForWindow(hwnd); dpi > 0 {
		return float64(dpi) / 96
	}
	return 1
}

func scaled(hwnd w32.HWND, length int) int32 {
	return int32(float64(length)*dpiScale(hwnd) + 0.5)
}

// tabViewRect is where a tab's page shows in its frame: under the strip.
func tabViewRect(frame w32.HWND) w32.RECT {
	rect := w32.RECT{}
	if client := clientRect(frame); client != nil {
		rect = *client
	}
	rect.Top = min(scaled(frame, stripHeight()), rect.Bottom)
	return rect
}

// attachTabView puts a tab's WebView2 in its frame under the strip unless it
// is there, and says whether it is. One coming from its own window comes
// hidden, for its caller to show: a WebView2 is made shown, and would come
// in at its own window's size, over the whole frame, strip and all.
func attachTabView(frame *tabFrame, tab *appTab) bool {
	controller, host := controllerOf(tab.window), hwndOf(frame.window)
	if controller == nil || host == 0 {
		return false
	}
	var parent uintptr
	controller.call(controllerGetParentWindow, uintptr(unsafe.Pointer(&parent)))
	if parent != uintptr(host) {
		tabViewChild(tab.window)
		controller.call(controllerPutIsVisible, 0)
		controller.call(controllerPutParentWindow, uintptr(host))
	}
	if place := tabViewPlace(host, tab); viewBounds(controller) != place {
		putBounds(controller, place)
	}
	tab.host = frame
	return true
}

// A WebView2's controller is told to show, hide or move only when that
// changes something: each such call waits on its browser, which holds the
// window's thread — and the keys typed meanwhile — while it is busy with
// pages starting or going (the Windows VM, 2026-12-07: a Ctrl+W's showing
// of the next tab held it 1.75 s, much of it in pages behind, shown and in
// place already, told so again). What a controller says of itself it
// answers at once (under 8 ms each, the same VM).

// showTabWebView shows or hides a tab's WebView2.
func showTabWebView(tab *appTab, shown bool) {
	if controller := controllerOf(tab.window); controller != nil {
		var now int32
		controller.call(controllerGetIsVisible, uintptr(unsafe.Pointer(&now)))
		if (now != 0) == shown {
			return
		}
		on := uintptr(0)
		if shown {
			on = 1
		}
		controller.call(controllerPutIsVisible, on)
	}
}

// viewBounds is where a WebView2 is in its window.
func viewBounds(controller *comObject) w32.RECT {
	var rect w32.RECT
	controller.call(controllerGetBounds, uintptr(unsafe.Pointer(&rect)))
	return rect
}

// placeFrame puts a frame where it was kept, maximized if it was, or where
// a tab dragged out of another window was let go.
func placeFrame(frame *application.WebviewWindow, kept *savedFrame) {
	hwnd := hwndOf(frame)
	if hwnd == 0 {
		return
	}
	if box := kept.Frame; box != nil && box[2] >= 200 && box[3] >= 200 {
		rect := w32.RECT{Left: int32(box[0]), Top: int32(box[1]), Right: int32(box[0] + box[2]), Bottom: int32(box[1] + box[3])}
		if w32.MonitorFromRect(&rect, w32.MONITOR_DEFAULTTONULL) != 0 {
			placement := w32.WINDOWPLACEMENT{RcNormalPosition: rect, ShowCmd: w32.SW_HIDE}
			placement.Length = uint32(unsafe.Sizeof(placement))
			visible := w32.IsWindowVisible(hwnd)
			if visible {
				placement.ShowCmd = w32.SW_SHOWNORMAL
				if kept.Maximized {
					placement.ShowCmd = w32.SW_SHOWMAXIMIZED
				}
			}
			w32.SetWindowPlacement(hwnd, &placement)
			if !visible && kept.Maximized {
				enterOnShow(hwnd, showMaximized)
			}
		}
	}
	if at := kept.At; at != nil {
		// A tab dragged out opens in a window the size of the one it left,
		// its corner where it was let go, as Notion 7.44.1's Windows app
		// opens one (measured at two drops). The page's screen point is in
		// CSS pixels; the window's left edge lies the resizing border
		// before what shows. Dragged out of a maximized or full-screen
		// window, whose size is the screen's, it keeps its own size there
		// and enters that window's state as it shows (adopt, takeFrontState).
		scale := dpiScale(hwnd)
		x, y := int(float64(at[0])*scale)-int(resizeBorder(hwnd)), int(float64(at[1])*scale)
		flags := uint(w32.SWP_NOZORDER | w32.SWP_NOACTIVATE)
		width, height := 0, 0
		if from := hwndOf(kept.From); from != 0 && !w32.IsZoomed(from) && !kept.From.IsFullscreen() {
			rect := w32.GetWindowRect(from)
			width, height = int(rect.Right-rect.Left), int(rect.Bottom-rect.Top)
		} else {
			flags |= w32.SWP_NOSIZE
		}
		w32.SetWindowPos(hwnd, 0, x, y, width, height, flags)
	}
}

// frameRect is the frame's place when not maximized, to keep.
func frameRect(frame *application.WebviewWindow) *[4]float64 {
	hwnd := hwndOf(frame)
	if hwnd == 0 || frame.IsFullscreen() {
		return nil
	}
	placement := w32.WINDOWPLACEMENT{}
	placement.Length = uint32(unsafe.Sizeof(placement))
	if !w32.GetWindowPlacement(hwnd, &placement) {
		return nil
	}
	rect := placement.RcNormalPosition
	return &[4]float64{float64(rect.Left), float64(rect.Top), float64(rect.Right - rect.Left), float64(rect.Bottom - rect.Top)}
}

// stripPointIn says whether a screen point a strip gave (CSS pixels) is
// over a frame's strip or within so many pixels (at 96 dpi) around it, and
// whether it is over the frame at all.
func stripPointIn(frame *application.WebviewWindow, px, py, margin int) (onStrip, onWindow bool) {
	hwnd := hwndOf(frame)
	if hwnd == 0 || !w32.IsWindowVisible(hwnd) {
		return false, false
	}
	scale := dpiScale(hwnd)
	x, y := int(float64(px)*scale), int(float64(py)*scale)
	left, top := w32.ClientToScreen(hwnd, 0, 0)
	client := clientRect(hwnd)
	if client == nil {
		return false, false
	}
	right, bottom, around := left+int(client.Right), top+int(client.Bottom), int(scaled(hwnd, margin))
	onWindow = x >= left && x < right && y >= top && y < bottom
	onStrip = x >= left-around && x < right+around && y >= top-around && y < top+int(scaled(hwnd, stripHeight()))+around
	return onStrip, onWindow
}

// frameMaximized says whether the frame is maximized, to keep.
func frameMaximized(frame *application.WebviewWindow) bool {
	hwnd := hwndOf(frame)
	return hwnd != 0 && w32.IsZoomed(hwnd)
}

// addTabView puts a tab's web view in its frame, behind the shown one,
// hidden (attachTabView).
func addTabView(frame *tabFrame, tab *appTab) {
	attachTabView(frame, tab)
}

// showTabView shows a tab's web view in its frame, the frame's other tabs
// behind it — hidden, or under it those in view as they start
// (window_tabs_windows_behind.go) — with the keyboard when focus says. A
// page hidden till now goes over the page over the frame, which stays shown
// under it till the new one has drawn (riseShown). The keyboard goes to it
// as soon as it shows, before the rest is put away: what is typed after the
// press then waits for it, where before it went into the page left — a page
// closed with Ctrl+W lost the first keys typed after it (the Windows VM,
// 2026-12-07). The pages in view behind stay where they are, under it.
func showTabView(frame *tabFrame, tab *appTab, focus bool) {
	if !attachTabView(frame, tab) {
		return
	}
	over := pageOver(frame, tab)
	if over != nil {
		showTabWebView(tab, true)
		raiseTabView(frame, tab)
		frame.rising, frame.leaving = tab, over
		time.AfterFunc(riseAtMost, func() { onMain(func() { riseShown(frame, tab) }) })
	} else {
		frame.rising, frame.leaving = nil, nil
		showTabWebView(tab, true)
		raiseTabView(frame, tab)
	}
	if focus {
		focusTabView(frame, tab)
	}
	for _, other := range desktopTabs.pageTabs() {
		if other != tab && other != over && other.host == frame && other.window != nil {
			showTabWebView(other, inViewBehind(other))
		}
	}
}

// focusTabView gives the shown tab's page the keyboard, unless the page
// showing in the frame holds it already: handed again, its page would blur
// and focus again, as the strip's would (focusStrip).
func focusTabView(frame *tabFrame, tab *appTab) {
	if tab.window == nil || tab.host != frame {
		return
	}
	if hwnd := hwndOf(frame.window); hwnd != 0 {
		view := viewWithKeys(hwnd)
		if own := tabViewChild(tab.window); own != 0 {
			if view == own {
				return
			}
		} else if view != 0 && !isStripView(hwnd, view) && w32.IsWindowVisible(view) {
			return
		}
	}
	moveKeysInto(frame, controllerOf(tab.window))
}

// releaseTabView takes a tab's web view out of its frame, back into the
// tab's own window, before that window closes or the tab moves.
func releaseTabView(window *application.WebviewWindow) {
	if controller, own := controllerOf(window), hwndOf(window); controller != nil && own != 0 {
		controller.call(controllerPutIsVisible, 0)
		controller.call(controllerPutParentWindow, uintptr(own))
	}
}

// keepTabWindowHidden: a tab's own window never shows (it is made hidden and
// off the taskbar). Wails hides a hidden window's WebView2 once its first
// page has loaded, and makes a new one after its browser process ends: each
// load puts the tab's page back in its frame, shown if it is the shown tab,
// or in view under it while it starts — the first in its room under the
// strip (tabViewPlace). The app's keys pressed in its page are the app's
// alone, but for its Ctrl+W, which the page hears as well (answerAppKeys).
func keepTabWindowHidden(window *application.WebviewWindow) {
	answerAppKeys(window, tabKeyBindings(), closeTabKey)
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		onMain(func() {
			tabViewsLoaded[window.ID()] = true
			for _, tab := range desktopTabs.pageTabs() {
				if tab.window == window && tab.host != nil && containsFrame(desktopTabs.frames, tab.host) {
					frame := tab.host
					if attachTabView(frame, tab) {
						placeTabWebView(frame, tab, true)
						keysAfterFirstLoad(frame, tab)
					}
				}
			}
		})
	})
}

// tabHistory says whether the tab's page can go back and forward.
func tabHistory(window *application.WebviewWindow) (bool, bool) {
	_, webView := webView2Of(window)
	if webView == nil {
		return false, false
	}
	var back, forward int32
	webView.call(webViewGetCanGoBack, uintptr(unsafe.Pointer(&back)))
	webView.call(webViewGetCanGoForward, uintptr(unsafe.Pointer(&forward)))
	return back != 0, forward != 0
}

// goTabHistory goes back or forward in the tab's page.
func goTabHistory(window *application.WebviewWindow, forward bool) {
	if _, webView := webView2Of(window); webView != nil {
		if forward {
			webView.call(webViewGoForward)
		} else {
			webView.call(webViewGoBack)
		}
	}
}

// tabHistoryList: WebView2 lists no history (pageKeepsHistory).
func tabHistoryList(*application.WebviewWindow, bool) []historyEntry { return nil }
