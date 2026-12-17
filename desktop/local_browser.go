package main

import (
	"errors"
	"net/url"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/devicecode"
)

// LocalBrowser opens the window's server in this computer's browser, as the
// app's window asks (web/src/lib/desktopBrowserOpen.ts — "웹으로 열기", a page
// asked for in a new tab): at the server's outside address when it has one,
// else where the window reaches it — this computer's own server or another
// one the app is signed in to — on the page of a one-time device code the
// window made there, which signs that browser in as a device of the window's
// account and goes on at the page asked for. The page carries the app's mark
// for this computer on that server (profile), as a notice's does
// (markedPage).
type LocalBrowser struct{}

// OpenDevicePageAt opens the page for a device code at a server's origin in
// the system's browser, going on at next. Only such a page opens: what a
// code looks like is the server's own rule (devicecode.Page), and the
// origin is a web server's, nothing more.
func (*LocalBrowser) OpenDevicePageAt(profile, origin, code, next string) error {
	base, ok := browserOrigin(origin)
	if !ok {
		return errors.New("only a server's address opens")
	}
	page, ok := devicecode.Page(code, next)
	if !ok {
		return errors.New("only a device code's page opens")
	}
	letBrowserTakeFront()
	return openInBrowser(markedPage(profile, base+page))
}

// OpenPageAt opens a page of a server in the system's browser, where its own
// sign-in signs it in: for a server whose rules make no device code.
func (*LocalBrowser) OpenPageAt(profile, origin, path string) error {
	base, ok := browserOrigin(origin)
	if !ok || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `/\`) {
		return errors.New("only a page of a server's address opens")
	}
	letBrowserTakeFront()
	return openInBrowser(markedPage(profile, base+path))
}

// OpenOutside opens a page outside Leafen — an http or https address, such
// as the install guide a phone's first screen points to — in the device's
// browser.
func (*LocalBrowser) OpenOutside(address string) error {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return errors.New("only a web page's address opens")
	}
	letBrowserTakeFront()
	return openInBrowser(parsed.String())
}

// openInBrowser opens an address in the device's browser: a computer's by
// the system's own opener; a phone's through the app's platform, which hands
// it to Safari or the default browser (a computer's opener isn't there).
func openInBrowser(address string) error {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		application.Mobile.OpenURL(address)
		return nil
	}
	return application.Get().Browser.OpenURL(address)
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
