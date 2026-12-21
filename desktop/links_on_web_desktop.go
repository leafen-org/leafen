//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"net"
	"net/url"
	"strings"
)

// A link the computer's app is handed (links.go) — a leafen: link another
// app opened, a Leafen address the app was started with, a screen its own
// server opens for the person — opens in this computer's browser, logged in,
// as a notice's page does (openNoticePage), unless the app's window takes it
// now (windowTakesPlaces): the window then takes it as ever. The links that
// name the address they lead to open so: leafen://open?url=<address>, the
// way Leafen gives a person a link to open through the app
// (internal/app/person_links.go), leafen://<host>/<path>, and a server's
// address itself — each logged in as the account the app keeps on the
// server at that address, or as the address alone on a server the app
// keeps no account on. A page's leafen://page/<ID>, which names no server,
// is the window's page's to read, which knows the one it is on
// (web/src/lib/packagedLinks.ts packagedLinkTarget, which reads the others
// the same way for the window).

// linkOpensOnWeb opens a link the app was handed in the browser where the
// window doesn't take it now, and says whether it did.
func linkOpensOnWeb(link string) bool {
	address, ok := linkAddress(link)
	if !ok || windowTakesPlaces() {
		return false
	}
	if windowHasTabs {
		// Which server an address is on may wait for the app's own to answer.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), noticeOpenWait)
			defer cancel()
			openAsTab(profileServing(ctx, address), "", address.String())
		}()
		return true
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), noticeOpenWait)
		defer cancel()
		openPlaceOnWeb(ctx, profileServing(ctx, address), "", address.String())
	}()
	return true
}

// linkAddress is the web address a link leads to, where it names one.
func linkAddress(link string) (*url.URL, bool) {
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, false
	}
	switch parsed.Scheme {
	case "http", "https":
		return webAddress(parsed)
	case "leafen":
	default:
		return nil, false
	}
	host := parsed.Host
	switch {
	case host == "open":
		inner, err := url.Parse(parsed.Query().Get("url"))
		if err != nil {
			return nil, false
		}
		return webAddress(inner)
	case strings.ContainsAny(host, ".:") || host == "localhost":
		// A host of a server the app keeps an account on, at the scheme it
		// reaches it by; else https.
		scheme := "https"
		for _, profile := range menuBarSignIns.profiles() {
			if known, err := url.Parse(menuBarOrigin(profile)); err == nil && known.Host == host {
				scheme = known.Scheme
				break
			}
		}
		address := *parsed
		address.Scheme = scheme
		return webAddress(&address)
	}
	return nil, false
}

// webAddress is an http or https address with a host and no sign-in in it.
func webAddress(parsed *url.URL) (*url.URL, bool) {
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" {
		return nil, false
	}
	return parsed, true
}

// profileServing is the profile of the server at an address — the app's own
// at this computer's loopback address, once it answers (the app may have
// been started for the link), or a server the app keeps an account on —,
// "" for none.
func profileServing(ctx context.Context, address *url.URL) string {
	origin := originOf(address)
	if host := address.Hostname(); host == "localhost" || net.ParseIP(host).IsLoopback() {
		if ownServerOrigin(ctx) == origin {
			return localProfile
		}
		return ""
	}
	for _, profile := range menuBarSignIns.profiles() {
		if profile != localProfile && menuBarOrigin(profile) == origin {
			return profile
		}
	}
	return ""
}

// ownServerOrigin is the app's own server's address once it answers, within
// ctx; "" where it runs none.
func ownServerOrigin(ctx context.Context) string {
	desktopBackground.mu.Lock()
	local := desktopBackground.local
	desktopBackground.mu.Unlock()
	if local == nil {
		return ""
	}
	if ready, _, _, _ := local.current(); ready != nil {
		select {
		case <-ready:
		case <-ctx.Done():
			return ""
		}
	}
	return menuBarOrigin(localProfile)
}
