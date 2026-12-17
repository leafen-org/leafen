package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server's services, for its administrators: one line a service — what
// it is, whether it runs, how many people use it and what it stores — in one
// shape for every service the server holds; the pages are the one there is
// today. What a service holds inside, its workspaces and their content, is
// managed in the service by its own administrators: the server's page only
// sums it up.

func registerAdministratorServiceRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/admin/services", listAdministratorServices)
}

// listAdministratorServices answers the server's services with their counts,
// read as the page asks, each kept by the server as what it counts changes:
// the pages' people — each account that owns or is in a workspace there,
// once, but for an app's own workspace and one being deleted, and never a
// connection's own account (administrator_service_people_schema.go) — and
// the files the pages keep, the sum the server keeps as each file goes in,
// changes size or goes (its use report's count). Each counted afresh at
// each opening, the page's line took longer the more members and files the
// server held.
func listAdministratorServices(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	pages := administratorService{ID: administratorServicePages, State: administratorServiceRunning}
	if err := event.App.DB().NewQuery(`
		SELECT MAX([[people]], 0) FROM {{leafen_page_people_count}} WHERE [[id]] = 'current'
	`).Row(&pages.People); err != nil {
		return administratorServicesError(event, err, "people")
	}
	if err := event.App.DB().NewQuery(`
		SELECT [[storage_bytes]] FROM {{leafen_instance_report_authority}} WHERE [[id]] = 'current'
	`).Row(&pages.StorageBytes); err != nil {
		return administratorServicesError(event, err, "storage")
	}
	items := []administratorService{pages}
	// A service that gives lines of its own — each installed app of the
	// platform's — has them here, in the same shape, while it answers; its
	// own line called as the reader calls the service (service_names.go).
	for _, service := range services {
		if service.Lines == nil || !serviceAnswers(event.Request.Context(), service) {
			continue
		}
		reader, _ := authenticatedUser(event)
		readerID := ""
		if reader != nil {
			readerID = reader.Id
		}
		for _, line := range service.Lines(event.Request.Context(), readerID) {
			if line.ID == service.Name {
				line.Name = serviceNameFor(event.Request.Context(), event.App, service.Name, readerID)
			}
			items = append(items, administratorService{ID: line.ID, State: administratorServiceRunning, People: line.People,
				StorageBytes: line.StorageBytes, Name: line.Name, Path: line.Path, Icon: line.Icon})
		}
	}
	return event.JSON(http.StatusOK, administratorServiceList{Items: items})
}

func administratorServicesError(event *core.RequestEvent, err error, stage string) error {
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed,
		"Couldn't read the server's services.", "administrator-services", stage, errorCodeAdministratorReadFailed, err)
}
