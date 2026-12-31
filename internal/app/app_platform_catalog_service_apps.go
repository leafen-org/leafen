//go:build !leafen_noapps

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/applisting"
)

// A schema 2 index lists both kinds of Leafen apps in one list (the
// server's one list of apps, Browse and Installed, holds both): page
// plugins as schema 1 lists them, and apps on the app
// platform, kind "service-app" — each by its package's address and SHA-256,
// its maker's signing key, its digest and the oldest Leafen it installs on.
// A server older than schema 2 refuses such an index whole, so Leafen's
// releases still carry a schema 1 index of the page plugins for those, and a
// server that reads schema 2 is given another official address
// (appOfficialCatalogURL). Every reader of a catalog takes its page plugins
// from Apps as before; the platform's apps are kept apart (ServiceApps),
// offered on Browse beside them, and installed by the platform from the
// catalog (account.Checks.CatalogPackage), which checks the package against
// the entry before anything is installed.

const (
	appCatalogKindPagePlugin = "page-plugin"
	appCatalogKindServiceApp = "service-app"
	// appCatalogServicePackageMaxBytes is the most of an app on the app
	// platform downloaded, its package's own bound.
	appCatalogServicePackageMaxBytes = 32 << 20
)

func init() {
	serviceCatalogPackage = catalogServicePackage
}

// appCatalogServiceUse is a service an app on the app platform reaches as its
// people, and how far: "read" or "change".
type appCatalogServiceUse struct {
	Service string `json:"service"`
	May     string `json:"may"`
	// Why is why the app says it uses the service, and how, by language.
	Why map[string]string `json:"why,omitempty"`
}

// appCatalogKindProblem is what an entry's kind lacks, "" for none — and
// for a page plugin, whose own checks follow (appCatalogEntryProblem).
func appCatalogKindProblem(entry appCatalogApp) string {
	switch entry.Kind {
	case "", appCatalogKindPagePlugin:
		return ""
	case appCatalogKindServiceApp:
	default:
		return fmt.Sprintf("kind %q isn't page-plugin or service-app", entry.Kind)
	}
	switch {
	case !appKeyLike(entry.ID):
		return "id is empty, over 128 characters or holds a space or slash"
	case entry.Slug == "", entry.Version == "", len(entry.Name) == 0:
		return "slug, version or name is empty"
	case entry.Package.URL == "":
		return "package.url is empty"
	case !appDigestPattern.MatchString(entry.Package.SHA256):
		return "package.sha256 isn't a SHA-256 digest"
	case entry.KeyFingerprint != "" && !appDigestPattern.MatchString(entry.KeyFingerprint):
		return "keyFingerprint isn't a key's SHA-256 fingerprint"
	case entry.Digest != "" && !appDigestPattern.MatchString(entry.Digest):
		return "digest isn't a SHA-256 digest"
	case entry.MinLeafen != "" && !appVersionPattern.MatchString(entry.MinLeafen):
		return "minLeafen isn't a semantic version"
	case appCatalogScreenshotProblem(entry) != "":
		return appCatalogScreenshotProblem(entry)
	}
	for _, use := range entry.Uses {
		if use.Service == "" || use.May != "read" && use.May != "change" {
			return "uses names a service with read or change"
		}
	}
	return ""
}

// appCatalogSchemaProblem is what an index's schema refuses of its entries:
// a schema 1 index lists page plugins alone.
func appCatalogSchemaProblem(index appCatalogIndex) string {
	for position, entry := range index.Apps {
		if index.Schema == 1 && entry.Kind == appCatalogKindServiceApp {
			return fmt.Sprintf("apps[%d] (%q) is an app on the app platform, which only a schema 2 index lists", position, entry.ID)
		}
	}
	return ""
}

// splitAppCatalogKinds keeps an index's page plugins in Apps and puts its
// apps on the app platform in ServiceApps.
func splitAppCatalogKinds(index *appCatalogIndex) {
	plugins := make([]appCatalogApp, 0, len(index.Apps))
	index.ServiceApps = nil
	for _, entry := range index.Apps {
		if entry.Kind == appCatalogKindServiceApp {
			index.ServiceApps = append(index.ServiceApps, entry)
			continue
		}
		plugins = append(plugins, entry)
	}
	index.Apps = plugins
}

// appServiceAppsInstalled are the apps on the app platform installed now, by
// their manifest id, at their versions (Service.AppsInstalled).
func appServiceAppsInstalled(ctx context.Context) map[string]string {
	installed, _ := appPlatformInstalls(ctx)
	return installed
}

// appPlatformInstalls are the apps on the app platform installed now, and
// whether a service that installs them answers at all.
func appPlatformInstalls(ctx context.Context) (map[string]string, bool) {
	installed, platform := map[string]string{}, false
	for _, service := range servicesOn() {
		if service.AppsInstalled != nil && serviceAnswers(ctx, service) {
			platform = true
			for id, version := range service.AppsInstalled(ctx) {
				installed[id] = version
			}
		}
	}
	return installed, platform
}

// appCatalogServiceEntries are the apps on the app platform a catalog offers
// on Browse: not retired unless installed, not revoked — by their key or
// their digest, as the platform stops what is installed —, with whether this
// server is new enough.
func appCatalogServiceEntries(catalog storedAppCatalog, index appCatalogIndex, installed map[string]string,
	revoked account.AppRevocations, updates appSelfUpdates) []appCatalogEntryWire {
	featured := map[string]bool{}
	for _, id := range index.Featured {
		featured[id] = true
	}
	entries := []appCatalogEntryWire{}
	for _, entry := range index.ServiceApps {
		entry = entry.over(installed[entry.ID])
		if appCatalogIndexRetires(index, entry.ID) && installed[entry.ID] == "" || revoked.Revoked(entry.KeyFingerprint, entry.Digest) != "" {
			continue
		}
		uses := []appCatalogServiceUseWire{}
		for _, use := range entry.Uses {
			uses = append(uses, appCatalogServiceUseWire{Service: use.Service, May: use.May})
		}
		needs := leafenNeeded(entry.MinLeafen)
		// An app on the app platform reaches outside only through Leafen, by
		// the addresses its entry names (network.relay): its screen asks no
		// address, its worker only the platform (platform-apps).
		network, relay := appCatalogServiceReach(entry.Network)
		wire := appCatalogEntryWire{IconURL: appCatalogEntryIcon(entry.Icon), CatalogID: catalog.ID, CatalogName: catalog.Name,
			CatalogKind: catalog.Kind, ID: entry.ID, Slug: entry.Slug, Name: entry.Name, Summary: appTextOrEmpty(entry.Summary),
			Developer: entry.Developer, Category: entry.Category, Tags: entry.Tags, Version: entry.Version, Reviewed: entry.Reviewed,
			Added: entry.Added, Updated: entry.Updated, Languages: entry.Languages, Network: network, Relay: relay, Risk: "medium",
			Featured: featured[entry.ID], Example: entry.Example, InstalledVersion: installed[entry.ID],
			InstalledChange: appInstalledChange(installed[entry.ID], entry.Version), Kind: appCatalogKindServiceApp,
			MinLeafen: entry.MinLeafen, Fits: needs == "", KeyFingerprint: entry.KeyFingerprint, Uses: uses, Agent: entry.Agent,
			Schedules: entry.Schedules, Reaches: entry.Reaches, Newer: entry.newer()}
		wire.SelfUpdate = updates.says(context.Background(), listedVersion(catalog.ID, entry), wire.InstalledChange, appCatalogKindServiceApp)
		if wire.Tags == nil {
			wire.Tags = []string{}
		}
		if wire.Languages == nil {
			wire.Languages = []string{}
		}
		entries = append(entries, appCatalogListed(wire, catalog, entry))
	}
	return entries
}

// appCatalogKindsFilled marks Browse's page plugins as such — reaching
// nothing as the platform's apps do —, keeps to one kind when one is asked for, and counts each catalog's apps as
// Browse offers them.
func appCatalogKindsFilled(catalogs []appCatalogSourceWire, apps []appCatalogEntryWire, kind string) ([]appCatalogSourceWire, []appCatalogEntryWire) {
	offered := map[string]int{}
	kept := apps[:0]
	for position := range apps {
		if apps[position].Kind == "" {
			apps[position].Kind = appCatalogKindPagePlugin
		}
		if kind != "" && apps[position].Kind != kind {
			continue
		}
		if apps[position].Uses == nil {
			apps[position].Uses = []appCatalogServiceUseWire{}
		}
		offered[apps[position].CatalogID]++
		kept = append(kept, apps[position])
	}
	apps = kept
	for position := range catalogs {
		catalogs[position].AppCount = offered[catalogs[position].ID]
	}
	appCatalogListingFilled(apps)
	return catalogs, apps
}

// catalogServiceEntry is a trusted catalog's entry for an app on the app
// platform, refused where the server can't install it: too old for it, or
// the catalog retired the app and it isn't here.
func catalogServiceEntry(ctx context.Context, app core.App, catalogID, appID string) (storedAppCatalog, appCatalogApp, error) {
	catalog, err := loadAppCatalog(app, catalogID)
	if errors.Is(err, sql.ErrNoRows) {
		return catalog, appCatalogApp{}, fmt.Errorf("no catalog %q is trusted here", catalogID)
	}
	if err != nil {
		return catalog, appCatalogApp{}, err
	}
	index, ok := readAppCatalogIndex(catalog)
	if !ok {
		return catalog, appCatalogApp{}, fmt.Errorf("the catalog %q hasn't been read yet", catalog.Name)
	}
	for _, entry := range index.ServiceApps {
		if entry.ID != appID {
			continue
		}
		entry = entry.over(appServiceAppsInstalled(ctx)[entry.ID])
		if refusal := needsLeafen(entry.MinLeafen); refusal != nil {
			return catalog, entry, refusal
		}
		// A retired app goes on where it is installed, its new versions too, and is installed nowhere else (app_platform_catalog_retired.go).
		if appCatalogIndexRetires(index, entry.ID) && appServiceAppsInstalled(ctx)[entry.ID] == "" {
			return catalog, entry, fmt.Errorf("the catalog %q retired %s: only a server that installed it takes its new versions", catalog.Name, entry.ID)
		}
		return catalog, entry, nil
	}
	return catalog, appCatalogApp{}, fmt.Errorf("the catalog %q lists no app %q on the app platform", catalog.Name, appID)
}

// catalogServicePackage is an app on the app platform a trusted catalog
// lists, its package downloaded and checked against the entry's SHA-256
// (account.Checks.CatalogPackage); without download, what the entry says of
// it alone (CatalogListed), beside why it can't be installed here where so.
func catalogServicePackage(ctx context.Context, app core.App, catalogID, appID string, download bool) (account.CatalogPackage, error) {
	catalog, entry, err := catalogServiceEntry(ctx, app, catalogID, appID)
	if err != nil && (download || entry.ID == "") {
		return account.CatalogPackage{}, err
	}
	listed := account.CatalogPackage{ID: entry.ID, Version: entry.Version, KeyFingerprint: entry.KeyFingerprint, Digest: entry.Digest,
		SHA256: entry.Package.SHA256, Catalog: catalog.Name, Official: catalog.Kind == "official", Repo: applisting.RepoName(entry.Repo)}
	if entry.newest != nil {
		listed.NewerVersion, listed.NewerNeeds = entry.newest.Version, entry.newest.MinLeafen
	}
	if !download {
		return listed, err
	}
	if listed.Data, err = downloadCatalogServicePackage(ctx, app, catalog, entry); err != nil {
		return account.CatalogPackage{}, err
	}
	return listed, nil
}

// downloadCatalogServicePackage downloads an entry's package as the page
// plugins' are, its address read against the catalog's, and keeps it only
// when its SHA-256 is the entry's. A catalog given as a file names packages
// only by an address.
func downloadCatalogServicePackage(ctx context.Context, app core.App, catalog storedAppCatalog, entry appCatalogApp) ([]byte, error) {
	base, _ := url.Parse(catalog.URL)
	if base == nil {
		base = &url.URL{}
	}
	target, err := base.Parse(entry.Package.URL)
	if err != nil {
		return nil, fmt.Errorf("the catalog's package.url for %q isn't an address", entry.ID)
	}
	spool, err := serverSpoolDir(app.DataDir(), "app-package")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(spool)
	path := filepath.Join(spool, "package.zip")
	digest, err := fetchAppCatalogFile(ctx, target.String(), appCatalogServicePackageMaxBytes, path)
	if err != nil {
		return nil, err
	}
	if digest != entry.Package.SHA256 {
		return nil, fmt.Errorf("%s's package isn't the one the catalog lists: its SHA-256 differs", entry.ID)
	}
	return os.ReadFile(path)
}
