package platform

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/appframe"
)

// Addresses an app's screen reaches itself (docs/platform-apps.md "Reaching
// outside"), as a page plugin's network.direct: an https address and what
// the screen loads from it — connect, img, font, media, frame. The
// administrator sees them before installing the app. While the server's
// "Apps connect only through this server" is on, no screen reaches any
// directly: the worker's relay goes instead, and each call is recorded.

type directEntry struct {
	URL   string   `json:"url"`
	Kinds []string `json:"kinds"`
}

// checkDirect holds network.direct to a page plugin's rules, in its words.
func (manifest Manifest) checkDirect() error {
	for _, direct := range manifest.Network.Direct {
		if appframe.CSPSource(direct.URL) == "" {
			return fmt.Errorf("network.direct %q must be an https address", direct.URL)
		}
		if len(direct.Kinds) == 0 {
			return fmt.Errorf("network.direct %q names what it is for", direct.URL)
		}
		for _, kind := range direct.Kinds {
			if !slices.Contains(appframe.DirectKinds, kind) {
				return fmt.Errorf("network.direct %q kind %q isn't one of %s", direct.URL, kind, strings.Join(appframe.DirectKinds, ", "))
			}
		}
	}
	return nil
}

// throughServer says the server keeps every app's outside calls to its
// relay, or shut them all (outside_closed.go); a server that can't say keeps them so.
func (service *Service) throughServer(ctx context.Context) bool {
	if service.outsideClosed(ctx) {
		return true
	}
	if service.checks.AppsThroughServer == nil {
		return true
	}
	strict, err := service.checks.AppsThroughServer(ctx)
	return err != nil || strict
}

// ownFileKinds are the files of an app's own its page loads, as frameRules
// lets it.
var ownFileKinds = []string{"script", "style", "img", "font", "media"}

// pageRules are an app's page's policy: frameRules, with the folder of the
// app's own files a ticket opens, named beside 'self' — which is none of them
// to a page with no origin in some browsers (appframe.FolderSource) —, and
// the addresses its screen reaches directly where the server lets it, and its
// person (out: carriesOut).
func (service *Service) pageRules(request *http.Request, app *installed, ticket string, out bool) string {
	return service.rulesFor(request, app.manifest, ticket, service.directNow(request.Context(), app, out))
}

// rulesFor is the policy of a page of an app's by its manifest, at a ticket's
// folder, whose screen reaches these addresses itself.
func (service *Service) rulesFor(request *http.Request, manifest Manifest, ticket string, outside []directEntry) string {
	direct := map[string][]string{}
	if service.checks.FrameOrigins != nil {
		origins, _ := service.checks.FrameOrigins(request)
		for _, origin := range origins {
			folder := appframe.FolderSource(origin, service.ticketFolder(manifest.Slug, ticket))
			if folder == "" {
				continue
			}
			for _, kind := range ownFileKinds {
				direct[kind] = append(direct[kind], folder)
			}
		}
	}
	// The rooms' sockets, for an app that has rooms (rooms.go), and the same
	// address asked by plain requests where a proxy stops them (appframe.Live).
	if manifest.Realtime != nil {
		if origin, err := service.origin(request); err == nil {
			socket := strings.Replace(strings.Replace(origin, "https://", "wss://", 1), "http://", "ws://", 1)
			direct["connect"] = append(direct["connect"], socket+RoomsPrefix, origin+RoomsPrefix)
		}
	}
	for _, entry := range outside {
		for _, kind := range entry.Kinds {
			direct[kind] = append(direct[kind], appframe.CSPSource(entry.URL))
		}
	}
	rules := frameRules
	if manifest.computes() {
		rules = openCompute(rules)
	}
	if len(direct) == 0 {
		return rules
	}
	directives := strings.Split(rules, "; ")
	for index, directive := range directives {
		name, sources, _ := strings.Cut(directive, " ")
		kind := strings.TrimSuffix(name, "-src")
		if added := direct[kind]; len(added) > 0 && kind != name {
			if sources == "'none'" {
				sources = ""
			}
			directives[index] = strings.TrimSpace(name + " " + sources + " " + strings.Join(added, " "))
		}
	}
	return strings.Join(directives, "; ")
}

// directReach is what the screen loads directly, as the review shows it.
func (manifest Manifest) directReach() []string {
	lines := []string{}
	if manifest.Network != nil {
		for _, entry := range manifest.Network.Direct {
			lines = append(lines, entry.URL+" ("+strings.Join(entry.Kinds, ", ")+")")
		}
	}
	return lines
}

// loginNames are the outside logins the app asks for, the app's own marked.
func (manifest Manifest) loginNames() []string {
	names := []string{}
	if manifest.Network != nil {
		for _, provider := range manifest.Network.OAuth {
			name := provider.Key
			if provider.ForApp() {
				name += " (app)"
			}
			names = append(names, name)
		}
	}
	return names
}
