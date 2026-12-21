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
	for _, app := range service.installedApps() {
		if app.data == nil {
			continue
		}
		if err := app.data.take(ctx); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", app.manifest.Slug, err))
			continue
		}
		app.data.close()
		app.data.give()
	}
	if db := service.records(); db != nil {
		failures = append(failures, datafiles.CloseDatabase(db))
	}
	return errors.Join(failures...)
}

// open brings platform.db up to its newest step, opens it, and opens each
// installed app's own file.
func (service *Service) open(ctx context.Context, path string) error {
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	version := 0
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		_ = db.Close()
		return err
	}
	for index := version; index < len(steps); index++ {
		tx, err := db.BeginTx(ctx, nil)
		if err == nil {
			_, err = tx.ExecContext(ctx, steps[index])
			if err == nil {
				_, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, index+1))
			}
			if err == nil {
				err = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
		}
		if err != nil {
			_ = db.Close()
			return fmt.Errorf("platform.db step %d: %w", index+1, err)
		}
	}
	service.mu.Lock()
	service.db, service.folder = db, filepath.Dir(path)
	service.openings.Begin()
	service.mu.Unlock()
	dropBodiesBeside(filepath.Dir(path))
	if err := service.loadScreenKey(ctx); err != nil {
		return err
	}
	if err := service.loadApps(ctx); err != nil {
		return err
	}
	service.startNotices()
	return nil
}

// installed is an installed app as the platform holds it in memory. It isn't
// changed once held: a new version, or a change of who may use it, holds
// another in its place.
type installed struct {
	manifest     Manifest
	digest       string
	packageBytes int64
	signedBy     string
	// audience is who may use the app (audience.go).
	audience audience
	// data is the app's file, nil while it can't be used; problem then says why.
	data    *appData
	problem string
	// running holds a place for each of the app's calls running now
	// (maxAppCalls): one busy app waits on itself, not on every app.
	running chan struct{}
	// paused says why the app doesn't run now, "" while it does (pause.go).
	paused string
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
	rows, err := service.db.QueryContext(ctx, `SELECT manifest, digest, package_bytes, signed_by, audience, paused, source, rowid FROM apps`)
	if err != nil {
		return err
	}
	defer rows.Close()
	apps := map[string]*installed{}
	for rows.Next() {
		raw, to, from, app := "", "", "", &installed{running: make(chan struct{}, maxAppCalls)}
		if err := rows.Scan(&raw, &app.digest, &app.packageBytes, &app.signedBy, &to, &app.paused, &from, &app.added); err != nil {
			return err
		}
		app.audience, app.source = readAudience(to), readSource(from)
		if err := json.Unmarshal([]byte(raw), &app.manifest); err != nil {
			return err
		}
		registerAppFile(app.manifest.Slug)
		if app.data, err = service.openInstalled(ctx, app.manifest); err != nil {
			app.problem = err.Error()
		}
		apps[app.manifest.Slug] = app
	}
	if err := rows.Err(); err != nil {
		return err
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
	if err := data.migrate(ctx, manifest.Storage.Migrations, service.keepBefore(ctx, manifest)); err != nil {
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
		Version: func(ctx context.Context, db *sql.DB) (int, error) {
			version := 0
			return version, db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
		},
		Open: func(context.Context, string) error { return nil },
	})
}

// Why a package isn't installed, beside what its own steps do wrong.
var (
	errOtherApp    = errors.New("another app holds this slug")
	errOtherSlug   = errors.New("the app is installed under another slug")
	errKeptData    = errors.New("the data of another app removed from this slug is still kept")
	errOtherSigner = errors.New("another key signed the version this one follows")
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
// it came, and brings the app's file up to its steps.
func (service *Service) install(ctx context.Context, pack Package, by string, from source) error {
	service.installing.Lock()
	defer service.installing.Unlock()
	slug := pack.Manifest.Slug
	if err := service.follows(ctx, pack); err != nil {
		return err
	}
	if err := service.tablesFit(pack); err != nil {
		return err
	}
	left, _, err := service.removedApp(ctx, slug)
	if err != nil {
		return err
	}
	app, held := service.app(slug)
	registerAppFile(slug)
	data, kept := (*appData)(nil), false
	if held && app.data != nil {
		data = app.data
	} else {
		opened, err := openAppData(ctx, service.appFile(slug))
		if err != nil {
			return err
		}
		data = opened
		defer func() {
			if !kept {
				opened.close()
			}
		}()
	}
	// The app's file takes the new steps first: a step that fails leaves
	// the version installed as it was.
	if err := data.migrate(ctx, pack.Manifest.Storage.Migrations, service.keepBefore(ctx, pack.Manifest)); err != nil {
		return err
	}
	size := int64(0)
	for _, content := range pack.Files {
		size += int64(len(content))
	}
	_, err = service.change(slug, func(now *installed) (*installed, error) {
		// Who may use it goes on as it stands now, with the data: for the
		// version this one follows, or for the app removed whose data it
		// takes. So does a stop, one that came as the steps above ran too.
		next := &installed{manifest: pack.Manifest, digest: pack.Digest, packageBytes: size, signedBy: pack.SignedBy,
			audience: left.audience, data: data, running: make(chan struct{}, maxAppCalls), source: from}
		if now != nil {
			next.audience, next.running, next.paused = now.audience, now.running, now.paused
		}
		return next, service.keepPackage(ctx, pack, next, by)
	})
	if err != nil {
		return err
	}
	kept = true
	// The version's events are what it hears from now on (tables.go).
	service.watchTables(slug)
	// A catalog's package of it kept for a question is behind what is installed now (catalog.go).
	service.fetched.forget(pack.Manifest.ID)
	return nil
}

// keepPackage writes an app to platform.db as it stands once its package is
// installed: the version, its files, and who may use it.
func (service *Service) keepPackage(ctx context.Context, pack Package, app *installed, by string) error {
	slug := pack.Manifest.Slug
	manifest, _ := json.Marshal(pack.Manifest)
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO apps (slug, app_id, version, manifest, digest, package_bytes, installed_at, installed_by, signed_by, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (slug) DO UPDATE SET version = excluded.version, manifest = excluded.manifest,
			digest = excluded.digest, package_bytes = excluded.package_bytes,
			installed_at = excluded.installed_at, installed_by = excluded.installed_by, signed_by = excluded.signed_by,
			source = excluded.source`,
		slug, pack.Manifest.ID, pack.Manifest.Version, string(manifest), pack.Digest, app.packageBytes,
		time.Now().UTC().Format(time.RFC3339), by, pack.SignedBy, app.source.kept()); err != nil {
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
	if _, err := tx.ExecContext(ctx, `UPDATE apps SET audience = ? WHERE slug = ?`, app.audience.kept(), slug); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT rowid FROM apps WHERE slug = ?`, slug).Scan(&app.added); err != nil {
		return err
	}
	// What people let the version before do, this one does only where it asks to.
	if keep := service.checks.Apps.Keep; keep != nil {
		if err := keep(ctx, actorID(pack.Manifest.ID), pack.Manifest.Uses); err != nil {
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
		slug, userID, time.Now().UTC().Format(time.RFC3339))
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
	return size
}
