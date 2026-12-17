//go:build !leafen_noapps

package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A catalog's apps it no longer offers (catalog-apps/README.md): the index
// names them in "retired" (the official catalog's list is
// catalog-apps/retired.json) and still carries their latest version, so a
// server that installed one keeps it running and is offered its fixes as an
// update, but no other server is shown it in "Browse apps", the server's App
// catalog or a person's Apps page, or may install it from a catalog.
// appCatalogRetired names the ones Leafen retired before an index could say
// so, for a catalog made then — a closed network's older bundle: the Vault
// was only ever a trial of the app platform.
var appCatalogRetired = map[string]bool{"app.leafen.vault": true}

// appCatalogIndexRetires reports whether a catalog no longer offers an app.
func appCatalogIndexRetires(index appCatalogIndex, appID string) bool {
	return appCatalogRetired[appID] || slices.Contains(index.Retired, appID)
}

// appCatalogOffered is the entries of a catalog's index a server is shown:
// a retired app's only where it is installed, and none for an app the
// executable carries (builtin), which comes and updates with Leafen and shows
// once, as Leafen's own.
func appCatalogOffered(index appCatalogIndex, installed map[string]string, builtin map[string]bool) []appCatalogApp {
	offered := make([]appCatalogApp, 0, len(index.Apps))
	for _, entry := range index.Apps {
		if builtin[entry.ID] {
			continue
		}
		if _, has := installed[entry.ID]; has || !appCatalogIndexRetires(index, entry.ID) {
			offered = append(offered, entry)
		}
	}
	return offered
}

// appBuiltinIDs are the IDs of the apps the executable carries.
func appBuiltinIDs() map[string]bool {
	ids := map[string]bool{}
	for _, builtin := range loadAppBuiltins() {
		ids[builtin.Package.Manifest.ID] = true
	}
	return ids
}

// appCatalogRetiredFor reports whether a catalog app is one its catalog no
// longer offers and this server has no install of it, as if the catalog
// didn't list it.
func appCatalogRetiredFor(app core.App, index appCatalogIndex, appID string) (bool, error) {
	if !appCatalogIndexRetires(index, appID) {
		return false, nil
	}
	installs, err := loadAppInstalls(app, "[[app_id]] = {:app}", dbx.Params{"app": appID})
	return len(installs) == 0, err
}
