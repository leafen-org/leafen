package appframe

import (
	"net/url"
	"regexp"
	"slices"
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

// plainHost is a host with its port as a policy can name it: a name or an
// address, nothing that would end a source or a directive.
var plainHost = regexp.MustCompile(`^([A-Za-z0-9._-]+|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?$`)

// plainFolder is a path to a folder, likewise.
var plainFolder = regexp.MustCompile(`^/([A-Za-z0-9._~-]+/)+$`)

// FolderSource is a folder at one of the server's addresses as a page's
// policy names it, "" for one a policy can't: a page with no origin of its
// own has no 'self' in every browser engine — WebKitGTK's matches none of the
// server's files —, so a page names where its files are.
func FolderSource(origin, folder string) string {
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil ||
		strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" || parsed.Fragment != "" ||
		!plainHost.MatchString(parsed.Host) || !plainFolder.MatchString(folder) {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host + folder
}

// DirectKinds are what a screen may reach an address directly for.
var DirectKinds = []string{"connect", "font", "frame", "img", "media"}

// DirectRules are what of a page's policy says where those come from, which a
// page that stands open takes beside the one it came with (Narrow). Of two
// policies it is the first, which names each kind of load
// (PolicyNamingFilesOnce).
func DirectRules(policy string) string {
	policy, _, _ = strings.Cut(policy, ", ")
	return strings.Join(slices.DeleteFunc(strings.Split(policy, "; "), func(rule string) bool {
		name, _, _ := strings.Cut(rule, " ")
		return !slices.Contains(DirectKinds, strings.TrimSuffix(name, "-src"))
	}), "; ")
}
