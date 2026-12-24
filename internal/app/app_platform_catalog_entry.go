//go:build !leafen_noapps

package app

import (
	"encoding/base64"
	"strings"
)

// A catalog's index and its app entries (docs/apps.md "Distribution"): what
// `leafen app publish` writes for a package and the index signs, what a
// server checks before it trusts the index, and the icon a list shows for an
// app that isn't installed yet.

// appCatalogIndex is a catalog's signed index. Retired names the apps it
// still carries for the servers that installed them but offers no one else
// (app_platform_catalog_retired.go).
type appCatalogIndex struct {
	Schema   int                `json:"schema"`
	Catalog  string             `json:"catalog"`
	Featured []string           `json:"featured,omitempty"`
	Retired  []string           `json:"retired,omitempty"`
	Apps     []appCatalogApp    `json:"apps"`
	Revoked  []appCatalogRevoke `json:"revoked,omitempty"`
	// PlatformRevoked is what it revokes of the platform's apps
	// (app_platform_catalog_platform_revoked.go).
	PlatformRevoked []appCatalogPlatformRevoke `json:"platformRevoked,omitempty"`
	// ServiceApps are the apps on the app platform a schema 2 index lists
	// beside its page plugins, which Apps keeps alone
	// (app_platform_catalog_service_apps.go).
	ServiceApps []appCatalogApp `json:"-"`
}

type appCatalogRevoke struct {
	ID          string `json:"id"`
	PackageHash string `json:"packageHash"`
	Reason      string `json:"reason"`
}

type appCatalogApp struct {
	ID        string            `json:"id"`
	Slug      string            `json:"slug"`
	Name      map[string]string `json:"name"`
	Summary   map[string]string `json:"summary,omitempty"`
	Developer string            `json:"developer"`
	Category  string            `json:"category,omitempty"`
	Tags      []string          `json:"tags,omitempty"`
	Reviewed  bool              `json:"reviewed,omitzero"`
	Score     float64           `json:"score,omitempty"`
	Downloads int64             `json:"downloads,omitzero"`
	Added     string            `json:"added,omitempty"`
	Paid      bool              `json:"paid,omitzero"`
	// Example is a sample, made to show how an app is built, which the lists
	// mark beside its name (internal/applisting).
	Example bool `json:"example,omitzero"`
	// Icon is the package's icon as a data address (appCatalogEntryIcon).
	Icon string `json:"icon,omitempty"`
	// Kind is which kind of app a schema 2 index lists, and Repo its source's repository.
	Kind string `json:"kind,omitempty"`
	Repo string `json:"repo,omitempty"`
	appCatalogVersion
	// Older are the newest versions for servers whose Leafen is too old for
	// the entry's own, the newest first (app_platform_catalog_older.go).
	Older []appCatalogVersion `json:"older,omitempty"`
	// newest is the entry's own version, where this server is offered an older one in its place.
	newest *appCatalogVersion
}

// appCatalogVersion is what an entry says of one version of its app.
type appCatalogVersion struct {
	Version   string            `json:"version"`
	Updated   string            `json:"updated,omitempty"`
	Languages []string          `json:"languages,omitempty"`
	Network   appCatalogNetwork `json:"network,omitzero"`
	// Reaches is what else an app on the app platform reaches past Leafen
	// and lets in, as its entry names it for the review (leafen app publish).
	Reaches *appCatalogReachesWire `json:"reaches,omitempty"`
	Risk    string                 `json:"risk,omitempty"`
	Package appCatalogPackage      `json:"package"`
	// MinLeafen is the oldest Leafen it installs on; and for an app on the
	// app platform its signing key, its digest and what it reaches
	// (app_platform_catalog_service_apps.go).
	MinLeafen      string                 `json:"minLeafen,omitempty"`
	KeyFingerprint string                 `json:"keyFingerprint,omitempty"`
	Digest         string                 `json:"digest,omitempty"`
	Uses           []appCatalogServiceUse `json:"uses,omitempty"`
	Agent          bool                   `json:"agent,omitzero"`
	Schedules      int                    `json:"schedules,omitzero"`
	// What Leafen's list asks of each app: the devices it is made for, its
	// screenshots on each, its source's license and what its version
	// changed (app_platform_catalog_listing.go).
	Devices     []string              `json:"devices,omitempty"`
	Screenshots appCatalogScreenshots `json:"screenshots,omitzero"`
	License     string                `json:"license,omitempty"`
	Changes     map[string]string     `json:"changes,omitempty"`
}

type appCatalogPackage struct {
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	PackageHash string `json:"packageHash"`
	Size        int64  `json:"size"`
}

// appCatalogEntryProblem is what an index's app lacks, or "". An icon Leafen
// can't draw is no problem: the list draws the name's first letter.
func appCatalogEntryProblem(entry appCatalogApp) string {
	if problem := appCatalogKindProblem(entry); problem != "" || entry.Kind == appCatalogKindServiceApp {
		return problem
	}
	switch {
	case !appKeyLike(entry.ID):
		return "id is empty, over 128 characters or holds a space or slash"
	case entry.Slug == "":
		return "slug is empty"
	case entry.Version == "":
		return "version is empty"
	case len(entry.Name) == 0:
		return "name is empty"
	case entry.Package.URL == "":
		return "package.url is empty"
	case !appDigestPattern.MatchString(entry.Package.SHA256):
		return "package.sha256 isn't a SHA-256 digest"
	case !appDigestPattern.MatchString(entry.Package.PackageHash):
		return "package.packageHash isn't a SHA-256 digest"
	}
	return ""
}

func appKeyLike(id string) bool {
	return id != "" && len(id) <= 128 && !strings.ContainsAny(id, " /\\\x00")
}

// appCatalogIconMaxBytes bounds the picture an entry carries, smaller than a
// built-in app's: an index holds up to 5000 apps in at most
// appCatalogIndexMaxBytes, and every list of the catalog carries them all.
const appCatalogIconMaxBytes = 16 << 10

// appCatalogEntryIcon is an entry's icon as the data address a list draws —
// a PNG, JPEG, WebP or SVG picture, base64, of at most appCatalogIconMaxBytes
// — or "" for none or one Leafen doesn't draw.
func appCatalogEntryIcon(icon string) string {
	kind, encoded, found := strings.Cut(strings.TrimPrefix(icon, "data:"), ";base64,")
	if !found || !strings.HasPrefix(icon, "data:") || len(encoded) > base64.StdEncoding.EncodedLen(appCatalogIconMaxBytes) {
		return ""
	}
	known := false
	for _, allowed := range appIconKinds {
		known = known || kind == allowed
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if !known || err != nil || len(data) == 0 || len(data) > appCatalogIconMaxBytes {
		return ""
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}
