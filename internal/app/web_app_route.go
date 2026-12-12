package app

import (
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

// registerAppDocumentRoute serves a document address that has a route of its
// own — a share link's, a site's, a form's — at pattern and with a slash at
// its end alike, one address as the app reads it (appDocumentAddress): left
// to the app's page route, the address with the slash would be headed as the
// server, without its page's title and cover or its form's framing.
func registerAppDocumentRoute(event *core.ServeEvent, pattern string, serve func(*core.RequestEvent) error) {
	event.Router.GET(pattern, serve)
	event.Router.GET(pattern+"/{$}", serve)
}

// webBuildFilePath says whether a path names one of the web build's files
// rather than a page of the app: anything in its folders of files, or a
// file at its root (a name with an extension, as favicon.ico or sw.js).
func webBuildFilePath(path string) bool {
	name := strings.TrimPrefix(path, "/")
	for _, folder := range []string{"assets/", "fonts/", "covers/"} {
		if strings.HasPrefix(name, folder) {
			return true
		}
	}
	return name != "" && !strings.Contains(name, "/") && strings.Contains(strings.TrimPrefix(name, "."), ".")
}
