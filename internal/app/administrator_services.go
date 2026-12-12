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

// administratorServicePeopleSQL counts the people of the pages: each
// account that owns or is in a workspace there, once, but for an app's own
// workspace and one being deleted, and never a connection's own account.
var administratorServicePeopleSQL = `
	SELECT COUNT(*) FROM (
		SELECT [[workspace]].[[workspace_owner]] AS [[person]] FROM {{leafen_workspaces}} [[workspace]]
		WHERE COALESCE([[workspace]].[[deletion_job_id]], '') = '' AND COALESCE([[workspace]].[[workspace_owner]], '') != ''
			AND [[workspace]].[[id]] NOT IN (SELECT [[workspace_id]] FROM {{leafen_app_workspaces}})
		UNION
		SELECT [[member]].[[user_id]] AS [[person]] FROM {{leafen_workspace_memberships}} [[member]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[member]].[[workspace_id]]
		WHERE COALESCE([[workspace]].[[deletion_job_id]], '') = ''
			AND [[workspace]].[[id]] NOT IN (SELECT [[workspace_id]] FROM {{leafen_app_workspaces}})
	) [[people]] WHERE NOT ` + integrationAccountSQL("[[people]].[[person]]")

// listAdministratorServices answers the server's services with their counts,
// read as the page asks: the files the pages keep are what they store.
func listAdministratorServices(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	pages := administratorService{ID: administratorServicePages, State: administratorServiceRunning}
	if err := event.App.DB().NewQuery(administratorServicePeopleSQL).Row(&pages.People); err != nil {
		return administratorServicesError(event, err, "people")
	}
	if err := event.App.DB().NewQuery(`SELECT COALESCE(SUM([[size]]), 0) FROM {{leafen_files}}`).Row(&pages.StorageBytes); err != nil {
		return administratorServicesError(event, err, "storage")
	}
	return event.JSON(http.StatusOK, administratorServiceList{Items: []administratorService{pages}})
}

func administratorServicesError(event *core.RequestEvent, err error, stage string) error {
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed,
		"Couldn't read the server's services.", "administrator-services", stage, errorCodeAdministratorReadFailed, err)
}
