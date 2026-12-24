package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/webscreens"
	platformweb "leafen.org/leafen/platform-web"
)

// maxActionInput bounds what a screen sends an action.
const maxActionInput = 1 << 20

// BuildFiles is the folder the platform's own screens are answered from.
const BuildFiles = ownPrefix + "web/"

// Routes makes the platform's handler, given the server's checks about a person.
func (service *Service) Routes(checks account.Checks) http.Handler {
	service.checks = checks
	if service.peopleFrom.directory != nil {
		// The drive and the messenger hand it these too, where they are on.
		service.peopleFrom.directory.UseAccounts(checks)
	}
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
	mux.HandleFunc("POST "+fromCatalogRoute+"/check", onlyLooks(service.checkFromCatalog))
	mux.HandleFunc("POST "+fromGitHubRoute, service.fromGitHub)
	mux.HandleFunc("GET "+mailStopPath+"{link}", service.mailStopPage)
	mux.HandleFunc("POST "+mailStopPath+"{link}", service.stopMails)
	mux.HandleFunc("GET "+ownPrefix+"guide", guide)
	mux.HandleFunc("GET "+ownPrefix+"sdk/{file...}", sdkFile)
	mux.HandleFunc("POST "+ownPrefix+"api/apps/check", onlyLooks(service.checkApp))
	mux.Handle("GET "+ownPrefix+"web/", screens)
	service.adminRoutes(mux)
	service.tryRoutes(mux, screens)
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
	mux.HandleFunc(passedFilesRoute, service.servePassed)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/files/save", service.savedFrom)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/files/keep", service.keepInDrive)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/uploads", service.startSend)
	mux.HandleFunc("PUT "+Prefix+"{slug}/_/uploads/{upload}", service.takeSend)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/uploads/{upload}", service.dropSend)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/allow", service.allow)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/allow", service.disallow)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/asks", service.listAsks)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/apps/ask", service.askForApp)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/use/ask", service.askForUse)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/explain", service.explainPart)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/doors/ask", service.askForDoor)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/apps/let", service.letAppHere)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/notices", service.switchNotices)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/schedules", service.switchSchedule)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/notices/seen", service.seeNotices)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/location", service.location)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/location", service.letLocation)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/asks/{ask}", service.answerAsk)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/people", service.pickPeople)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/link", service.placeAddress)
	service.outsidePageRoutes(mux)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/credentials", service.listCredentials)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/oauth", service.listOAuth)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/oauth/{key}", service.startOAuth)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/oauth/{key}", service.disconnectOAuth)
	mux.HandleFunc("GET "+oauthCallbackPath, service.oauthCallback)
	mux.HandleFunc("POST "+oauthCallbackPath, service.oauthCallback)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/hooks/{key}", service.receiveHook)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/rooms", service.listRooms)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/rooms/{room}", service.roomTicket)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guests", service.makeGuestLink)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guests/let", service.letGuestsHere)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guests/ask", service.askForGuests)
	mux.HandleFunc("DELETE "+Prefix+"{slug}/_/guests/{id}", service.revokeGuestLink)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/session", service.openGuestSession)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/visit", service.openByAddress)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/room", service.guestRoom)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/guest/rooms", service.guestRooms)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/guest/location", service.guestLocation)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/links", service.guestMakesLink)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/actions/{action}", service.guestAction)
	mux.HandleFunc(guestFilesRoute, service.guestFile)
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
		// A page outside that one of these leads to isn't told where from, whichever way it goes there (platform-web/src/pressedTab.ts).
		response.Header().Set("Referrer-Policy", "same-origin")
		page := request.Clone(request.Context())
		page.URL.Path = BuildFiles
		if strings.HasPrefix(request.PathValue("rest"), "_/place/") {
			places.ServeHTTP(response, page)
			return
		}
		screens.ServeHTTP(response, page)
	})
	return service.countedWhileServed(service.audited(mux))
}

// refuse answers an error in the platform's shape.
func refuse(response http.ResponseWriter, status int, code, message string) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(refusalBody(code, message))
}

// refuseAs answers a refusal made elsewhere.
func refuseAs(response http.ResponseWriter, refusal *account.AppRefusal) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(refusal.Status)
	_ = json.NewEncoder(response).Encode(refusal.Body)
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
	Unseen  int  `json:"unseen,omitempty"`
	Manages bool `json:"manages,omitempty"` // the app was passed on to the person (managers.go)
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
			Unseen: service.unseen(request.Context(), app, identity.UserID), Manages: service.managesHanded(request.Context(), app.manifest.ID, identity.UserID)})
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
	pack, err := service.readForHere(body)
	if err != nil {
		refuseAs(response, packageRefused("package_invalid", err))
		return pack, false
	}
	if err := service.installsHere(request.Context(), pack); err != nil {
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
	answer(response, service.packageAbout(request.Context(), pack, source{Kind: sourceFile}, service.language(request.Context(), identity.UserID)))
}

// packageAbout is what a package is, as its administrator reads it before
// they install it from a source: who made it, what this version changed, what
// it asks (askedBy, with the services it uses and the other apps' actions in
// full), and what is installed of it now — with the fields a window made
// before that list reads (asked_before.go).
func (service *Service) packageAbout(ctx context.Context, pack Package, from source, language string) map[string]any {
	manifest := pack.Manifest
	asks, boxes := service.askedBy(ctx, pack, from, language)
	next := service.askedOf(ctx, manifest, language, func(name string) []byte { return pack.Files[name] })
	about := map[string]any{"id": manifest.ID, "slug": manifest.Slug, "name": manifest.NameIn(language), "version": manifest.Version,
		"signedBy": pack.SignedBy, "devices": manifest.devices(), "license": manifest.License, "changes": nameIn(manifest.Changes, language), "description": nameIn(manifest.Description, language),
		"asks": asks, "boxes": boxes, "reads": manifest.readsOf(), "reviewed": from.Reviewed, "uses": service.usesOf(ctx, manifest, language),
		"unready": service.unready(ctx, pack, next), "toGive": service.newToGive(next)}
	maps.Copy(about, askedBefore(asks, manifest, language))
	// What it runs of other apps, and they of it, with what installing it lets (links.go).
	// dropped read: unread, the review says nothing of them, and the install lets none that can't be undone
	if links, err := service.linksReviewed(ctx, pack, language); err == nil && len(links) > 0 {
		about["links"] = links
	}
	// What the review asks of the guests it takes, the box as it opens (guest_lets.go).
	if line := service.guestsLineOf(ctx, pack, from, language); line != nil {
		about["guestLinks"] = line
	}
	if manifest.Developer != nil {
		about["developer"] = manifest.Developer.Name
	}
	if why := service.revocations(ctx).Revoked(pack.SignedBy, pack.Digest); why != "" {
		about["revoked"] = why
	}
	if app, held := service.app(manifest.Slug); held {
		was := map[string]any{"version": app.manifest.Version, "source": app.source, "change": service.changeOf(app, pack)}
		maps.Copy(was, service.installedBefore(ctx, app.manifest, language))
		about["installed"] = was
	} else if left, _, err := service.removedApp(ctx, manifest.Slug); err == nil {
		// Who may use it as it is installed, unless its review says otherwise: those who could before it was removed.
		if who, err := service.audienceViewed(ctx, left.audience); err == nil {
			about["who"] = who
		}
	}
	return about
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
	service.installReviewed(response, request, identity, pack, source{Kind: sourceFile}, map[string]any{})
}

// info is what the platform's frame needs to draw an app. Its digest is the
// package installed, as the screen's files carry it in their ETag: a screen
// left open reads it again and says when another was installed since
// (platform-web/src/newVersion.ts), the same version installed anew too.
func (service *Service) info(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	app, here := service.app(request.PathValue("slug"))
	switch {
	case !here:
		refuse(response, http.StatusNotFound, "app_not_found", "No app is installed here.")
		return
	case !service.mayUse(request.Context(), app, identity.UserID):
		service.refuseNotGiven(response, request, app, identity)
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
	location, err := service.locationOf(request.Context(), app, identity.UserID)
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
		"version": app.manifest.Version, "digest": app.digest, "screen": service.screenAddress(slug, identity.UserID, screen), "device": app.manifest.frameDevice(),
		"files":    map[string]any{"folder": service.screenAddress(slug, identity.UserID, ""), "sizes": sizes},
		"icon":     service.screenAddress(slug, identity.UserID, app.manifest.Icon),
		"manifest": service.manifestAddress(slug, identity.UserID),
		// What the person may do with its rooms, as the screen is told it (context.can; guest_visits.go).
		"can":     guestCan{Rooms: app.manifest.Realtime != nil, Invite: app.manifest.Guests != nil}.with(service.canFor(request.Context(), app, identity.UserID)),
		"actions": app.manifest.Actions, "uses": uses, "allowed": held.Covers(asking(uses)), "held": held, "out": service.outTold(request.Context(), app),
		"reviewed": app.source.Reviewed,
		// What they said of its asking where they are, null for one that doesn't (location.go).
		"location":  location,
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
	offered, given := app.manifest.agentAction(action)
	if !given && identity.SessionID == "" {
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
	// A person or a file an agent names is given the worker by its ID (agent_values.go).
	if identity.SessionID == "" {
		if input, err = service.agentInput(request.Context(), service.givingOf(request, app, identity, action, false), offered, input); err != nil {
			refusal, is := unmeantAs(err)
			if !is {
				refusal = &account.AppRefusal{Status: http.StatusInternalServerError, Body: refusalBody("people_unread", "The people of this server couldn't be read; try again.")}
			}
			refuseAs(response, refusal)
			return
		}
	}
	told, asks := map[string]any{"input": input}, &asksOfRun{}
	if from, given := seatOf(request); given {
		told["from"] = from
	}
	output, err := service.perform(request.Context(), performance{app: app, person: identity, action: action, by: byWhom(identity), told: told, made: request, asks: asks})
	needs := service.needed(request.Context(), app, identity, asks)
	if err != nil {
		status, code, message := actionRefusal(err)
		body := refusalBody(code, message)
		if len(needs) > 0 {
			body["needs"] = needs
		}
		refuseAs(response, &account.AppRefusal{Status: status, Body: body})
		return
	}
	service.used(request.Context(), app.manifest.Slug, identity.UserID)
	if !json.Valid(output) {
		output, _ = json.Marshal(string(output))
	}
	answered := map[string]any{"ok": true, "output": json.RawMessage(output), "asks": asks.all()}
	if len(needs) > 0 {
		answered["needs"] = needs
	}
	if identity.SessionID == "" {
		answered["output"], answered["note"] = service.forAgent(request, app, identity, output), agentOutputNote
	}
	answer(response, answered)
}
