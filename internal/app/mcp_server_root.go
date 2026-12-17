package app

import (
	"net/http"
	"strings"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An MCP client given only the server's address — its host, as a phone
// agent's connector window takes it — reaches Leafen's own MCP endpoint
// there. A request at the root that is MCP's — a POST or a DELETE, or a GET
// that asks for an event stream and not a page — is served as nativeMCPPath
// is; without a key it is told where to sign in, the root's protected
// resource metadata naming the root, the address the client was given, as
// the resource. A sign-in for the root is one for that endpoint
// (mcpRequestedResource): the same login and the same consent, the token
// the endpoint's. A browser's GET of the root stays the app's page.

const mcpServerRootRoute = "/{$}"

// mcpServerRootHandler is the native endpoint's handler, for the root's GET
// the app's page route reads (web_app_route.go).
var mcpServerRootHandler atomic.Pointer[http.Handler]

func registerMCPServerRoot(event *core.ServeEvent, native http.Handler) {
	mcpServerRootHandler.Store(&native)
	serve := func(request *core.RequestEvent) error {
		return serveMCPRequest(request, native)
	}
	event.Router.POST(mcpServerRootRoute, serve).Bind(requestBodyLimit(mcpRequestBodyBytes(mcpToolSurfaceNative)))
	event.Router.DELETE(mcpServerRootRoute, serve)
	event.Router.GET(mcpProtectedResourceMetadataPath, serveMCPProtectedResourceMetadata)
	event.Router.OPTIONS(mcpProtectedResourceMetadataPath, serveMCPProtectedResourceMetadata)
}

// mcpServerRootPath says whether a request's path is the server's root.
func mcpServerRootPath(path string) bool { return path == "/" || path == "" }

// serveMCPServerRootEvents serves a GET of the root that asks for an MCP
// event stream and not a page, reporting whether it did.
func serveMCPServerRootEvents(request *core.RequestEvent) (bool, error) {
	if !mcpServerRootPath(request.Request.URL.Path) {
		return false, nil
	}
	accept := strings.ToLower(request.Request.Header.Get("Accept"))
	handler := mcpServerRootHandler.Load()
	if handler == nil || !strings.Contains(accept, "text/event-stream") || strings.Contains(accept, "text/html") {
		return false, nil
	}
	return true, serveMCPRequest(request, *handler)
}

// mcpRequestedResource is the resource an authorization, a code's exchange
// or a refresh names, the server's root — with or without its slash, at any
// of the server's addresses — read as its MCP endpoint there.
func mcpRequestedResource(request *http.Request, resource string) string {
	root := strings.TrimSuffix(strings.TrimSpace(resource), "/")
	if root == "" {
		return resource
	}
	origins := []string{runningTunnelOrigin(), chosenServerOrigin()}
	if origin, err := answeredAtOrigin(request); err == nil {
		origins = append(origins, origin)
	}
	for _, origin := range origins {
		if origin != "" && strings.EqualFold(root, origin) {
			return origin + nativeMCPPath
		}
	}
	return resource
}
