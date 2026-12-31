//go:build !leafen_noapps

package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An app's action from a database automation or button (docs/app-platform.md
// 10): the same worker function and rules as from the app's screen. It goes
// to the app's durable queue, retried as its other calls are, and runs for
// the person whose change set it off (a button: who pressed it). An action
// that asks for approval, a high-risk one, or any action where the
// administrator oversees the organization doesn't run unattended.

const (
	appQueueAutomation       = "automation"
	appAutomationInputBytes  = 16 << 10
	appAutomationViaButton   = "button"
	appAutomationViaDatabase = "automation"
)

var errAppAutomationAction = errors.New("the app's action can't run from an automation")

func normalizeInteractiveAutomationAppAction(action *interactiveAutomationAction) error {
	action.AppInstallID, action.AppAction = strings.TrimSpace(action.AppInstallID), strings.TrimSpace(action.AppAction)
	if !boundedAutomationString(action.AppInstallID, interactiveAutomationMaxIdentifierRunes) {
		return automationRefused("appInstallId names the installed app, 1–%d characters", interactiveAutomationMaxIdentifierRunes)
	}
	if !appKeyPattern.MatchString(action.AppAction) {
		return automationRefused("appAction is the key of one of the app's actions, not %q", action.AppAction)
	}
	if len(action.AppInput) == 0 {
		action.AppInput = json.RawMessage(`{}`)
	}
	if len(action.AppInput) > appAutomationInputBytes || !appJSONObject(action.AppInput) {
		return automationRefused("appInput is an object of at most %d bytes", appAutomationInputBytes)
	}
	return nil
}

// appAutomationAction is the app's action an automation names, when it may
// run unattended for the person in the organization.
func appAutomationAction(app core.App, installID, key, personID, tenancy string) (storedAppInstall, appManifest, appManifestAction, error) {
	install, err := loadAppInstall(app, installID)
	if err != nil || install.Status != "active" || install.RemovedAt != 0 {
		return install, appManifest{}, appManifestAction{}, refusedUnlessStorage(errAppAutomationAction, err)
	}
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return install, manifest, appManifestAction{}, err
	}
	action, found := appManifestActionByKey(manifest, key)
	if !found || action.asksBeforeOthersRun() || appOverseen(app, tenancy) {
		return install, manifest, action, errAppAutomationAction
	}
	if granted, err := appGranted(app, install.ID, tenancy, personID); err != nil || !granted {
		return install, manifest, action, refusedUnlessStorage(errAppAutomationAction, err)
	}
	return install, manifest, action, nil
}

// appAutomationRunAction is the queued call's action, if it may still run.
func appAutomationRunAction(app core.App, install storedAppInstall, key, personID, tenancy string) (appManifestAction, error) {
	_, _, action, err := appAutomationAction(app, install.ID, key, personID, tenancy)
	return action, err
}

// refuseInteractiveAutomationAppAction refuses a button's step whose app
// isn't its presser's to use, or whose action runs from no button: queued all
// the same, it was dropped unrun and the press said nothing of it.
func refuseInteractiveAutomationAppAction(app core.App, authorization pageAuthorization, action interactiveAutomationAction) error {
	tenancy, err := appWorkspaceTenancyOf(app, authorization.Workspace.WorkspaceID)
	if err != nil {
		return err
	}
	personID := authorization.Workspace.PrincipalID
	install, _, _, refused := appAutomationAction(app, action.AppInstallID, action.AppAction, personID, tenancy)
	if refused == nil || storageFailure(refused) {
		return refused
	}
	if install.ID != "" && install.Status == "active" && install.RemovedAt == 0 {
		if granted, err := appGranted(app, install.ID, tenancy, personID); err != nil {
			return err
		} else if !granted {
			return refuse(&interactiveAutomationLack{Reason: interactiveAutomationPressRefusedApp},
				"appInstallId names an app you aren't among the people who may use: ask an administrator")
		}
	}
	return refuse(&interactiveAutomationLack{Reason: interactiveAutomationPressRefusedAction},
		"appAction names no action of an app here that runs from a button: the app is turned off or removed, or the action asks a person first")
}

// automationAppActionAllowed says the saving person may name the app's
// action in an automation of this workspace; err is the workspace's
// organization not read.
func automationAppActionAllowed(app core.App, authorization pageAuthorization, action interactiveAutomationAction) (bool, error) {
	tenancy, err := appWorkspaceTenancyOf(app, authorization.Workspace.WorkspaceID)
	if err != nil {
		return false, err
	}
	_, _, _, err = appAutomationAction(app, action.AppInstallID, action.AppAction, authorization.Workspace.PrincipalID, tenancy)
	if storageFailure(err) {
		return false, err
	}
	return err == nil, nil
}

// usableAppAutomations are the actions an automation may run — those that
// don't ask for approval and aren't high risk — with the fields of their
// input.
func usableAppAutomations(manifest appManifest) []usableAppAutomationWire {
	automations := []usableAppAutomationWire{}
	for _, action := range manifest.Actions {
		if action.asksBeforeOthersRun() {
			continue
		}
		schema := struct {
			Properties map[string]struct {
				Title string `json:"title"`
				Type  any    `json:"type"`
			} `json:"properties"`
			Required []string `json:"required"`
		}{}
		_ = json.Unmarshal(action.Input, &schema)
		fields := []usableAppInputFieldWire{}
		for _, key := range appSchemaPropertyOrder(action.Input) {
			property := schema.Properties[key]
			kind, _ := property.Type.(string)
			if !appOneOf(kind, []string{"string", "number", "integer", "boolean"}) {
				kind = "other"
			}
			label := key
			if title := strings.TrimSpace(property.Title); title != "" {
				label = title
			}
			fields = append(fields, usableAppInputFieldWire{Key: key, Label: label, Labels: appTextOrEmpty(action.InputLabels[key]), Type: kind,
				Required: appOneOf(key, schema.Required)})
		}
		automations = append(automations, usableAppAutomationWire{Key: action.Key, Name: appTextOrEmpty(action.Name),
			ExternalEffect: action.ExternalEffect, Fields: fields})
	}
	return automations
}

// appWorkspaceTenancyOf names the organization a workspace belongs to — the
// server's for one of none; a workspace not read is an error, never the
// server's.
func appWorkspaceTenancyOf(app core.App, workspaceID string) (string, error) {
	var organization string
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": workspaceID}), &organization); err != nil {
		return "", err
	}
	if organization == "" {
		return appTenancyServer, nil
	}
	return "org:" + organization, nil
}

// queueAutomationAppActions puts the run's app actions in their apps'
// queues, once for the run.
func queueAutomationAppActions(app core.App, candidate databaseAutomationEvaluationCandidate, actions []interactiveAutomationAction, outcomeID string, now time.Time) error {
	tenancy := ""
	for _, action := range actions {
		if action.Type != interactiveAutomationActionRunAppAction {
			continue
		}
		if tenancy == "" {
			var err error
			if tenancy, err = appWorkspaceTenancyOf(app, candidate.WorkspaceID); err != nil {
				return err
			}
		}
		via, definition := appAutomationViaDatabase, candidate.DefinitionID
		if button, ok := strings.CutPrefix(definition, interactiveAutomationButtonDeliveryPrefix); ok {
			via, definition = appAutomationViaButton, button
		}
		body, _ := json.Marshal(map[string]any{"input": action.AppInput, "via": map[string]string{
			"kind": via, "automation": definition, "database": candidate.DatabaseID, "page": candidate.RowID}})
		// One for an app turned off here is kept as let go of, not to run once
		// the app is on again.
		status, finished := "waiting", int64(0)
		if on, err := appOnIn(app, action.AppInstallID, tenancy); err != nil {
			return err
		} else if !on {
			status, finished = appTurnedOff, now.UnixMilli()
		}
		if _, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_app_hook_events}}
			([[id]], [[install_id]], [[hook]], [[delivery]], [[content_type]], [[body]], [[status]], [[finished_at]], [[received_at]], [[kind]],
				[[topic]], [[person_id]])
			SELECT {:id}, [[id]], {:key}, {:delivery}, 'application/json', {:body}, {:status}, {:finished}, {:now}, {:kind}, {:tenancy}, {:person}
			FROM {{leafen_app_installs}} WHERE [[id]] = {:install} AND [[removed_at]] = 0`).Bind(dbx.Params{
			"id": security.RandomString(20), "install": action.AppInstallID, "key": action.AppAction,
			"delivery": automationStableID("haa", outcomeID, action.ID), "body": body, "now": now.UnixMilli(),
			"kind": appQueueAutomation, "status": status, "finished": finished, "tenancy": tenancy, "person": candidate.ActorID,
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
