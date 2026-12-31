package app

import (
	"net/http"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/nothingdone"
)

// registerServiceRoutes mounts a door for each service under its prefix, for
// each method a request comes with: the app's page answers every GET the
// server's own routes don't (web_app_route.go), and a route of no method
// would match some of those as well. The server's router is made once, as it
// starts, so the services that are off have theirs too, which leads nowhere
// (serviceDoor) until the service is turned on; its handler is made only
// then (service_turn_on.go), and here for those on.
func registerServiceRoutes(event *core.ServeEvent) {
	// The large-file folder, as the services keep their files' bytes in it (stored_files.go).
	serveStoredFiles(event)
	for _, service := range mountedServices {
		// A browser's visit to one whose data didn't open sees the app's page say so (service_maintenance.go).
		door := serviceDoor(service, func(routes http.Handler) func(*core.RequestEvent) error {
			return sayingMaintenance(service, serveService(service, routes))
		})
		for _, method := range slices.Concat(serviceMethods, service.Methods) {
			route := event.Router.Route(method, service.Prefix+"{path...}", door)
			// A WebDAV client's OPTIONS reaches the service (service_methods.go).
			if method == http.MethodOptions && len(service.Methods) > 0 {
				route.Unbind(apis.DefaultCorsMiddlewareId).Bind(serviceOptionsCORS(event.Router, service))
			}
		}
		registerServiceBodyLimits(event, service)
	}
	checks := accountChecks(event.App)
	for _, service := range servicesOn() {
		// The documents' requests to it inside the server reach the same (service_inner_routes.go).
		keepServiceRoutes(event.App, service.Prefix, makeServiceRoutes(event.App, checks, service))
		handServiceTakeover(event.App, service)
	}
	// What waited for them to be told a change of address goes on (service_address_change.go).
	close(servicesServing(event.App))
	// A service on again hears what happened to accounts while it was off, and answers then (service_catching_up.go).
	catchServicesUp(event.App)
}

// makeServiceRoutes makes a service's handler. While its file couldn't be
// upgraded, it says it is under maintenance (datafiles.Upgrade).
func makeServiceRoutes(app core.App, checks account.Checks, service Service) http.Handler {
	return datafiles.Guard(service.Name, service.Routes(notingDeeds(serviceWindows(app, checks, service.Name))))
}

// serviceDoor answers a request under a service's prefix by serve, given the
// handler its server keeps for it — while the service is on, once it has heard
// what it missed while it was off (serviceCaughtUp). Off, a page of its is
// led to where another service shows it (Service.WhenOff), and any other
// request is answered as on a server without the service (answerNoService).
// Whether it does anything is noted from here (nothingdone), so that one the
// service finds its file held for is told to come again.
func serviceDoor(service Service, serve func(routes http.Handler) func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		if ServiceOn(service.Name) {
			if !serviceCaughtUp(event.Request.Context(), event.App, event.Request, service.Name) {
				return serverBusy(event)
			}
			if routes, kept := keptServiceRoutes(event.App, service.Prefix); kept {
				event.Request = nothingdone.Watch(event.Request)
				return serve(routes)(event)
			}
		} else if service.WhenOff != nil && ServiceOn(service.Needs) && webDocumentRequest(event.Request) {
			if place := service.WhenOff(event.Request.URL.Path); place != "" {
				return event.Redirect(http.StatusFound, place)
			}
		}
		return answerNoService(event)
	}
}
