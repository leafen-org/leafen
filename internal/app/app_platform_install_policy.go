//go:build !leafen_noapps

package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How people come to apps (docs/app-platform.md 3). Installs are the
// server's, by its administrators, who choose who uses each app; nobody else
// installs or adds one. A person who once added an app themselves — when
// the server let people add the apps its administrators allowed — keeps it
// as one of the people it is given to, and agrees again to what it may do
// when that changes (appConsentNeeded). The allowlist and the policy those
// people came by stay stored and are read no more.

func registerAppInstallPolicyRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+appConsentPath, appConsentRoute)
}

// appPerson is the person choosing their apps — signed in or through their
// key — never an app's token.
func appPerson(event *core.RequestEvent) (*core.Record, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return nil, false
	}
	if appTokenCall(event) {
		_ = apiError(event, http.StatusForbidden, errorCodeUserKeyClosed, "An app can't choose apps.")
		return nil, false
	}
	return user, true
}

// appPolicyFailure answers a person's call about an app: one not installed is not found.
func appPolicyFailure(event *core.RequestEvent, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return apiError(event, http.StatusNotFound, errorCodeAppInstallNotFound, "App not found.")
	}
	return appPlatformFailure(event, err)
}

func saveAppConsent(app core.App, installID, personID, permissionsHash string, now time.Time) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{leafen_app_consents}} ([[install_id]], [[person_id]], [[permissions_hash]], [[consented_at]])
		VALUES ({:install}, {:person}, {:hash}, {:now}) ON CONFLICT ([[install_id]], [[person_id]]) DO UPDATE
		SET [[permissions_hash]] = excluded.[[permissions_hash]], [[consented_at]] = excluded.[[consented_at]]`).Bind(dbx.Params{
		"install": installID, "person": personID, "hash": permissionsHash, "now": now.UnixMilli()}).Execute()
	return err
}

// appConsentNeeded is what a person who added an app themselves must agree
// to again because its permissions changed since they did; nil otherwise.
func appConsentNeeded(app core.App, install storedAppInstall, personID string) (*appConsentWire, error) {
	var consented string
	err := app.DB().NewQuery(`SELECT [[permissions_hash]] FROM {{leafen_app_consents}} WHERE [[install_id]] = {:install} AND [[person_id]] = {:person}`).
		Bind(dbx.Params{"install": install.ID, "person": personID}).Row(&consented)
	if errors.Is(err, sql.ErrNoRows) || err == nil && consented == install.PermissionsHash {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return nil, err
	}
	// The same approvals as the version they agreed to: nothing to agree to again.
	if carried, err := carryAppConsent(app, install, manifest, personID, consented); err != nil || carried {
		return nil, err
	}
	previous, agentChanges, err := appConsentedChanges(app, install.AppID, consented, personID, manifest)
	if err != nil {
		return nil, err
	}
	return &appConsentWire{AppID: manifest.ID, Name: manifest.Name, Developer: manifest.Developer.Name, Permissions: appPackagePermissions(app, install.PackageHash, manifest),
		PermissionsHash: install.PermissionsHash, InstallID: install.ID, Slug: install.Slug, PreviousPermissions: previous, AgentChanges: agentChanges,
		Builtin: appInstallBuiltin(app, install), DeveloperClaimed: appDeveloperClaimed(app, manifest, install.PackageHash)}, nil
}

func appConsentRoute(event *core.RequestEvent) error {
	user, ok := appPerson(event)
	if !ok {
		return nil
	}
	input := appConsentInput{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid,
			refusalMessage("Agree to what the app may do.", bodyRefusalReason("consent", err)))
	}
	install, err := loadAppInstall(event.App, event.Request.PathValue("installId"))
	if err != nil {
		return appPolicyFailure(event, err)
	}
	needed, err := appConsentNeeded(event.App, install, user.Id)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	if needed == nil {
		return event.JSON(http.StatusOK, appConsentWire{AppID: install.AppID, Name: map[string]string{}, Permissions: []appPermissionWire{},
			PermissionsHash: install.PermissionsHash, InstallID: install.ID, Slug: install.Slug})
	}
	// Without a hash: what the person is asked to agree to.
	if input.PermissionsHash == "" {
		return event.JSON(http.StatusOK, needed)
	}
	if input.PermissionsHash != install.PermissionsHash {
		return appPolicyFailure(event, errAppPermissionsChange)
	}
	if held, err := heldBeforeInstalling(event, install.PackageHash, outsideSaysConsent); held {
		return err
	} else if err != nil {
		return appPlatformFailure(event, err)
	}
	if err := event.App.RunInTransaction(func(tx core.App) error {
		if err := saveAppConsent(tx, install.ID, user.Id, install.PermissionsHash, time.Now()); err != nil {
			return err
		}
		return recordAppAudit(tx, install, "consent", user.Id, map[string]any{"permissionsHash": install.PermissionsHash})
	}); err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, needed)
}
