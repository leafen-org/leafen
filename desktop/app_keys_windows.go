//go:build windows

package main

import (
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// closeTabKey is the tab's page's Ctrl+W, which the page hears as well
// (answerAppKeys).
const closeTabKey = "ctrl+w"

// A key a window binds (its KeyBindings, tabKeyBindings) is the app's
// alone, answered once, by the app: Wails answers it from WebView2's
// AcceleratorKeyPressed, but then tells WebView2 every key is unhandled
// (v3.1.0 puts Handled back to false after its own answer), so the key
// went on into the web view as well. On the strip, which hands a shortcut
// on to the shown page as the app menu would answer it (stripShortcut), one
// Ctrl+W closed two tabs, and a window of two with it, and Ctrl+Tab went
// two tabs on (seen 2026-12-06 on the Windows VM, the strip holding the
// keys, every time). Each such window's WebView2 is answered a second time,
// after Wails, as it would have been: handled when the key is one the
// window binds, read as Wails reads it — the keyboard's state at that same
// moment — so a key Wails took is never also the page's or the strip's, and
// a key Wails didn't (Ctrl let go before a busy window thread read it) goes
// on to them as before, to be answered there once.
//
// But for the keys a page hears as well (pageHears): a tab's page hears its
// Ctrl+W, which closes its tab, in turn with the keys typed after it, and
// holds those from that key on for the page shown next (web
// lib/newTabTyping.ts holdAtCloseKey). Told only by the app's word, which
// comes through the window's thread and the browser behind the keys, a busy
// page took the first keys after it into its own title, which went with it
// (the Windows VM, 2026-12-08). The page answers nothing to it.
func answerAppKeys(window *application.WebviewWindow, bindings map[string]func(application.Window), pageHears ...string) {
	answer := &appKeysAnswer{methods: &appKeysAnswerMethods, keys: map[string]bool{}}
	for name := range bindings {
		answer.keys[keysName(strings.Split(strings.ToLower(name), "+"))] = true
	}
	for _, name := range pageHears {
		delete(answer.keys, keysName(strings.Split(name, "+")))
	}
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		application.InvokeAsync(func() { answer.listen(window) })
	})
}

// Places in the COM method tables of WebView2.h.
const (
	controllerAddAcceleratorKeyPressed = 19
	acceleratorArgsGetKeyEventKind     = 3
	acceleratorArgsGetVirtualKey       = 4
	acceleratorArgsPutHandled          = 8
	keyEventKindKeyDown                = 0
	keyEventKindSystemKeyDown          = 2
)

var iidAcceleratorKeyPressedHandler = windows.GUID{Data1: 0xb29c7e28, Data2: 0xfa79, Data3: 0x41a8,
	Data4: [8]byte{0x8e, 0x44, 0x65, 0x81, 0x1c, 0x76, 0xdc, 0xb2}}

// appKeysAnswer is an ICoreWebView2AcceleratorKeyPressedEventHandler, a COM
// object whose first word is its methods, with the keys its window binds.
type appKeysAnswer struct {
	methods *[4]uintptr
	keys    map[string]bool
	// The holder of the WebView2 it answers, Wails' own, so a new one made
	// after its browser process ended is answered too.
	holder unsafe.Pointer
}

var (
	appKeysAnswers       []*appKeysAnswer
	appKeysAnswerMethods [4]uintptr
)

// The answer's methods: QueryInterface, AddRef and Release (it lives as long
// as the app) and Invoke.
func init() {
	queryInterface := syscall.NewCallback(func(answer *appKeysAnswer, iid *windows.GUID, object *unsafe.Pointer) uintptr {
		if *iid != iidUnknown && *iid != iidAcceleratorKeyPressedHandler {
			*object = nil
			return comNoInterface
		}
		*object = unsafe.Pointer(answer)
		return 0
	})
	held := syscall.NewCallback(func(*appKeysAnswer) uintptr { return 1 })
	appKeysAnswerMethods = [4]uintptr{queryInterface, held, held, syscall.NewCallback(appKeyPressed)}
}

// listen answers the window's WebView2 unless it already does, on the main
// thread, after Wails' own answer, which comes first as its WebView2 is made.
func (answer *appKeysAnswer) listen(window *application.WebviewWindow) {
	holder, controller := wailsChromiumPart(window, "controller", "*edge.ICoreWebView2Controller")
	if controller == nil || holder == answer.holder {
		return
	}
	var token int64
	if controller.call(controllerAddAcceleratorKeyPressed, uintptr(unsafe.Pointer(answer)), uintptr(unsafe.Pointer(&token))) != 0 {
		return
	}
	if answer.holder == nil {
		appKeysAnswers = append(appKeysAnswers, answer)
	}
	answer.holder = holder
}

// appKeyPressed says a key the window binds is handled — its first press and
// its repeats alike, so a key held down is the app's once — and leaves every
// other key as Wails left it.
func appKeyPressed(answer *appKeysAnswer, _, args *comObject) uintptr {
	var kind int32
	if args.call(acceleratorArgsGetKeyEventKind, uintptr(unsafe.Pointer(&kind))) != 0 ||
		(kind != keyEventKindKeyDown && kind != keyEventKindSystemKeyDown) {
		return 0
	}
	var key uint32
	if args.call(acceleratorArgsGetVirtualKey, uintptr(unsafe.Pointer(&key))) != 0 {
		return 0
	}
	if name := pressedKeysName(uint(key)); name != "" && answer.keys[name] {
		args.call(acceleratorArgsPutHandled, 1)
	}
	return 0
}

// pressedKeysName names the key pressed with the modifiers held, as Wails
// reads them for its bindings: the keyboard's state and its key names.
func pressedKeysName(key uint) string {
	name, ok := application.VirtualKeyCodes[key]
	if !ok || key == w32.VK_CONTROL || key == w32.VK_MENU || key == w32.VK_SHIFT || key == w32.VK_LWIN || key == w32.VK_RWIN {
		return ""
	}
	var state [256]byte
	if !w32.GetKeyboardState(state[:]) {
		return ""
	}
	held := func(key int) bool { return state[key]&0x80 != 0 }
	var parts []string
	for _, modifier := range []struct {
		on   bool
		name string
	}{{held(w32.VK_CONTROL), "ctrl"}, {held(w32.VK_MENU), "alt"}, {held(w32.VK_SHIFT), "shift"},
		{held(w32.VK_LWIN) || held(w32.VK_RWIN), "win"}} {
		if modifier.on {
			parts = append(parts, modifier.name)
		}
	}
	return keysName(append(parts, name))
}

// keysName is a key's name with its modifiers in one order: "ctrl+shift+tab".
func keysName(parts []string) string {
	modifiers := slices.Clone(parts[:len(parts)-1])
	slices.Sort(modifiers)
	return strings.Join(append(modifiers, parts[len(parts)-1]), "+")
}
