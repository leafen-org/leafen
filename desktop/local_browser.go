package main

import (
	"errors"
	"net/url"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// LocalBrowser opens the window's server in this computer's browser, as the
// app's start screen asks (web/src/lib/desktopBrowserOpen.ts): at the
// server's outside address when it has one, else where the window reaches
// it — this computer's own server or another one the app is signed in to —
// on the page of a one-time device code the window made there, which signs
// that browser in as a device of the window's account and goes on at the
// page asked for. The page carries the app's mark for this computer on
// that server (profile), as a notice's does (markedPage).
type LocalBrowser struct{}

// OpenDevicePageAt opens the page for a device code at a server's origin in
// the system's browser, going on at next. Only such a page opens: what a
// code looks like is the server's own rule (app.DeviceCodePage), and the
// origin is a web server's, nothing more.
func (*LocalBrowser) OpenDevicePageAt(profile, origin, code, next string) error {
	base, ok := browserOrigin(origin)
	if !ok {
		return errors.New("only a server's address opens")
	}
	page, ok := app.DeviceCodePage(code, next)
	if !ok {
		return errors.New("only a device code's page opens")
	}
	letBrowserTakeFront()
	return application.Get().Browser.OpenURL(markedPage(profile, base+page))
}

// OpenPageAt opens a page of a server in the system's browser, where its own
// sign-in signs it in: for a server whose rules make no device code.
func (*LocalBrowser) OpenPageAt(profile, origin, path string) error {
	base, ok := browserOrigin(origin)
	if !ok || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `/\`) {
		return errors.New("only a page of a server's address opens")
	}
	letBrowserTakeFront()
	return application.Get().Browser.OpenURL(markedPage(profile, base+path))
}

// browserOrigin is an http or https origin as the browser opens it, without
// a path, a query or a sign-in in it.
func browserOrigin(origin string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSuffix(strings.TrimSpace(origin), "/"))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "" {
		return "", false
	}
	return parsed.Scheme + "://" + parsed.Host, true
}
