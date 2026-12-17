package app

import (
	"net/url"
	"strings"
)

// A published page's link to a page its visitor opens there names the page
// by its own ID, at the app's path, its query and anchor kept: the published
// page opens an app path there (richtextLinkHref), and a link may name its
// page as the server reads one (linkedPageID) — after its title as the API's
// url does, by the codec's UUID of a page made before pages had UUIDs, at
// leafen://page/ — which the published page could not open by the words of
// its address (2026-12-08: the API's url of a published sub-page led to
// "page not found" there).

// publicOpenPageLink is the span with its link at the page's own app path,
// or no change when the link already names it so.
func publicOpenPageLink(span map[string]any, pageID string) (map[string]any, bool) {
	link, _ := span["link"].(string)
	_, rest := linkedPageAddress(link)
	if end := strings.IndexAny(rest, "?#"); end >= 0 {
		rest = rest[end:]
	} else {
		rest = ""
	}
	address := pagePathPrefix + url.PathEscape(pageID) + rest
	if address == link {
		return nil, false
	}
	next := make(map[string]any, len(span))
	for key, value := range span {
		next[key] = value
	}
	next["link"] = address
	return next, true
}
