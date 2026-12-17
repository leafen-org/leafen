package appframe

import (
	"net/url"
	"strings"
)

// CSPSource is an address an app's manifest lists in network.direct as a
// page's policy names it: https only, a host that may start with "*.", and
// a path; "" for one that isn't such an address. Page plugins and apps on
// the app platform both open their screens' direct addresses by it.
func CSPSource(raw string) string {
	wildcard := strings.Contains(raw, "://*.")
	parsed, err := url.Parse(strings.Replace(raw, "://*.", "://", 1))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || strings.ContainsAny(raw, " ;,'\"") {
		return ""
	}
	host := parsed.Host
	if wildcard {
		host = "*." + host
	}
	return "https://" + host + parsed.EscapedPath()
}

// DirectKinds are what a screen may reach an address directly for.
var DirectKinds = []string{"connect", "font", "frame", "img", "media"}
