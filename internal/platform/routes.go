package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/webscreens"
	platformweb "leafen.org/leafen/platform-web"
)

// maxActionInput bounds what a screen sends an action.
const maxActionInput = 1 << 20

// maxAppCalls is how many of one app's calls run at once; another waits for
// a place up to appCallWait, then is answered that the app is busy.
const (
	maxAppCalls = 2
	appCallWait = 10 * time.Second
)

// BuildFiles is the folder the platform's own screens are answered from.
const BuildFiles = ownPrefix + "web/"

// Routes makes the platform's handler, given the server's checks about a person.
func (service *Service) Routes(checks account.Checks) http.Handler {
	service.checks = checks
	// What runs at once follows the memory the server plans for (memory.go).
	service.plan(checks)
	service.startSchedules()
	screens := webscreens.Screens{Prefix: BuildFiles, Dist: platformweb.Dist(), Missing: platformweb.MissingBuildPage}
	// A place an app has in a page is framed by the phone app's page too; an
	// app's own page, where a person lets it act as them, by the server's alone.
	places := screens
	places.Framing = appframe.PackagedOrigins
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+ownPrefix+"api/cards", service.cards)
	mux.HandleFunc("GET "+ownPrefix+"api/pages", service.pagesApps)
	mux.HandleFunc("GET "+ownPrefix+"api/availability", service.availability)
	mux.HandleFunc("GET "+ownPrefix+"api/agent", service.agentApps)
	mux.HandleFunc("GET "+ownPrefix+"api/apps", service.listApps)
	mux.HandleFunc("POST "+ownPrefix+"api/apps", service.installApp)
	mux.HandleFunc("POST "+fromCatalogRoute, service.installFromCatalog)
	mux.HandleFunc("POST "+fromCatalogRoute+"/check", service.checkFromCatalog)
	mux.HandleFunc("POST "+fromGitHubRoute, service.fromGitHub)
	mux.HandleFunc("GET "+ownPrefix+"guide", guide)
	mux.HandleFunc("GET "+ownPrefix+"sdk/{file...}", sdkFile)
	mux.HandleFunc("POST "+ownPrefix+"api/apps/check", service.checkApp)
	mux.Handle("GET "+ownPrefix+"web/", screens)
	service.adminRoutes(mux)
	// The apps are administered in the server's one list of apps: the
	// platform's own page of them went there.
	mux.HandleFunc("GET "+ownPrefix+"admin/", func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, adminPage(""), http.StatusFound)
	})
	mux.HandleFunc("GET "+Prefix+"{slug}/"+manifestFile, service.homeScreenManifest)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/info", service.info)
	mux.HandleFunc(screenFilesRoute, service.uiFile)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/actions/{action}", service.action)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/files/{id}", service.personFile)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/allow", service.allow)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/allow", service.disallow)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/asks", service.listAsks)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/notices", service.switchNotices)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/schedules", service.switchSchedule)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/notices/seen", service.seeNotices)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/asks/{ask}", service.answerAsk)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/credentials", service.listCredentials)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/oauth", service.listOAuth)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/oauth/{key}", service.startOAuth)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/oauth/{key}", service.disconnectOAuth)
	mux.HandleFunc("GET "+oauthCallbackPath, service.oauthCallback)
	mux.HandleFunc("POST "+oauthCallbackPath, service.oauthCallback)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/hooks/{key}", service.receiveHook)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/rooms/{room}", service.roomTicket)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guests", service.makeGuestLink)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/guests/{id}", service.revokeGuestLink)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/session", service.openGuestSession)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/room", service.guestRoom)
	mux.HandleFunc(roomSocketRoute, service.serveRoom)
	for _, method := range outbound.EndpointMethods {
		if method != http.MethodHead {
			mux.HandleFunc(method+" "+EndpointsPrefix+"{slug}/{key}/{path...}", service.serveEndpoint)
		}
	}
	mux.HandleFunc("PUT "+Prefix+"{slug}/_/credentials/{key}", service.giveCredential)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/credentials/{key}", service.dropCredential)
	mux.HandleFunc("GET "+Prefix+"{slug}", func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, Prefix+request.PathValue("slug")+"/", http.StatusPermanentRedirect)
	})
	// Every other address of an app is its page: the platform's frame, which
	// draws the app's screen inside it, or says that no app is here or that
	// it isn't given to the person.
	mux.HandleFunc("GET "+Prefix+"{slug}/{rest...}", func(response http.ResponseWriter, request *http.Request) {
		if !slugPattern.MatchString(request.PathValue("slug")) {
			http.NotFound(response, request)
			return
		}
		page := request.Clone(request.Context())
		page.URL.Path = BuildFiles
		if strings.HasPrefix(request.PathValue("rest"), "_/place/") {
			places.ServeHTTP(response, page)
			return
		}
		screens.ServeHTTP(response, page)
	})
	return service.countedWhileServed(mux)
}

// refuse answers an error in the platform's shape.
func refuse(response http.ResponseWriter, status int, code, message string) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(refusalBody(code, message))
}

func refusalBody(code, message string) map[string]any {
	return map[string]any{"ok": false, "error": code, "message": message}
}

func answer(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(response).Encode(value)
}

// person is who a request is, when they may act; it answers the refusal
// itself otherwise.
func (service *Service) person(response http.ResponseWriter, request *http.Request) (account.Identity, bool) {
	identity, ok := account.FromRequest(request)
	if !ok {
		refuse(response, http.StatusUnauthorized, "unauthorized", "Log in to use this app.")
		return identity, false
	}
	if service.checks.MayAct != nil {
		if may, err := service.checks.MayAct(request.Context(), identity.UserID); err != nil || !may {
			refuse(response, http.StatusForbidden, "account_off", "This account can't use apps now.")
			return identity, false
		}
	}
	return identity, true
}

// administrator is the server's administrator making a request.
func (service *Service) administrator(response http.ResponseWriter, request *http.Request) (account.Identity, bool) {
	identity, ok := service.person(response, request)
	if !ok {
		return identity, false
	}
	if service.checks.Administrator == nil {
		refuse(response, http.StatusForbidden, "not_administrator", "Only the server's administrator installs apps.")
		return identity, false
	}
	if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
		refuse(response, http.StatusForbidden, "not_administrator", "Only the server's administrator installs apps.")
		return identity, false
	}
	return identity, true
}

// card is an app as the service chooser shows it. ID is the id its maker
// gave it, which the person's connection to it is kept by ("app:" and it).
type card struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	Path string `json:"path"`
	Icon string `json:"icon"`
	// Unseen is how many of the app's notices wait for the person (notices.go).
	Unseen int `json:"unseen,omitempty"`
}

// cards are the apps a person may open (openable), for the service
// chooser.
func (service *Service) cards(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	language := service.language(request.Context(), identity.UserID)
	cards := []card{}
	for _, app := range service.openable(request.Context(), identity.UserID) {
		slug := app.manifest.Slug
		cards = append(cards, card{ID: app.manifest.ID, Slug: slug, Name: app.manifest.NameIn(language), Path: Prefix + slug + "/", Icon: service.screenAddress(slug, identity.UserID, app.manifest.Icon),
			Unseen: service.unseen(request.Context(), app, identity.UserID)})
	}
	answer(response, map[string]any{"cards": cards})
}

// listApps answers the installed apps, for the administrator.
func (service *Service) listApps(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administrator(response, request); !ok {
		return
	}
	items := []map[string]any{}
	for _, app := range service.installedApps() {
		items = append(items, map[string]any{"slug": app.manifest.Slug, "id": app.manifest.ID, "version": app.manifest.Version,
			"name": app.manifest.Name, "digest": app.digest, "actions": app.manifest.Actions})
	}
	answer(response, map[string]any{"apps": items})
}

// administratorThemself is the server's administrator signed in on a screen
// of theirs, for what changes what apps may do: an agent's key, however
// much it may do in the documents, doesn't install an app or say who may use
// it — an agent misled by something it read would otherwise bring in the
// very code its person never saw. Reading stays open to it.
func (service *Service) administratorThemself(response http.ResponseWriter, request *http.Request) (account.Identity, bool) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return identity, false
	}
	// An agent's key changes the apps only with the administrator's yes to that very request (manage.go).
	if identity.SessionID == "" && !(identity.Key() && identity.AppYes) {
		refuse(response, http.StatusForbidden, "sign_in_needed",
			"What apps may do changes from the administrator's own screen ("+adminPage("")+"), or by their agent with their yes to each change.")
		return identity, false
	}
	return identity, true
}

// sentPackage reads the package an administrator sent, its zip the request's
// body, and checks that it could be installed here: a version comes from the
// maker of the version installed — a package signed by another key, or none,
// never replaces a signed app, nor takes the data a signed app left. It
// answers the refusal itself.
func (service *Service) sentPackage(response http.ResponseWriter, request *http.Request) (Package, bool) {
	body, err := io.ReadAll(io.LimitReader(request.Body, maxPackageBytes+1))
	if err != nil {
		refuse(response, http.StatusBadRequest, "package_unread", "The package didn't arrive whole.")
		return Package{}, false
	}
	pack, err := readPackage(body)
	if err != nil {
		refuse(response, http.StatusBadRequest, "package_invalid", err.Error())
		return pack, false
	}
	if err := service.follows(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return pack, false
	}
	return pack, true
}

// checkApp answers what a package is, installing nothing: what its
// administrator reads before they install it.
func (service *Service) checkApp(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	pack, ok := service.sentPackage(response, request)
	if !ok {
		return
	}
	answer(response, service.packageAbout(request.Context(), pack, service.language(request.Context(), identity.UserID)))
}

// packageAbout is what a package is, as its administrator reads it before
// they install it: what it uses and why, the devices it is made for, what
// this version changed, and what is installed of it now.
func (service *Service) packageAbout(ctx context.Context, pack Package, language string) map[string]any {
	manifest := pack.Manifest
	about := map[string]any{"slug": manifest.Slug, "name": manifest.NameIn(language), "version": manifest.Version,
		"signedBy": pack.SignedBy, "uses": service.usesOf(ctx, manifest, language), "notices": manifest.Notices,
		"agent": manifest.agentMay(language), "schedules": scheduleNames(manifest, language), "devices": manifest.devices(),
		"network": manifest.reach(), "sockets": manifest.socketReach(language), "credentials": manifest.credentialNames(language),
		"logins": manifest.loginNames(), "direct": manifest.directReach(), "webhooks": manifest.hookNames(language),
		"endpoints": manifest.endpointNames(language), "publicEndpoints": manifest.publicEndpointNames(language),
		"device": manifest.deviceAllowed(), "webrtc": manifest.keepsWebRTC(), "tables": manifest.tableKeys(), "events": manifest.eventKeys(),
		"license": manifest.License, "changes": nameIn(manifest.Changes, language)}
	// People with no account it lets into its rooms by a link, once the administrator lets it (guests.go).
	if manifest.Guests != nil {
		about["guests"] = manifest.Guests.MaxPerRoom
	}
	if manifest.Developer != nil {
		about["developer"] = manifest.Developer.Name
	}
	if why := service.revocations(ctx).Revoked(pack.SignedBy, pack.Digest); why != "" {
		about["revoked"] = why
	}
	if app, held := service.app(manifest.Slug); held {
		about["installed"] = map[string]any{"version": app.manifest.Version, "uses": service.usesOf(ctx, app.manifest, language),
			"source": app.source, "change": service.changeOf(app, pack), "network": app.manifest.reach()}
	}
	return about
}

// changeOf is what installing a package does to the app installed, as its
// review says it: "unchanged" for the very package installed, "update" to a
// later version, "downgrade" to an earlier one, "reinstall" for the same
// version of another package.
func (service *Service) changeOf(app *installed, pack Package) string {
	switch {
	case app.digest == pack.Digest:
		return "unchanged"
	case service.checks.VersionChange == nil:
		return "update"
	}
	return service.checks.VersionChange(app.manifest.Version, pack.Manifest.Version)
}

// installApp installs a package, or a new version of an app installed. One
// not signed is installed only when the administrator says they trust its
// maker (?trust=unsigned).
func (service *Service) installApp(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	pack, ok := service.sentPackage(response, request)
	if !ok {
		return
	}
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		refuse(response, http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
		return
	}
	if service.refusedRevoked(response, request.Context(), pack) {
		return
	}
	if err := service.install(request.Context(), pack, identity.UserID, source{Kind: sourceFile}); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	installed := map[string]any{"ok": true, "slug": pack.Manifest.Slug, "version": pack.Manifest.Version, "digest": pack.Digest,
		"signedBy": pack.SignedBy}
	// Letting people with no account in is the administrator's own press, never an agent's (adminGuests).
	if pack.Manifest.Guests != nil && !service.guestsOn(request.Context(), pack.Manifest.ID) {
		installed["guests"] = "off: the administrator lets it take guests themself, in Server admin › Apps"
	}
	answer(response, installed)
}

// refuseInstall says why a package isn't installed.
func refuseInstall(response http.ResponseWriter, pack Package, err error) {
	place := Prefix + pack.Manifest.Slug + "/"
	switch {
	case errors.Is(err, errOtherApp):
		refuse(response, http.StatusConflict, "slug_taken", "Another app is installed at "+place+".")
	case errors.Is(err, errOtherSlug):
		refuse(response, http.StatusConflict, "installed_elsewhere", "This app is installed already, under another slug.")
	case errors.Is(err, errKeptData):
		refuse(response, http.StatusConflict, "slug_kept", "Another app was removed from "+place+" and its data is still kept; "+
			"this app can take the address once that data is deleted.")
	case errors.Is(err, errOtherSigner):
		refuse(response, http.StatusConflict, "signer_changed",
			"Another key signed the version this one follows; it must be signed by the same one.")
	case errors.Is(err, errDataAhead):
		refuse(response, http.StatusConflict, "data_ahead", err.Error())
	default:
		refuse(response, http.StatusBadRequest, "install_failed", err.Error())
	}
}

// info is what the platform's frame needs to draw an app. Its digest is the
// package installed, as the screen's files carry it in their ETag: a screen
// left open reads it again and says when another was installed since
// (platform-web/src/newVersion.ts), the same version installed anew too.
func (service *Service) info(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	slug := app.manifest.Slug
	if !app.runs() {
		status, code, message := pausedRefusal(app)
		refuse(response, status, code, message)
		return
	}
	// A place of a page's draws the screen the app has for it.
	screen := app.manifest.Screen
	if place := request.URL.Query().Get("place"); place != "" {
		entry, found := app.manifest.entryOf(place)
		if !found {
			refuse(response, http.StatusNotFound, "place_not_found", "The app shows nothing here.")
			return
		}
		screen = entry
	}
	uses := service.usesOf(request.Context(), app.manifest, service.language(request.Context(), identity.UserID))
	held, err := service.allowed(request.Context(), app, identity.UserID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "app_unread", "What you let the app do couldn't be read.")
		return
	}
	// Its places in the person's organizations are made behind the answer (tables.go).
	service.placeOnOpen(app, identity.UserID)
	sizes, err := service.screenSizes(request.Context(), slug)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "app_unread", "The app's files couldn't be read.")
		return
	}
	answer(response, map[string]any{"slug": slug, "name": app.manifest.NameIn(service.language(request.Context(), identity.UserID)),
		"version": app.manifest.Version, "digest": app.digest, "screen": service.screenAddress(slug, identity.UserID, screen), "device": app.manifest.deviceAllowed(),
		"files":    map[string]any{"folder": service.screenAddress(slug, identity.UserID, ""), "sizes": sizes},
		"icon":     service.screenAddress(slug, identity.UserID, app.manifest.Icon),
		"manifest": service.manifestAddress(slug, identity.UserID),
		"actions":  app.manifest.Actions, "uses": uses, "allowed": held.Covers(asking(uses)), "held": held,
		"reviewed":  app.source.Reviewed,
		"notices":   map[string]bool{"sends": app.manifest.Notices, "on": !service.noticesOff(request.Context(), app, identity.UserID)},
		"schedules": service.schedulesOf(request.Context(), app, identity.UserID, service.language(request.Context(), identity.UserID))})
}

// action runs one of an app's actions as the person who asked: the app's
// worker gets the person and what the screen sent, and reaches only its own
// data.
func (service *Service) action(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if app.data == nil {
		refuse(response, http.StatusServiceUnavailable, "app_unavailable", "The app's data can't be used now; the server's administrator sees why.")
		return
	}
	action := request.PathValue("action")
	if !slices.Contains(app.manifest.Actions, action) {
		refuse(response, http.StatusNotFound, "action_not_found", "The app has no such action.")
		return
	}
	// An agent does what the app gives agents (agents.go); what it asks its
	// person first was asked before this.
	if _, given := app.manifest.agentAction(action); !given && identity.SessionID == "" {
		refuse(response, http.StatusForbidden, "not_for_agents", "Only the person does this, on the app's own page: the app gives it to no agent.")
		return
	}
	if onlyReads(request) && !app.manifest.actionReads(action) {
		refuse(response, http.StatusForbidden, "changes_something", "This action changes something: run it with "+Name+"-run-app.")
		return
	}
	input, err := actionInput(request.Body)
	switch {
	case errors.Is(err, errInputTooLarge):
		refuse(response, http.StatusRequestEntityTooLarge, "input_too_large", "What the screen sent is too large.")
		return
	case err != nil:
		refuse(response, http.StatusBadRequest, "input_invalid", "An action takes JSON.")
		return
	}
	told, asks := map[string]any{"input": input}, &asksOfRun{}
	if from, given := seatOf(request); given {
		told["from"] = from
	}
	output, err := service.perform(request.Context(), performance{app: app, person: identity, action: action, told: told, made: request, asks: asks})
	if err != nil {
		status, code, message := actionRefusal(err)
		refuse(response, status, code, message)
		return
	}
	service.used(request.Context(), app.manifest.Slug, identity.UserID)
	if !json.Valid(output) {
		output, _ = json.Marshal(string(output))
	}
	answered := map[string]any{"ok": true, "output": json.RawMessage(output), "asks": asks.all()}
	if identity.SessionID == "" {
		answered["note"] = agentOutputNote
	}
	answer(response, answered)
}
