//go:build !leafen_noapps

package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An installed app acts for an agent too: on a session of its screen that the
// agent's key opened, or that was opened in a browser the agent logged in, by
// a tool of its own the agent ran, and at an address of its own called with an
// app password the agent made. What it reads and writes as the person, or as
// itself, is the agent's then (outside_made_ways.go), whichever of its calls
// does it: each carries whom it acts for on its key's authority. No one can be
// asked there. A tool that reaches outside was asked about before it ran, but
// by what it was given: that says nothing of a page the app then writes on.

// noteAppSessionOpened keeps that a session was opened in a browser an agent
// logged in, and forgets those that ended.
func noteAppSessionOpened(event *core.RequestEvent, token, userID string) error {
	by, err := letInByOf(event)
	if err != nil || by.Login == "" || token == "" {
		return err
	}
	if _, err := event.App.DB().NewQuery(`DELETE FROM {{leafen_made_through_agents}} WHERE [[made_id]] > {:from} AND [[made_id]] < {:to}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_app_delegations}} WHERE {:from} || [[token_hash]] = [[made_id]])`).
		Bind(dbx.Params{"from": appSessionMade, "to": appSessionMade + "~"}).Execute(); err != nil {
		return err
	}
	return by.noteLogin(event.App, appSessionMade+mcpTokenHash(token), userID)
}

// actsOutside is whether an action may send what it is given outside: it says
// so, or its app reaches there.
func (action appManifestAction) actsOutside(manifest appManifest) bool {
	return action.ExternalEffect || manifest.reachesOutside()
}

// appSeenOutside says whether people with no account come to an app now: to
// its rooms by a link, or at an address of its open to anyone.
func appSeenOutside(app core.App, install storedAppInstall, manifest appManifest) (bool, error) {
	if manifest.Guests != nil && appGuestsEnabled(app, install.ID) {
		return true, nil
	}
	for _, endpoint := range manifest.Endpoints {
		if opened, err := appEndpointOpened(app, install, endpoint); err != nil || opened {
			return opened, err
		}
	}
	return false, nil
}

// appActionGoes is where an action takes what it is given: outside itself, or
// into an app that people from outside come to.
func appActionGoes(app core.App, install storedAppInstall, manifest appManifest, action appManifestAction, input []byte) ([]outsideGoing, error) {
	seen := false
	if !action.actsOutside(manifest) {
		var err error
		if seen, err = appSeenOutside(app, install, manifest); err != nil || !seen {
			return nil, err
		}
	}
	return []outsideGoing{goesToAppAction(install.ID, appAgentName(manifest.Name, install.Slug), action.Key, appAgentName(action.Name, action.Key), input, seen)}, nil
}

// heldBeforeAppAction stops such an action, run on the app's screen in a
// browser an agent logged in; a person's own runs. true once answered.
func heldBeforeAppAction(event *core.RequestEvent, install storedAppInstall, manifest appManifest, action appManifestAction, input []byte) (bool, error) {
	if holds, err := readsOutsideHeld(event.App); err != nil || !holds {
		return err != nil, err
	}
	goings, err := appActionGoes(event.App, install, manifest, action, input)
	if err != nil {
		return true, appPlatformFailure(event, err)
	}
	return heldBeforeOutside(event, goings...)
}
