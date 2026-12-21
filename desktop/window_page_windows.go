//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// The window's own page on Windows, drawn by WebView2: the mark it carries and
// the scripts it runs for the tabs.

// markScript gives each page of the window's own the app window's mark on its
// root element from its start (shared-web/src/appWindow.ts): bare, which
// tells it from one in a tab (window_tab_hears.go tabWatchScript), so what
// the start screen opens is a tab. WebView2 runs it before the page has a
// root element, so it marks the root as it comes, before any script of the
// page's runs.
const markScript = `(() => {
  const mark = () => document.documentElement?.setAttribute("data-leafen-app-window", "");
  if (document.documentElement) return mark();
  new MutationObserver((_, watching) => {
    if (!document.documentElement) return;
    mark();
    watching.disconnect();
  }).observe(document, { childList: true });
})();`

// markWebViewPages gives the window's own page the mark, and has it say which
// keys of the tabs' it let by (window_tabs_windows_keys.go), go without
// asking as the app ends (window_tabs_windows_leave.go) and say when it has
// drawn what changed out of sight (window_tabs_windows_owncover.go), the page
// there now and each one after; on the main thread, once for each WebView2
// (new_window_windows.go).
func markWebViewPages(webView *comObject) {
	for _, script := range []string{markScript, tabKeysScript(postToApp), tabLeavesScript, ownPageDrawnScript(postToApp)} {
		if text, err := windows.UTF16PtrFromString(script); err == nil {
			webView.call(coreWebView2AddScriptToExecuteOnDocumentCreated, uintptr(unsafe.Pointer(text)), 0)
			webView.call(coreWebView2ExecuteScript, uintptr(unsafe.Pointer(text)), 0)
		}
	}
}

// Places in the COM method tables of WebView2.h.
const (
	coreWebView2AddScriptToExecuteOnDocumentCreated = 27
	coreWebView2ExecuteScript                       = 29
)
