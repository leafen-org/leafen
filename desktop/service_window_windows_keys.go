//go:build windows

package main

import (
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The app window's keys that a browser answers itself, with Ctrl where a
// Mac's menu bar has ⌘: loading the page shown again (F5; Ctrl+F5, Shift+F5
// and Ctrl+Shift+R past what is kept; Ctrl+R where the page lets it by,
// reloadKey), going back and forward in it
// (Alt+← →, a mouse's or keyboard's back and forward keys), its zoom
// (Ctrl+= or +, Ctrl+-, Ctrl+0) and the whole screen (F11). WebView2 leaves
// them to the app (Wails turns its browser keys off), so the app answers
// them as they come to any of the window's web views (hearKeys), and the
// page hears none of them. Every other key — Ctrl+[ ], Ctrl+\, Ctrl+F,
// Ctrl+P and the rest the pages answer — stays the page's, but the tabs'
// (window_tabs_windows_keys.go).

// Places in the COM method tables of WebView2.h.
const (
	controllerPutZoom                  = 8
	controllerMoveFocus                = 12
	controllerAddGotFocus              = 15
	controllerAddAcceleratorKeyPressed = 19
	acceleratorArgsGetKeyEventKind     = 3
	acceleratorArgsGetVirtualKey       = 4
	acceleratorArgsGetPhysicalKey      = 6
	acceleratorArgsPutHandled          = 8
	keyEventKindKeyDown                = 0
	keyEventKindSystemKeyDown          = 2
)

var iidAcceleratorKeyPressedHandler = windows.GUID{Data1: 0xb29c7e28, Data2: 0xfa79, Data3: 0x41a8,
	Data4: [8]byte{0x8e, 0x44, 0x65, 0x81, 0x1c, 0x76, 0xdc, 0xb2}}

var iidFocusChangedHandler = windows.GUID{Data1: 0x05ea24bd, Data2: 0x6452, Data3: 0x4926,
	Data4: [8]byte{0x90, 0x14, 0x4b, 0x82, 0xb4, 0x98, 0x13, 0x5d}}

// The page's zoom steps by 0.1 between these, as a browser's does.
const (
	windowZoomStep  = 0.1
	windowZoomLeast = 0.5
	windowZoomMost  = 4.9
)

// ownPageKeys is what the app answers of the keys of the window's own page:
// the holder of the WebView2 it answers, Wails' own, so a new one made after
// its browser process ended is answered too; the key of the tabs' its page
// was given first; and its page's zoom.
var ownPageKeys = struct {
	holder  unsafe.Pointer
	offered tabKeyOffer
	zoom    float64
}{zoom: 1}

// answerWindowKeys answers the keys of the window's own page unless it
// already does, on the main thread, after Wails' own answer.
func answerWindowKeys(window *application.WebviewWindow) {
	holder, controller := wailsChromiumPart(window, "controller", "*edge.ICoreWebView2Controller")
	if controller == nil || holder == ownPageKeys.holder {
		return
	}
	if hearKeys(controller, &ownPageKeys.offered) {
		passFocus(controller, false)
		// Wails gives this page the keys in its own time, out of sight too, as
		// the window goes into full screen: they are the page shown's.
		hearEvent(controller, controllerAddGotFocus, &iidFocusChangedHandler, func(*comObject) {
			if tabShown != "" {
				go onMain(func() { focusShownPage(window) })
			}
		})
		ownPageKeys.holder = holder
	}
}

// windowKeyDoes is what a key pressed with the modifiers held now does for
// the window, nil for a key that stays the page's.
func windowKeyDoes(key uint32) func() {
	held := func(key int32) bool { return w32.GetKeyState(key) < 0 }
	ctrl, shift, alt := held(w32.VK_CONTROL), held(w32.VK_SHIFT), held(w32.VK_MENU)
	window := links.appWindow()
	if window == nil || held(w32.VK_LWIN) || held(w32.VK_RWIN) {
		return nil
	}
	switch {
	case key == w32.VK_F5 && !alt && (ctrl || shift), key == 'R' && ctrl && shift && !alt:
		return func() { reloadShownPage(window, true) }
	case key == w32.VK_F5 && !alt:
		return func() { reloadShownPage(window, false) }
	case key == w32.VK_LEFT && alt && !ctrl && !shift, key == w32.VK_BROWSER_BACK:
		return func() { runInShownPage(window, "history.back()") }
	case key == w32.VK_RIGHT && alt && !ctrl && !shift, key == w32.VK_BROWSER_FORWARD:
		return func() { runInShownPage(window, "history.forward()") }
	case key == w32.VK_F11 && !ctrl && !shift && !alt:
		return func() { window.ToggleFullscreen() }
	case !ctrl || alt:
		return nil
	case key == w32.VK_OEM_PLUS || key == w32.VK_ADD:
		return func() { zoomShownPage(window, 1) }
	case (key == w32.VK_OEM_MINUS || key == w32.VK_SUBTRACT) && !shift:
		return func() { zoomShownPage(window, -1) }
	case (key == '0' || key == w32.VK_NUMPAD0) && !shift:
		return func() { zoomShownPage(window, 0) }
	}
	return nil
}

// reloadByKey loads the page shown again for Ctrl+R (reloadKey).
func reloadByKey(window *application.WebviewWindow) { reloadShownPage(window, false) }

// reloadShownPage loads the page shown again, a tab's or the window's own,
// as it goes when the app ends; past what is kept, at once.
func reloadShownPage(window *application.WebviewWindow, whole bool) {
	switch shown := shownTabView(); {
	case shown != nil:
		shown.reload()
	case whole:
		window.ForceReload()
	default:
		reloadPage(window)
	}
}

func runInShownPage(window *application.WebviewWindow, script string) {
	if shown := shownTabView(); shown != nil {
		shown.when(func() { shown.run(script) })
		return
	}
	window.ExecJS(script)
}

// zoomShownPage steps the zoom of the page shown in (change > 0), out (< 0)
// or back (0), kept to tenths. The row keeps its size.
func zoomShownPage(window *application.WebviewWindow, change int) {
	zoom := &ownPageKeys.zoom
	shown := shownTabView()
	if shown != nil {
		zoom = &shown.zoom
	}
	switch {
	case change > 0:
		*zoom += windowZoomStep
	case change < 0:
		*zoom -= windowZoomStep
	default:
		*zoom = 1
	}
	*zoom = math.Round(min(windowZoomMost, max(windowZoomLeast, *zoom))*10) / 10
	if shown == nil {
		window.SetZoom(*zoom)
		return
	}
	shown.when(func() { putDouble(shown.controller, controllerPutZoom, shown.zoom) })
}
