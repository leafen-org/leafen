package platform

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	_ "golang.org/x/image/webp"
)

// An installed app as an app of its own on a computer or a phone — its own
// icon in the Dock, the taskbar or the home screen, its own window — through
// the browser's install, from its web app manifest at
// /a/<slug>/manifest.webmanifest: its id and scope the app's address, as the
// services' own manifests give theirs (the Leafen app's title bar reads them,
// web/src/lib/serviceWindow.ts). A browser reads a manifest and its icons
// without the person's sign-in, so the one the app's page names (info) carries
// the person's ticket (screens.go), which gives the app's name and icon to
// whom may use it; asked without one, the address answers the same id and
// scope for any app's address, whether an app is there or not, and names
// nothing.

// homeScreenColor is the ground an app's window opens on: Leafen's own
// manifest's (web/public/manifest.webmanifest), as the frame's page around
// the app's screen is.
const homeScreenColor = "#f9f8f7"

// homeScreenShortName is as long as a name under an icon is kept.
const homeScreenShortName = 12

// manifestFile is the manifest's name under an app's address.
const manifestFile = "manifest.webmanifest"

// manifestAddress is the manifest a person's page of an app names.
func (service *Service) manifestAddress(slug, userID string) string {
	return Prefix + slug + "/" + manifestFile + "?t=" + service.ticket(slug, userID)
}

// homeScreenManifest answers an app's web app manifest.
func (service *Service) homeScreenManifest(response http.ResponseWriter, request *http.Request) {
	slug := request.PathValue("slug")
	if !slugPattern.MatchString(slug) {
		http.NotFound(response, request)
		return
	}
	place := Prefix + slug + "/"
	manifest := map[string]any{"id": place, "scope": place, "start_url": place, "display": "standalone"}
	person, ticketed := service.ticketPerson(slug, request.URL.Query().Get("t"))
	app, held := service.app(slug)
	if ticketed && held && service.mayOpenFiles(request.Context(), app, person) {
		language := service.language(request.Context(), person)
		name := app.manifest.NameIn(language)
		short := name
		if utf8.RuneCountInString(short) > homeScreenShortName {
			short = string([]rune(short)[:homeScreenShortName])
		}
		manifest["name"], manifest["short_name"], manifest["lang"] = name, short, language
		if description := nameIn(app.manifest.Description, language); description != "" {
			manifest["description"] = description
		}
		manifest["theme_color"], manifest["background_color"] = homeScreenColor, homeScreenColor
		manifest["icons"] = []map[string]string{service.homeScreenIcon(request, app, person)}
	}
	body, err := json.Marshal(manifest)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "manifest_unmade", "The app's manifest wasn't made.")
		return
	}
	header := response.Header()
	header.Set("Content-Type", "application/manifest+json")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-cache")
	_, _ = response.Write(body)
}

// homeScreenIcon is the app's icon as its manifest lists it: at its ticketed
// address, by its type and size — a drawing (SVG) any size.
func (service *Service) homeScreenIcon(request *http.Request, app *installed, person string) map[string]string {
	file := app.manifest.Icon
	kind := screenTypes[strings.ToLower(path.Ext(file))]
	if kind == "" {
		kind = "image/png"
	}
	icon := map[string]string{"src": service.screenAddress(app.manifest.Slug, person, file), "type": kind, "sizes": "any", "purpose": "any"}
	if kind == "image/svg+xml" {
		return icon
	}
	// dropped read: an icon whose size didn't read is listed for any size
	if content, found, err := service.file(request.Context(), app.manifest.Slug, file); err == nil && found {
		if config, _, err := image.DecodeConfig(bytes.NewReader(content)); err == nil {
			icon["sizes"] = strconv.Itoa(config.Width) + "x" + strconv.Itoa(config.Height)
		}
	}
	return icon
}
