//go:build !leafen_noapps

package platformmount

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// What `leafen app publish --listed` says last, once the list needs nothing
// more: how the version reaches Leafen's list of apps. Every version enters
// it through a pull request to apps.json in leafen-org/apps — never an
// issue, and never a release by itself: the first adds the app's line,
// which names the release to list in "tag", and each later one changes only
// that line's "tag". The line is written when the package's address is a
// release of a GitHub repository, which names both the repository and the
// tag; another address, such as the list's own copies on leafen.org, gets
// nothing more.

// releaseOf is the repository and tag of a GitHub release's download
// address, https://github.com/<owner>/<name>/releases/download/<tag>/<file>.
func releaseOf(address string) (repo, tag string, found bool) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "github.com" {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 6 || parts[2] != "releases" || parts[3] != "download" {
		return "", "", false
	}
	return parts[0] + "/" + parts[1], strings.Join(parts[4:len(parts)-1], "/"), true
}

// listLine prints the app's line for apps.json, in the list's order of
// keys, and the pull request it goes in.
func listLine(stdout io.Writer, entry map[string]any, packageURL string) {
	repo, tag, found := releaseOf(packageURL)
	if !found {
		return
	}
	text := func(value any) string {
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
	line := fmt.Sprintf(`{ "id": %s, "kind": "service-app", "repo": %s, "keyFingerprint": %s, "category": %s`,
		text(entry["id"]), text(repo), text(entry["keyFingerprint"]), text(entry["category"]))
	if entry["example"] == true {
		line += `, "example": true`
	}
	if minLeafen, given := entry["minLeafen"]; given {
		line += `, "minLeafen": ` + text(minLeafen)
	}
	line += `, "tag": ` + text(tag) + ` }`
	fmt.Fprintf(stdout, "for Leafen's list of apps: a pull request to apps.json in leafen-org/apps, not an issue; a first version adds this line:\n  %s\n", line)
	fmt.Fprintf(stdout, "a new version of an app listed already changes only its line's \"tag\", to %s: a release alone reaches no server, so the manifest's changes say all that changed since the version the list has\n", text(tag))
}
