package app

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server's administrator turns a service on or off in Server admin →
// Apps or from its place on the start screen (service_switches.go). The choice is the server's settings',
// kept with the rest of them and in its audit log, and the server, which
// reads it as it starts, starts again on its own once it has answered, as
// after a restore; the desktop app's own server, whose window the person is
// in, starts again when they say ("지금 다시 시작") or as the app starts next.
// A server whose LEAFEN_SERVICES names its services takes no choice here.

// serverAuditServices is the audit log's line of a service turned on or
// off, from and to the services off, comma-separated.
const serverAuditServices = "services"

// switchAdministratorService turns one service on or off for the server.
func switchAdministratorService(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	input := administratorServiceSwitchInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "The service's setting is not valid.")
	}
	name := strings.TrimSpace(event.Request.PathValue("service"))
	switched := switchedServices()
	index := slices.IndexFunc(switched, func(service Service) bool { return service.Name == name })
	if index < 0 {
		return apiError(event, http.StatusNotFound, errorCodeInvalidInput, refusalMessage("No such service turns on or off on this server.",
			"the pages are always on; the others are "+strings.Join(serviceNamesOf(switched), ", ")))
	}
	if set, _, _ := servicesFromEnvironment(); set {
		return apiError(event, http.StatusConflict, errorCodeAdministratorSettingsConflict,
			"The server's environment sets which services are on ("+servicesEnvironment+").")
	}
	service := switched[index]
	stored, err := storedServicesOff(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorSettingsSaveFailed, "Couldn't read the server's services.", err)
	}
	if input.On && service.Needs != "" && stored[service.Needs] {
		return apiError(event, http.StatusConflict, errorCodeAdministratorSettingsConflict,
			"Turn on "+serviceTitle(service.Needs)+" first: "+serviceTitle(service.Name)+" runs on it.")
	}
	next := map[string]bool{}
	for each := range stored {
		next[each] = true
	}
	delete(next, name)
	if !input.On {
		next[name] = true
	}
	from, to := joinServiceNames(stored), joinServiceNames(next)
	// A key's call that turns a service off asks its person (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if from != to {
		administrator, _ := authenticatedUser(event)
		err = event.App.RunInTransaction(func(txApp core.App) error {
			// Apart from the settings' revision: a settings page open elsewhere saves as it would have.
			if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[services_off]] = {:off}
				WHERE [[id]] = 'default'`).Bind(dbx.Params{"off": to}).Execute(); err != nil {
				return err
			}
			actor := ""
			if administrator != nil {
				actor = administrator.Id
			}
			return insertServerAuditLine(txApp, actor, serverAuditServices, from, to)
		})
		if err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorSettingsSaveFailed, "Couldn't save the server's services.", err)
		}
		keptOwnAuditLine(event)
	} else {
		administratorRequestChangedNothing(event)
	}
	list, stage, err := readAdministratorServices(event)
	if err != nil {
		return administratorServicesError(event, err, stage)
	}
	status := http.StatusOK
	if servicesChangeWaits(event.App) && list.Restart == restoreRestartAutomatic {
		status = http.StatusAccepted
	}
	if err := event.JSON(status, list); err != nil {
		return err
	}
	// The server starts again on the choice once its answer has gone.
	if status == http.StatusAccepted {
		restartForServicesSoon(event.App)
	}
	return nil
}

// restartForServiceSwitches starts the desktop app's own server again, where
// a service's switch waits for it, as "지금 다시 시작" asks from a browser.
func restartForServiceSwitches(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	if !servicesChangeWaits(event.App) {
		return apiError(event, http.StatusConflict, errorCodeAdministratorSettingsConflict, "No service waits for the server to start again.")
	}
	if err := event.JSON(http.StatusAccepted, map[string]bool{"restarting": true}); err != nil {
		return err
	}
	restartForServicesSoon(event.App)
	return nil
}

// servicesChangeWaits says whether the services on differ from those the next
// start runs.
func servicesChangeWaits(app core.App) bool {
	wanted, err := wantedServicesOff(app)
	// dropped read: unread, no restart is asked now; the choice saved applies at the server's next start all the same
	if err != nil {
		return false
	}
	for _, service := range switchedServices() {
		if wanted[service.Name] == ServiceOn(service.Name) {
			return true
		}
	}
	return false
}

// restartForServicesSoon starts the server again a moment after its answer.
func restartForServicesSoon(app core.App) {
	time.AfterFunc(restoreRestartDelay, func() {
		if err := restartServer(app); err != nil {
			app.Logger().Error("leafen: the server didn't start again on its services' switches; they apply at its next start", "error", err)
		}
	})
}

// serviceNamesOf are services' names.
func serviceNamesOf(of []Service) []string {
	names := []string{}
	for _, service := range of {
		names = append(names, service.Name)
	}
	return names
}
