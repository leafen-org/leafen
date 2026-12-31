//go:build !leafen_noapps

package app

import (
	"net/http"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appframe"
)

// An app's screen that reaches outside by itself — at network.direct's
// addresses, or by its peer connections — goes by the policy its page came
// with, which nothing changes in an open page. So a session says which it has,
// and the list of apps, which every open screen reads again as apps change
// (apps_changed_follow.go), which it has now: the page around has the screen
// narrow itself as strict mode comes on, the app is stopped or taken from its
// person (web/src/components/apps/useAppWays.ts, appframe.Narrow). The other
// ways out go through the server, which asks at each.

// goesOutItself says a version asks for a way its screens would go out by themselves.
func (manifest appManifest) goesOutItself() bool {
	return len(manifest.Network.Direct) > 0 || manifest.Realtime != nil && manifest.Realtime.WebRTC
}

// appWaysAtFirst are the ways an app's screen has as it opens, nil for one that has none.
func appWaysAtFirst(app core.App, request *http.Request, usable usableApp, ticket string) (*appScreenWaysWire, error) {
	manifest := usable.Manifest
	if !manifest.goesOutItself() {
		return nil, nil
	}
	origins, err := framingOrigins(request)
	if err != nil {
		return nil, err
	}
	directly, err := appsGoDirectly(app)
	if err != nil {
		return nil, err
	}
	ways := &appScreenWaysWire{Direct: directly(usable), WebRTC: manifest.Realtime != nil && manifest.Realtime.WebRTC}
	manifest.Network.Direct = nil
	ways.Shut = appframe.DirectRules(appFramePolicy(origins, ticket, manifest, true))
	return ways, nil
}

// appsGoDirectly tells of each app whether its screens reach their own
// addresses outside now, under no strict mode of the server's or its tenancy's.
func appsGoDirectly(app core.App) (func(usable usableApp) bool, error) {
	settings, err := loadAppPlatformSettings(app)
	if err != nil {
		return nil, err
	}
	strict := []string{}
	if err := queryColumn(app.DB().NewQuery(`SELECT [[tenancy_key]] FROM {{leafen_app_strict_tenancies}}`).Bind(dbx.Params{}), &strict); err != nil {
		return nil, err
	}
	return func(usable usableApp) bool {
		return len(usable.Manifest.Network.Direct) > 0 && !settings.StrictNetwork && !slices.Contains(strict, usable.TenancyKey)
	}, nil
}
