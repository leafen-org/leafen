package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"leafen.org/leafen/internal/appkv"
	"net/http"
	"os"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// Removing an app ends it — its screen, its actions, what people let it do
// as them — and keeps its data, with who could use it: its file stays where it is, in
// every backup as before, until the administrator empties it. The same app
// installed again finds its data; another app takes the slug only once the
// data is emptied. Emptying takes everything out of the file and leaves the
// file itself, which a replica goes on following as it does any change.

// removed is an app removed whose data is kept, and with it who could use it.
type removed struct {
	Slug, AppID, SignedBy, RemovedAt string
	Name                             map[string]string
	audience                         audience
}

// removedApp is the removed app a slug's kept data is of, false for none.
func (service *Service) removedApp(ctx context.Context, slug string) (removed, bool, error) {
	app, names, to := removed{Slug: slug}, "", ""
	err := service.db.QueryRowContext(ctx, `SELECT app_id, name, signed_by, removed_at, audience FROM removed_apps WHERE slug = ?`, slug).
		Scan(&app.AppID, &names, &app.SignedBy, &app.RemovedAt, &to)
	if errors.Is(err, sql.ErrNoRows) {
		return app, false, nil
	}
	if err != nil {
		return app, false, err
	}
	app.audience = readAudience(to)
	return app, true, json.Unmarshal([]byte(names), &app.Name)
}

// removedView is a removed app as the administration shows it.
type removedView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	RemovedAt    string `json:"removedAt"`
	StorageBytes int64  `json:"storageBytes"`
}

// removedApps are the apps removed whose data is kept, the last removed first.
func (service *Service) removedApps(ctx context.Context, language string) ([]removedView, error) {
	views := []removedView{}
	rows, err := service.db.QueryContext(ctx, `SELECT slug, name, removed_at FROM removed_apps ORDER BY removed_at DESC, slug`)
	if err != nil {
		return views, err
	}
	defer rows.Close()
	for rows.Next() {
		slug, names, view := "", "", removedView{}
		if err := rows.Scan(&slug, &names, &view.RemovedAt); err != nil {
			return views, err
		}
		manifest := Manifest{}
		if json.Unmarshal([]byte(names), &manifest.Name) != nil || len(manifest.Name) == 0 {
			manifest.Name = map[string]string{"en": slug}
		}
		view.ID, view.Name, view.StorageBytes = "app:"+slug, manifest.NameIn(language), service.storage(slug, 0)
		views = append(views, view)
	}
	return views, rows.Err()
}

// remove ends an installed app, keeping its data.
func (service *Service) remove(ctx context.Context, slug, by string) error {
	service.installing.Lock()
	defer service.installing.Unlock()
	app, held := service.app(slug)
	if !held {
		return nil
	}
	// First what people let it do: an app is gone only once it may act as no one.
	if end := service.checks.Apps.End; end != nil {
		if err := end(ctx, actorID(app.manifest.ID), ""); err != nil {
			return err
		}
	}
	// Who turned its notices off is forgotten with it; its notices go behind the answer (dropRemovedAppsCalls).
	_, offErr := service.records().ExecContext(ctx, `DELETE FROM notices_off WHERE app_id = ?`, actorID(app.manifest.ID))
	if err := errors.Join(service.dropAsks(ctx, actorID(app.manifest.ID), ""), offErr, service.dropSchedules(ctx, actorID(app.manifest.ID), "")); err != nil {
		return err
	}
	if _, err := service.change(slug, func(now *installed) (*installed, error) {
		return nil, service.keepRemoved(ctx, now, by)
	}); err != nil {
		return err
	}
	// Its notices and its hooks' calls, which may be many, go once it is gone, a piece at a time behind the
	// answer (pieces.go): no one is shown those of an app no longer there. Those from before it went alone go,
	// should it be installed again meanwhile; what a stop leaves, their days clear (notices, clearHooks).
	go service.dropRemovedAppsCalls(context.WithoutCancel(ctx), app.manifest.ID, stamp(time.Now()))
	// It hears nothing more of its places, and no one is let in them; they stay, for it installed again (tables.go).
	service.stopTables(app.manifest.ID)
	if end := service.checks.AppTables.End; end != nil && app.manifest.keepsPlaces() {
		_ = end(context.WithoutCancel(ctx), actorID(app.manifest.ID), true)
	}
	// What it kept in memory goes with it; its long run stops at the next tick.
	appkv.Default.Forget(app.manifest.ID)
	service.closeRooms(app.manifest.ID)
	if app.data != nil {
		// A statement running now ends first; the action it belongs to ends at its next one.
		if app.data.take(context.WithoutCancel(ctx)) == nil {
			app.data.close()
			app.data.give()
		}
	}
	return nil
}

// keepRemoved writes an installed app to platform.db as one removed, whose
// data and who could use it are kept.
func (service *Service) keepRemoved(ctx context.Context, app *installed, by string) error {
	slug := app.manifest.Slug
	names, _ := json.Marshal(app.manifest.Name)
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO removed_apps (slug, app_id, name, signed_by, removed_by, removed_at, audience)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, slug, app.manifest.ID, string(names), app.signedBy, by, time.Now().UTC().Format(time.RFC3339),
		app.audience.kept()); err != nil {
		return err
	}
	// Its package's files and the record of who used it go with it (ON DELETE CASCADE), and the secrets it was given.
	if _, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE slug = ?`, slug); err != nil {
		return err
	}
	if err := errors.Join(dropSecrets(ctx, tx, app.manifest.ID), dropConnections(ctx, tx, app.manifest.ID), dropLogins(ctx, tx, app.manifest.ID),
		dropHooks(ctx, tx, app.manifest.ID), dropGuests(ctx, tx, app.manifest.ID),
		dropEndpoints(ctx, tx, app.manifest.ID)); err != nil {
		return err
	}
	return tx.Commit()
}

// empty takes everything out of a removed app's file; the slug is free then.
func (service *Service) empty(ctx context.Context, slug string) error {
	service.installing.Lock()
	defer service.installing.Unlock()
	left, found, err := service.removedApp(ctx, slug)
	if err != nil || !found {
		return err
	}
	// Its places in the organizations go for good with its data (tables.go).
	if end := service.checks.AppTables.End; end != nil {
		if err := end(ctx, actorID(left.AppID), false); err != nil {
			return err
		}
	}
	path := service.appFile(slug)
	if err := emptyFile(ctx, path); err != nil {
		// One that doesn't read as a database any more goes whole.
		for _, beside := range []string{"-wal", "-shm", ""} {
			if err := os.Remove(path + beside); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	_, err = service.db.ExecContext(ctx, `DELETE FROM removed_apps WHERE slug = ?`, slug)
	return err
}

// emptyFile drops all an app's file holds and gives its space back.
func emptyFile(ctx context.Context, path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(0)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for {
		// A virtual table first: the tables it keeps itself in go with it.
		kind, name := "", ""
		err := db.QueryRowContext(ctx, `SELECT type, name FROM sqlite_master WHERE type IN ('view', 'table') AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
			ORDER BY type = 'view' DESC, sql LIKE 'CREATE VIRTUAL%' DESC, name LIMIT 1`).Scan(&kind, &name)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `DROP `+strings.ToUpper(kind)+` "`+strings.ReplaceAll(name, `"`, `""`)+`"`); err != nil {
			return err
		}
	}
	for _, statement := range []string{`PRAGMA user_version = 0`, `VACUUM`, `PRAGMA wal_checkpoint(TRUNCATE)`} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// namedApp reads which app an administrator's request names, answering the
// refusal itself.
func (service *Service) namedApp(response http.ResponseWriter, request *http.Request) (account.Identity, string, bool) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return identity, "", false
	}
	asked := struct {
		App string `json:"app"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.App == "" {
		refuse(response, http.StatusBadRequest, "app_invalid", `This takes {"app": "…"}.`)
		return identity, "", false
	}
	return identity, asked.App, true
}

// adminRemove removes an installed app.
func (service *Service) adminRemove(response http.ResponseWriter, request *http.Request) {
	identity, id, ok := service.namedApp(response, request)
	if !ok {
		return
	}
	slug, _ := appSlug(id)
	if _, held := service.app(slug); !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such app.")
		return
	}
	if err := service.remove(request.Context(), slug, identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "remove_failed", "The app wasn't removed.")
		return
	}
	answer(response, map[string]any{"ok": true})
}

// adminEmpty deletes the data kept of an app removed.
func (service *Service) adminEmpty(response http.ResponseWriter, request *http.Request) {
	_, id, ok := service.namedApp(response, request)
	if !ok {
		return
	}
	slug, _ := appSlug(id)
	if _, found, err := service.removedApp(request.Context(), slug); err != nil || !found {
		refuse(response, http.StatusNotFound, "app_not_found", "No data of a removed app is kept under this name.")
		return
	}
	if err := service.empty(request.Context(), slug); err != nil {
		refuse(response, http.StatusInternalServerError, "empty_failed", "The app's data wasn't deleted.")
		return
	}
	answer(response, map[string]any{"ok": true})
}

// Departure is what the platform does as an account is deleted: it keeps
// none from going, and stops counting the person among each app's. What an
// app keeps of its people is in the app's own data.
func (service *Service) Departure() account.Departure {
	return account.Departure{Leave: func(ctx context.Context, departed account.Departed) error {
		if service.db == nil {
			return errors.New("platform.db isn't open")
		}
		if err := errors.Join(service.dropAsks(ctx, "", departed.UserID), service.dropNotices(ctx, "", departed.UserID),
			service.dropSchedules(ctx, "", departed.UserID)); err != nil {
			return err
		}
		// What they gave apps of their own goes with them.
		if _, err := service.db.ExecContext(ctx, `DELETE FROM person_credentials WHERE user_id = ?`, departed.UserID); err != nil {
			return err
		}
		if _, err := service.db.ExecContext(ctx, `DELETE FROM oauth_tokens WHERE holder = ?`, departed.UserID); err != nil {
			return err
		}
		_, err := service.db.ExecContext(ctx, `DELETE FROM app_people WHERE user_id = ?`, departed.UserID)
		return err
	}}
}
