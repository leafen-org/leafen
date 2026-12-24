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
	// Turning a service on or off (administrator_service_switches.go).
	event.Router.PUT(apiRoot+"/admin/services/{service}", switchAdministratorService)
	event.Router.POST(apiRoot+"/admin/services/restart", restartForServiceSwitches)
	// The seat of primary owner of a service's workspaces (administrator_service_workspaces.go).
	event.Router.GET(administratorServiceWorkspacesPath, listAdministratorServiceWorkspaces)
	event.Router.GET(administratorServiceWorkspacesPath+"/{serviceWorkspaceId}/heirs", listAdministratorServiceHeirs)
	event.Router.PUT(administratorServiceWorkspacesPath+"/{serviceWorkspaceId}/owner", handOnAdministratorServiceWorkspace)
}

// listAdministratorServices answers the server's services with their counts,
// read as the page asks, each kept by the server as what it counts changes:
// the pages' people — each account that owns or is in a workspace there,
// once, but for an app's own workspace and one being deleted, and never a
// connection's own account (administrator_service_people_schema.go) —, the
// files the pages keep, the sum the server keeps as each file goes in,
// changes size or goes (its use report's count), and the server's accounts
// (administratorReportUsersSQL). Each counted afresh at each opening, the
// page's line took longer the more members, files and accounts the server
// held.
func listAdministratorServices(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	list, stage, err := readAdministratorServices(event)
	if err != nil {
		return administratorServicesError(event, err, stage)
	}
	return event.JSON(http.StatusOK, list)
}

// readAdministratorServices is the services' lines, the pages' first, and
// the stage that failed where one did.
func readAdministratorServices(event *core.RequestEvent) (administratorServiceList, string, error) {
	pages := administratorService{ID: administratorServicePages, State: administratorServiceRunning}
	if err := event.App.DB().NewQuery(`
		SELECT MAX([[people]], 0) FROM {{leafen_page_people_count}} WHERE [[id]] = 'current'
	`).Row(&pages.People); err != nil {
		return administratorServiceList{}, "people", err
	}
	if err := event.App.DB().NewQuery(`
		SELECT [[storage_bytes]] FROM {{leafen_instance_report_authority}} WHERE [[id]] = 'current'
	`).Row(&pages.StorageBytes); err != nil {
		return administratorServiceList{}, "storage", err
	}
	list, err := administratorServiceLines(event, pages)
	if err != nil {
		return list, "switches", err
	}
	// Whom turning a service off, or removing an app everyone has, reaches:
	// every account of a person's, as the server's users list counts them.
	if err := event.App.DB().NewQuery(`SELECT ` + administratorReportUsersSQL +
		` FROM {{leafen_instance_report_authority}} WHERE [[id]] = 'current'`).Row(&list.Accounts); err != nil {
		return administratorServiceList{}, "accounts", err
	}
	return list, "", nil
}

// administratorServiceLines are the pages' line and each service's: those on
// as they say themselves, with their switches, and those off by their names
// alone, as their files are closed.
func administratorServiceLines(event *core.RequestEvent, pages administratorService) (administratorServiceList, error) {
	ctx := event.Request.Context()
	wanted, err := wantedServicesOff(event.App)
	if err != nil {
		return administratorServiceList{}, err
	}
	setting := servicesFromEnvironment()
	list := administratorServiceList{Items: []administratorService{pages}, SetByEnvironment: setting.set, SettingMistakes: setting.mistakes,
		Restart: restoreRestartMode(event.App)}
	if len(setting.mistakes) > 0 {
		list.SettingNames = servicesSettingNames()
	}
	reader, _ := authenticatedUser(event)
	readerID := ""
	if reader != nil {
		readerID = reader.Id
	}
	owner, err := serverOwner(event.App)
	if err != nil {
		return list, err
	}
	listed := map[string]bool{}
	for _, service := range mountedServices {
		on := ServiceOn(service.Name)
		if !on {
			if !listed[service.Name] {
				listed[service.Name] = true
				list.Items = append(list.Items, serviceSwitchLine(service, administratorService{ID: service.Name, State: administratorServiceOff,
					Name: serviceNameFor(ctx, event.App, service.Name, readerID)}, wanted))
			}
			continue
		}
		if service.Lines == nil || !serviceAnswers(ctx, service) {
			continue
		}
		for _, line := range service.Lines(ctx, readerID) {
			item := administratorService{ID: line.ID, State: administratorServiceRunning, People: line.People,
				StorageBytes: line.StorageBytes, Name: line.Name, Path: line.Path, Icon: line.Icon}
			if line.ID == service.Name {
				item.Name = serviceNameFor(ctx, event.App, service.Name, readerID)
				item = serviceSwitchLine(service, item, wanted)
				item.WorkspaceOwners = service.WorkspaceOwners.HandOn != nil && readerID != "" && readerID == owner
				listed[service.Name] = true
			}
			list.Items = append(list.Items, item)
		}
	}
	return list, nil
}

// serviceSwitchLine adds to a service's own line its switch: whether its
// administrators turn it off, what it needs on, and what the next start
// runs where a change waits for it.
func serviceSwitchLine(service Service, item administratorService, wanted map[string]bool) administratorService {
	item.Switchable, item.Needs = !service.Always, service.Needs
	if next := !wanted[service.Name]; next != ServiceOn(service.Name) {
		item.Next = administratorServiceOff
		if next {
			item.Next = administratorServiceRunning
		}
	}
	return item
}

func administratorServicesError(event *core.RequestEvent, err error, stage string) error {
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed,
		"Couldn't read the server's services.", "administrator-services", stage, errorCodeAdministratorReadFailed, err)
}
