package app

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The names right under the server's address, /<name>, are Leafen's: its
// screens, its routes and the services' own paths are there. An installed
// app's public endpoint may be given one of the rest as a short address
// (internal/platform/endpoint_short.go), which this server only leads on from,
// to the endpoint's own address. This file decides the two sides of it: which
// names no app is given (rootNameHeld), and that a short address is read last
// of all, after every route, screen and file of Leafen's (leadShortAddress).
//
// Leafen's always wins. A name a later release puts a route, a screen or a
// held word at is Leafen's from that release: the short address an app had
// there ends, its endpoint opens on at its own address, and the administrator
// is told to choose another where the endpoint was opened.

// screenRootNames are the words the documents' and the sign-in's screens draw
// something at. scripts/check-web-app-boundaries.mjs reads the screens and
// fails where they open at a word that isn't here.
var screenRootNames = []string{"account", "admin", "app-guest", "apps", "auth", "connect", "database", "developers", "device", "form",
	"home", "join", "library", "login", "my-tasks", "p", "pages", "people", "reset-password", "server", "settings", "setup", "share",
	"sign-out-request", "signup", "site", "take", "trash", "verify-email", "view", "workspace"}

// heldRootNames are words no app is given though nothing may answer there yet:
// what Leafen's own parts are called, and what a later one is likely to be.
// A word added here is held from that release on, as a route's is.
var heldRootNames = []string{"about", "accounts", "ai", "api", "app", "archive", "assets", "billing", "blog", "calendar", "chat", "contact",
	"contacts", "console", "crm", "dashboard", "databases", "docs", "document", "documents", "download", "downloads", "drive", "error", "explore",
	"feed", "file", "files", "forms", "graphql", "health", "help", "inbox", "index", "install", "invite", "invites", "legal", "license", "link",
	"links", "mail", "mcp", "me", "meet", "messenger", "metrics", "new", "notifications", "office", "official", "open", "organization",
	"organizations", "page", "ping", "plugins", "policy", "privacy", "private", "profile", "public", "register", "root", "rpc", "search",
	"security", "service", "services", "shared", "sheets", "sites", "slides", "sso", "start", "static", "status", "store", "support", "system",
	"team", "teams", "templates", "terms", "update", "updates", "upgrade", "user", "users", "v1", "v2", "v3", "verify", "wails", "webhooks",
	"welcome", "wiki", "workspaces", "leafen-local"}

// leafenSoundingNames are words that say Leafen itself is asking something of
// whoever opens the address: no name has one, alone, between hyphens or spelt
// with hyphens in it.
var leafenSoundingNames = []string{"leafen", "login", "logon", "logout", "signin", "signup", "signout", "admin", "admins", "administrator",
	"password", "passkey", "oauth", "auth"}

// lookalikeLetters are the digits read as the letters they are taken for.
var lookalikeLetters = []*strings.Replacer{
	strings.NewReplacer("0", "o", "1", "l", "3", "e", "4", "a", "5", "s", "7", "t", "vv", "w", "rn", "m"),
	strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "vv", "w", "rn", "m"),
}

// soundsLikeLeafen says whether a name reads as Leafen's own asking someone to
// log in, or for a password: one of leafenSoundingNames as a word of it, as
// words of it joined, or — for those no other word holds — anywhere in it.
func soundsLikeLeafen(name string) bool {
	for _, spelt := range append([]*strings.Replacer{strings.NewReplacer()}, lookalikeLetters...) {
		words := strings.Split(spelt.Replace(name), "-")
		for from := range words {
			for to := from + 1; to <= len(words); to++ {
				if slices.Contains(leafenSoundingNames, strings.Join(words[from:to], "")) {
					return true
				}
			}
		}
		whole := strings.Join(words, "")
		if strings.HasPrefix(whole, "admin") || strings.HasSuffix(whole, "admin") ||
			slices.ContainsFunc([]string{"leafen", "login", "password", "passkey"}, func(word string) bool { return strings.Contains(whole, word) }) {
			return true
		}
	}
	return false
}

// rootNameHeld says whether a name right under the server's address is
// Leafen's: a word held above, a path kept for the services, a folder of the
// build's or one the server alone answers in, or one a route answers at.
func rootNameHeld(app core.App, name string) bool {
	path := "/" + name
	return slices.Contains(screenRootNames, name) || slices.Contains(heldRootNames, name) || soundsLikeLeafen(name) ||
		keptForService(path) || serverOnlyPath(path) || webBuildFilePath(path) || webBuildFilePath(path+"/x") ||
		slices.ContainsFunc(servicePrefixes, func(prefix string) bool { return strings.HasPrefix(prefix, path+"/") }) || routedAtRoot(app, name)
}

// rootRoutesStoreKey keeps the server's routes for routedAtRoot.
const rootRoutesStoreKey = "leafenRootRoutes"

// keepRootRoutes has the names the server's routes answer at read from the
// routes themselves, once they are all built: a route added later holds its
// name with nothing written here.
func keepRootRoutes(event *core.ServeEvent) {
	if event.Server == nil {
		return
	}
	if routes, built := event.Server.Handler.(*http.ServeMux); built {
		event.App.Store().Set(rootRoutesStoreKey, routes)
	}
}

// routedAtRoot says whether a route of the server's, other than the app's page
// at every path (registerWebAppRoute) and the framework's answer for what
// nothing takes, answers at a name right under the server's address.
func routedAtRoot(app core.App, name string) bool {
	routes, _ := app.Store().Get(rootRoutesStoreKey).(*http.ServeMux)
	if routes == nil {
		return false
	}
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, "PROPFIND"} {
		for _, path := range []string{"/" + name, "/" + name + "/", "/" + name + "/x"} {
			request, err := http.NewRequestWithContext(context.Background(), method, path, http.NoBody)
			if err != nil {
				return true
			}
			_, pattern := routes.Handler(request)
			_, at, _ := strings.Cut(pattern, " ")
			if pattern != "" && pattern != "/" && at != webAppPath && at != "/" {
				return true
			}
		}
	}
	return false
}

// leadShortAddress leads a browser on from an app's short address to its
// public endpoint's own, with what follows the name and what is asked kept,
// and says whether it did. Never kept by the browser (no-store): the address
// ends the moment the administrator shuts the endpoint. The rest of the path
// is only ever a path under the endpoint's own address.
func leadShortAddress(event *core.RequestEvent) bool {
	name, rest, below := strings.Cut(strings.TrimPrefix(event.Request.URL.EscapedPath(), "/"), "/")
	// A television's keys may write it in capitals.
	if name = strings.ToLower(name); name == "" {
		return false
	}
	for _, service := range servicesOn() {
		if service.ShortAddress == nil {
			continue
		}
		to := service.ShortAddress(event.Request.Context(), name)
		if to == "" || rootNameHeld(event.App, name) {
			continue
		}
		if below {
			to += rest
		}
		if event.Request.URL.RawQuery != "" {
			to += "?" + event.Request.URL.RawQuery
		}
		event.Response.Header().Set("Cache-Control", "no-store")
		http.Redirect(event.Response, event.Request, to, http.StatusFound)
		return true
	}
	return false
}
