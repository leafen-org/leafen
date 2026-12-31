package app

import (
	"context"
	"net"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// Links between services (internal/servicelinks): a page's or a database's
// link put into the messenger, a drive file's, is read through one set the
// server keeps, which each holding service gives its provider to. The
// documents tell the set the addresses that are the server's own, whether
// an agent's connection is asked about what it does and what an installed
// app may do in each service as its person, and give the pages' provider
// (page_service_links.go); the program's entry gives the other services'.

// serviceLinksServer is the server the set's answers about the documents
// read, the last one made.
var serviceLinksServer atomic.Pointer[serviceLinksApp]

type serviceLinksApp struct{ app core.App }

// registerPagesServiceLinks gives the server's set the pages' provider, once
// however many servers the process makes.
var registerPagesServiceLinks = sync.OnceFunc(func() { servicelinks.Server().Register(pagesServiceLinks()) })

// serveServiceLinks has the server's set read this server.
func serveServiceLinks(app core.App) {
	serviceLinksServer.Store(&serviceLinksApp{app: app})
	registerPagesServiceLinks()
	set := servicelinks.Server()
	set.UseOrigins(func(context.Context) []string {
		origins := serverLinkOrigins()
		// And those the pages know a pasted link of theirs by (server_own_origins.go):
		// the ones its administrators' browsers opened it at among them, for a server
		// told no address — a container in a home network, one behind a proxy.
		if serving := serviceLinksServer.Load(); serving != nil {
			for origin := range serverOwnAddresses(serving.app) {
				origins = append(origins, origin)
			}
		}
		return origins
	})
	set.UseAsking(func(_ context.Context, identity account.Identity) (bool, error) {
		serving := serviceLinksServer.Load()
		if serving == nil || !identity.Key() {
			return true, nil
		}
		asks, _, err := mcpConnectionAsks(serving.app, identity.ConnectionID, "sharing")
		return asks, err
	})
	set.UseAppAccess(serviceLinksAppMay)
}

// serviceLinksAppMay is what an installed app acting as its person may do in
// a service, as the person let it (personAppConnection): what the server
// holds the app's own requests to that service to (callForPersonApp).
func serviceLinksAppMay(ctx context.Context, identity account.Identity, service string) (account.AppMay, error) {
	serving := serviceLinksServer.Load()
	if serving == nil {
		return "", errServiceLinksNotServing
	}
	_, access, found, err := personAppConnection(ctx, serving.app, identity.App.ID, identity.UserID)
	if err != nil || !found {
		return "", err
	}
	return access[service], nil
}

// serverLinkOrigins are the addresses a link someone copied names the server
// by: the one it hands out (its written address, the way out chosen in its
// settings), a running tunnel's, and those it listens at — this computer's
// own name for a server listening on it alone.
func serverLinkOrigins() []string {
	origins := []string{}
	add := func(address string) {
		if origin := webOrigin(address); origin != "" && !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	add(standingStartAddress())
	add(configuredServerAddress())
	add(chosenServerOrigin())
	add(runningTunnelOrigin())
	for _, origin := range listenOrigins() {
		add(origin)
		if parsed, err := url.Parse(origin); err == nil {
			if address := net.ParseIP(parsed.Hostname()); address != nil && address.IsLoopback() {
				add(parsed.Scheme + "://" + net.JoinHostPort("localhost", parsed.Port()))
			}
		}
	}
	return origins
}
