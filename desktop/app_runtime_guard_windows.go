//go:build windows

package main

import (
	"reflect"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A page's message (window.chrome.webview.postMessage) reaches the app
// through Wails' answers to the WebView2's (v3.1.0: the Chromium's
// MessageCallback, and MessageWithAdditionalObjectsCallback for one that
// carries files), which take every page's as the app's. Each is told here
// first, and a message posted by a page that isn't one of the app's own —
// a server's page in a tab (window_tabs.go), a site in it — goes
// no further (app_runtime_guard.go ownPageMessage). Neither does what the
// window's own page says of the tabs' keys, which is the tabs'
// (window_tabs_windows_keys.go), nor of being drawn
// (window_tabs_windows_owncover.go).

// The page that posted a message, in ICoreWebView2WebMessageReceivedEventArgs'
// method table (WebView2.h).
const webMessageArgsGetSource = 3

// guardedChromium is each window's WebView2 holder (Wails' own) whose
// messages are told here first.
var guardedChromium = map[*application.WebviewWindow]unsafe.Pointer{}

// guardPageMessages has the window's WebView2 hand on only its own pages'
// messages, unless it already does; on the main thread, where WebView2 tells
// of them. It is asked as each of the window's pages has loaded
// (new_window_windows.go listen), so a WebView2 Wails made anew after its
// browser process ended, its answers set anew, is guarded too.
func guardPageMessages(window *application.WebviewWindow) {
	holder, chromium := wailsChromiumHolder(window)
	if !chromium.IsValid() || guardedChromium[window] == holder {
		return
	}
	for _, name := range []string{"MessageCallback", "MessageWithAdditionalObjectsCallback"} {
		answer := chromium.FieldByName(name)
		if !answer.IsValid() || answer.Kind() != reflect.Func || answer.IsNil() || !answer.CanSet() ||
			answer.Type().NumIn() != 3 || answer.Type().In(2).Kind() != reflect.Pointer {
			continue
		}
		wails := reflect.ValueOf(answer.Interface())
		answer.Set(reflect.MakeFunc(answer.Type(), func(args []reflect.Value) []reflect.Value {
			if args[2].IsNil() {
				return nil
			}
			source, ok := argsAddress((*comObject)(args[2].UnsafePointer()), webMessageArgsGetSource)
			if !ok || !ownPageMessage(source) || tookKeyLetBy(&ownPageKeys.offered, args[0].String()) || tookOwnPageDrawn(window, args[0].String()) {
				return nil
			}
			return wails.Call(args)
		}))
	}
	guardedChromium[window] = holder
}

// wailsChromiumHolder is the window's WebView2 holder where Wails keeps it
// (v3.1.0: WebviewWindow.impl.chromium), as a value whose answers can be set;
// nil when the window has none yet or Wails keeps it elsewhere.
func wailsChromiumHolder(window *application.WebviewWindow) (unsafe.Pointer, reflect.Value) {
	if window == nil {
		return nil, reflect.Value{}
	}
	value := reflect.ValueOf(window).Elem().FieldByName("impl")
	if value.Kind() == reflect.Interface {
		value = value.Elem()
	}
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
		return nil, reflect.Value{}
	}
	value = value.Elem().FieldByName("chromium")
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Type().Elem().Kind() != reflect.Struct ||
		value.Type().String() != "*edge.Chromium" {
		return nil, reflect.Value{}
	}
	holder := value.UnsafePointer()
	// Reached through Wails' unexported fields the value can't be changed;
	// the same struct seen afresh at its address can.
	return holder, reflect.NewAt(value.Type().Elem(), holder).Elem()
}
