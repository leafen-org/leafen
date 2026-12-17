package app

import (
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/web"
)

// The server's pages installed as an app — added to a phone's home screen,
// installed from a computer's browser — go by the server's name, as its
// people read it (linkPreviewNaming.title: its administrators' name, or its
// alias in their language), under Leafen's icon: two servers added from one
// phone were two icons alike (2026-12-02). A server without a name of its
// own goes by the app's, Leafen Pages, as the phone apps name the pages. The
// web app's manifests (light and dark, web/public) are served with that
// name — their id stays the one every install was made with, so an app
// installed before takes the name and the pages' start as its browser reads
// the manifest again —, and the app's document tells Safari the same, which
// names a home screen icon by its own head.

var homeScreenManifests = []string{"/manifest.webmanifest", "/manifest-dark.webmanifest"}

func registerHomeScreenNameRoutes(event *core.ServeEvent) {
	for _, path := range homeScreenManifests {
		event.Router.GET(path, serveHomeScreenManifest)
	}
}

// pagesAppName is the installed pages' name where the server has none of
// its own.
const pagesAppName = "Leafen Pages"

// homeScreenNames are the manifest's short name — the server's name alone,
// which a home screen has room for — and its whole name, the server's and
// the app's.
func homeScreenNames(naming linkPreviewNaming) (short, whole string) {
	short = naming.title()
	if short == "" || short == "Leafen" || short == pagesAppName {
		return pagesAppName, pagesAppName
	}
	return short, short + " — " + pagesAppName
}

// serveHomeScreenManifest serves the build's manifest named for this server.
func serveHomeScreenManifest(event *core.RequestEvent) error {
	raw, err := fs.ReadFile(web.Dist(), strings.TrimPrefix(event.Request.URL.Path, "/"))
	if err != nil {
		return event.NotFoundError("", nil)
	}
	manifest := map[string]any{}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return event.Blob(http.StatusOK, "application/manifest+json", raw)
	}
	short, whole := homeScreenNames(loadLinkPreviewNaming(event.App, event.Request))
	manifest["short_name"], manifest["name"] = short, whole
	named, err := json.Marshal(manifest)
	if err != nil {
		return event.Blob(http.StatusOK, "application/manifest+json", raw)
	}
	// Read anew as the server is renamed.
	event.Response.Header().Set("Cache-Control", "no-cache")
	return event.Blob(http.StatusOK, "application/manifest+json", named)
}

// appDocumentWithHomeScreenName tells Safari the name a home screen icon of
// this server takes. An app's own page (/apps/<slug>, as the web app's router
// reads it) names no manifest of Leafen's: Safari keeps the first manifest a
// document names, and the app's page names its own once its screen knows the
// app and the person, or Leafen's where they have none of it
// (useAppHomeScreenManifest.ts) — added to an iPhone's home screen, an app's
// page that began with Leafen's put the server there (2026-12-09).
func appDocumentWithHomeScreenName(document string, naming linkPreviewNaming, path string) string {
	short, _ := homeScreenNames(naming)
	meta := `<meta name="apple-mobile-web-app-title" content="` + html.EscapeString(short) + `" />`
	document = strings.Replace(document, "</head>", "    "+meta+"\n  </head>", 1)
	if appPageDocumentPath.MatchString(path) {
		document = homeScreenManifestLink.ReplaceAllString(document, "")
	}
	return document
}

var (
	appPageDocumentPath    = regexp.MustCompile(`^/apps/[a-z0-9][a-z0-9-]{1,39}(?:/.*)?$`)
	homeScreenManifestLink = regexp.MustCompile(`\n?[ \t]*<link rel="manifest"[^>]*>`)
)
