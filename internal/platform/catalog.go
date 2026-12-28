package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// An app from one of the catalogs the server trusts (account.Checks
// .CatalogPackage, the server's one list of apps): its
// Browse installs it, or its newer version, by POST api/apps/from-catalog
// {"catalog": id, "app": its manifest id}. The server downloads the package
// the entry names and keeps it only when its SHA-256 is the entry's; here
// the package must be the rest of the entry too — its manifest's id and
// version, its digest, and signed by the key whose fingerprint the entry
// names — so another package at the same address, or a maker's key changed
// without the list's line, is refused. An entry naming no key is installed
// as an unsigned package is, with trust=unsigned; what the catalogs revoked
// is refused as for any package, and an agent's key installs only with the
// administrator's yes (manageQuestion). What the administrator reviews is
// the package itself, as a file's (api/apps/from-catalog/check): what it
// uses and reaches as its manifest says, never as the entry says it, and
// the install names the digest the review read.

// fromCatalogRoute installs an app from a catalog.
const fromCatalogRoute = ownPrefix + "api/apps/from-catalog"

// officialCatalog is the id Leafen's own list has among the catalogs of every server.
const officialCatalog = "official"

// listedInstall is an install of an app a catalog lists, as an agent's tool asks for it, with what it says beside (installSaid).
func listedInstall(asked catalogAsked, said string) (*http.Request, error) {
	raw, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, fromCatalogRoute+said, bytes.NewReader(raw))
	if err == nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, err
}

// catalogAsked is what a catalog install names.
type catalogAsked struct {
	Catalog string `json:"catalog"`
	App     string `json:"app"`
}

// catalogRead is what a catalog's package is read for.
type catalogRead int

const (
	// readNow is for an install with nothing asked before: what the catalog lists now.
	readNow catalogRead = iota
	// readToReview is for what an administrator reads before they say yes.
	readToReview
	// readReviewed is for the install they said yes to.
	readReviewed
)

// errCatalogChanged is a yes to a package the catalog lists no more.
var errCatalogChanged = errors.New("the catalog's package changed since it was reviewed: read it again")

// catalogPackage is the package a catalog lists for an app, read and held to
// its entry. An install is asked about first — an agent's of its
// administrator, the administrator's in its review —, and the package read to
// ask is what it installs: it is kept meanwhile, and taken only while it is
// what the catalog lists. A catalog read again since may list another
// version, which no one said yes to, nor is the one before offered any more.
func (service *Service) catalogPackage(ctx context.Context, asked catalogAsked, read catalogRead) (Package, account.CatalogPackage, error) {
	if service.checks.CatalogPackage == nil || service.checks.CatalogListed == nil {
		return Package{}, account.CatalogPackage{}, errors.New("this server keeps no catalogs of apps")
	}
	if read == readNow {
		return service.fetchCatalogPackage(ctx, asked)
	}
	listed, err := service.checks.CatalogListed(ctx, asked.Catalog, asked.App)
	if err != nil {
		return Package{}, listed, err
	}
	kept, held := service.fetched.get(asked)
	switch {
	case held && kept.got.SHA256 == listed.SHA256:
		return kept.pack, kept.got, nil
	case held && read == readReviewed:
		service.fetched.forget(asked.App)
		return Package{}, listed, errCatalogChanged
	}
	pack, got, err := service.fetchCatalogPackage(ctx, asked)
	if err == nil {
		service.fetched.keep(asked, pack, got)
	}
	return pack, got, err
}

// fetchedLife is how long a catalog's package, downloaded and checked, is
// kept for an agent's install: until it is installed, or another version of
// the app is.
const (
	fetchedLife = 10 * time.Minute
	fetchedMost = 2
)

// fetchedPackages are the catalogs' packages downloaded lately, by catalog
// and app.
type fetchedPackages struct {
	mu   sync.Mutex
	kept map[catalogAsked]fetchedPackage
}

type fetchedPackage struct {
	pack  Package
	got   account.CatalogPackage
	until time.Time
}

// get is the package kept for what is asked.
func (fetched *fetchedPackages) get(asked catalogAsked) (fetchedPackage, bool) {
	fetched.mu.Lock()
	defer fetched.mu.Unlock()
	kept, held := fetched.kept[asked]
	return kept, held && time.Now().Before(kept.until)
}

// forget lets go of what is kept of an app, from every catalog: a version of
// it was installed.
func (fetched *fetchedPackages) forget(appID string) {
	fetched.mu.Lock()
	defer fetched.mu.Unlock()
	for key := range fetched.kept {
		if key.App == appID {
			delete(fetched.kept, key)
		}
	}
}

func (fetched *fetchedPackages) keep(asked catalogAsked, pack Package, got account.CatalogPackage) {
	fetched.mu.Lock()
	defer fetched.mu.Unlock()
	if fetched.kept == nil {
		fetched.kept = map[catalogAsked]fetchedPackage{}
	}
	now := time.Now()
	for key, kept := range fetched.kept {
		if now.After(kept.until) {
			delete(fetched.kept, key)
		}
	}
	// The one kept longest goes for a new one past fetchedMost: a package is up to 32 MB.
	for len(fetched.kept) >= fetchedMost {
		oldest, first := catalogAsked{}, time.Time{}
		for key, kept := range fetched.kept {
			if first.IsZero() || kept.until.Before(first) {
				oldest, first = key, kept.until
			}
		}
		delete(fetched.kept, oldest)
	}
	// Its zip is read already (pack): the bytes aren't kept twice.
	got.Data = nil
	fetched.kept[asked] = fetchedPackage{pack: pack, got: got, until: now.Add(fetchedLife)}
}

// fetchCatalogPackage downloads an app's package from a catalog and checks
// it against the catalog's entry.
func (service *Service) fetchCatalogPackage(ctx context.Context, asked catalogAsked) (Package, account.CatalogPackage, error) {
	got, err := service.checks.CatalogPackage(ctx, asked.Catalog, asked.App)
	if err != nil {
		return Package{}, got, err
	}
	pack, err := service.readForHere(got.Data)
	older := (*account.NeedsLeafen)(nil)
	switch {
	case errors.As(err, &older):
		return pack, got, err
	case err != nil:
		return pack, got, fmt.Errorf("the catalog's package for %s doesn't read: %w", got.ID, err)
	case pack.Manifest.ID != got.ID || pack.Manifest.Version != got.Version:
		return pack, got, fmt.Errorf("the package is %s %s, not the %s %s the catalog lists", pack.Manifest.ID, pack.Manifest.Version, got.ID, got.Version)
	case got.Digest != "" && pack.Digest != got.Digest:
		return pack, got, errors.New("the package's files aren't the ones the catalog lists")
	case got.KeyFingerprint != "" && pack.SignedBy != got.KeyFingerprint:
		return pack, got, errors.New("the package isn't signed by the key the catalog names for this app")
	}
	return pack, got, nil
}

const catalogChangedRefusal = "The catalog's package changed since it was reviewed: read it again."

// readCatalogAsked reads what a catalog install names.
func readCatalogAsked(body io.Reader) (catalogAsked, bool) {
	asked, _, ok := readCatalogReviewed(body)
	return asked, ok
}

// readCatalogReviewed reads what a catalog install names, and the digest of
// the package its review read, if it names one.
func readCatalogReviewed(body io.Reader) (catalogAsked, string, bool) {
	read := struct {
		catalogAsked
		Digest string `json:"digest"`
	}{}
	raw, err := io.ReadAll(io.LimitReader(body, 4096))
	if err != nil || json.Unmarshal(raw, &read) != nil || read.Catalog == "" || read.App == "" {
		return read.catalogAsked, "", false
	}
	return read.catalogAsked, read.Digest, true
}

// checkFromCatalog answers what a catalog's package for an app is, as
// checkApp does a file's: its review reads the package itself — what it uses
// and reaches, never the entry's word for it — and its install names the
// digest read (POST api/apps/from-catalog/check {"catalog", "app"}).
func (service *Service) checkFromCatalog(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked, ok := readCatalogAsked(request.Body)
	if !ok {
		refuse(response, http.StatusBadRequest, "catalog_app_unnamed", `Name the app as {"catalog": "<catalog id>", "app": "<its id>"}.`)
		return
	}
	pack, got, err := service.catalogPackage(request.Context(), asked, readToReview)
	if err != nil {
		refuseAs(response, packageRefused("catalog_package_refused", err))
		return
	}
	if err := service.installsHere(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	about := service.packageAbout(request.Context(), pack, asked.source(got), service.language(request.Context(), identity.UserID))
	about["digest"] = pack.Digest
	if got.NewerVersion != "" {
		about["newer"] = map[string]string{"version": got.NewerVersion, "minLeafen": got.NewerNeeds}
	}
	answer(response, about)
}

// installFromCatalog installs an app a catalog lists.
func (service *Service) installFromCatalog(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked, reviewed, ok := readCatalogReviewed(request.Body)
	if !ok {
		refuse(response, http.StatusBadRequest, "catalog_app_unnamed", `Name the app as {"catalog": "<catalog id>", "app": "<its id>"}.`)
		return
	}
	// By a key, it comes only with the administrator's yes to its question
	// (manage.go); the package a review read is the one kept for it.
	read := readNow
	if identity.SessionID == "" || reviewed != "" {
		read = readReviewed
	}
	pack, got, err := service.catalogPackage(request.Context(), asked, read)
	if errors.Is(err, errCatalogChanged) {
		refuse(response, http.StatusConflict, "catalog_package_changed", catalogChangedRefusal)
		return
	}
	if err != nil {
		refuseAs(response, packageRefused("catalog_package_refused", err))
		return
	}
	// What the administrator said yes to is the package its review read, never what the catalog lists since.
	if reviewed != "" && reviewed != pack.Digest {
		refuse(response, http.StatusConflict, "catalog_package_changed", catalogChangedRefusal)
		return
	}
	if err := service.installsHere(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		refuse(response, http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
		return
	}
	if service.refusedRevoked(response, request.Context(), pack) {
		return
	}
	from := asked.source(got)
	service.installReviewed(response, request, identity, pack, from, map[string]any{"catalog": got.Catalog, "reviewed": from.Reviewed})
}

// source is where a catalog's package came from, as the server fetched it:
// reviewed where the catalog is Leafen's own list, whatever a request says.
func (asked catalogAsked) source(got account.CatalogPackage) source {
	return source{Kind: sourceCatalog, Catalog: asked.Catalog, CatalogName: got.Catalog, Repo: got.Repo, Reviewed: got.Official}
}

// AppsInstalled are the installed apps by their manifest id, at their
// versions: what the server's one list of apps marks installed.
func (service *Service) AppsInstalled(context.Context) map[string]string {
	installed := map[string]string{}
	for _, app := range service.installedApps() {
		installed[app.manifest.ID] = app.manifest.Version
	}
	return installed
}

// ReadPackage reads a package's zip as an install would, without installing
// it: its manifest, files, digest and signing key — what a catalog's entry
// for it names (leafen app publish).
func ReadPackage(data []byte) (Package, error) {
	return readPackage(data)
}
