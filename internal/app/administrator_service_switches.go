package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// A server's administrator turns a service on or off in Server admin →
// Apps or from its place on the start screen (service_switches.go). The choice is the server's settings',
// kept with the rest of them and in its audit log. Turned on, a service comes
// while the server serves, before the answer (service_turn_on.go), and with
// it the one it runs on. Turned off, it goes with the server's next start,
// where nobody is in the middle of anything there: the server starts again on
// its own once it has answered, as after a restore; the desktop app's own
// server, whose window the person is in, starts again when they say ("지금
// 다시 시작") or as the app starts next.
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
	if servicesFromEnvironment().set {
		return apiError(event, http.StatusConflict, errorCodeAdministratorSettingsConflict,
			"The server's environment sets which services are on ("+servicesEnvironment+").")
	}
	service := switched[index]
	// A key's call that turns a service on or off asks its person (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	stored, err := loadServiceSwitches(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorSettingsSaveFailed, "Couldn't read the server's services.", err)
	}
	actor := ""
	if administrator, _ := authenticatedUser(event); administrator != nil {
		actor = administrator.Id
	}
	if input.On {
		if ServiceOn(name) && !stored.off[name] {
			administratorRequestChangedNothing(event)
			return answerServicesSwitched(event, false)
		}
		// Its line is the turning on's own, once it is on.
		keptOwnAuditLine(event)
		return turnOnAdministratorService(event, service, actor)
	}
	if stored.off[name] {
		administratorRequestChangedNothing(event)
		return answerServicesSwitched(event, servicesChangeWaits(event.App))
	}
	next := stored.turnedOff([]string{name})
	if err := event.App.RunInTransaction(func(txApp core.App) error {
		if err := saveServiceSwitches(txApp, next); err != nil {
			return err
		}
		return insertServerAuditLine(txApp, actor, serverAuditServices, joinServiceNames(stored.off), joinServiceNames(next.off))
	}); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorSettingsSaveFailed, "Couldn't save the server's services.", err)
	}
	keptOwnAuditLine(event)
	return answerServicesSwitched(event, servicesChangeWaits(event.App))
}

// answerServicesSwitched answers the services as they are now: 202 where the
// server starts again on the choice, once its answer has gone.
func answerServicesSwitched(event *core.RequestEvent, waits bool) error {
	list, stage, err := readAdministratorServices(event)
	if err != nil {
		return administratorServicesError(event, err, stage)
	}
	restarts := waits && list.Restart == restoreRestartAutomatic
	status := http.StatusOK
	if restarts {
		status = http.StatusAccepted
	}
	if err := event.JSON(status, list); err != nil {
		return err
	}
	if restarts {
		restartForServicesSoon(event.App)
	}
	return nil
}

// turnOnAdministratorService turns a service on, with the one it runs on, and
// answers once it is on (service_turn_on.go) — or, where its data takes long
// to bring up, 202 with its line saying it is still coming (Turning): the
// list read again then says it is on, or why not.
func turnOnAdministratorService(event *core.RequestEvent, service Service, actor string) error {
	ended := turnOnServices(event.App, []string{service.Name}, actor, serverAuditThrough(event.App))
	wait := time.NewTimer(serviceTurnAnswerWait)
	defer wait.Stop()
	select {
	case failure := <-ended:
		if failure != nil {
			return refuseServiceTurnOn(event, failure)
		}
		return answerServicesSwitched(event, false)
	case <-wait.C:
	case <-event.Request.Context().Done():
	}
	list, stage, err := readAdministratorServices(event)
	if err != nil {
		return administratorServicesError(event, err, stage)
	}
	return event.JSON(http.StatusAccepted, list)
}

// serviceTurnOnReasons are why a service stays off, by cause, for whoever
// turned it on.
var serviceTurnOnReasons = map[string]string{
	datafiles.FailureNoWrite:  "The server can't write to its data folder.",
	datafiles.FailureNoCopy:   "The server couldn't keep a copy of its data from before the update.",
	datafiles.FailureNoRoom:   "The server's disk has no room for it.",
	datafiles.FailureNewer:    "A newer Leafen updated its data: update this server first.",
	datafiles.FailureStep:     "Its data couldn't be brought up to this version of Leafen.",
	serviceTurnFailedAccounts: "It couldn't take in what happened to accounts while it was off.",
	serviceTurnFailedStart:    "It didn't start.",
	serviceTurnFailedSave:     "The choice couldn't be saved.",
	serviceTurnFailedStopping: "The server is stopping or starting again: turn it on once the server answers.",
}

// serviceTurnOnSaid says that a service stays off, and why.
func serviceTurnOnSaid(failure *serviceTurnFailure) string {
	return serviceTitle(failure.service) + " stays off. " + serviceTurnOnReasons[failure.cause] + " Nothing in it changed for anyone."
}

// refuseServiceTurnOn answers that a service stays off, and why: its cause
// for the screens to say in the person's language, and in words for an agent.
func refuseServiceTurnOn(event *core.RequestEvent, failure *serviceTurnFailure) error {
	if errors.Is(failure.err, errServerDiskLow) || errors.Is(failure.err, errServerDiskAway) {
		return writeServerDiskLow(event, "service-turn-on", failure.err)
	}
	status := http.StatusInternalServerError
	switch failure.cause {
	case datafiles.FailureNewer:
		status = http.StatusConflict
	case datafiles.FailureNoRoom:
		status = http.StatusInsufficientStorage
	case serviceTurnFailedStopping:
		status = http.StatusServiceUnavailable
	}
	apiErrorBecause(event, "", failure.cause)
	return apiErrorWithCause(event, status, errorCodeAdministratorServiceTurnOnFailed,
		serviceTurnOnSaid(failure),
		"administrator-services", "turn-on", errorCodeAdministratorServiceTurnOnFailed, failure)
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
