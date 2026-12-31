package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// The platform's own file, platform.db, keeps the apps installed on the
// server — each one's manifest and its package's files — and who has used
// each. It is one of the server's data files (internal/datafiles), so it is
// in every backup, restore, replica and upgrade. Each app's own data is a
// file of its own beside it, platform-app-<slug>.db (appdata.go), which the
// platform adds to the server's data files as it opens it: each app's file
// goes into backups as its copy at one moment, follows to a standby server,
// and is restored alone as the service platform-app-<slug>.

// FileName is the platform's file in the server's data folder.
const FileName = "platform.db"

// appFilePrefix starts the name of each app's own file and of the service
// it is restored as.
const appFilePrefix = "platform-app-"

// DataFile is platform.db as the server's data files register it.
func (service *Service) DataFile() datafiles.File {
	return datafiles.File{
		Service: Name,
		Name:    FileName,
		Newest:  len(steps),
		Version: func(ctx context.Context, db *sql.DB) (int, error) {
			version := 0
			return version, db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
		},
		Open:  service.open,
		Close: service.close,
		Names: appFileNames,
		// Those installed, and those removed whose data is kept.
		Holds: []datafiles.Counted{{One: "app", Many: "apps", Rows: `SELECT slug FROM apps UNION SELECT slug FROM removed_apps`}},
		// Its screens' secret is made with the file and stays its own.
		Made:  datafiles.QueryMade(`SELECT hex(value), EXISTS (SELECT 1 FROM apps) OR EXISTS (SELECT 1 FROM removed_apps) FROM secrets WHERE name = 'screens'`),
		Stays: managersStay,
		// What it keeps sealed with the server's key it can let go of, the
		// key lost for good (forget.go).
		Unopened: unopened,
	}
}

// close closes platform.db and each installed app's own file as the server
// stops, once the call using an app's file has ended or ctx has.
func (service *Service) close(ctx context.Context) error {
	failures := []error{service.openings.End(ctx)}
	// The outbox was its server's, which stopped: a server started again in
	// the same program has a delivery of its own (startNotices).
	service.notices.mu.Lock()
	service.notices.push = nil
	service.notices.mu.Unlock()
	service.kept.settle("")
	failures = append(failures, service.closeAppData(ctx)...)
	if db := service.records(); db != nil {
		failures = append(failures, datafiles.CloseDatabase(db.DB))
	}
	return errors.Join(failures...)
}

// open brings platform.db up to its newest step, opens it, and opens each
// installed app's own file.
func (service *Service) open(ctx context.Context, path string) error {
	// What is let go of is wiped (log_emptied.go).
	// A transaction takes its turn to write as it begins, and waits for it: one
	// that reads first and writes after is refused at once ("database is
	// locked") where another wrote between the two.
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)&_txlock=immediate")
	if err != nil {
		return err
	}
	if err := takeOwnSteps(ctx, db); err != nil {
		_ = db.Close()
		return err
	}
	service.mu.Lock()
	service.db, service.folder = &recordsFile{db}, filepath.Dir(path)
	service.openings.Begin(ctx)
	service.emptying.Clear()
	service.mu.Unlock()
	dropBodiesBeside(filepath.Dir(path))
	if err := service.loadScreenKey(ctx); err != nil {
		return err
	}
	if err := service.loadApps(ctx); err != nil {
		return err
	}
	if err := service.fillToldOut(ctx); err != nil {
		return err
	}
	if err := service.restoreRooms(ctx); err != nil {
		return err
	}
	service.startNotices()
	// A server cut off before it emptied the log left there what it had let go of.
	service.emptyLogSoon(path)
	return nil
}

// installed is an installed app as the platform holds it in memory. It isn't
// changed once held: a new version, or a change of who may use it, holds
// another in its place.
type installed struct {
	// manifest is what the app runs by: its package's, whole, no wider than
	// what the administrator opened of it (doors_opened.go).
	manifest     Manifest
	whole        Manifest
	opened       opened
	digest       string
	packageBytes int64
	signedBy     string
	unkept       bool     // signed, and its signature isn't here (share_apps.go)
	audience     audience // who may use the app (audience.go)
	// data is the app's file, nil while it can't be used; problem then says why.
	data    *appData
	problem string
	// ahead is how many steps the data has taken where the version knows fewer
	// of them, which is why it can't be used: a later version opens it. 0 for data that isn't ahead.
	ahead int
	// places holds a place for each of the app's runs under way (places.go).
	places *appPlaces
	// paused says why the app doesn't run now, "" while it does, and
	// turnedOn when it was last turned on again here, zero for not since the
	// server started (pause.go).
	paused   string
	turnedOn time.Time
	// source is where the version came from (sources.go).
	source source
	// added grows with each app installed here: the row's own number in
	// platform.db, which a new version keeps (start_apps.go).
	added int64
}

// loadApps reads the installed apps and opens each one's file, bringing it up
// to the steps of the version installed: a file restored alone from a backup
// made before that version lacks some. An app whose file doesn't open or
// take its steps is held unavailable (its data nil), the others serve.
func (service *Service) loadApps(ctx context.Context) error {
	rows, err := service.db.QueryContext(ctx, `SELECT manifest, digest, package_bytes, signed_by, audience, paused, source, rowid, signed_by != '' AND length(signature) = 0 FROM apps`)
	if err != nil {
		return err
	}
	defer rows.Close()
	apps := map[string]*installed{}
	for rows.Next() {
		raw, to, from, app := "", "", "", &installed{places: newAppPlaces()}
		if err := rows.Scan(&raw, &app.digest, &app.packageBytes, &app.signedBy, &to, &app.paused, &from, &app.added, &app.unkept); err != nil {
			return err
		}
		app.audience, app.source = readAudience(to), readSource(from)
		if err := json.Unmarshal([]byte(raw), &app.whole); err != nil {
			return err
		}
		// Until what is opened to it is read, below: this read holds the file.
		app.manifest = app.whole
		registerAppFile(app.manifest.Slug)
		if app.data, err = service.openInstalled(ctx, app.manifest); err != nil {
			app.problem = err.Error()
			if errors.Is(err, errDataAhead) {
				// dropped read: unread, it is data that can't be used for some reason, as it was
				app.ahead, _ = stepsKept(ctx, service.appFile(app.manifest.Slug))
			}
		}
		apps[app.manifest.Slug] = app
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, app := range apps {
		if app.opened, err = service.readOpened(ctx, app.whole); err != nil {
			return fmt.Errorf("what is opened to %s: %w", app.whole.Slug, err)
		}
		app.manifest = app.opened.lets(app.whole)
	}
	service.mu.Lock()
	service.apps = apps
	service.mu.Unlock()
	return nil
}

// openInstalled opens an installed app's file, up to its version's steps. A
// file that isn't there isn't made anew: an app whose data is gone says so,
// rather than starting empty as if it had never had any.
func (service *Service) openInstalled(ctx context.Context, manifest Manifest) (*appData, error) {
	if _, err := os.Stat(service.appFile(manifest.Slug)); errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("the app's data file isn't there: restore it from a backup, or install the app again to start without data")
	}
	data, err := openAppData(ctx, service.appFile(manifest.Slug))
	if err != nil {
		return nil, err
	}
	data.diskLow = service.diskLow
	if err := service.takeSteps(ctx, data, manifest); err != nil {
		data.close()
		return nil, err
	}
	return data, nil
}

// keepBefore keeps a copy of an app's file as it is before a version's steps.
func (service *Service) keepBefore(ctx context.Context, manifest Manifest) func(from int) error {
	return func(from int) error {
		return datafiles.KeepBefore(ctx, service.folder, appFilePrefix+manifest.Slug, from, len(manifest.Storage.Migrations))
	}
}

func (service *Service) appFile(slug string) string {
	return filepath.Join(service.folder, appFilePrefix+slug+".db")
}

// Discover registers each app's file a data folder holds, as the server
// learns its data folder (datafiles.Discover): a command run beside the
// server — a backup, a restore of one app — knows them without opening the
// platform.
func Discover(dataDir string) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		slug, isApp := strings.CutPrefix(strings.TrimSuffix(name, ".db"), appFilePrefix)
		if entry.Type().IsRegular() && isApp && strings.HasSuffix(name, ".db") && slugPattern.MatchString(slug) {
			registerAppFile(slug)
		}
	}
}

// registerAppFile adds an app's file to the server's data files, once.
func registerAppFile(slug string) {
	name := appFilePrefix + slug
	if _, held := datafiles.Lookup(name); held {
		return
	}
	datafiles.Register(datafiles.File{
		Service: name,
		Name:    name + ".db",
		// An app's file takes its steps as the app's versions are installed,
		// never as the server starts; it holds at most as many as a manifest may list.
		Newest: maxMigrations,
		Itself: true,
		App:    appKept(slug),
		Version: func(ctx context.Context, db *sql.DB) (int, error) {
			version := 0
			return version, db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
		},
		Open: func(context.Context, string) error { return nil },
		// The packed documents of its rooms (rooms_kept_files.go).
		Stored: storedRoomKeys,
		// What an app keeps is counted as the app it is of, by the platform's file; held against a copy, by its rows.
		Holds: []datafiles.Counted{}, Whole: appRows,
	})
	registerRoomFiles(slug)
}

// Why a package isn't installed, beside what its own steps do wrong.
var (
	errOtherApp    = errors.New("another app holds this slug")
	errOtherSlug   = errors.New("the app is installed under another slug")
	errKeptData    = errors.New("the data of another app removed from this slug is still kept")
	errOtherSigner = errors.New("another key signed the version this one follows")
	// errInstalledSince is a version that would come by itself over another than it was held against.
	errInstalledSince = errors.New("another version was installed meanwhile")
)

// follows says whether a package may take the place of what its slug holds:
// a version of the same app, or the same app's data kept since it was
// removed, and signed by the key that signed it, if one did.
func (service *Service) follows(ctx context.Context, pack Package) error {
	for _, app := range service.installedApps() {
		switch {
		case app.manifest.Slug == pack.Manifest.Slug && app.manifest.ID != pack.Manifest.ID:
			return errOtherApp
		case app.manifest.Slug != pack.Manifest.Slug && app.manifest.ID == pack.Manifest.ID:
			return errOtherSlug
		case app.manifest.Slug == pack.Manifest.Slug && app.signedBy != "" && app.signedBy != pack.SignedBy:
			return errOtherSigner
		}
	}
	left, found, err := service.removedApp(ctx, pack.Manifest.Slug)
	switch {
	case err != nil:
		return err
	case found && left.AppID != pack.Manifest.ID:
		return errKeptData
	case found && left.SignedBy != "" && left.SignedBy != pack.SignedBy:
		return errOtherSigner
	}
	return nil
}

// install keeps a package as the app its manifest names — a new app, a new
// version of one installed, or one removed whose data is kept —, from where
// it came, and brings the app's file up to its steps. said is what the
// administrator answered in its review, kept with the version: it never runs
// otherwise.
func (service *Service) install(ctx context.Context, pack Package, by string, from source, said installAnswers) error {
	service.installing.Lock()
	defer service.installing.Unlock()
	slug := pack.Manifest.Slug
	if err := service.installsHere(ctx, pack); err != nil {
		return err
	}
	left, again, err := service.removedApp(ctx, slug)
	if err != nil {
		return err
	}
	app, held := service.app(slug)
	if said.over != "" && (!held || app.digest != said.over) {
		return errInstalledSince
	}
	before := app
	called, err := readLinks(ctx, service.db, `callee_id = ? AND let = 1`, pack.Manifest.ID)
	if err != nil {
		return err
	}
	versioned, gives := service.watchVersion(ctx, pack.Manifest.ID), service.watchPeopleGive(ctx, pack.Manifest.ID)
	registerAppFile(slug)
	// The version before it is made ready no more, and whichever stands after is.
	service.stopReadying(slug)
	defer func() {
		if stands, held := service.app(slug); held {
			service.readySoon(stands)
		}
	}()
	// One that comes by itself holds it back already, as it waited for the app to rest (self_update.go).
	if held && said.over == "" {
		defer service.holdBehind(ctx, app, pack.Manifest)()
	}
	data, kept := (*appData)(nil), false
	if held && app.data != nil {
		data = app.data
	} else {
		opened, err := openAppData(ctx, service.appFile(slug))
		if err != nil {
			return err
		}
		data = opened
		data.diskLow = service.diskLow
		defer func() {
			if !kept {
				opened.close()
			}
		}()
	}
	// No one's run begins to change the data between the steps and the version they are of.
	open, err := app.shutOut(said.over != "")
	// What it keeps running begins anew once it may, as whichever version stands then (version_runs.go).
	if !said.cutOff {
		defer func() { service.keepLongRuns(service.openings.Now()) }()
	}
	defer open()
	if err == nil {
		err = service.renewBeforeSteps(ctx, app, data, pack.Manifest)
	}
	// Two files take the version, one after the other: cut off between them, the next start finishes it.
	if err == nil {
		err = service.beginUpdate(ctx, pack, by, from, said, data)
	}
	if err != nil {
		return err
	}
	defer func() {
		if !kept {
			service.updateFailed(ctx, pack, data)
		}
	}()
	// The app's file takes the new steps first: a step that fails leaves
	// the version installed as it was.
	if err := service.takeSteps(ctx, data, pack.Manifest); err != nil {
		return err
	}
	// From here it goes to its end though whoever asked is gone: data left with
	// the steps and the version before them would let that one change nothing.
	ctx = context.WithoutCancel(ctx)
	size := int64(0)
	for _, content := range pack.Files {
		size += int64(len(content))
	}
	app, err = service.change(slug, func(now *installed) (*installed, error) {
		// Who may use it goes on as it stands now, with the data: for the
		// version this one follows, or for the app removed whose data it
		// takes. So does a stop, one that came as the steps above ran too.
		next := &installed{whole: pack.Manifest, digest: pack.Digest, packageBytes: size, signedBy: pack.SignedBy,
			audience: left.audience, data: data, places: newAppPlaces(), source: from}
		if said.who != nil {
			next.audience = *said.who
		}
		if now != nil {
			next.audience, next.places, next.paused = now.audience, now.places, now.paused
		}
		next.opened = said.opens(pack.Manifest, now)
		next.manifest = next.opened.lets(pack.Manifest)
		return next, service.keepPackage(ctx, pack, now, next, by, said)
	})
	open()
	if err != nil {
		return err
	}
	kept = true
	if said.guests != nil {
		service.guestsChanged(ctx, app, *said.guests, by)
	} else {
		// A version that doesn't open by the app's address, or was never let to, has no guests by it.
		service.keepToLinks(ctx, app)
	}
	service.linksChanged(context.WithoutCancel(ctx), before, called, app, by)
	service.keptAnew(before, app)
	service.renewLongRun(app.manifest.ID)
	versioned(app, by)
	service.doorsAnswered(context.WithoutCancel(ctx), app, by)
	service.installedLater(context.WithoutCancel(ctx), app, before, again)
	service.watchTables(slug) // The version's events are what it hears from now on (tables.go).
	service.notedInstalled(ctx, by, before, app)
	gives(app, by)
	// A catalog's package of it kept for a question is behind what is installed now (catalog.go).
	service.fetched.forget(pack.Manifest.ID)
	return nil
}

// keepPackage writes an app to platform.db as it stands once its package is
// installed: the version, its files, who may use it, what it runs of other
// apps and they of it, whether people may give it accounts of theirs, and
// whether it takes guests where the administrator said so with it.
func (service *Service) keepPackage(ctx context.Context, pack Package, before, app *installed, by string, said installAnswers) error {
	slug := pack.Manifest.Slug
	manifest, _ := json.Marshal(pack.Manifest)
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	updates, err := service.updatesAfter(ctx, tx, pack)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO apps (slug, app_id, version, manifest, digest, package_bytes, installed_at, installed_by, signed_by, source, updates, signature)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (slug) DO UPDATE SET version = excluded.version, manifest = excluded.manifest,
			digest = excluded.digest, package_bytes = excluded.package_bytes,
			installed_at = excluded.installed_at, installed_by = excluded.installed_by, signed_by = excluded.signed_by,
			source = excluded.source, updates = excluded.updates, signature = excluded.signature`,
		slug, pack.Manifest.ID, pack.Manifest.Version, string(manifest), pack.Digest, app.packageBytes,
		appNow().UTC().Format(time.RFC3339), by, pack.SignedBy, app.source.kept(), updates, signatureKept(pack)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_files WHERE slug = ?`, slug); err != nil {
		return err
	}
	for name, content := range pack.Files {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_files (slug, path, content) VALUES (?, ?, ?)`, slug, name, content); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM removed_apps WHERE slug = ?`, slug); err != nil {
		return err
	}
	// Begun, it is installed now (updates_begun.go).
	if err := dropBegun(ctx, tx, slug); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE apps SET audience = ? WHERE slug = ?`, app.audience.kept(), slug); err != nil {
		return err
	}
	if said.guests != nil {
		if err := keepGuests(ctx, tx, pack.Manifest.ID, letGuestsIn(said.guests.Links, said.guests.Address, app.audience), by); err != nil {
			return err
		}
	} else if was, held := service.app(slug); !held || opensFirst(pack.Manifest, was) {
		if _, err := tx.ExecContext(ctx, `UPDATE guest_policy SET by_address = 0 WHERE app_id = ?`, pack.Manifest.ID); err != nil {
			return err
		}
	}
	if err := errors.Join(service.keepLinks(ctx, tx, pack, by, said), keepOpened(ctx, tx, pack.Manifest.ID, app.opened, by)); err != nil {
		return err
	}
	if asksPeopleAnew(before, app) {
		if err := letPeopleGive(ctx, tx, pack.Manifest.ID, said.credentials, by); err != nil {
			return err
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT rowid FROM apps WHERE slug = ?`, slug).Scan(&app.added); err != nil {
		return err
	}
	// What people let the version before do, this one does only where it asks to.
	if keep := service.checks.Apps.Keep; keep != nil {
		if err := keep(ctx, actorID(pack.Manifest.ID), app.manifest.Uses.most()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// file is one of an app's package's files.
func (service *Service) file(ctx context.Context, slug, name string) ([]byte, bool, error) {
	content := []byte(nil)
	err := service.db.QueryRowContext(ctx, `SELECT content FROM app_files WHERE slug = ? AND path = ?`, slug, name).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return content, err == nil, err
}

// used notes that a person used an app now.
func (service *Service) used(ctx context.Context, slug, userID string) {
	_, _ = service.db.ExecContext(ctx, `
		INSERT INTO app_people (slug, user_id, last_used_at) VALUES (?, ?, ?)
		ON CONFLICT (slug, user_id) DO UPDATE SET last_used_at = excluded.last_used_at`,
		slug, userID, appNow().UTC().Format(time.RFC3339))
}

// people is how many people have used an app.
func (service *Service) people(ctx context.Context, slug string) int64 {
	count := int64(0)
	_ = service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_people WHERE slug = ?`, slug).Scan(&count)
	return count
}

// storage is what an app keeps: its package and its own file.
func (service *Service) storage(slug string, packageBytes int64) int64 {
	size := packageBytes
	for _, name := range []string{"", "-wal"} {
		if info, err := os.Stat(service.appFile(slug) + name); err == nil {
			size += info.Size()
		}
	}
	return size + service.roomsStorage(context.Background(), slug)
}
