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
	"leafen.org/leafen/internal/keptroom"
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
	// Storage says of that and of its files, kept for it installed again, each apart.
	Storage appStorage `json:"storage"`
	// TakesOut is as an installed app's (appView).
	TakesOut bool         `json:"takesOut,omitempty"`
	Untaken  *untakenView `json:"untaken,omitempty"`
	// Managers are who manages it, as they did while it was installed.
	Managers managersView `json:"managers"`
	appID    string
}

// removedApps are the apps removed whose data is kept, the last removed first,
// for the administrator userID.
func (service *Service) removedApps(ctx context.Context, language, userID string) ([]removedView, error) {
	views, files := []removedView{}, service.filesUse(ctx)
	rows, err := service.db.QueryContext(ctx, `SELECT slug, app_id, name, removed_at FROM removed_apps ORDER BY removed_at DESC, slug`)
	if err != nil {
		return views, err
	}
	defer rows.Close()
	for rows.Next() {
		slug, id, names, view := "", "", "", removedView{}
		if err := rows.Scan(&slug, &id, &names, &view.RemovedAt); err != nil {
			return views, err
		}
		manifest := Manifest{}
		if json.Unmarshal([]byte(names), &manifest.Name) != nil || len(manifest.Name) == 0 {
			manifest.Name = map[string]string{"en": slug}
		}
		view.ID, view.Name, view.StorageBytes = "app:"+slug, manifest.NameIn(language), service.storage(slug, 0)
		view.Storage, view.appID = service.storageOf(slug, id, 0, false, files), id
		views = append(views, view)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return views, err
	}
	for index := range views {
		views[index].TakesOut, views[index].Untaken = service.takesOut(ctx, views[index].appID, userID), service.takeouts.untaken(views[index].appID, userID)
		if views[index].Managers, err = service.managersViewed(ctx, views[index].appID); err != nil {
			return views, err
		}
	}
	return views, nil
}

// remove ends an installed app, keeping its data.
func (service *Service) remove(ctx context.Context, slug, by string) error {
	defer keptroom.MakingRoom()()
	service.installing.Lock()
	defer service.installing.Unlock()
	app, held := service.app(slug)
	if !held {
		return nil
	}
	service.stopReadying(slug)
	// First what people let it do: an app is gone only once it may act as no one.
	if end := service.checks.Apps.End; end != nil {
		if err := end(ctx, actorID(app.manifest.ID), ""); err != nil {
			return err
		}
	}
	// Who turned its notices off is forgotten with it; its notices go behind the answer (dropRemovedAppsCalls).
	_, offErr := service.records().ExecContext(ctx, `DELETE FROM notices_off WHERE app_id = ?`, actorID(app.manifest.ID))
	// The modules brought in among its files are let go of as all it was let is: installed again, whoever manages it runs each first anew.
	if err := errors.Join(service.dropAsks(ctx, actorID(app.manifest.ID), ""), offErr, service.dropSchedules(ctx, actorID(app.manifest.ID), ""),
		service.dropLocations(ctx, actorID(app.manifest.ID), ""), service.dropFollows(ctx, app.manifest.ID, ""),
		service.dropToldOut(ctx, app.manifest.ID, ""), service.endHeldWork(ctx, app.manifest.ID),
		service.forgetCode(ctx, app.manifest.ID)); err != nil {
		return err
	}
	if _, err := service.change(slug, func(now *installed) (*installed, error) {
		return nil, service.keepRemoved(ctx, now, by)
	}); err != nil {
		return err
	}
	cutShut(app.manifest.ID)
	service.noted(ctx, by, account.Administered{What: account.AppRemoved, App: app.audited()})
	service.didWithHanded(ctx, managedApp{id: app.manifest.ID, slug: slug, names: app.manifest.Name}, didRemove, by, managedNote{})
	// What it asked to be mailed doesn't go any more. A mail this misses is dropped at its turn (mailLetter).
	_ = service.dropAppMails(context.WithoutCancel(ctx), app.manifest.ID)
	// What people let other apps run in it was for the app as it was: installed again, it is asked anew.
	service.endCallers(context.WithoutCancel(ctx), app.manifest.ID)
	// Its notices and its hooks' calls, which may be many, go once it is gone, a piece at a time behind the
	// answer (pieces.go): no one is shown those of an app no longer there. Those from before it went alone go,
	// should it be installed again meanwhile; what a stop leaves, their days clear (notices, clearHooks).
	go service.dropRemovedAppsCalls(context.WithoutCancel(ctx), app.manifest.ID, stamp(appNow()))
	// It hears nothing more of its places, and no one is let in them; they stay, for it installed again (tables.go).
	service.stopTables(app.manifest.ID)
	if end := service.checks.AppTables.End; end != nil && app.manifest.keepsPlaces() {
		_ = end(context.WithoutCancel(ctx), actorID(app.manifest.ID), true)
	}
	// What it kept in memory goes with it; its long run stops at the next tick.
	appkv.Default.Forget(app.manifest.ID)
	compiled.Forget(datafiles.Scratch(service.folder, ""), slug)
	service.keptCode().Forget(slug)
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
		VALUES (?, ?, ?, ?, ?, ?, ?)`, slug, app.manifest.ID, string(names), app.signedBy, by, appNow().UTC().Format(time.RFC3339),
		app.audience.kept()); err != nil {
		return err
	}
	// Its package's files and the record of who used it go with it (ON DELETE CASCADE), and the secrets it was given.
	if _, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE slug = ?`, slug); err != nil {
		return err
	}
	// A version of it that was begun and couldn't be finished goes with it.
	if err := dropBegun(ctx, tx, slug); err != nil {
		return err
	}
	// What was opened to it isn't kept: installed again, it asks anew.
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_doors WHERE app_id = ?`, app.manifest.ID); err != nil {
		return err
	}
	if err := errors.Join(dropSecrets(ctx, tx, app.manifest.ID), dropConnections(ctx, tx, app.manifest.ID), dropLogins(ctx, tx, app.manifest.ID),
		dropHooks(ctx, tx, app.manifest.ID), dropGuests(ctx, tx, app.manifest.ID),
		dropEndpoints(ctx, tx, app.manifest.ID), dropLinks(ctx, tx, app.manifest.ID)); err != nil {
		return err
	}
	return tx.Commit()
}

// emptied is what emptying a removed app leaves: how many of its files a legal
// matter's hold or a retention rule keeps, and whether its files go later, as
// soon as the drive is on.
type emptied struct {
	FilesKept  int  `json:"filesKept"`
	FilesLater bool `json:"filesLater"`
}

// empty takes everything out of a removed app's file, and deletes its files
// in the drive for good; the slug is free then.
func (service *Service) empty(ctx context.Context, slug, by string) (emptied, error) {
	defer keptroom.MakingRoom()()
	service.installing.Lock()
	defer service.installing.Unlock()
	done := emptied{}
	left, found, err := service.removedApp(ctx, slug)
	if err != nil || !found {
		return done, err
	}
	// Its places in the organizations go for good with its data (tables.go).
	if end := service.checks.AppTables.End; end != nil {
		if err := end(ctx, actorID(left.AppID), false); err != nil {
			return done, err
		}
	}
	if done.FilesKept, done.FilesLater, err = service.clearFiles(ctx, left.AppID, by); err != nil {
		return done, err
	}
	if err := service.forgetCode(ctx, left.AppID); err != nil {
		return done, err
	}
	path := service.appFile(slug)
	if err := emptyFile(ctx, path); err != nil {
		// One that doesn't read as a database any more goes whole.
		for _, beside := range []string{"-wal", "-shm", ""} {
			if err := os.Remove(path + beside); err != nil && !errors.Is(err, os.ErrNotExist) {
				return done, err
			}
		}
	}
	// The documents of its rooms, which nothing has the names of now (rooms_kept_files.go).
	if err := emptyRoomFiles(ctx, slug); err != nil {
		return done, err
	}
	// The steps its data took, and the names of the changes it made in others and they in it, go with its data.
	if _, err := service.db.ExecContext(ctx, `DELETE FROM app_steps WHERE app_id = ?`, left.AppID); err != nil {
		return done, err
	}
	if _, err := service.db.ExecContext(ctx, `DELETE FROM app_requests WHERE caller_id = ? OR callee_id = ?`, left.AppID, left.AppID); err != nil {
		return done, err
	}
	// So do the numbers its lists of addresses gave, which its data alone held (dropConnections).
	if _, err := service.db.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND substr(key, -1) = '`+listAt+`'`, left.AppID); err != nil {
		return done, err
	}
	// And the addresses its setups brought, which its data alone named.
	if _, err := service.db.ExecContext(ctx, `DELETE FROM addresses_held WHERE app_id = ?`, left.AppID); err != nil {
		return done, err
	}
	// So do the IDs of the accounts deleted meanwhile, which its tables may have named.
	if _, err := service.db.ExecContext(ctx, `DELETE FROM app_gone_people WHERE app_id = ?`, left.AppID); err != nil {
		return done, err
	}
	if _, err = service.db.ExecContext(ctx, `DELETE FROM removed_apps WHERE slug = ?`, slug); err == nil {
		service.noted(ctx, by, account.Administered{What: account.AppDataDeleted, App: left.audited()})
		// Who manages it stays, for it installed again, and for what of its files a hold keeps.
		service.didWithHanded(ctx, managedApp{id: left.AppID, slug: slug, names: left.Name}, didEmpty, by, managedNote{App: left.Name, Kept: done.FilesKept > 0 || done.FilesLater})
	}
	return done, err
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

// refuseDeleting answers a deletion that failed, saying of a disk with no room
// for it that it is that: only room mends it.
func refuseDeleting(response http.ResponseWriter, err error, code, message string) {
	if keptroom.Full(err) {
		refuse(response, http.StatusInsufficientStorage, reasonDiskLow, message+
			" The server's disk is almost full. Ask the server's administrator to free space; this works again once there is room.")
		return
	}
	refuse(response, http.StatusInternalServerError, code, message)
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
		refuseDeleting(response, err, "remove_failed", "The app wasn't removed.")
		return
	}
	answer(response, map[string]any{"ok": true})
}

// adminEmpty deletes the data kept of an app removed.
func (service *Service) adminEmpty(response http.ResponseWriter, request *http.Request) {
	identity, id, ok := service.namedApp(response, request)
	if !ok {
		return
	}
	slug, _ := appSlug(id)
	if _, found, err := service.removedApp(request.Context(), slug); err != nil || !found {
		refuse(response, http.StatusNotFound, "app_not_found", "No data of a removed app is kept under this name.")
		return
	}
	if left, _, err := service.removedApp(request.Context(), slug); err != nil || service.takeouts.making(left.AppID) {
		refuse(response, http.StatusConflict, "takeout_making", "The app's data is being taken out now: delete it once that is done, or stop that first.")
		return
	}
	done, err := service.empty(request.Context(), slug, identity.UserID)
	if err != nil {
		refuseDeleting(response, err, "empty_failed", "The app's data wasn't deleted.")
		return
	}
	answer(response, map[string]any{"ok": true, "filesKept": done.FilesKept, "filesLater": done.FilesLater})
}

// Departure is what the platform does as an account is deleted: it keeps
// none from going, and stops counting the person among each app's. What an
// app keeps of its people is in the app's own data.
func (service *Service) Departure() account.Departure {
	return account.Departure{Leave: func(ctx context.Context, departed account.Departed) error {
		if service.db == nil {
			return errors.New("platform.db isn't open")
		}
		if err := errors.Join(service.tellDeleted(ctx, departed.UserID), service.managerDeleted(ctx, departed)); err != nil {
			return err
		}
		if err := errors.Join(service.dropAsks(ctx, "", departed.UserID), service.dropNotices(ctx, "", departed.UserID),
			service.dropSchedules(ctx, "", departed.UserID), service.dropGuestAsker(ctx, departed.UserID),
			service.dropLocations(ctx, "", departed.UserID), service.dropFollows(ctx, "", departed.UserID),
			service.dropToldOut(ctx, "", departed.UserID),
			service.dropMails(ctx, departed.UserID), service.dropFromAudiences(ctx, departed.UserID)); err != nil {
			return err
		}
		service.dropTakeoutsOf(departed.UserID)
		if err := service.keepGone(ctx, departed.UserID); err != nil {
			return err
		}
		// What they gave apps of their own goes with them.
		if _, err := service.db.ExecContext(ctx, `DELETE FROM person_credentials WHERE user_id = ?`, departed.UserID); err != nil {
			return err
		}
		if _, err := service.db.ExecContext(ctx, `DELETE FROM hook_addresses WHERE user_id = ?`, departed.UserID); err != nil {
			return err
		}
		if err := service.dropLoginsOf(ctx, departed.UserID); err != nil {
			return err
		}
		// What their changes in other apps were answered: a name of theirs still runs nothing twice.
		if _, err := service.db.ExecContext(ctx, `UPDATE app_requests SET answer = NULL WHERE user_id = ?`, departed.UserID); err != nil {
			return err
		}
		if _, err := service.db.ExecContext(ctx, `UPDATE addresses_held SET opened_by = '' WHERE opened_by = ?`, departed.UserID); err != nil {
			return err
		}
		if _, err := service.db.ExecContext(ctx, `DELETE FROM apps_brought WHERE brought_by = ?`, departed.UserID); err != nil {
			return err
		}
		_, err := service.db.ExecContext(ctx, `DELETE FROM app_people WHERE user_id = ?`, departed.UserID)
		return err
	}}
}
