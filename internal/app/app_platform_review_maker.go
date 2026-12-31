//go:build !leafen_noapps

package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appDeveloper is who a package says made it, with a key only when its
// signature proved it: signedKey is the key the package was verified against
// (the stored package's key_fingerprint, empty unless it was signed). The
// fingerprint a manifest names without a signature is the package's own word,
// so an unsigned package that wrote Leafen's key down showed it as if Leafen
// had signed it.
func appDeveloper(app core.App, manifest appManifest, hash, signedKey string) appDeveloperWire {
	return appDeveloperWire{Name: manifest.Developer.Name, URL: manifest.Developer.URL, KeyFingerprint: signedKey, Claimed: appDeveloperClaimed(app, manifest, hash)}
}

// appDeveloperClaimed says whether a package names Leafen as its maker while
// it is neither built in nor of the official catalog: every screen says then
// that the name is the package's own word.
func appDeveloperClaimed(app core.App, manifest appManifest, hash string) bool {
	return readsAsLeafen(manifest.Developer.Name) && !appFromLeafen(app, hash)
}

// appFromLeafen says whether a package is built in or came from the official
// catalog, which reviews what it lists.
func appFromLeafen(app core.App, hash string) bool {
	var kept struct {
		Trust     string `db:"trust"`
		CatalogID string `db:"catalog_id"`
	}
	// dropped read: unread, it is told of as any other package
	if err := app.DB().NewQuery(`SELECT [[trust]], COALESCE([[catalog_id]], '') AS [[catalog_id]] FROM {{leafen_app_packages}} WHERE [[hash]] = {:hash}`).
		Bind(dbx.Params{"hash": hash}).One(&kept); err != nil {
		return false
	}
	return kept.Trust == appTrustBuiltin || kept.Trust == appTrustCatalog && kept.CatalogID == appOfficialCatalogID
}

// appDeveloperLooksLike is the maker a package names that nothing shows it
// is: Leafen, or the maker of one of Leafen's apps (built in, or listed by
// the official catalog), for a package that isn't built in and didn't come
// from the official catalog. Anyone can write that name in a manifest, signed
// or not, so its review says so beside it, as it does for a name that passes
// for Leafen's (appNameLooksLike).
func appDeveloperLooksLike(app core.App, manifest appManifest, stored storedAppPackage) string {
	if appFromLeafen(app, stored.Hash) {
		return ""
	}
	claimed := nameShape(manifest.Developer.Name)
	if claimed == "" {
		return ""
	}
	if readsAsLeafen(manifest.Developer.Name) {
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
		if nameShape(maker) == claimed {
			return maker
		}
	}
	return ""
}
