//go:build !leafen_noapps

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Built-in apps (docs/app-platform.md 16): the apps Leafen ships inside its
// executable, which vouches for their bytes (trust "builtin"). An
// administrator finds them in "앱 둘러보기" as Leafen's own, reviews and
// installs one like any other, on a closed network too, and a newer
// executable's version shows as an update. None is installed at first: the
// office's editors, which Word, Excel, PowerPoint and Hangul files open in,
// are the office's own and no app (leafen-drive/drive engine_packages.go).

//go:embed builtinapps
var builtinAppFiles embed.FS

// documentPreviewAssets holds the PDF app's pdf.js the file preview draws
// PDFs with: here the built-in apps themselves, one copy in the executable.
var documentPreviewAssets fs.FS = builtinAppFiles

const appBuiltinCatalogID = "builtin"

type appBuiltinList struct {
	Schema int                `json:"schema"`
	Apps   []appBuiltinListed `json:"apps"`
}

type appBuiltinListed struct {
	Folder   string `json:"folder"`
	Featured bool   `json:"featured,omitzero"`
	Example  bool   `json:"example,omitzero"`
}

type appBuiltin struct {
	appBuiltinListed
	Package appPackage
}

var appBuiltins struct {
	sync.Mutex
	source fs.FS
	read   bool
	apps   []appBuiltin
}

func init() {
	source, err := fs.Sub(builtinAppFiles, "builtinapps")
	if err != nil {
		panic(err)
	}
	useAppBuiltinSource(appBuiltinSourceWithSDK(source))
}

// useAppBuiltinSource reads built-in apps from source from now on.
func useAppBuiltinSource(source fs.FS) {
	appBuiltins.Lock()
	defer appBuiltins.Unlock()
	appBuiltins.source, appBuiltins.read, appBuiltins.apps = source, false, nil
}

// appBuiltinSourceNow is where built-in apps are read from now.
func appBuiltinSourceNow() fs.FS {
	appBuiltins.Lock()
	defer appBuiltins.Unlock()
	return appBuiltins.source
}

// loadAppBuiltins is the executable's built-in apps, read once. A broken one
// is the build's mistake: it is logged and no built-in app is offered.
func loadAppBuiltins() []appBuiltin {
	appBuiltins.Lock()
	defer appBuiltins.Unlock()
	if !appBuiltins.read {
		apps, err := readAppBuiltins(appBuiltins.source)
		if err != nil {
			slog.Error("built-in apps unreadable", "error", err)
		}
		appBuiltins.read, appBuiltins.apps = true, apps
	}
	return appBuiltins.apps
}

// readAppBuiltins reads every folder builtin.json lists as a package.
func readAppBuiltins(source fs.FS) ([]appBuiltin, error) {
	list, err := readAppBuiltinList(source)
	if err != nil {
		return nil, err
	}
	apps, seen := []appBuiltin{}, map[string]bool{}
	for _, listed := range list {
		pkg, err := readAppBuiltin(source, listed.Folder)
		if err != nil {
			return nil, err
		}
		if seen[pkg.Manifest.ID] {
			return nil, fmt.Errorf("built-in app %s: %s twice: %w", listed.Folder, pkg.Manifest.ID, errAppPackageInvalid)
		}
		seen[pkg.Manifest.ID] = true
		apps = append(apps, appBuiltin{appBuiltinListed: listed, Package: pkg})
	}
	return apps, nil
}

// readAppBuiltinList is what builtin.json lists: each app's folder and marks.
func readAppBuiltinList(source fs.FS) ([]appBuiltinListed, error) {
	raw, err := fs.ReadFile(source, "builtin.json")
	if err != nil {
		return nil, err
	}
	list := appBuiltinList{}
	if err := json.Unmarshal(raw, &list); err != nil || list.Schema != 1 {
		return nil, fmt.Errorf("builtin.json: %w", errAppPackageInvalid)
	}
	for _, listed := range list.Apps {
		if !fs.ValidPath(listed.Folder) || listed.Folder == "." || strings.Contains(listed.Folder, "/") {
			return nil, fmt.Errorf("built-in folder %q: %w", listed.Folder, errAppPackageInvalid)
		}
	}
	return list.Apps, nil
}

// readAppBuiltin reads one built-in app's folder as a package without holding
// its files: each is fingerprinted as it streams by, and only the manifest,
// the signature, data/ files and the icon keep their bytes. The executable
// keeps the files themselves, which keeping the package writes from there to
// the file storage once (keepAppPackageFiles), with no copy on disk on the
// way: holding them for "앱 둘러보기" kept about a hundred megabytes in the
// server's memory.
func readAppBuiltin(source fs.FS, folder string) (appPackage, error) {
	icon := struct {
		Icon string `json:"icon"`
	}{}
	raw, err := fs.ReadFile(source, folder+"/"+appManifestFile)
	if err != nil {
		return appPackage{}, fmt.Errorf("built-in app %s: %w", folder, err)
	}
	// A manifest that can't be read here is refused below, saying why.
	_ = json.Unmarshal(raw, &icon)
	files := []appPackageFile{}
	var signature []byte
	var total int64
	err = walkAppFolder(source, folder, func(relative, name string) error {
		data, err := source.Open(name)
		if err != nil {
			return err
		}
		defer data.Close()
		digest := sha256.New()
		var kept *bytes.Buffer
		sink := io.Writer(digest)
		if relative == appManifestFile || relative == appSignatureFile || relative == icon.Icon || strings.HasPrefix(relative, "data/") {
			kept = &bytes.Buffer{}
			sink = io.MultiWriter(digest, kept)
		}
		size, err := io.Copy(sink, data)
		if err != nil {
			return err
		}
		total += size
		if relative == appSignatureFile {
			signature = kept.Bytes()
			return nil
		}
		file := appPackageFile{Path: relative, Size: size, SHA256: hex.EncodeToString(digest.Sum(nil)), ContentType: appContentType(relative)}
		if kept != nil {
			file.Data = append([]byte{}, kept.Bytes()...)
		} else {
			file.Source, file.SourceName = source, name
		}
		files = append(files, file)
		return nil
	})
	if err != nil {
		return appPackage{}, fmt.Errorf("built-in app %s: %w", folder, err)
	}
	// A package's limits hold for the executable's own, as its catalog
	// package, packed from the same folder, meets them.
	if len(files) > appPackageMaxFiles || total > appPackageMaxUncompressedBytes {
		return appPackage{}, fmt.Errorf("built-in app %s: %w", folder, errAppPackageTooLarge)
	}
	pkg, err := appPackageOf(files, signature, total)
	if err != nil {
		return appPackage{}, fmt.Errorf("built-in app %s: %w", folder, err)
	}
	return pkg, nil
}

// appPackageTops are what a package holds at its top.
var appPackageTops = map[string]bool{appManifestFile: true, appSignatureFile: true, "ui": true, "workers": true, "data": true, "templates": true, "site": true}

// walkAppFolder visits a folder's package files as a .leafenapp holds them:
// the manifest, the signature and the ui/, workers/, data/, templates/ and
// site/ folders. Anything else there — sources, notes, hidden files — stays
// out. visit gets each file's path in the package and its name in source.
func walkAppFolder(source fs.FS, folder string, visit func(relative, name string) error) error {
	return fs.WalkDir(source, folder, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative := name
		if folder != "." {
			relative = strings.TrimPrefix(strings.TrimPrefix(name, folder), "/")
		}
		if relative == "" || relative == "." {
			return nil
		}
		top, _, _ := strings.Cut(relative, "/")
		if !appPackageTops[top] || strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		return visit(relative, name)
	})
}

// writeAppFolderPackage writes a folder's package to w a file at a time,
// never holding more than one file's piece in memory.
func writeAppFolderPackage(w io.Writer, source fs.FS, folder string) error {
	archive := zip.NewWriter(w)
	err := walkAppFolder(source, folder, func(relative, name string) error {
		data, err := source.Open(name)
		if err != nil {
			return err
		}
		defer data.Close()
		file, err := archive.CreateHeader(&zip.FileHeader{Name: relative, Method: zip.Deflate})
		if err == nil {
			_, err = io.Copy(file, data)
		}
		return err
	})
	if err != nil {
		return err
	}
	return archive.Close()
}

// appBuiltinEntries shows the built-in apps in "앱 둘러보기".
func appBuiltinEntries(installed map[string]string, revoked map[string]appCatalogRevoke, updates appSelfUpdates) []appCatalogEntryWire {
	entries := []appCatalogEntryWire{}
	for _, builtin := range loadAppBuiltins() {
		manifest := builtin.Package.Manifest
		_, isRevoked := revoked[builtin.Package.Hash]
		languages := []string{}
		for language := range manifest.Name {
			languages = append(languages, language)
		}
		sort.Strings(languages)
		tags := manifest.Tags
		if tags == nil {
			tags = []string{}
		}
		entries = append(entries, appCatalogEntryWire{IconURL: appBuiltinIcon(builtin), CatalogID: appBuiltinCatalogID, CatalogName: "Leafen", CatalogKind: "builtin", ID: manifest.ID,
			Slug: manifest.Slug, Name: manifest.Name, Summary: appTextOrEmpty(manifest.Description), Developer: manifest.Developer.Name,
			Category: appOneOfOr(manifest.Category, appCategories, "work"), Tags: tags, Version: manifest.Version, Reviewed: true,
			Languages: languages, Network: appManifestNetworkKind(manifest), Risk: appManifestRisk(manifest),
			Featured: builtin.Featured, Example: builtin.Example, InstalledVersion: installed[manifest.ID],
			InstalledChange: appInstalledChange(installed[manifest.ID], manifest.Version), Revoked: isRevoked, Fits: true,
			SelfUpdate: updates.says(context.Background(), listedBuiltin(builtin), appInstalledChange(installed[manifest.ID], manifest.Version), appCatalogKindPagePlugin)})
	}
	return entries
}

// appBuiltinIcon is a built-in app's icon as a data address, as nothing serves
// the files of an app that isn't installed yet; a catalog's entry carries its
// own in its signed index (app_platform_catalog_entry.go).
func appBuiltinIcon(builtin appBuiltin) string {
	icon := builtin.Package.Manifest.Icon
	for _, file := range builtin.Package.Files {
		if icon != "" && file.Path == icon {
			return appIconDataURL(icon, file.Data, appInlineIconMaxBytes)
		}
	}
	return ""
}

// appManifestNetworkKind says how an app reaches outside: straight from its
// window, only through Leafen, or not at all.
func appManifestNetworkKind(manifest appManifest) string {
	switch network := manifest.Network; {
	case len(network.Direct) > 0:
		return "direct"
	case len(network.Relay) > 0 || len(network.Sockets) > 0 || len(network.OAuth) > 0:
		return "relay"
	}
	return "none"
}

// appManifestRisk is the highest risk of what an app asks for.
func appManifestRisk(manifest appManifest) string {
	risk := "low"
	for _, permission := range appPermissions(manifest) {
		if permission.Risk == "high" {
			return "high"
		}
		if permission.Risk == "medium" {
			risk = "medium"
		}
	}
	return risk
}

// fetchAppBuiltinPackage keeps a built-in app's package for review as the
// executable's own, however its bytes first came.
func fetchAppBuiltinPackage(app core.App, appID, actorID string) (string, error) {
	for _, builtin := range loadAppBuiltins() {
		if builtin.Package.Manifest.ID == appID {
			return keepAppBuiltinPackage(context.Background(), app, builtin.Package, actorID)
		}
	}
	return "", errAppCatalogAppMissing
}

// keepAppBuiltinPackage stores a built-in app's package as the executable's
// own, unless that version is revoked, until ctx ends.
func keepAppBuiltinPackage(ctx context.Context, app core.App, pkg appPackage, actorID string) (string, error) {
	if revoked, err := appPackageRevoked(app, pkg.Hash); err != nil {
		return "", err
	} else if revoked {
		return "", errAppRevoked
	}
	if err := storeAppPackageUntil(ctx, app, pkg, appTrustBuiltin, actorID); err != nil {
		return "", err
	}
	if _, err := app.DB().Update(appPackagesTable, dbx.Params{"trust": appTrustBuiltin, "catalog_id": ""},
		dbx.HashExp{"hash": pkg.Hash}).Execute(); err != nil {
		return "", err
	}
	return pkg.Hash, nil
}

// appInstallBuiltin says whether an install is one of the apps Leafen ships:
// screens say "리펜 제공" for it, as its card does.
func appInstallBuiltin(app core.App, install storedAppInstall) bool {
	var trust string
	// dropped read: unread, the app shows as not one of Leafen's own — its
	// label goes and it isn't told whether the person administers the
	// server; it gains nothing.
	_, _ = queryRow(app.DB().NewQuery(`SELECT [[trust]] FROM {{leafen_app_packages}} WHERE [[hash]] = {:hash}`).
		Bind(dbx.Params{"hash": install.PackageHash}), &trust)
	return trust == appTrustBuiltin
}
