//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/app"
)

// The browser the app opens on a server's page — from its title bar
// (local_browser.go), a notice pressed, a command
// search's pick or a link the app was handed, which open there unless the
// app's window shows a service (windowTakesPlaces) — carries the app's mark for this computer on that
// server (noticePageAddress), so that browser leaves the notices the menu
// bar shows to it. A notice's page opens signed in, as the title bar's
// "웹으로 열기" does: at the server's outside address when it has one that
// reaches it, else where the app asks it (the app's own server here), on the
// page of a one-time device code the app makes there with the notice's
// account's sign-in; where no code can be made, at the page itself, which its
// own sign-in guards.

// noticeOpenWait is how long a notice pressed may take to open.
const noticeOpenWait = 20 * time.Second

// markedPage is an address on a profile's server with the app's mark for
// this computer.
func markedPage(profile, address string) string {
	if page := noticePageAddress(profile, address); page != "" {
		return page
	}
	return address
}

// openNoticePage opens a notice's page — or a command search's pick — in the
// person's browser, signed in as the notice's account (user) on its server
// (profile); in a tab of the app's window, where it has tabs, else in the
// window while it shows a service the person opened in it
// (windowTakesPlaces, service_window.go).
func openNoticePage(profile, user, address string) {
	if openAsTab(profile, user, address) {
		return
	}
	go func() {
		if windowTakesPlaces() && openInAppWindow(profile, user, address) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), noticeOpenWait)
		defer cancel()
		openPlaceOnWeb(ctx, profile, user, address)
	}()
}

// openPlaceOnWeb opens a place of a server's in the person's browser, signed
// in as the account there (signedInNoticePage); the browser comes in front,
// as the person's press brought the app there.
func openPlaceOnWeb(ctx context.Context, profile, user, address string) {
	if page := signedInNoticePage(ctx, profile, user, address); page != "" {
		letBrowserTakeFront()
		_ = openInBrowser(page)
	}
}

// signedInNoticePage is where a notice's page opens: see above.
func signedInNoticePage(ctx context.Context, profile, user, address string) string {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	path := parsed.RequestURI()
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	origin := menuBarOrigin(profile)
	if origin == "" {
		origin = parsed.Scheme + "://" + parsed.Host
	}
	identity := menuBarSignIns.identity(origin)
	base := outsideOrigin(ctx, origin, identity)
	if token := keptToken(profile, user); token != "" {
		if code := makeDeviceCode(ctx, origin, identity, token); code != "" {
			if page, ok := app.DeviceCodePage(code, path); ok {
				return markedPage(profile, base+page)
			}
		}
	}
	return markedPage(profile, base+path)
}

// keptToken is the sign-in the app keeps for an account on a server, or for
// the one used last there when none is named.
func keptToken(profile, user string) string {
	for _, kept := range keptAccounts(menuBarSignIns.secret(profile)) {
		if user == "" || kept.User.ID == user {
			return kept.Token
		}
	}
	return ""
}

// outsideOrigin is the server's outside address, the one other devices open
// it at, when it has one that still reaches it (its runtime settings'
// publicAddress); else origin.
func outsideOrigin(ctx context.Context, origin, identity string) string {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/leafen/v1/runtime-config", nil)
	if err != nil {
		return origin
	}
	response, err := askServer(origin, identity, request)
	if err != nil {
		return origin
	}
	defer response.Body.Close()
	settings := struct {
		PublicAddress          string `json:"publicAddress"`
		PublicAddressUnreached bool   `json:"publicAddressUnreached"`
	}{}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&settings) != nil ||
		settings.PublicAddressUnreached {
		return origin
	}
	if outside, ok := browserOrigin(settings.PublicAddress); ok {
		return outside
	}
	return origin
}

// makeDeviceCode makes a one-time device code for the signed-in account on a
// server, "" where it can't.
func makeDeviceCode(ctx context.Context, origin, identity, token string) string {
	code, _ := deviceCodeOrRefused(ctx, origin, identity, token)
	return code
}

// deviceCodeOrRefused is makeDeviceCode's code, and whether the server
// refused the sign-in it was asked with as over (401).
func deviceCodeOrRefused(ctx context.Context, origin, identity, token string) (code string, refused bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/leafen/v1/account/device-codes", strings.NewReader(""))
	if err != nil {
		return "", false
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := askServer(origin, identity, request)
	if err != nil {
		return "", false
	}
	defer response.Body.Close()
	made := struct {
		Code string `json:"code"`
	}{}
	if response.StatusCode != http.StatusCreated || json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&made) != nil {
		// Sent on to another address, it wasn't taken at this one either.
		return "", response.StatusCode == http.StatusUnauthorized || sentOnTo(response, origin) != ""
	}
	return made.Code, false
}
