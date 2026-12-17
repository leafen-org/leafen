package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app's endpoints may use and used: an administrator's limits for the
// app, the hours' counts,
// and the files its endpoints kept for each person.

const (
	// A public endpoint answers whoever comes, each address up to so many
	// requests a minute.
	appEndpointPublicPerMinute = 600
	// Every other endpoint answers a person's own programs, signed in with
	// their app password, and a program asks far more than a person does:
	// Finder sends some twenty requests for each small file it copies, so a
	// folder of three hundred stopped at the twenty-sixth under a public
	// endpoint's number. These have as many as an administrator may allow,
	// which no copying reaches; what keeps one person's programs from crowding
	// out the others' is half the app's requests at once (admit), and
	// Leafen's own work stays ahead by the app's budget of calls.
	appEndpointPersonPerMinute    = appEndpointMaxPerMinute
	appEndpointDefaultConcurrent  = 4
	appEndpointMaxPerMinute       = 60000
	appEndpointMaxConcurrent      = 64
	appEndpointMaxPersonStorageMB = 10 << 20
)

// appEndpointDefaults are the limits of an app's endpoints — one of them, or
// all it has — while an administrator set none: no storage limit of the
// app's own beyond the organization's, and a public endpoint's requests a
// minute where all of them are public.
func appEndpointDefaults(endpoints ...appManifestEndpoint) appEndpointLimitsWire {
	limits := appEndpointLimitsWire{PerMinute: appEndpointPersonPerMinute, Concurrent: appEndpointDefaultConcurrent}
	if !slices.ContainsFunc(endpoints, func(endpoint appManifestEndpoint) bool { return !endpoint.Public }) {
		limits.PerMinute = appEndpointPublicPerMinute
	}
	return limits
}

// loadAppEndpointLimits is what an administrator set for the app's
// endpoints, or the defaults of these endpoints when they set none. Limits
// not read are an error, never the defaults.
func loadAppEndpointLimits(app core.App, installID string, endpoints ...appManifestEndpoint) (appEndpointLimitsWire, error) {
	limits := appEndpointDefaults(endpoints...)
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[per_minute]], [[concurrent]], [[person_storage_mb]] FROM {{leafen_app_endpoint_limits}}
		WHERE [[install_id]] = {:install}`).Bind(dbx.Params{"install": installID}), &limits.PerMinute, &limits.Concurrent, &limits.PersonStorageMB); err != nil {
		return appEndpointLimitsWire{}, err
	}
	return limits, nil
}

// appEndpointStoredBytes is what an app's endpoints keep now for a person —
// or, with no person, for everyone: the files it kept that are still there.
func appEndpointStoredBytes(app core.App, installID, userID string) (int64, error) {
	var stored int64
	err := app.DB().NewQuery(`SELECT CAST(COALESCE(SUM([[file]].[[size]]), 0) AS INTEGER) FROM {{leafen_app_endpoint_files}} [[kept]]
		JOIN {{leafen_files}} [[file]] ON [[file]].[[id]] = [[kept]].[[file_id]]
		WHERE [[kept]].[[install_id]] = {:install} AND ({:user} = '' OR [[kept]].[[user_id]] = {:user})`).
		Bind(dbx.Params{"install": installID, "user": userID}).Row(&stored)
	return stored, err
}

// appEndpointOpened reports whether an administrator opened a public
// endpoint for the app's permissions as they are now; an update that
// changes them closes it again.
func appEndpointOpened(app core.App, install storedAppInstall, endpoint appManifestEndpoint) (bool, error) {
	if !endpoint.Public {
		return false, nil
	}
	hash := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[permissions_hash]] FROM {{leafen_app_endpoint_public}} WHERE [[install_id]] = {:install} AND [[endpoint_key]] = {:key}`).
		Bind(dbx.Params{"install": install.ID, "key": endpoint.Key}), &hash); err != nil {
		return false, err
	}
	return hash != "" && hash == install.PermissionsHash, nil
}
