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
	// Icon is the address of an installed app's icon, for the administrator.
	Icon string `json:"icon,omitempty"`
	// Developer and SignedBy say who made an installed app and the key its
	// package is signed by ("" for one its administrator trusted unsigned).
	Developer string `json:"developer,omitempty"`
	SignedBy  string `json:"signedBy,omitempty"`
	// Audience are the company's groups whose people may use an installed
	// app; empty is every account, the server's guests with Guests alone.
	Audience []string `json:"audience,omitempty"`
	Guests   bool     `json:"guests,omitempty"`
	// InPages says it shows in Leafen's pages, where each organization may
	// turn it off in its own (pages.go).
	InPages bool `json:"inPages,omitempty"`
	// Problem says why an installed app's data can't be used now, "" while it can.
	Problem string `json:"problem,omitempty"`
	// Paused says why an installed app doesn't run now, "" while it does
	// (pause.go), and Revoked why a trusted catalog revoked it (revoked.go).
	Paused  string `json:"paused,omitempty"`
	Revoked string `json:"revoked,omitempty"`
	// Uses are the services it asks each person to let it use.
	Uses []use `json:"uses"`
	// Schedules are what it does at set times, and Failed its last run that failed in a day.
	Schedules []string   `json:"schedules,omitempty"`
	Failed    *failedRun `json:"failed,omitempty"`
	// Trouble is, by schedule, what was skipped or failed in the last day.
	Trouble []scheduleTrouble `json:"trouble,omitempty"`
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
	// Logins are its outside logins (oauth.go), and Hooks the webhooks it takes (hooks.go).
	Logins *loginsView `json:"logins,omitempty"`
	Hooks  []hookView  `json:"hooks,omitempty"`
	// Events are the changes in its places it hears of (tables.go), with those it lost.
	Events []eventView `json:"events,omitempty"`
	// Endpoints are where programs outside Leafen reach it (endpoints.go).
	Endpoints []endpointView `json:"endpoints,omitempty"`
	// TakesGuests says it declares guests, and GuestsOn that the administrator lets it take them (guests.go).
	TakesGuests bool `json:"takesGuests,omitempty"`
	GuestsOn    bool `json:"guestsOn,omitempty"`
	// Source is where the version installed came from, and whether Leafen's
	// list reviewed it (sources.go); Devices what it is made for, and
	// License its source's license, as its manifest names it.
	Source  source   `json:"source"`
	Devices []string `json:"devices"`
	License string   `json:"license,omitempty"`
	// Ends is what removing it takes away beside it, its data apart (remove_ends.go).
	Ends []string `json:"ends"`
}

func (service *Service) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ownPrefix+"api/admin", service.adminOverview)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/calls", service.adminCalls)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/audience", service.adminAudience)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/pause", service.adminPause)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/remove", service.adminRemove)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/secret", service.adminSecret)
	mux.HandleFunc("GET "+ownPrefix+"api/admin/relay", service.adminRelay)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/setting", service.adminSetting)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/credentials", service.adminCredentials)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/hook", service.adminHook)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/guests", service.adminGuests)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/endpoints", service.adminEndpoints)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/empty", service.adminEmpty)
}

// adminOverview answers the apps, those removed whose data is kept, and the
// company's groups. What couldn't be read is a refusal, never an empty list.
func (service *Service) adminOverview(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	language, revoked := service.language(ctx, identity.UserID), service.revocations(ctx)
	apps := []appView{}
	for _, app := range service.installedApps() {
		developer := ""
		if app.manifest.Developer != nil {
			developer = app.manifest.Developer.Name
		}
		apps = append(apps, appView{ID: "app:" + app.manifest.Slug, Slug: app.manifest.Slug,
			Name: app.manifest.NameIn(language), Version: app.manifest.Version,
			Icon:      service.screenAddress(app.manifest.Slug, identity.UserID, app.manifest.Icon),
			Developer: developer, SignedBy: app.signedBy,
			Audience: app.audience.Groups, Guests: app.audience.Guests, InPages: app.manifest.Pages != nil, Problem: app.problem, Paused: app.paused,
			Revoked: revoked.Revoked(app.signedBy, app.digest), Uses: service.usesOf(ctx, app.manifest, language),
			Notices: app.manifest.Notices, Agent: app.manifest.agentMay(language),
			Schedules: scheduleNames(app.manifest, language), Failed: service.lastFailure(ctx, app, language),
			Trouble: service.troubles(ctx, app, language), Source: app.source, Devices: app.manifest.devices(), License: app.manifest.License, Ends: app.manifest.ends(),
			Network: service.networkOf(ctx, app), Sockets: app.manifest.socketReach(language)})
		apps[len(apps)-1].Settings, apps[len(apps)-1].Credentials = service.connectionsOf(ctx, app, language)
		apps[len(apps)-1].Logins, apps[len(apps)-1].Hooks = service.loginsOf(request, app), service.hooksOf(request, app, language)
		apps[len(apps)-1].Events, apps[len(apps)-1].Endpoints = service.eventsOf(ctx, app), service.endpointsOf(request, app, language)
		apps[len(apps)-1].TakesGuests, apps[len(apps)-1].GuestsOn = app.manifest.Guests != nil, service.guestsOn(ctx, app.manifest.ID)
	}
	removed, err := service.removedApps(ctx, language)
	groups, unread := service.companyGroups(ctx)
	if err = errors.Join(err, unread); err != nil {
		refuse(response, http.StatusInternalServerError, "apps_unread", "The installed apps weren't read: "+err.Error())
		return
	}
	answer(response, map[string]any{"apps": apps, "removed": removed, "groups": groups})
}

func readJSON(request *http.Request, value any) error {
	body, err := io.ReadAll(io.LimitReader(request.Body, 64<<10))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, value)
}
