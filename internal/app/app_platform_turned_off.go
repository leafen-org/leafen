//go:build !leafen_noapps

package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app does nothing where it is turned off (appOnIn). None of its runs
// begins there, whichever way runs begin: every one comes through
// runAppWorkerWith, which asks (appRunsIn), and what queues them queues none.
// As it is turned off, the runs it has there end at once, as an emergency
// stop's do, and read as ended by it rather than as failed; the calls that
// waited are let go of. None of them is run again once it is on: the next
// turns are its next ones. Where it stays on it goes on as it was, and a run
// for no organization in particular is told of those that have it on alone.

// errAppTurnedOff is a run of an app where it is turned off: one that didn't
// begin, or that ended as it was turned off.
var errAppTurnedOff = errors.New("ended as the app was turned off there")

func init() {
	appTurnOffCleanups = append(appTurnOffCleanups, appWorkers.haltIn, cutAppLongRuns, cutAppRoomLoops)
}

// appRunsIn refuses a run where the app is turned off. A run for no
// organization has none to ask about.
func appRunsIn(app core.App, installID, tenancyKey string) error {
	if tenancyKey == "" {
		return nil
	}
	if on, err := appOnIn(app, installID, tenancyKey); err != nil || on {
		return err
	}
	return errAppTurnedOff
}

// loadAppWorkspacesOn are the app's workspaces where it is on.
func loadAppWorkspacesOn(app core.App, installID string) ([]storedAppWorkspace, error) {
	workspaces, err := loadAppWorkspaces(app, installID)
	if err != nil {
		return nil, err
	}
	on := make([]storedAppWorkspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		is, err := appOnIn(app, installID, workspace.TenancyKey)
		if err != nil {
			return nil, err
		}
		if is {
			on = append(on, workspace)
		}
	}
	return on, nil
}
