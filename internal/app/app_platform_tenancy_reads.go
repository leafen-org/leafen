//go:build !leafen_noapps

package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which organization an app's call works in, read through the read
// boundary (db_read.go): an organization not read is an error, never one the
// app has no workspace in.

// appWorkspaceTenancyKnown says the app has a workspace in the organization.
func appWorkspaceTenancyKnown(app core.App, installID, tenancy string) (bool, error) {
	if tenancy == "" {
		return false, nil
	}
	var count int
	_, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_app_workspaces}} WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy}`).
		Bind(dbx.Params{"install": installID, "tenancy": tenancy}), &count)
	return count > 0, err
}

// appRunRequestTenancy is the organization a host call works in: the run's,
// else the one the call names when the app has a workspace there.
func appRunRequestTenancy(host *appWorkerHost, named string) (string, error) {
	if host.run.Tenancy != "" {
		return host.run.Tenancy, nil
	}
	known, err := appWorkspaceTenancyKnown(host.app, host.install.ID, named)
	if err != nil || !known {
		return "", err
	}
	return named, appRunsIn(host.app, host.install.ID, named)
}

// appEndpointPublicTenancy is the organization an unsigned request names
// with ?org=, when the app has a workspace there; otherwise none.
func appEndpointPublicTenancy(app core.App, install storedAppInstall, request *http.Request) (string, error) {
	organization := request.URL.Query().Get("org")
	if organization == "" {
		return "", nil
	}
	known, err := appWorkspaceTenancyKnown(app, install.ID, "org:"+organization)
	if err != nil || !known {
		return "", err
	}
	return "org:" + organization, nil
}
