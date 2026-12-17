package app

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages' Notion-compatible doors are under the pages' own address, /pages,
// so that what programs reach of an app of the server sits under that app's
// name: /pages/v1/… is the Notion-compatible API at /v1/…, /pages/admin/v1/…
// its administration API at /admin/v1/…, /pages/mcp the Notion-compatible
// MCP at /mcp, and /.well-known/oauth-protected-resource/pages/mcp that MCP's
// protected resource metadata — the same routes, the same tokens and keys,
// the same limits and answers. The root addresses stay as they were, earlier
// addresses that go on working for every program already set up with them.
// The pages' web entrance is /pages itself (PagesEntrancePath); the rest of
// the pages' addresses under it — a page's, Home's, a site's — are read in
// front of the routes the same way (pages_address_space.go), and their
// words are none of the doors'.
const (
	pagesNotionAPIRoot      = "/pages/v1"
	pagesNotionAdminAPIRoot = "/pages/admin/v1"
	pagesMCPPath            = "/pages/mcp"
	pagesMCPMetadataPath    = "/.well-known/oauth-protected-resource/pages/mcp"
)

// pagesDoorKey keeps, on a request that came in at one of the pages' doors,
// the door it came in at.
type pagesDoorKey struct{}

// pagesDoorAt is the door an escaped path is at, written as the door is, and
// the root's address it stands for in its place; "" for a path at none.
func pagesDoorAt(escaped string) (door, root string) {
	switch {
	case escaped == pagesMCPPath:
		return pagesMCPPath, mcpRoutePath
	case escaped == pagesMCPMetadataPath:
		return pagesMCPMetadataPath, mcpProtectedResourceMetadataPath + mcpRoutePath
	case escaped == pagesNotionAPIRoot || strings.HasPrefix(escaped, pagesNotionAPIRoot+"/"):
		return pagesNotionAPIRoot, notionAPIRoot
	case escaped == pagesNotionAdminAPIRoot || strings.HasPrefix(escaped, pagesNotionAdminAPIRoot+"/"):
		return pagesNotionAdminAPIRoot, notionAdminAPIRoot
	}
	return "", ""
}

// atPagesDoorRoot is an address at one of the pages' doors as the root's, and
// the door; another of the pages' addresses under /pages/ as the root's it
// stands for (pagesAddressPrefix), and ""; any other as it is, and "". The
// door's letters and those of the pages' prefixes are never escaped, so the
// path starts with them as its escaped form does.
func atPagesDoorRoot(address url.URL) (url.URL, string) {
	escaped := address.EscapedPath()
	door, root := pagesDoorAt(escaped)
	from := door
	if door == "" {
		if from, root = pagesAddressPrefix(escaped); from == "" {
			return address, ""
		}
	}
	if address.RawPath != "" {
		address.RawPath = root + strings.TrimPrefix(escaped, from)
	}
	address.Path = root + strings.TrimPrefix(address.Path, from)
	return address, door
}

// servePagesCompatibilityDoors puts the pages' doors in front of the server's
// routes once they are built: a request at a door is read as one at the root's
// address before any route or middleware sees it — what decides by the path
// (the request limits, a moved or read-only server's refusals, an earlier
// address's forwarding) decides alike at both — and the door is kept for what
// is said back about the address: the MCP's resource and where its metadata is
// (mcpEndpointResource).
func servePagesCompatibilityDoors(event *core.ServeEvent) {
	// A serve with no server of its own — one that serves its routes itself — has no front to put them at.
	if event.Server == nil || event.Server.Handler == nil {
		return
	}
	routes := event.Server.Handler
	event.Server.Handler = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		routes.ServeHTTP(response, requestAtPagesDoorRoot(request))
	})
}

// requestAtPagesDoorRoot is a request at one of the pages' doors as one at the
// root's address, its door kept, and one at another of the pages' addresses
// under /pages/ as one at the root's it stands for; any other as it came.
// What meets a request before the server's routes do and decides by its path
// reads it so too (an earlier address's way in, forwardServedInPlace).
func requestAtPagesDoorRoot(request *http.Request) *http.Request {
	if request.URL == nil {
		return request
	}
	address, door := atPagesDoorRoot(*request.URL)
	if address.Path == request.URL.Path && address.RawPath == request.URL.RawPath {
		return request
	}
	at := request.Context()
	if door != "" {
		at = context.WithValue(at, pagesDoorKey{}, door)
	}
	request = request.WithContext(at)
	request.URL = &address
	return request
}

// atPagesMCPDoor says whether a request came in at the pages' door to the
// Notion-compatible MCP or to its metadata.
func atPagesMCPDoor(request *http.Request) bool {
	door, _ := request.Context().Value(pagesDoorKey{}).(string)
	return door == pagesMCPPath || door == pagesMCPMetadataPath
}

// pagesDoorResourceAtRoot is an address at one of the pages' doors as the
// root's address it stands for — a token granted for either is one for both —
// and any other as it is.
func pagesDoorResourceAtRoot(resource string) string {
	parsed, err := url.Parse(resource)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return resource
	}
	if address, door := atPagesDoorRoot(*parsed); door != "" && door != pagesMCPMetadataPath {
		return address.String()
	}
	return resource
}
