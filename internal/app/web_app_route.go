package app

import (
	"io/fs"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/web"
)

// webAppPath is the route the app's own pages and build files are served at.
const webAppPath = "/{path...}"

// registerWebAppRoute serves the app's own pages and its build files at every
// path no route before it answers (web_build_files.go serves the files).
func registerWebAppRoute(event *core.ServeEvent) {
	static := apis.Static(web.Dist(), true)
	buildFiles := apis.Static(web.Dist(), false)
	event.Router.GET(webAppPath, func(request *core.RequestEvent) error {
		// An API path no route answers is a missing API, not a page of the
		// app — as the organization module's paths are on the core alone.
		if strings.HasPrefix(request.Request.URL.Path, apiRoot+"/") {
			return apiError(request, http.StatusNotFound, errorCodeAPIRouteNotFound, "This server has no such API.")
		}
		// A path kept for the services beside the documents is never one of
		// their pages (service_routes.go).
		if keptForService(request.Request.URL.Path) {
			return answerNoService(request)
		}
		// A path in a folder only the server answers in is missing when no
		// route takes it, never a page of the app (serverOnlyPath).
		if serverOnlyPath(request.Request.URL.Path) {
			return apis.NewNotFoundError("", nil)
		}
		// An MCP client's event stream at the root (mcp_server_root.go).
		if served, err := serveMCPServerRootEvents(request); served {
			return err
		}
		setLeafenDocumentPolicy(request.Response.Header(), "")
		// A build file this build doesn't have — an older build's module a
		// tab still running it asks for — is missing, not a page of the
		// app, whose page in its place would leave the module unloaded.
		if webBuildFilePath(request.Request.URL.Path) {
			return serveWebBuildFile(request, buildFiles)
		}
		// Nothing of Leafen's is at the path: an installed app's short address
		// leads on to its public endpoint (root_names.go).
		if leadShortAddress(request) {
			return nil
		}
		// The app's page names this build's modules: a browser asks again
		// before using a copy it kept, which an older build's would name
		// modules this server no longer has (2026-11-05: a tab Chrome put
		// away and opened after a new build stayed blank). Asked again, it
		// is sent whole, never "not modified" by its file's time: a server
		// that gives its page one (a development build reading the web
		// build from disk; an embedded build gives none) answered so a
		// browser holding a newer build's page once it went back to an
		// older build, and the newer page's modules were asked for in vain
		// (2026-11-18).
		request.Response.Header().Set("Cache-Control", "no-cache")
		request.Request.Header.Del("If-Modified-Since")
		// The app's own document is headed with its link preview (link_preview_page.go).
		if appDocumentPath(request.Request.URL.Path) {
			return serveAppDocument(request)
		}
		return static(request)
	})
}

// answerNoService answers a request to a path kept for the services beside
// the documents with no service there, or one that is off: the server has
// nothing to answer, as for a path no route takes. Opened in a browser — a
// link to a file or a message of a service turned off since, kept in a page, a
// mail or a bookmark — it is answered by the app saying so (ServiceNotHere),
// with 404; a program's call — of its API, WebDAV — and what a page asks for
// stay simply missing.
func answerNoService(request *core.RequestEvent) error {
	reads := request.Request.Method == http.MethodGet || request.Request.Method == http.MethodHead
	if reads && webDocumentRequest(request.Request) {
		setLeafenDocumentPolicy(request.Response.Header(), "")
		return serveAppDocumentAs(request, http.StatusNotFound)
	}
	return apis.NewNotFoundError("", nil)
}

// registerAppDocumentRoute serves a document address that has a route of its
// own — a share link's, a site's, a form's — at pattern and with a slash at
// its end alike, one address as the app reads it (appDocumentAddress): left
// to the app's page route, the address with the slash would be headed as the
// server, without its page's title and cover or its form's framing.
func registerAppDocumentRoute(event *core.ServeEvent, pattern string, serve func(*core.RequestEvent) error) {
	event.Router.GET(pattern, serve)
	event.Router.GET(pattern+"/{$}", serve)
}

// serverOnlyFolders are the folders of addresses only the server answers in
// — a git client's (this server runs no git center, so nothing answers
// there), the frames installed apps and uploaded HTML run in, the addresses
// of what came in shut (held_things_addresses.go), an app's endpoints a
// program calls, the OAuth endpoints an agent's client calls,
// the discovery documents a client reads under /.well-known — none of them a
// page of the app: a client or a frame asking there for something the
// server lacks took the app's page, a 200 HTML document, for its answer
// rather than the 404 that says there is none. The app's service worker
// leaves the same folders to the server (web/public/sw.js
// SERVER_PAGE_PREFIXES; scripts/check-web-app-boundaries.mjs keeps the two
// lists one).
var serverOnlyFolders = []string{"/git", "/apps-frame", "/html-frame", "/held", "/app-endpoints", "/oauth", "/.well-known"}

// serverOnlyPath says whether a path is one of serverOnlyFolders or in one.
func serverOnlyPath(path string) bool {
	for _, folder := range serverOnlyFolders {
		if path == folder || strings.HasPrefix(path, folder+"/") {
			return true
		}
	}
	return false
}

// webBuildFilePath says whether a path names one of the web build's files
// rather than a page of the app: anything in one of the build's own folders
// (its modules, fonts, covers, icons — whichever it has), or a file at its
// root (a name with an extension, as favicon.ico or sw.js). The folders are
// the build's, not a list kept beside it: a list once left out the icons'
// folder, and a missing icon came back as the app's page with 200.
func webBuildFilePath(path string) bool {
	name := strings.TrimPrefix(path, "/")
	if folder, _, inFolder := strings.Cut(name, "/"); inFolder {
		if folder == "" || folder == "." || !fs.ValidPath(folder) {
			return false
		}
		info, err := fs.Stat(web.Dist(), folder)
		return err == nil && info.IsDir()
	}
	return name != "" && strings.Contains(strings.TrimPrefix(name, "."), ".")
}
