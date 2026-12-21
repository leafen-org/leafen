package app

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A link to one of the server's pages is often its whole address, pasted
// as it was copied: at a quick tunnel's address that changes at each start,
// at the app's 127.0.0.1, at a name the server was opened at. Kept as
// written, the link names the page
// as long as the server knows the address as its own: the app opens it at
// the address it has now (web/src/lib/pageLinks.ts, with
// linkedServerAddresses in its runtime settings), and an export links it to the page's file or at
// the server's address now (ownPageLinkPath) — not at the old address, which
// answered nothing once it changed or reached no one it was sent to
// (2026-12-02: a link at a quick tunnel's address before a restart opened
// Cloudflare's error, and an export sent out kept 127.0.0.1 links).

// pastServerAddresses are the quick tunnels' addresses the server came up at
// before and no longer has, kept a while (socket_earlier_origins.go).
// Nothing answers at them.
func pastServerAddresses(app core.App) []string {
	if app == nil {
		return nil
	}
	kept := earlierQuickAddressesOf(app)
	kept.mu.Lock()
	defer kept.mu.Unlock()
	addresses := []string{}
	for _, address := range kept.current(app, time.Now()) {
		if !sameAddress(address.Origin, runningTunnelOrigin()) {
			addresses = append(addresses, address.Origin)
		}
	}
	return addresses
}

// loopbackServerAddresses are this computer's own names for the server at
// its port, at which the app on the same computer opens it.
func loopbackServerAddresses() []string {
	port := serverOwnPortNumber.Load()
	if port <= 0 {
		return nil
	}
	addresses := []string{}
	for _, host := range []string{"127.0.0.1", "localhost", "::1"} {
		addresses = append(addresses, "http://"+net.JoinHostPort(host, strconv.FormatInt(port, 10)))
	}
	return addresses
}

// linkedServerAddresses are the addresses besides its own and those
// forwarding here that a link may name the server by, for the app to know a
// link at one as this server's (web/src/lib/pageLinks.ts): the quick
// tunnels' it had and this computer's own names at its port. A gone
// tunnel's name and 127.0.0.1 name no network of the person's.
func linkedServerAddresses(app core.App) []string {
	return append(pastServerAddresses(app), loopbackServerAddresses()...)
}

// serverOwnAddresses are the addresses the server is or was reached at, by
// the address rule (addressKey): its address now, the one its start settings
// give, its running tunnel's and its chosen way's, those forwarding here, the
// quick tunnels' it had, those its administrators' browsers opened it at, and
// this computer's own names at its port.
func serverOwnAddresses(app core.App) map[string]bool {
	own := map[string]bool{}
	add := func(origin string) {
		if key := addressKey(origin); key != "" && strings.Contains(key, "://") {
			own[key] = true
		}
	}
	add(configuredPublicOrigin())
	add(standingStartAddress())
	add(runningTunnelOrigin())
	for _, address := range append(earlierServerAddresses(), pastServerAddresses(app)...) {
		add(address)
	}
	if app == nil {
		return own
	}
	if settings, err := loadServerTunnelSettings(app); err == nil { // dropped read: one source of names less
		add(settings.Address)
		add(settings.TailscaleAddress)
	}
	opened := []string{}
	// dropped read: the addresses an administrator used are one source of names; unread, the others stand
	_ = app.DB().NewQuery(`SELECT [[origin]] FROM {{leafen_server_administrator_addresses}}`).Column(&opened)
	for _, origin := range opened {
		add(origin)
	}
	for _, address := range loopbackServerAddresses() {
		add(address)
	}
	return own
}

// ownPageLinkPath is a link's path in the app — /p/ID with its query and
// anchor, the root's form whichever the link has (pagesLinkAtRoot) — when it
// is a whole address of one of the server's pages at one of its addresses
// (own, by addressKey); "" for any other link.
func ownPageLinkPath(link string, own map[string]bool) string {
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" ||
		!own[addressKey(parsed.Scheme+"://"+parsed.Host)] || notionMarkdownPageLinkID(parsed.EscapedPath()) == "" ||
		!pagesPageAddress(parsed.EscapedPath()) {
		return ""
	}
	path := pagesLinkAtRoot(parsed.EscapedPath())
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	return path
}

// appPathHandedOut is a path in the app a text's link keeps as the server
// hands it out: one naming a page or a database here in the form the server
// makes its address in (pagesAddressOf), any other as written.
func appPathHandedOut(app core.App, link string) string {
	if id := notionMarkdownPageLinkID(link); id != "" {
		// dropped read: unread, it is handed out as written, which opens the same
		if here, err := pageLinkNamesHere(app, id); err == nil && here {
			return pagesAddressOf(pagesLinkAtRoot(link))
		}
	}
	return link
}

// ownHandedOutLink is the link a text kept for an address the server handed
// out of it: the page's path in the app whose link reads as that address
// (notionAPITextLink), as one at the app's address does. An agent writing
// back the address it read keeps the link it read, so it goes on naming the
// page at whatever address the server has next; "" for any other address,
// which a text keeps as written. The MCP's tools (mcp) read such a link as
// the app's own path, /pages/ID, but for one kept at the app's address
// (notionAppAddressLink), so a whole address an agent writes there of
// anything else is its own and stays as written: one of a database, which no
// page's link reads as, became the app's, and read back as a path beside the
// pages' whole addresses.
func ownHandedOutLink(app core.App, workspaceID, link string, mcp bool) string {
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" || !strings.HasPrefix(parsed.Path, PagesEntrancePath+"/") {
		return ""
	}
	kept := ownPageLinkPath(link, serverOwnAddresses(app))
	if kept == "" || mcp && !notionAppAddressLink(kept) ||
		notionAPITextLink(app, workspaceID, "", kept, parsed.Scheme+"://"+parsed.Host) != link {
		return ""
	}
	return kept
}
