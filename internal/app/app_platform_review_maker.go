//go:build !leafen_noapps

package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appDeveloper is who a package says made it, with a key only when its
// signature proved it: signedKey is the key the package was verified against
// (the stored package's key_fingerprint, empty unless it was signed). The
// fingerprint a manifest names without a signature is the package's own word,
// so an unsigned package that wrote Leafen's key down showed it as if Leafen
// had signed it.
func appDeveloper(manifest appManifest, signedKey string) appDeveloperWire {
	return appDeveloperWire{Name: manifest.Developer.Name, URL: manifest.Developer.URL, KeyFingerprint: signedKey}
}

// appDeveloperLooksLike is the maker a package names that nothing shows it
// is: Leafen, or the maker of one of Leafen's apps (built in, or listed by
// the official catalog), for a package that isn't built in and didn't come
// from the official catalog. Anyone can write that name in a manifest, signed
// or not, so its review says so beside it, as it does for a name that passes
// for Leafen's (appNameLooksLike).
func appDeveloperLooksLike(app core.App, manifest appManifest, stored storedAppPackage) string {
	if stored.Trust == appTrustBuiltin {
		return ""
	}
	if stored.Trust == appTrustCatalog {
		var catalogID string
		// dropped read: the official catalog's mark only; unread, the review warns as for any other package
		if err := app.DB().NewQuery(`SELECT [[catalog_id]] FROM {{leafen_app_packages}} WHERE [[hash]] = {:hash}`).
			Bind(dbx.Params{"hash": stored.Hash}).Row(&catalogID); err == nil && catalogID == appOfficialCatalogID {
			return ""
		}
	}
	fold := func(value string) string { return strings.ToLower(strings.Join(strings.Fields(value), "")) }
	claimed := fold(manifest.Developer.Name)
	if claimed == "" {
		return ""
	}
	if strings.Contains(claimed, "leafen") || strings.Contains(claimed, "리펜") {
		return "Leafen"
	}
	makers := []string{}
	for _, builtin := range loadAppBuiltins() {
		makers = append(makers, builtin.Package.Manifest.Developer.Name)
	}
	// dropped read: an unread catalog leaves only the built-in apps' makers to compare
	if catalogs, err := loadAppCatalogs(app); err == nil {
		for _, catalog := range catalogs {
			if index, ok := readAppCatalogIndex(catalog); ok && catalog.Kind == "official" {
				for _, entry := range index.Apps {
					makers = append(makers, entry.Developer)
				}
			}
		}
	}
	for _, maker := range makers {
		if fold(maker) == claimed {
			return maker
		}
	}
	return ""
}
