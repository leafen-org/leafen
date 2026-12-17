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
// Mac's menu bar has ⌘: loading the page again (F5, Ctrl+R; Ctrl+F5,
// Shift+F5 and Ctrl+Shift+R past what is kept), going back and forward
// (Alt+← →, a mouse's or keyboard's back and forward keys), the page's zoom
// (Ctrl+= or +, Ctrl+-, Ctrl+0), the whole screen (F11) and closing the
// window (Ctrl+W, as ⌘W closes the Mac's). WebView2 leaves them to the app
// (Wails turns its browser keys off), so the app answers them as they come
// to the page, and the page hears none of them. Every other key — Ctrl+[ ],
// Ctrl+\, Ctrl+F, Ctrl+P and the rest the pages answer — stays the page's.

// Places in the COM method tables of WebView2.h.
const (
	controllerMoveFocus                = 12
	controllerAddAcceleratorKeyPressed = 19
	acceleratorArgsGetKeyEventKind     = 3
	acceleratorArgsGetVirtualKey       = 4
	acceleratorArgsPutHandled          = 8
	keyEventKindKeyDown                = 0
	keyEventKindSystemKeyDown          = 2
)

var iidAcceleratorKeyPressedHandler = windows.GUID{Data1: 0xb29c7e28, Data2: 0xfa79, Data3: 0x41a8,
	Data4: [8]byte{0x8e, 0x44, 0x65, 0x81, 0x1c, 0x76, 0xdc, 0xb2}}

// The page's zoom steps by 0.1 between these, as a browser's does.
const (
	windowZoomStep  = 0.1
	windowZoomLeast = 0.5
	windowZoomMost  = 4.9
)

// windowKeys is an ICoreWebView2AcceleratorKeyPressedEventHandler, a COM
// object whose first word is its methods, for the app's window.
type windowKeys struct {
	methods *[4]uintptr
	window  *application.WebviewWindow
	// The holder of the WebView2 it answers, Wails' own, so a new one made
	// after its browser process ended is answered too.
	holder unsafe.Pointer
	zoom   float64
}

var (
	windowKeysAnswers []*windowKeys
	windowKeysMethods [4]uintptr
)

// The answer's methods: QueryInterface, AddRef and Release (it lives as long
// as the app) and Invoke.
func init() {
	queryInterface := systemCallback(func(answer *windowKeys, iid *windows.GUID, object *unsafe.Pointer) uintptr {
		if *iid != iidUnknown && *iid != iidAcceleratorKeyPressedHandler {
			*object = nil
			return comNoInterface
		}
		*object = unsafe.Pointer(answer)
		return 0
	})
	held := systemCallback(func(*windowKeys) uintptr { return 1 })
	windowKeysMethods = [4]uintptr{queryInterface, held, held, systemCallback(windowKeyPressed)}
}

// answerWindowKeys answers the window's WebView2 unless it already does, on
// the main thread, after Wails' own answer.
func answerWindowKeys(window *application.WebviewWindow) {
	var answer *windowKeys
	for _, each := range windowKeysAnswers {
		if each.window == window {
			answer = each
		}
	}
	holder, controller := wailsChromiumPart(window, "controller", "*edge.ICoreWebView2Controller")
	if controller == nil || (answer != nil && holder == answer.holder) {
		return
	}
	if answer == nil {
		answer = &windowKeys{methods: &windowKeysMethods, window: window, zoom: 1}
		windowKeysAnswers = append(windowKeysAnswers, answer)
	}
	var token int64
	if controller.call(controllerAddAcceleratorKeyPressed, uintptr(unsafe.Pointer(answer)), uintptr(unsafe.Pointer(&token))) == 0 {
		answer.holder = holder
	}
}

// windowKeyPressed does what a key of the window's asks, its first press
// and its repeats alike, and says it is handled; every other key is left
// as it was.
func windowKeyPressed(answer *windowKeys, _, args *comObject) uintptr {
	var kind int32
	if args.call(acceleratorArgsGetKeyEventKind, uintptr(unsafe.Pointer(&kind))) != 0 ||
		(kind != keyEventKindKeyDown && kind != keyEventKindSystemKeyDown) {
		return 0
	}
	var key uint32
	if args.call(acceleratorArgsGetVirtualKey, uintptr(unsafe.Pointer(&key))) != 0 {
		return 0
	}
	if do := answer.keyDoes(key); do != nil {
		args.call(acceleratorArgsPutHandled, 1)
		go onMain(do)
	}
	return 0
}

// keyDoes is what a key pressed with the modifiers held now does, nil for a
// key that stays the page's.
func (answer *windowKeys) keyDoes(key uint32) func() {
	held := func(key int32) bool { return w32.GetKeyState(key) < 0 }
	ctrl, shift, alt := held(w32.VK_CONTROL), held(w32.VK_SHIFT), held(w32.VK_MENU)
	window := answer.window
	if held(w32.VK_LWIN) || held(w32.VK_RWIN) {
		return nil
	}
	switch {
	case key == w32.VK_F5 && !alt && (ctrl || shift), key == 'R' && ctrl && shift && !alt:
		return func() { window.ForceReload() }
	case key == w32.VK_F5 && !alt, key == 'R' && ctrl && !shift && !alt:
		return func() { reloadPage(window) }
	case key == w32.VK_LEFT && alt && !ctrl && !shift, key == w32.VK_BROWSER_BACK:
		return func() { window.ExecJS("history.back()") }
	case key == w32.VK_RIGHT && alt && !ctrl && !shift, key == w32.VK_BROWSER_FORWARD:
		return func() { window.ExecJS("history.forward()") }
	case key == w32.VK_F11 && !ctrl && !shift && !alt:
		return func() { window.ToggleFullscreen() }
	case key == 'W' && ctrl && !shift && !alt:
		return func() { window.Close() }
	case !ctrl || alt:
		return nil
	case key == w32.VK_OEM_PLUS || key == w32.VK_ADD:
		return func() { answer.zoomBy(1) }
	case (key == w32.VK_OEM_MINUS || key == w32.VK_SUBTRACT) && !shift:
		return func() { answer.zoomBy(-1) }
	case (key == '0' || key == w32.VK_NUMPAD0) && !shift:
		return func() { answer.zoomBy(0) }
	}
	return nil
}

// zoomBy steps the page's zoom in (change > 0), out (< 0) or back (0), kept
// to tenths. The title bar keeps its size.
func (answer *windowKeys) zoomBy(change int) {
	zoom := answer.zoom
	switch {
	case change > 0:
		zoom += windowZoomStep
	case change < 0:
		zoom -= windowZoomStep
	default:
		zoom = 1
	}
	answer.zoom = math.Round(min(windowZoomMost, max(windowZoomLeast, zoom))*10) / 10
	answer.window.SetZoom(answer.zoom)
}
