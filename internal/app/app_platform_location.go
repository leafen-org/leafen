//go:build !leafen_noapps

package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether a person lets a page plugin know where they are, as an app of the
// app platform (internal/platform/location.go): the browser's one answer to
// Leafen would do for every plugin whose manifest names the location, so no
// frame is let ask the browser. The plugin's page asks the page around it
// (internal/appframe/location.go), which asks the person for this plugin, once,
// and reads it for it. What they said is kept here, and changed on their page
// of the plugins they use.

const appDeviceLocation = "geolocation"

// appAsksLocation says the plugin's manifest names the location.
func appAsksLocation(manifest appManifest) bool {
	return slices.Contains(manifest.Device, appDeviceLocation)
}

// appFrameDevice are the browser's features the plugin's frame lets its screen ask for: never the location.
func appFrameDevice(manifest appManifest) []string {
	return slices.DeleteFunc(append([]string{}, manifest.Device...), func(each string) bool { return each == appDeviceLocation })
}

func registerAppLocationRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+appPlatformPersonLocationsPath, listPersonAppLocationsRoute)
	event.Router.GET(apiRoot+appPlatformPersonLocationPath, readPersonAppLocationRoute)
	event.Router.PUT(apiRoot+appPlatformPersonLocationSetPath, setPersonAppLocationRoute).Bind(requestBodyLimit(appPlatformInputMaxBytes))
}

// personAppLocations are the plugins the person may use that ask where they
// are, and what they said of each: "yes", "no", "" where they weren't asked.
func personAppLocations(app core.App, userID string) ([]appPersonLocationWire, error) {
	usable, err := usableApps(app, userID)
	if err != nil {
		return nil, err
	}
	locations := []appPersonLocationWire{}
	for _, each := range usable {
		id := each.Install.ID
		if !appAsksLocation(each.Manifest) || slices.ContainsFunc(locations, func(listed appPersonLocationWire) bool { return listed.InstallID == id }) {
			continue
		}
		let := false
		said := ""
		err := app.DB().NewQuery(`SELECT [[let]] FROM {{` + appLocationsTable + `}} WHERE [[install_id]] = {:install} AND [[user_id]] = {:user}`).
			Bind(dbx.Params{"install": id, "user": userID}).Row(&let)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, err
		case let:
			said = "yes"
		default:
			said = "no"
		}
		locations = append(locations, appPersonLocationWire{InstallID: id, AppName: appTextOrEmpty(each.Manifest.Name), Let: said})
	}
	return locations, nil
}

func listPersonAppLocationsRoute(event *core.RequestEvent) error {
	user, ok := appPerson(event)
	if !ok {
		return nil
	}
	locations, err := personAppLocations(event.App, user.Id)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, appPersonLocationList{Apps: locations})
}

// readPersonAppLocationRoute answers how one stands: read before a plugin is
// told where the person is and every few seconds while it follows them, so
// what they took back elsewhere, a plugin stopped, or one no longer theirs to
// use ends it.
func readPersonAppLocationRoute(event *core.RequestEvent) error {
	user, ok := appPerson(event)
	if !ok {
		return nil
	}
	return answerPersonAppLocation(event, user.Id)
}

func answerPersonAppLocation(event *core.RequestEvent, userID string) error {
	locations, err := personAppLocations(event.App, userID)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	for _, each := range locations {
		if each.InstallID == event.Request.PathValue("installId") {
			return event.JSON(http.StatusOK, each)
		}
	}
	return apiError(event, http.StatusNotFound, errorCodeAppInstallNotFound, "You use no such app that asks where you are.")
}

// setPersonAppLocationRoute keeps what the person said: theirs to say at their
// own screen, never a key's (user_key_account_routes.go).
func setPersonAppLocationRoute(event *core.RequestEvent) error {
	user, ok := appPerson(event)
	if !ok {
		return nil
	}
	input := appPersonLocationInput{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil {
		return appPlatformFailure(event, bodyRefusal(errAppInputInvalid, "location choice", err))
	}
	locations, err := personAppLocations(event.App, user.Id)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	installID := event.Request.PathValue("installId")
	if slices.ContainsFunc(locations, func(each appPersonLocationWire) bool { return each.InstallID == installID }) {
		if _, err := event.App.DB().NewQuery(`INSERT INTO {{` + appLocationsTable + `}} ([[install_id]], [[user_id]], [[let]], [[created]])
			VALUES ({:install}, {:user}, {:let}, {:now}) ON CONFLICT ([[install_id]], [[user_id]]) DO UPDATE SET [[let]] = excluded.[[let]], [[created]] = excluded.[[created]]`).
			Bind(dbx.Params{"install": installID, "user": user.Id, "let": input.On, "now": time.Now().UnixMilli()}).Execute(); err != nil {
			return appPlatformFailure(event, err)
		}
	}
	return answerPersonAppLocation(event, user.Id)
}
