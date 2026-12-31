package platform

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// The platform's administration, for the server's administrator: the apps
// installed, what each uses of the server's services as the people who let
// it, who may use it, removing one and deleting the data it left
// (remove.go), and the record of calls (call_record.go). Its screen is the
// server's one list of apps, beside the page plugins (adminPage).

// adminPage is where the server's administrator manages the installed apps,
// at an app's line where slug names one.
func adminPage(slug string) string {
	page := "/server/apps?part=installed"
	if slug != "" {
		page += "&app=" + url.QueryEscape(slug)
	}
	return page
}

// appView is an app as the administration shows it.
type appView struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Version string `json:"version"`
	// Languages are those it speaks, none for one that says none of itself.
	Languages []string `json:"languages,omitempty"`
	// Icon is the address of an installed app's icon, for the administrator.
	Icon string `json:"icon,omitempty"`
	// Developer and SignedBy say who made an installed app and the key its
	// package is signed by ("" for one its administrator trusted unsigned).
	// DeveloperClaimed says that it reads as Leafen's while Leafen didn't review the app (sources.go).
	Developer        string `json:"developer,omitempty"`
	DeveloperClaimed bool   `json:"developerClaimed,omitempty"`
	SignedBy         string `json:"signedBy,omitempty"`
	// Who is who may use an installed app (audience_set.go). Audience and
	// Guests say it to a window from before people were chosen: the company's
	// groups whose people may, none for every account.
	Who      *audienceView `json:"who,omitempty"`
	Audience []string      `json:"audience,omitempty"`
	Guests   bool          `json:"guests,omitempty"`
	// InPages says it shows in Leafen's pages, where each organization may
	// turn it off in its own (pages.go).
	InPages bool `json:"inPages,omitempty"`
	// Problem says why an installed app's data can't be used now, "" while it can.
	Problem string `json:"problem,omitempty"`
	// DataAhead says that is as its data is a later version's, which opens it once installed again.
	DataAhead bool `json:"dataAhead,omitempty"`
	// Paused says why an installed app doesn't run now, "" while it does
	// (pause.go), and Revoked why a trusted catalog revoked it (revoked.go).
	Paused  string `json:"paused,omitempty"`
	Revoked string `json:"revoked,omitempty"`
	// Uses are the services it asks each person to let it use.
	Uses []use `json:"uses"`
	// Links are the actions it runs of other apps and they of it, each as it stands (links.go).
	Links []linkView `json:"links,omitempty"`
	// Schedules are what it does at set times, and Failed its last run that failed in a day.
	Schedules []string `json:"schedules,omitempty"`
	// WorkHeld says that what it does at set times, keeps running or was called for waits for the administrator (work_held.go).
	WorkHeld bool       `json:"workHeld,omitempty"`
	Failed   *failedRun `json:"failed,omitempty"`
	// Trouble is, by schedule, what was skipped or failed in the last day.
	Trouble []scheduleTrouble `json:"trouble,omitempty"`
	// LongRunWaits is, while the action it keeps running waits for its turn, how many the server keeps going at once (long_turns.go).
	LongRunWaits int `json:"longRunWaits,omitempty"`
	// Agent is what it lets a person's agent change, nil for an app that
	// gives agents nothing.
	Agent *agentMay `json:"agent,omitempty"`
	// Notices says it sends them notices.
	Notices bool `json:"notices,omitempty"`
	// Network are the outside addresses it reaches through Leafen, with the
	// secrets each carries as set (network.go).
	Network []relayView `json:"network,omitempty"`
	// Sockets are the TCP and TLS addresses it opens, Settings the
	// addresses the administrator sets for them, and Credentials whether
	// people may give it theirs (connections.go).
	Sockets     []reachView      `json:"sockets,omitempty"`
	Settings    []settingView    `json:"settings,omitempty"`
	Credentials *credentialsView `json:"credentials,omitempty"`
	// Web says it reads any public address, WebHTTP that it reads those of http
	// too, and OutsidePages where its screen opens new tabs, "*" for anywhere
	// (outside_doors.go).
	Web          bool     `json:"web,omitempty"`
	WebHTTP      bool     `json:"webHttp,omitempty"`
	OutsidePages []string `json:"outsidePages,omitempty"`
	// Accounts are its own at a mail server, which the administrator gives (app_accounts.go).
	Accounts []accountView `json:"accounts,omitempty"`
	// Logins are its outside logins (oauth.go), and Hooks the webhooks it takes (hooks.go).
	Logins *loginsView `json:"logins,omitempty"`
	Hooks  []hookView  `json:"hooks,omitempty"`
	// HookAddresses are the webhooks of other services people gave it to send to (hook_addresses.go).
	HookAddresses *hooksOverview `json:"hookAddresses,omitempty"`
	// Events are the changes in its places it hears of (tables.go), with those it lost.
	Events []eventView `json:"events,omitempty"`
	// Later are the actions it does later, with what waits, was missed and failed of each (later_admin.go).
	Later []laterView `json:"later,omitempty"`
	// Endpoints are where programs outside Leafen reach it (endpoints.go).
	Endpoints []endpointView `json:"endpoints,omitempty"`
	// TakesGuests says it declares guests, and GuestsOn that the administrator lets it take them, its own
	// setting: guestsBlocked beside the apps says the server blocks every app's (guest_lets.go).
	// ByAddress says its version opens to anyone with its address too, AddressOn that the administrator lets it, and
	// AddressShut that they had, before the app was given to the ones it is given to now.
	TakesGuests bool `json:"takesGuests,omitempty"`
	GuestsOn    bool `json:"guestsOn,omitempty"`
	// GuestsAskAgain is how many people letting it take them asks again (asks_again.go).
	GuestsAskAgain int  `json:"guestsAskAgain,omitempty"`
	ByAddress      bool `json:"byAddress,omitempty"`
	AddressOn      bool `json:"addressOn,omitempty"`
	AddressShut    bool `json:"addressShut,omitempty"`
	// Embed is which websites' pages may hold its screen, nil for a version that says nothing of it (embed_sites.go).
	Embed *embedView `json:"embed,omitempty"`
	// KeepsRooms says what people make in its rooms is kept (rooms_admin.go).
	KeepsRooms bool `json:"keepsRooms,omitempty"`
	// GuestActs are what they may do beside being in its rooms, once let in (guest_actions.go).
	GuestActs []guestActView `json:"guestActs,omitempty"`
	// GuestFiles are how much they may put in its files, nil where they may none
	// (asked_installed.go), and GuestAlso what else comes of what they do (guestAlso).
	GuestFiles *guestFilesView `json:"guestFiles,omitempty"`
	GuestAlso  []askedLine     `json:"guestAlso,omitempty"`
	// Source is where the version installed came from, and whether Leafen's
	// list reviewed it (sources.go); Devices what it is made for, and
	// License its source's license, as its manifest names it.
	Source  source   `json:"source"`
	Devices []string `json:"devices"`
	License string   `json:"license,omitempty"`
	// Ends is what removing it takes away beside it, its data apart (remove_ends.go).
	Ends []string `json:"ends"`
	// Doors are the parts of its manifest the administrator opens one by one (asked_boxes.go).
	Doors []doorAsked `json:"doors,omitempty"`
	// SendsBy says an app it works with could send on what it tells that one, and
	// Told that one tells it what that one reads (ways_out.go).
	SendsBy bool `json:"sendsBy,omitempty"`
	Told    bool `json:"told,omitempty"`
	// Storage is what it takes: its data, and its files where it keeps some (app_storage.go).
	Storage appStorage `json:"storage"`
	// TakesOut says the administrator who reads this may take its data out (takeout.go).
	TakesOut bool `json:"takesOut,omitempty"`
	// Untaken is a bundle of its data no one downloaded yet, nil for none.
	Untaken *untakenView `json:"untaken,omitempty"`
	// Managers are who manages it (managers.go).
	Managers managersView `json:"managers"`
}

func (service *Service) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ownPrefix+"api/admin", service.adminOverview)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/calls", service.adminCalls)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/asked", service.adminAsked)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/audience", service.adminAudience)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/people", service.adminPeople)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/pause", service.adminPause)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/remove", service.adminRemove)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/link", service.adminLink)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/secret", service.adminSecret)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/relay", service.adminRelay)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/setting", service.adminSetting)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/address", service.adminAddress)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/certificate", service.adminCertificate)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/credentials", service.adminCredentials)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/logins/again", service.adminLoginsAgain)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/logins/return", service.adminLoginReturn)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/account", service.adminAccount)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/hook", service.adminHook)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/guests", service.adminGuests)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/guest-block", service.adminGuestBlock)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/embed", service.adminEmbed)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/outside", service.adminOutside)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/guest-asks", service.adminGuestAsks)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/guest-asks/{id}", service.adminAnswerGuestAsk)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/endpoints", service.adminEndpoints)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/doors", service.adminDoors)
	mux.HandleFunc("POST "+accessRoute, service.setAccess)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/hook-addresses", service.adminHooks)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/empty", service.adminEmpty)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/mail", service.adminMail)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/managers", service.adminManagers)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/managed", service.adminManaged)
	// What whoever manages an app reads, and passes on (managers_page.go).
	mux.HandleFunc("GET "+ownPrefix+"api/managed", service.listManaged)
	mux.HandleFunc("GET "+ownPrefix+"api/managed/app", service.manageApp)
	mux.HandleFunc("GET "+ownPrefix+"api/managed/choices", service.manageChoices)
	mux.HandleFunc("GET "+ownPrefix+"api/managed/log", service.readManaged)
	mux.HandleFunc("POST "+ownPrefix+"api/managed/pass", service.passManaged)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/later", service.adminLaterHeld)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/later", service.adminLater)
	service.takeoutRoutes(mux)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/rooms", service.adminRooms)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/rooms", service.adminTakeRoomBack)
}

// adminOverview answers the apps, those removed whose data is kept, and the
// company's groups. What couldn't be read is a refusal, never an empty list.
func (service *Service) adminOverview(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	language, revoked, unlinked := service.language(ctx, identity.UserID), service.revocations(ctx), error(nil)
	apps, files := []appView{}, service.filesUse(ctx)
	spoken, unheard := service.spoken(ctx)
	again := service.countsAgain(ctx)
	for _, app := range service.installedApps() {
		developer := ""
		if app.manifest.Developer != nil {
			developer = app.manifest.Developer.Name
		}
		apps = append(apps, appView{ID: "app:" + app.manifest.Slug, Slug: app.manifest.Slug,
			Name: app.manifest.NameIn(language), Version: app.manifest.Version, Languages: spoken[app.manifest.Slug],
			Icon:      service.screenAddress(app.manifest.Slug, identity.UserID, app.manifest.Icon),
			Developer: developer, DeveloperClaimed: service.developerClaimed(app.manifest, app.source), SignedBy: app.signedBy,
			Audience: app.audience.audienceBefore(), Guests: app.audience.Guests && !app.audience.narrowed(), InPages: app.manifest.Pages != nil,
			Problem: app.problem, DataAhead: app.ahead > 0, Paused: app.paused,
			Revoked: revoked.Revoked(app.signedBy, app.digest), Uses: service.usesOf(ctx, app.manifest, language),
			Notices: app.manifest.Notices, Agent: app.manifest.agentMay(language),
			Schedules: scheduleNames(app.manifest, language), WorkHeld: service.heldWork(ctx, app) > 0, Failed: service.lastFailure(ctx, app, language),
			Trouble: service.troubles(ctx, app, language), Source: app.source, Devices: app.manifest.devices(), License: app.manifest.License, Ends: app.manifest.ends(),
			Doors:   service.doorsAsked(ctx, app, language),
			SendsBy: service.sendsByOthers(app.manifest, map[string]bool{app.manifest.ID: true}), Told: service.told(app.manifest),
			Network: service.networkOf(ctx, app, language), Sockets: app.manifest.socketReach(language),
			Storage: service.storageOf(app.manifest.Slug, app.manifest.ID, app.packageBytes, app.manifest.Files != nil, files)})
		apps[len(apps)-1].Settings, apps[len(apps)-1].Credentials = service.connectionsOf(ctx, app, language)
		apps[len(apps)-1].Accounts = service.accountsOf(ctx, app, language)
		network := partOf(app.manifest.Network)
		apps[len(apps)-1].Web, apps[len(apps)-1].WebHTTP, apps[len(apps)-1].OutsidePages = network.Web, network.readsHTTP(), network.Outside.Under
		if network.Outside.Anywhere {
			apps[len(apps)-1].OutsidePages = []string{"*"}
		}
		apps[len(apps)-1].Logins, apps[len(apps)-1].Hooks = service.loginsOf(request, app), service.hooksOf(request, app, language)
		apps[len(apps)-1].Events, apps[len(apps)-1].Endpoints = service.eventsOf(ctx, app), service.endpointsOf(request, app, language)
		apps[len(apps)-1].Later = service.laterOfApp(ctx, app, language)
		if service.longRunState(app) == longWaiting {
			apps[len(apps)-1].LongRunWaits = service.longPlaces()
		}
		apps[len(apps)-1].KeepsRooms = partOf(app.manifest.Realtime).Keep != "" && app.data != nil
		apps[len(apps)-1].TakesOut, apps[len(apps)-1].Untaken = service.takesOut(ctx, app.manifest.ID, identity.UserID), service.takeouts.untaken(app.manifest.ID, identity.UserID)
		if view, guests := &apps[len(apps)-1], app.whole.Guests; guests != nil {
			let := service.guestsLet(ctx, app.manifest.ID)
			view.TakesGuests, view.GuestsOn, view.ByAddress, view.AddressOn = true, let.Links, guests.ByAddress, guests.ByAddress && let.opensTo(app.audience)
			view.AddressShut = guests.ByAddress && let.shutSince(app.audience)
			view.GuestActs, view.GuestFiles = app.guestsMay(language)
			view.GuestAlso = service.guestAlso(ctx, app, language)
			view.Embed = service.embedOf(request, app)
		}
		links, err := service.linksOf(ctx, app, language)
		who, unnamed := service.audienceViewed(ctx, app.audience)
		managers, unmanaged := service.managersViewed(ctx, app.manifest.ID)
		given, ungiven := service.hooksOverviewed(ctx, app, identity.UserID, language)
		apps[len(apps)-1].Links, apps[len(apps)-1].Who, apps[len(apps)-1].Managers, unlinked = links, &who, managers, errors.Join(unlinked, err, unnamed, unmanaged, ungiven)
		apps[len(apps)-1].HookAddresses = given
		again.said(app, &apps[len(apps)-1])
		if managers.Handed {
			// Its secrets are its managers' to give: not even what one ends with is told here.
			withoutEnds(apps[len(apps)-1].Network)
		}
	}
	removed, err := service.removedApps(ctx, language, identity.UserID)
	groups, unread := service.companyGroups(ctx)
	mail, unsaid := service.mailOverview(ctx, language)
	left, unmanaged := service.leftManaged(ctx, language)
	if err = errors.Join(err, unread, unlinked, unsaid, unmanaged, unheard); err != nil {
		refuse(response, http.StatusInternalServerError, "apps_unread", "The installed apps weren't read: "+err.Error())
		return
	}
	held := service.laterHeldOn(ctx)
	// How many people each of the server's switches asks again, turned off (asks_again.go).
	outsideAsks, unblockAsks := again.byOutside(), again.byUnblock()
	if again.unread != nil {
		refuse(response, http.StatusInternalServerError, "apps_unread", "What people let the apps do wasn't read: "+again.unread.Error())
		return
	}
	answer(response, map[string]any{"apps": apps, "removed": removed, "groups": groups, "guestsBlocked": service.guestsBlocked(ctx),
		"guestBlockAsksAgain": unblockAsks, "outsideClosed": service.outsideClosed(ctx), "outsideAsksAgain": outsideAsks,
		"laterHeld": held.Count, "workHeld": held.Work, "laterStopped": held.Stopped, "mail": mail, "leftManaged": left, "tellsAsked": true,
		"taken": service.outlast(ctx, language, identity.UserID)})
}

func readJSON(request *http.Request, value any) error {
	body, err := io.ReadAll(io.LimitReader(request.Body, 64<<10))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, value)
}
