//go:build !leafen_noapps

package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app session a key opened — an agent connection's or an MCP token's,
// POST /installed-apps/{id}/sessions — is that connection's, not the person
// at the app's screen (docs/apps.md 'Agents'). It opens only an app chosen
// for the connection, lasts no longer than it, and reaches what it reaches
// of the app: the app's access to the person's data, their store for it and
// its actions, held as the connection's app tools are — only one the app
// offers to agents, put to its person first where it asks or is high risk,
// with their hour kept for the connection. What only the app's screen does
// is refused, as the connection's own key is: outside addresses with the
// person's sign-ins (the relay and outside logins), the temporary store,
// rooms, and guest links and reports.

// appTokenInstall is the running app whose screen calls, with the person:
// for what only the screen does. A session a key opened is refused.
func appTokenInstall(event *core.RequestEvent) (storedAppInstall, appManifest, string, bool, error) {
	install, manifest, personID, ok, failure := appCallerInstall(event)
	if authority, _ := userKeyOf(event); ok && authority.AppOpenedBy != "" {
		return storedAppInstall{}, appManifest{}, "", false, apiError(event, http.StatusForbidden, errorCodeUserKeyClosed,
			"Only the app's own screen does this, not a session a connection's key opened: that session runs the app's actions "+
				"(as leafen_app_call does) and reads and changes the person's store for the app.")
	}
	return install, manifest, personID, ok, failure
}

// refuseUnchosenApp refuses a connection an app its person didn't choose for
// it; handled says it answered the call.
func refuseUnchosenApp(event *core.RequestEvent, connectionID, installID string) (handled bool, failure error) {
	chosen, limited, err := appConnectionChosenApps(event.App, connectionID)
	if err != nil {
		return true, appPlatformFailure(event, err)
	}
	if limited && !chosen[installID] {
		return true, apiError(event, http.StatusForbidden, errorCodeUserKeyClosed, "This app isn't one of those chosen for this connection.")
	}
	return false, nil
}

// appSessionOpener is the connection that opened an app session; found is
// false once it was disconnected.
func appSessionOpener(app core.App, connectionID string) (mcpAuthority, bool, error) {
	key, found, err := findUserKeyByID(app, connectionID)
	if err != nil || !found {
		return mcpAuthority{}, found, err
	}
	return mcpAuthority{ConnectionID: key.ConnectionID, PrincipalID: key.OwnerID, ClientName: key.Name, Scope: key.Scope,
		WorkspaceIDs: key.WorkspaceIDs, AllWorkspaces: key.AllWorkspaces, Agent: key.Agent}, true, nil
}

// gateOpenerAppAction checks an action run through a session a key opened.
// handled says it answered the call — refused, or waiting for the person's
// yes; else opener is the connection the run is for. The person's yes the
// agent passes on comes in the approval header, as in leafen_app_call.
func gateOpenerAppAction(event *core.RequestEvent, install storedAppInstall, manifest appManifest, action appManifestAction,
	session userKeyAuthority, input []byte) (opener mcpAuthority, handled bool, failure error) {
	opener, found, err := appSessionOpener(event.App, session.AppOpenedBy)
	if err != nil {
		return opener, true, appPlatformFailure(event, err)
	}
	if !found {
		return opener, true, apiError(event, http.StatusForbidden, errorCodeUserKeyClosed,
			"The connection that opened this app was disconnected.")
	}
	if !action.offeredToAgents() {
		return opener, true, apiError(event, http.StatusForbidden, errorCodeUserKeyClosed,
			"The app keeps this action from agents: its person runs it on the app's screen.")
	}
	usable := usableApp{Install: install, Manifest: manifest, TenancyKey: session.TenancyKey}
	chosen, err := appAgentChosen(event.App, opener, []usableApp{usable})
	if err != nil {
		return opener, true, appPlatformFailure(event, err)
	}
	if len(chosen) == 0 {
		return opener, true, apiError(event, http.StatusForbidden, errorCodeUserKeyClosed,
			"This app isn't one of those chosen for this connection.")
	}
	answer, err := askAppAgentAction(event.Request.Context(), event.App, usable, action, opener, input, event.Request.Header.Get(appApprovalHeader),
		"send this call again with the "+appApprovalHeader+" header set to %[1]s (or call leafen_app_call with the same input and approval set to %[1]s).")
	switch {
	case errors.Is(err, errMCPToolInvalid):
		return opener, true, apiError(event, http.StatusForbidden, errorCodeAppApprovalInvalid,
			strings.TrimPrefix(err.Error(), errMCPToolInvalid.Error()+": "))
	case err != nil:
		return opener, true, appPlatformFailure(event, err)
	case answer == nil:
		return opener, false, nil
	case answer.Approval == nil:
		return opener, true, apiError(event, http.StatusForbidden, errorCodeAppApprovalDeclined, "They didn't allow it; nothing ran.")
	}
	return opener, true, event.JSON(http.StatusPreconditionRequired, map[string]any{
		"error":    map[string]string{"code": errorCodeAppApprovalRequired, "message": answer.Approval.Message},
		"approval": answer.Approval,
	})
}
