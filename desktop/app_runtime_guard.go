//go:build darwin || windows || (linux && !android)

package main

import (
	"net/http"
	"net/url"
	"strings"
)

// Only the app's own pages reach the app — its Go services, its events,
// its streams — through the window's runtime, under /wails/. The window
// shows other sites too: a web page a page embeds, in its frame; on a
// computer a server's own pages (a service beside the pages, an app the
// server installed: window_tabs.go); on an iPhone or an iPad the site an
// embedded page moves the whole window to when it is pressed. The web view
// hands every request to the app as it hands its own pages', the window
// named on it, and another site must not reach the app. The app's own pages
// are at its own origin — wails:// on a Mac, an iPhone and an iPad, the
// reserved host wails.localhost on Windows — and their requests say so: by
// their origin (Origin, which WebView2 gives a script's), else by the page
// they came from (Referer, which WebKit gives them for the app's own
// scheme), else as a same-origin one (Sec-Fetch-Site). A request that says
// none of these — a picture's or a link's from a page that sends no
// referrer — is refused too.
//
// So it is on a computer for what a page posts to the app past the runtime
// — on Windows by window.chrome.webview.postMessage, on a Mac by WebKit's
// message handler — which moves, sizes or drags the window and tells the
// app its runtime is ready: the app takes a message only from one of its
// own pages, by the address of the page that posted it (ownPageMessage),
// and drops another site's (app_runtime_guard_windows.go,
// app_runtime_guard_darwin.m). On an iPhone or an iPad the window takes no
// frame's message, and the top page's move, size or drag nothing there, so
// the runtime alone is guarded.

// appRuntimePath is where the window's runtime answers.
const appRuntimePath = "/wails/"

// ownPagesReachApp refuses a request under appRuntimePath that doesn't come
// from one of the app's own pages; the rest goes on as it came.
func ownPagesReachApp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, appRuntimePath) && !fromOwnPage(request) {
			http.Error(response, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		next.ServeHTTP(response, request)
	})
}

// fromOwnPage says whether a request comes from one of the app's own pages,
// as the request says it (above).
func fromOwnPage(request *http.Request) bool {
	if origin := request.Header.Get("Origin"); origin != "" {
		return ownPageAddress(origin)
	}
	if referer := request.Header.Get("Referer"); referer != "" {
		return ownPageAddress(referer)
	}
	return request.Header.Get("Sec-Fetch-Site") == "same-origin"
}

// ownPageAddress says whether an address (an origin, or a page's address)
// is one of the app's own pages'.
func ownPageAddress(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch parsed.Scheme {
	case "wails":
		return true
	case "http", "https":
		return strings.EqualFold(parsed.Hostname(), "wails.localhost")
	}
	return false
}

// ownPageMessage says whether a message posted to the app came from one of
// its own pages, by the address (or the origin) of the page that posted it.
func ownPageMessage(source string) bool {
	return ownPageAddress(source)
}
