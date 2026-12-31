package platform

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/webscreens"
)

// An app's screen — the files under ui/ of its package — opens in a frame
// with no origin (platform-web), whose requests carry no sign-in. So each
// file's address carries a ticket the platform made for the person who opened
// the app: it names the app and the person until a day, sealed with the
// platform's own key, and each file asked for with it is held to whether the
// person may use the app now. A person an app isn't given to, or one not
// signed in, gets none of its files, nor hears that it is there.

// frameRules keep an app's pages in a sandbox with no origin, whatever opens
// them: the frame Leafen draws, or the address typed in a tab. Such a page
// reaches neither the server's storage nor its sign-in, and its scripts make
// no requests of their own: they talk to Leafen only through the frame's
// channel (platform-web). It holds no other page in a frame of its own but at
// the addresses opened to it for that (pageRules), and such a page is in the
// same sandbox, with no origin either; what it says to Leafen's pages goes
// unheard, as they hear the app's own frame alone. Where the frame may go is the page's around it,
// which keeps it to the app's own files. The pages around it are the
// server's own and, where the app stands in a page the phone app draws, the
// phone app's (framedBy).
var frameRules = "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; " +
	"connect-src 'none'; frame-src 'none'; form-action 'none'; base-uri 'none'; " + framedBy

// fileRules keep any other of an app's files, opened as a page of its own,
// from running anything: a drawing (SVG) may hold scripts, which would run
// without what Leafen puts first in an app's pages.
var fileRules = "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:; " + framedBy

// framedBy names every page that may be around an app's screen.
var framedBy = "frame-ancestors 'self' " + strings.Join(appframe.PackagedOrigins, " ")

// screenFilesRoute is where an app's screen reads its files, under its ticket.
const screenFilesRoute = "GET " + Prefix + "{slug}/_/ui/{ticket}/{file...}"

// FrameRoutes are the routes an app's screen, in its frame with no origin
// of its own, reads its files and the app's (file_passes.go) and opens its rooms at: a server that answers
// only its own pages (the desktop app's) answers its requests there, which
// say their origin is "null", and nowhere else (app.Service's FrameRoutes).
// The ticket in each address is what opens it.
var FrameRoutes = []string{screenFilesRoute, passedFilesRoute, roomSocketRoute}

// ticketLife is how long a ticket opens an app's files, at least.
const ticketLife = 7 * 24 * time.Hour

// noWebRTCFile is where Leafen's own script stands among an app's files,
// firstFile where the part of it stands that runs in an app that keeps its
// peer connections (realtime.webrtc). With keptFile a page reads what the
// browser kept of it, and with waitFile it waits for that (appframe.Kept);
// liveFile is in the pages of an app with rooms alone (appframe.Live), and
// narrowFile in those of one that asks to go out by itself (screen_ways.go).
const (
	noWebRTCFile = ".leafen/no-webrtc.js"
	firstFile    = ".leafen/first.js"
	keptFile     = ".leafen/kept.js"
	waitFile     = ".leafen/wait.js"
	liveFile     = ".leafen/live.js"
	narrowFile   = ".leafen/narrow.js"
)

// ownScript is Leafen's own script at a file's name, nil for the package's.
func ownScript(file string) []byte {
	switch file {
	case noWebRTCFile:
		return slices.Concat(screenClock(), appframe.NoWebRTC, inEveryScreen())
	case firstFile:
		return slices.Concat(screenClock(), inEveryScreen())
	case keptFile:
		return appframe.Handed
	case waitFile:
		return appframe.Wait
	case liveFile:
		return appframe.Live
	case narrowFile:
		return appframe.Narrow
	}
	return nil
}

// inEveryScreen is what of Leafen's own runs first in every page of an app's.
func inEveryScreen() []byte {
	return slices.Concat(appframe.Look, appframe.Language, appframe.Location, appframe.Presses, appframe.EscapeOut,
		appframe.FocusBeside, appframe.FocusOpened, appframe.Drawn)
}

// screenTypes are the types an app's files are served as, where a system's
// own list may say otherwise (Windows keeps one anything may change).
var screenTypes = map[string]string{".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8",
	".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".svg": "image/svg+xml", ".json": "application/json", ".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp",
	".woff2": "font/woff2", ".wasm": "application/wasm"}

// loadScreenKey reads the key the tickets are sealed with, making it once.
func (service *Service) loadScreenKey(ctx context.Context) error {
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return err
	}
	if _, err := service.db.ExecContext(ctx, `INSERT INTO secrets (name, value) VALUES ('screens', ?) ON CONFLICT (name) DO NOTHING`, fresh); err != nil {
		return err
	}
	return service.db.QueryRowContext(ctx, `SELECT value FROM secrets WHERE name = 'screens'`).Scan(&service.screenKey)
}

func (service *Service) seal(slug, userID, until string) string {
	sealed := hmac.New(sha256.New, service.screenKey)
	sealed.Write([]byte("leafen-app-screen-v1\n" + slug + "\n" + userID + "\n" + until))
	return base64.RawURLEncoding.EncodeToString(sealed.Sum(nil)[:18])
}

// ticket opens an app's files to a person: the same for a day, so a browser
// keeps the files.
func (service *Service) ticket(slug, userID string) string {
	until := strconv.FormatInt(appNow().UTC().Truncate(24*time.Hour).Add(ticketLife+24*time.Hour).Unix(), 36)
	return base64.RawURLEncoding.EncodeToString([]byte(userID)) + "." + until + "." + service.seal(slug, userID, until)
}

// screenAddress is the address a file under ui/ of an app's package opens at
// for a person.
func (service *Service) screenAddress(slug, userID, file string) string {
	return service.ticketFolder(slug, service.ticket(slug, userID)) + strings.TrimPrefix(file, "ui/")
}

func (service *Service) ticketFolder(slug, ticket string) string {
	return Prefix + slug + "/_/ui/" + ticket + "/"
}

// ticketPerson is whom a ticket was made for, false for one that isn't the
// platform's, is another app's, or is past its day.
func (service *Service) ticketPerson(slug, ticket string) (string, bool) {
	person, until, sealed := service.ticketFor(slug, ticket)
	return person, sealed && appNow().Unix() < until
}

// ticketFor is whom a ticket was made for and when it ends, sealed false for
// one that isn't the platform's or is another app's.
func (service *Service) ticketFor(slug, ticket string) (person string, until int64, sealed bool) {
	parts := strings.Split(ticket, ".")
	if len(parts) != 3 {
		return "", 0, false
	}
	named, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || !hmac.Equal([]byte(parts[2]), []byte(service.seal(slug, string(named), parts[1]))) {
		return "", 0, false
	}
	until, err = strconv.ParseInt(parts[1], 36, 64)
	return string(named), until, err == nil
}

// mayOpenFiles says whether a person gets an app's files: one who may use
// it, or the server's administrator, whose pages show its icon.
func (service *Service) mayOpenFiles(ctx context.Context, app *installed, userID string) bool {
	// A guest opens the screen of an app that takes guests while it lets it
	// (guests.go), one by the app's address while it is open by it (guest_visits.go).
	if userID == addressGuest {
		return service.opensByAddress(ctx, app)
	}
	if userID == embeddedGuest {
		return len(service.embedsOn(ctx, app)) > 0
	}
	if strings.HasPrefix(userID, "guest:") {
		return service.guestsOn(ctx, app)
	}
	if service.checks.MayAct != nil {
		if may, err := service.checks.MayAct(ctx, userID); err != nil || !may {
			return false
		}
	}
	if service.mayUse(ctx, app, userID) {
		return true
	}
	if service.checks.Administrator == nil {
		return false
	}
	admin, err := service.checks.Administrator(ctx, userID)
	return err == nil && admin
}

// screenSizes are the sizes of an app's files under ui/ that a browser keeps
// — all but its pages (uiFile) —, by their names there: what it has of one is
// measured against them (platform-web/src/whole.ts).
func (service *Service) screenSizes(ctx context.Context, slug string) (map[string]int64, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT path, length(content) FROM app_files WHERE slug = ?`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sizes := map[string]int64{}
	for rows.Next() {
		name, size := "", int64(0)
		if err := rows.Scan(&name, &size); err != nil {
			return nil, err
		}
		file, shown := strings.CutPrefix(name, "ui/")
		if shown && !isPage(screenType(name)) {
			sizes[file] = size
		}
	}
	return sizes, rows.Err()
}

// screenType is the type one of an app's files is served as.
func screenType(name string) string {
	if kind := screenTypes[strings.ToLower(path.Ext(name))]; kind != "" {
		return kind
	}
	if kind := mime.TypeByExtension(path.Ext(name)); kind != "" {
		return kind
	}
	return "application/octet-stream"
}

func isPage(kind string) bool { return strings.HasPrefix(kind, "text/html") }

// uiFile serves one of an app's files under ui/ to whom its ticket names.
func (service *Service) uiFile(response http.ResponseWriter, request *http.Request) {
	slug, ticket, file := request.PathValue("slug"), request.PathValue("ticket"), request.PathValue("file")
	person, ok := service.ticketPerson(slug, ticket)
	app, held := service.app(slug)
	name := "ui/" + file
	if !ok || !held || file == "" || path.Clean(name) != name || !service.mayOpenFiles(request.Context(), app, person) {
		http.NotFound(response, request)
		return
	}
	kind := screenType(name)
	page := isPage(kind)
	header := response.Header()
	header.Set("Content-Type", kind)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	// framedBy decides, not the server's X-Frame-Options, which can name no other origin.
	header.Del("X-Frame-Options")
	// The screen's page has no origin, so its modules and fonts come to it as
	// another's would; the address, which only its person has, is what opens them.
	webscreens.AnswerEveryOrigin(header)
	out := page && service.carriesOut(request.Context(), app, person) == nil
	webrtc := service.webrtcNow(request.Context(), app, out)
	rules := fileRules
	if page {
		rules = service.pageRules(request, app, ticket, out)
	}
	if person == embeddedGuest {
		rules = service.heldBySites(request.Context(), app, rules)
	}
	appframe.Hold(header, rules, page && webrtc)
	if own := ownScript(file); own != nil {
		// Leafen's own, never the package's file of that name.
		header.Set("Cache-Control", "no-cache")
		if file == waitFile {
			appframe.Rest(request)
		}
		_ = appframe.WriteBody(response, request, kind, name, own, appframe.KeptGzip("leafen "+file+string(screenClock()), own))
		return
	}
	// A browser that ended while it wrote a file down answers with the part it
	// had ever after, and asks here only whether the app is still the one it
	// had: a page, which nothing but its frame reads, is never kept, and the
	// rest is measured by the page around the frame (screenSizes).
	if page {
		header.Set("Cache-Control", "private, no-store")
	} else {
		header.Set("Cache-Control", "private, no-cache")
		header.Set("ETag", `"`+app.digest+`"`)
		if strings.Contains(request.Header.Get("If-None-Match"), app.digest) {
			response.WriteHeader(http.StatusNotModified)
			return
		}
	}
	content, found, err := service.file(request.Context(), slug, name)
	if err != nil {
		header.Del("ETag")
		refuse(response, http.StatusInternalServerError, "file_unread", "The app's file didn't read.")
		return
	}
	if !found {
		header.Del("ETag")
		http.NotFound(response, request)
		return
	}
	// Leafen's script takes peer connections away first, but from an app that declares them (realtime.webrtc).
	if page {
		first := noWebRTCFile
		if webrtc {
			first = firstFile
		}
		// What it asks for next is named in it, beside its first script (appframe.ModulesAhead).
		modules := appframe.ModulesAhead(app.digest, name, content, func(name string) ([]byte, error) {
			script, _, err := service.file(request.Context(), slug, name)
			return script, err
		})
		if app.manifest.Realtime != nil {
			content = appframe.WithFirstScript(content, service.ticketFolder(slug, ticket)+liveFile)
		}
		// Before that one, which holds on to the browser's WebSocket as it finds it.
		if app.whole.asksWays() {
			content = appframe.WithFirstScript(content, service.ticketFolder(slug, ticket)+narrowFile)
		}
		content = appframe.WithAhead(content, service.ticketFolder(slug, ticket), first, "", modules, appframe.Came, appframe.Kept)
		header.Set("Content-Security-Policy", app.screenPolicy(header.Get("Content-Security-Policy"), content))
	}
	// What gzip makes smaller goes so (Chrome keeps none of it, and asks for all of it at every opening); the rest as it
	// is, in parts too: Safari plays no sound or film it can't ask for in parts.
	if appframe.Compressible(kind, name) {
		_ = appframe.WriteBody(response, request, kind, name, content, appframe.GzipNow(content))
		return
	}
	appframe.WriteInParts(response, request, content)
}
