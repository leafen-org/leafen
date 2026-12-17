//go:build !darwin && !windows

package main

import "net/http"

// ownPagesReachApp passes what comes on Android: there the window's runtime
// calls reach the app by the web view's own bridge, not by this handler, and
// what the web view hands here comes without the page's own headers, so no
// page could be told apart; what may reach the app there is decided where
// that bridge is set up (app_runtime_guard.go).
func ownPagesReachApp(next http.Handler) http.Handler { return next }
