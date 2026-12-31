package platform

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// An app as it goes to another Leafen (bringin.KindApp). One from Leafen's own
// list goes by its name and version alone: whoever gets it installs it from
// that list, as it was reviewed. Any other goes as its package, its files and
// its signature as they were installed, so it is signed there by the same key.
// What is the server's — who uses it, what it was let, its data, its secrets —
// isn't in a package.
//
// The same package is the same bytes each time it is made: its files in the
// order of their names, stored as they are, with no time on them.

// stepSignatures keeps each signed package's signature beside its files: an
// app signed before this went is shared by its repository, or once installed again.
const stepSignatures = `
	ALTER TABLE apps ADD COLUMN signature BLOB NOT NULL DEFAULT x'';
	ALTER TABLE updates_begun ADD COLUMN signature BLOB NOT NULL DEFAULT x'';
	-- Each app a link brought that waits for the administrator (share_install.go):
	-- its package, or how it is named where it goes without one.
	CREATE TABLE apps_brought (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		name TEXT NOT NULL,
		version TEXT NOT NULL,
		named TEXT NOT NULL,
		package BLOB NOT NULL,
		host TEXT NOT NULL,
		brought_by TEXT NOT NULL,
		brought_at TEXT NOT NULL
	);
	-- Each address outside a setup brought that its app could send to
	-- (share_setups_held.go): shut till opened_at.
	CREATE TABLE addresses_held (
		app_id TEXT NOT NULL,
		address TEXT NOT NULL,
		brought TEXT NOT NULL,
		name TEXT NOT NULL,
		opened_by TEXT NOT NULL DEFAULT '',
		opened_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (app_id, address, brought)
	);
	CREATE INDEX addresses_held_brought ON addresses_held (brought);`

// signatureKept is a package's signature as platform.db has it, empty for none.
func signatureKept(pack Package) []byte { return append([]byte{}, pack.Signature...) }

// namedApp is an app that goes without its package: from Leafen's list, or
// from a repository's release where the server kept no signature of it.
type namedApp struct {
	ID       string            `json:"id"`
	Name     map[string]string `json:"name"`
	Version  string            `json:"version"`
	Listed   bool              `json:"listed,omitempty"`
	Repo     string            `json:"repo,omitempty"`
	Tag      string            `json:"tag,omitempty"`
	SignedBy string            `json:"signedBy,omitempty"`
}

// mostNamed bounds a namedApp.
const mostNamed = 16 << 10

// unshared is why an app signed before its signature was kept can't go, nil
// where its repository has it.
func (app *installed) unshared() error {
	if app.unkept && (app.source.Kind != sourceGitHub || app.source.Repo == "") {
		return shareRefused("app_signature_unkept", meant.ShareAppSignatureUnkept)
	}
	return nil
}

// goesAs is how an installed app goes: by its name, or nil with its package.
func (service *Service) goesAs(ctx context.Context, app *installed) (*namedApp, []byte, error) {
	from, named := app.source, namedApp{ID: app.whole.ID, Name: app.whole.Name, Version: app.whole.Version}
	if from.Kind == sourceCatalog && from.Reviewed {
		named.Listed = true
		return &named, nil, nil
	}
	pack := Package{Files: map[string][]byte{}}
	if err := service.records().QueryRowContext(ctx, `SELECT signature FROM apps WHERE slug = ?`, app.whole.Slug).Scan(&pack.Signature); err != nil {
		return nil, nil, err
	}
	if app.unkept {
		if err := app.unshared(); err != nil {
			return nil, nil, err
		}
		named.Repo, named.Tag, named.SignedBy = from.Repo, from.Tag, app.signedBy
		return &named, nil, nil
	}
	rows, err := service.records().QueryContext(ctx, `SELECT path, content FROM app_files WHERE slug = ?`, app.whole.Slug)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		name, content := "", []byte(nil)
		if err := rows.Scan(&name, &content); err != nil {
			return nil, nil, err
		}
		pack.Files[name] = content
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	data, err := pack.zipped()
	if err == nil {
		// What goes is what is installed here, whole: anything else would be refused there, or worse, not be.
		read, readErr := readPackage(data)
		if err = readErr; err == nil && (read.Digest != app.digest || read.SignedBy != app.signedBy) {
			err = errPackageNotWhole
		}
	}
	return nil, data, err
}

// zipped is a package as its zip, the same bytes for the same package.
func (pack Package) zipped() ([]byte, error) {
	for _, method := range []uint16{zip.Store, zip.Deflate} {
		out := bytes.Buffer{}
		archive := zip.NewWriter(&out)
		put := func(name string, content []byte) error {
			writer, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: method})
			if err == nil {
				_, err = writer.Write(content)
			}
			return err
		}
		for _, name := range slices.Sorted(maps.Keys(pack.Files)) {
			if err := put(name, pack.Files[name]); err != nil {
				return nil, err
			}
		}
		if len(pack.Signature) > 0 {
			if err := put(SignatureName, pack.Signature); err != nil {
				return nil, err
			}
		}
		if err := archive.Close(); err != nil {
			return nil, err
		}
		// Stored, a package near the most one may be is past it by its zip's own lines.
		if out.Len() <= MaxPackageBytes || method == zip.Deflate {
			return out.Bytes(), nil
		}
	}
	return nil, ErrPackageTooLarge
}

// sharesApp is the installed app someone shares, an administrator's to share as to install.
func (service *Service) sharesApp(ctx context.Context, by account.Identity, id string) (*installed, error) {
	app, _, held := service.sharedSlug(id)
	if !held {
		return nil, shareRefused("app_gone", meant.ShareAppGone)
	}
	may, err := service.checks.Administrator(ctx, by.UserID)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, shareRefused("app_by_administrator", meant.ShareAppByAdministrator)
	}
	return app, nil
}

// oneApp is what an app's part holds.
func oneApp() bringin.Contents { return bringin.Contents{Counts: []bringin.Count{{Of: "apps", N: 1}}} }

func (service *Service) offerApp(ctx context.Context, by account.Identity, id string, _ bool) (bringin.Offer, error) {
	app, err := service.sharesApp(ctx, by, id)
	if err != nil {
		return bringin.Offer{}, err
	}
	if err := app.unshared(); err != nil {
		return bringin.Offer{}, err
	}
	return bringin.Offer{Title: app.manifest.NameIn(service.language(ctx, by.UserID)), Goes: oneApp()}, nil
}

func (service *Service) packApp(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
	app, err := service.sharesApp(ctx, packing.By, packing.Thing.ID)
	if err != nil {
		return bringin.Packed{}, err
	}
	named, data, err := service.goesAs(ctx, app)
	if err == nil && named != nil {
		data, err = json.Marshal(named)
	}
	if err != nil {
		return bringin.Packed{}, err
	}
	// A package is its maker's, as it was installed: nothing of this server is in it to look for, and none of it can change.
	if _, err := bringin.Unwatched(packing.Out).Write(data); err != nil {
		return bringin.Packed{}, err
	}
	return bringin.Packed{Version: 1, NeedsLeafen: service.needsAtLeast(app.whole), Title: app.manifest.NameIn(service.language(ctx, packing.By.UserID)), Holds: oneApp()}, nil
}

// broughtApp is an app as a part has it: its package, or what it is named by.
type broughtApp struct {
	named namedApp
	pack  Package
	data  []byte
}

// readBroughtApp reads an app's part. What it says of itself is only a name:
// whether it is on Leafen's list, this server's own list says (listedHere).
func readBroughtApp(open func() (bringin.Opened, error)) (broughtApp, error) {
	data, err := partBytes(open, MaxPackageBytes)
	if err != nil && !errors.Is(err, errPartTooLarge) {
		return broughtApp{}, err
	}
	unread := func(why error) error {
		return shareRefused("app_unread", meant.ShareAppUnread(meant.Name(why.Error())))
	}
	if err != nil {
		return broughtApp{}, unread(ErrPackageTooLarge)
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		named := namedApp{}
		if len(data) > mostNamed || bringin.ReadJSON(data, &named) != nil || !idPattern.MatchString(named.ID) || !versionPattern.MatchString(named.Version) || checkNames("name", named.Name) != nil ||
			!named.Listed && named.Repo == "" {
			return broughtApp{}, unread(errNamedNoApp)
		}
		return broughtApp{named: named}, nil
	}
	pack, err := readPackage(data)
	if err != nil {
		return broughtApp{}, unread(err)
	}
	manifest := pack.Manifest
	return broughtApp{named: namedApp{ID: manifest.ID, Name: manifest.Name, Version: manifest.Version, SignedBy: pack.SignedBy}, pack: pack, data: data}, nil
}

func (service *Service) lookAtApp(_ context.Context, looking bringin.Looking) (bringin.Contents, error) {
	if _, err := readBroughtApp(looking.Open); err != nil {
		return bringin.Contents{}, err
	}
	return oneApp(), nil
}

// listedHere is what this server's own copy of Leafen's list has of an app, one
// it can't install too: retired there, or for a later Leafen.
func (service *Service) listedHere(ctx context.Context, appID string) (account.CatalogPackage, bool) {
	if service.checks.CatalogListed == nil {
		return account.CatalogPackage{}, false
	}
	// dropped read: what the list says of one it has comes beside why it isn't installed, and that is told as it is asked for.
	listed, _ := service.checks.CatalogListed(ctx, officialCatalog, appID)
	return listed, listed.Official && listed.ID == appID
}

// refOf is the app a part of a file is, for who is told it waits for one.
func (service *Service) refOf(ctx context.Context, named namedApp, part int, language string) *bringin.AppRef {
	listed, held := service.listedHere(ctx, named.ID)
	return &bringin.AppRef{ID: named.ID, Name: nameIn(named.Name, language), Version: cmp.Or(listed.Version, named.Version), Listed: held, Part: part}
}

var (
	errPackageNotWhole = errors.New("the app's files here aren't the package that was installed")
	errNamedNoApp      = errors.New("it names no app")
)
