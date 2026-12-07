//go:build windows

package main

import (
	"log"
	"net/url"
	"reflect"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// A tab's page whose WebView2 process fails is taken as Notion's app takes
// its tabs' (7.44.1, read 2026-12-06): a page that stops answering for a
// while — busy drawing a page that takes minutes, pressed meanwhile — is
// left to finish, its press landing once it can (Notion only notes an
// unresponsive renderer), and a page whose process ended loads again where
// its tab is now (Notion loads the crashed page's own address again).
//
// Wails (v3.1.0) loads such a page again at the address the app last gave
// its window, the tab's first one, not where its page has gone since: a
// tab of another server, its renderer busy on a page of 30,000 lines and
// pressed elsewhere, came back on a page that server didn't have and said
// "페이지 찾지 못함", and kept saying it when the app started again (the
// Windows VM, 2026-12-06). Wails offers no say in this, so the app puts its
// own taking before Wails' on the WebView2 it keeps unexported, as it finds
// the WebView2's controller (window_tabs_windows.go wailsChromiumPart); kept
// elsewhere, Wails' own stays.

// WebView2's kinds of a failed process (COREWEBVIEW2_PROCESS_FAILED_KIND).
const (
	webViewBrowserProcessExited  = 0
	webViewRenderProcessExited   = 1
	webViewRenderProcessHangs    = 2
	webViewProcessFailedKindNone = -1
)

// watchTabRenderer has a tab's page's process failing taken as above, from
// its first load on and again on each WebView2 Wails makes anew for it.
func watchTabRenderer(tab *appTab, window *application.WebviewWindow) {
	var taken unsafe.Pointer
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		onMain(func() {
			if chromium := takeRendererFailures(tab, window, taken); chromium != nil {
				taken = chromium
			}
		})
	})
}

// wailsWindowImpl is Wails' own Windows window behind a window, unexported.
func wailsWindowImpl(window *application.WebviewWindow) reflect.Value {
	if window == nil {
		return reflect.Value{}
	}
	impl := reflect.ValueOf(window).Elem().FieldByName("impl")
	if impl.Kind() == reflect.Interface {
		impl = impl.Elem()
	}
	if impl.Kind() != reflect.Pointer || impl.IsNil() || impl.Elem().Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return reflect.NewAt(impl.Type().Elem(), impl.UnsafePointer()).Elem()
}

// takeRendererFailures puts the app's taking before Wails' on the window's
// WebView2, unless it is the one taken already; it gives the WebView2 it
// took, or nil when there is none yet or Wails keeps it otherwise.
func takeRendererFailures(tab *appTab, window *application.WebviewWindow, taken unsafe.Pointer) unsafe.Pointer {
	impl := wailsWindowImpl(window)
	if !impl.IsValid() {
		return nil
	}
	chromium := impl.FieldByName("chromium")
	if chromium.Kind() != reflect.Pointer || chromium.IsNil() || chromium.Type().String() != "*edge.Chromium" {
		return nil
	}
	if chromium.UnsafePointer() == taken {
		return taken
	}
	callback := reflect.NewAt(chromium.Type().Elem(), chromium.UnsafePointer()).Elem().FieldByName("ProcessFailedCallback")
	if callback.Kind() != reflect.Func || callback.IsNil() || callback.Type().NumIn() != 2 || callback.Type().NumOut() != 0 {
		return nil
	}
	wails := reflect.ValueOf(callback.Interface())
	callback.Set(reflect.MakeFunc(callback.Type(), func(args []reflect.Value) []reflect.Value {
		switch processFailedKind(args[1]) {
		case webViewRenderProcessHangs:
			// WebView2 says so every few seconds while it is busy; the page
			// goes on once it is done.
			return nil
		case webViewRenderProcessExited, webViewBrowserProcessExited:
			reloadAtTabPage(tab, window)
		}
		wails.Call(args)
		return nil
	}))
	return chromium.UnsafePointer()
}

// processFailedKind is the kind a ProcessFailed event's arguments say.
func processFailedKind(args reflect.Value) int {
	if !args.IsValid() || args.Kind() != reflect.Pointer || args.IsNil() {
		return webViewProcessFailedKindNone
	}
	read := args.MethodByName("GetProcessFailedKind")
	if !read.IsValid() || read.Type().NumIn() != 0 || read.Type().NumOut() != 2 {
		return webViewProcessFailedKindNone
	}
	said := read.Call(nil)
	if !said[1].IsNil() {
		return webViewProcessFailedKindNone
	}
	switch said[0].Kind() {
	case reflect.Uint32, reflect.Uint, reflect.Uint64:
		return int(said[0].Uint())
	case reflect.Int32, reflect.Int, reflect.Int64:
		return int(said[0].Int())
	}
	return webViewProcessFailedKindNone
}

// reloadAtTabPage has Wails load the tab's page again where it is now, as
// its page last told it (Report): the address Wails keeps for its window
// takes the tab's page in place of where it first was. WebView2 says a
// process failed on the main thread, where the tabs live.
func reloadAtTabPage(tab *appTab, window *application.WebviewWindow) {
	if tab.window != window || tab.path == "" {
		return
	}
	impl := wailsWindowImpl(window)
	if !impl.IsValid() {
		return
	}
	last := impl.FieldByName("lastNavigatedURL")
	if last.Kind() != reflect.String {
		return
	}
	last = reflect.NewAt(last.Type(), unsafe.Pointer(last.UnsafeAddr())).Elem()
	address, err := url.Parse(last.String())
	page, pageErr := url.Parse(tab.path)
	if err != nil || pageErr != nil || address.Scheme == "" || page.Scheme != "" || page.Host != "" {
		return
	}
	address.Path, address.RawPath, address.RawQuery, address.Fragment = page.Path, page.RawPath, page.RawQuery, page.Fragment
	log.Printf("a tab's page process ended; loading it again at its page")
	last.SetString(address.String())
}
