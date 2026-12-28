package app

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// A service whose file couldn't be brought up to this version, or opened, as
// the server started is under maintenance while the rest of the server
// serves (datafiles.Upgrade). Its API and its programs hear 503 in their own
// form (datafiles.Guard). Someone who opens one of its addresses in a
// browser — a file, a message, an app — sees the app's page say so in their
// language (ServiceNotHere), as for a service that is off, and its
// administrator where the reason and the way back are.

// underMaintenance says a service answers nothing now for want of its data:
// its own, or the data of the one it keeps its files in (Service.Needs).
func underMaintenance(service Service) bool {
	return datafiles.Maintenance(service.Name) != nil || service.Needs != "" && datafiles.Maintenance(service.Needs) != nil
}

// servicesUnderMaintenance names the services on this server that are under
// maintenance, each once, for the screens (the runtime settings'
// servicesInMaintenance).
func servicesUnderMaintenance() []string {
	names := []string{}
	for _, service := range servicesOn() {
		if underMaintenance(service) && !slices.Contains(names, service.Name) {
			names = append(names, service.Name)
		}
	}
	return names
}

// sayingMaintenance serves a service, answering a browser's visit with the
// app's page while the service is under maintenance: 503, as its programs
// hear. An address an app password opens keeps to the programs it is for.
func sayingMaintenance(service Service, serve func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		request := event.Request
		if request.Method != http.MethodGet && request.Method != http.MethodHead || !webDocumentRequest(request) || !underMaintenance(service) ||
			slices.ContainsFunc(service.AppPasswordPaths, func(kept AppPasswordPath) bool { return strings.HasPrefix(request.URL.Path, kept.Path) }) {
			return serve(event)
		}
		setLeafenDocumentPolicy(event.Response.Header(), "")
		event.Response.Header().Set("Retry-After", datafiles.MaintenanceRetryAfter)
		return serveAppDocumentAs(event, http.StatusServiceUnavailable)
	}
}
