package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A primary that stops sending its replica where its standby follows it — its
// replication or its backups turned off, sent to another place, its data
// replaced by a restore or a reset — goes on alone. Its standby saw only its
// beat stand still, and took over: the primary stayed paused, and started
// again took changes beside the standby, two servers with one data each.
//
// The standby is let go first, at the place both see, and the change waits for
// that (letStandbyGoFirst): a standby that isn't told may take over. A server
// that finds itself gone on from a standby it never told — turned off by the
// environment or by an earlier version, restored or reset — tells it as it
// starts, or finds that it took over (settleLeftStandby). Until the place
// answers it is a paired primary that can't raise its beat, and pauses as one.

// pairedPlace is the place a standby follows this server at, and what opens
// its saved secrets.
type pairedPlace struct {
	stored  storedScheduledBackup
	decrypt func(string) (string, error)
}

// letStandbyGo tells the place, and has this server go on without a standby;
// over, if given, is what the store is read and written through.
func (place pairedPlace) letStandbyGo(ctx context.Context, app core.App, over func(scheduledBackupStore) scheduledBackupStore) error {
	store, err := openScheduledBackupStoreWith(ctx, place.stored, place.decrypt, scheduledBackupSpool(app))
	if err != nil {
		return err
	}
	defer closeScheduledBackupStore(store)
	if over != nil {
		store = over(store)
	}
	holder, err := loadReplicaHolder(app.DataDir())
	if err != nil {
		return err
	}
	letGo, err := letStandbyGo(store, holder.Holder)
	if err != nil {
		return err
	}
	return goOnAlone(app, letGo)
}

// goOnAlone has this server know no standby any more.
func goOnAlone(app core.App, letGo standbyPairing) error {
	if runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner); ok {
		runner.lease.forget(letGo)
		runner.noteDirect("")
	}
	_, err := updateReplicaHolder(app.DataDir(), func(holder *replicaHolder) error {
		holder.Paired = false
		return nil
	})
	return err
}

// replicaLeaves is whether the replica that goes to current's place goes there
// no more with next: off, or at another place — not the same one by another
// name, as a folder mounted elsewhere, which holds this server's replica.
func replicaLeaves(ctx context.Context, app core.App, current, next storedScheduledBackup) bool {
	if !replicationWanted(current) || (replicationWanted(next) && replicaPlace(next) == replicaPlace(current)) {
		return false
	}
	if !replicationWanted(next) {
		return true
	}
	holder, err := loadReplicaHolder(app.DataDir())
	if err != nil {
		return true
	}
	store, err := openScheduledBackupStore(ctx, app, next)
	if err != nil {
		return true
	}
	defer closeScheduledBackupStore(store)
	return ownsReplica(store, holder.Holder) != nil
}

// letStandbyGoFirst lets this server's standby go ahead of a change that takes
// the replica from its place, and answers the request where the change can't
// be made: the standby took over already, or couldn't be told. One whose
// replica goes on at another place (next) is taken at its word that the place
// before is gone, unless the standby itself says that it took over.
func letStandbyGoFirst(event *core.RequestEvent, stored, next storedScheduledBackup) (answered bool, err error) {
	app := event.App
	holder, err := loadReplicaHolder(app.DataDir())
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read this server's mark.", err)
	}
	if holder.Claimed != replicaPlace(stored) {
		// Its replica isn't there.
		return false, nil
	}
	runner, running := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner)
	paired := holder.Paired || (running && runner.lease.pairedNow())
	untold := pairedPlace{stored, administratorDecrypter(app)}.letStandbyGo(event.Request.Context(), app, nil)
	var moved errReplicaMoved
	switch {
	case errors.As(untold, &moved):
		return true, serverAway{where: webOrigin(moved.origin)}.refuse(event)
	case untold == nil, !paired:
		return false, nil
	case replicationWanted(next):
		if at := runner.standbyTookOver(event.Request.Context(), holder.PairSecret); at != "" {
			return true, serverAway{where: webOrigin(at)}.refuse(event)
		}
		return false, nil
	}
	return true, standbyUntold(event, untold)
}

// standbyUntold refuses what waits for the standby to be told.
func standbyUntold(event *core.RequestEvent, err error) error {
	return apiErrorFrom(event, http.StatusConflict, errorCodeStandbyUntold,
		"The backup place can't be reached, so the standby couldn't be told, and it may take over: nothing was changed. "+
			"Do this again once the place answers; where it is gone for good, choose another backup place.", err)
}

// standbyTookOver asks this server's standby directly whether it serves as the
// primary now, answering where it does, "" for anything else.
func (runner *replicationRunner) standbyTookOver(ctx context.Context, secret string) string {
	if runner == nil || secret == "" {
		return ""
	}
	standby, _, _ := runner.lease.snapshot(time.Now())
	if standby == nil {
		return ""
	}
	answer, at, err := askPair(ctx, pairCandidates(standby.Origin, standby.Reach, configuredPublicOrigin()),
		runner.lease.standbyAddress(standby), secret, standby.Holder, "0")
	if err != nil || answer.Role != replicaPairRolePrimary || !answer.Serving {
		return ""
	}
	return at
}

// hasLeftStandby is whether a standby follows this server, as far as its mark
// knows, at a place it sends nothing to with stored.
func (runner *replicationRunner) hasLeftStandby(stored storedScheduledBackup) bool {
	holder, err := loadReplicaHolder(runner.app.DataDir())
	// dropped read: unread, the runner's next look asks again
	return err == nil && holder.Paired && (!replicationWanted(stored) || holder.Claimed != replicaPlace(stored))
}

// settleLeftStandby tells that standby, or finds that it took over, and answers
// whether it is settled: not while the place doesn't answer. A place nothing
// here leads to any more can't be asked.
func (runner *replicationRunner) settleLeftStandby(ctx context.Context, stored storedScheduledBackup) bool {
	holder, err := loadReplicaHolder(runner.app.DataDir())
	if err != nil {
		return false
	}
	place, known := pairedPlaceOf(runner.app, holder, stored)
	if !known {
		runner.app.Logger().Warn("replica: the place a standby followed this server at isn't its settings' any more; " +
			"a standby still there may take over from what it has")
		return goOnAlone(runner.app, standbyPairing{}) == nil
	}
	ctx, cut := context.WithCancel(ctx)
	defer cut()
	began, heard, pause := time.Now(), &replicaPlaceHeard{}, func() { runner.notePauseAt(nil, true) }
	err = runner.besidePlace(ctx, replicaPlaceWait{where: "standby left", stored: place.stored, cut: cut, going: pause,
		silentSince: func(now time.Time) time.Time { return heard.silentSince(began, now) },
		silent:      func(time.Time) { pause() },
	}, func() error { return place.letStandbyGo(ctx, runner.app, heard.over) })
	var moved errReplicaMoved
	if errors.As(err, &moved) {
		if keptApart(runner.app) {
			return goOnAlone(runner.app, standbyPairing{}) == nil
		}
		runner.becomeMoved(moved, false)
		return true
	}
	if err != nil {
		runner.app.Logger().Warn("replica: the standby that followed this server couldn't be told that it goes on alone; trying again", "error", err)
	}
	return err == nil
}

// keptApart is whether an administrator had this server go on apart from the
// one that took its data over (keepServerApart), the last thing done to its
// replication: with an earlier version its mark goes on naming the standby.
func keptApart(app core.App) bool {
	_, apart := keptApartAt(app)
	return apart
}

// keptApartAt is when they did, in Unix milliseconds.
func keptApartAt(app core.App) (at int64, kept bool) {
	const apart = "POST /admin/backups/replication/apart"
	last := ""
	err := app.DB().NewQuery(`SELECT [[to_value]], [[created_at]] FROM {{leafen_server_settings_audit_events}}
		WHERE [[field]] = {:change} AND [[to_value]] IN ({:apart}, 'PUT /admin/backups/replication')
		ORDER BY [[created_at]] DESC, [[revision]] DESC LIMIT 1`).
		Bind(dbx.Params{"change": serverAuditAdministratorChange, "apart": apart}).Row(&last, &at)
	// dropped read: unread, the server isn't known to be kept apart, and its administrator keeps it so again
	return at, err == nil && last == apart
}

// pairedPlaceOf is the place whose replica this server's mark says it held
// last: its settings', or those of the data a restore or a reset put aside.
func pairedPlaceOf(app core.App, holder replicaHolder, stored storedScheduledBackup) (pairedPlace, bool) {
	if stored.targetSet() && replicaPlace(stored) == holder.Claimed {
		return pairedPlace{stored, administratorDecrypter(app)}, true
	}
	_, state, err := readRestoreStatus(app.DataDir())
	if err != nil || state == nil || state.Before == "" {
		return pairedPlace{}, false
	}
	folder := filepath.Join(restoreWorkDir(app.DataDir()), state.Before)
	before, err := scheduledBackupOfFolder(folder)
	// dropped read: a place that doesn't read out of the data put aside is one nothing here leads to
	if err != nil || replicaPlace(before) != holder.Claimed {
		return pairedPlace{}, false
	}
	if _, err := os.Stat(filepath.Join(folder, administratorSecretDirectory)); err != nil {
		// A reset leaves the server's keys where they are.
		return pairedPlace{before, administratorDecrypter(app)}, true
	}
	return pairedPlace{before, dataFolderDecrypter(folder)}, true
}

// scheduledBackupOfFolder reads the backup place of a data folder no server has
// open.
func scheduledBackupOfFolder(folder string) (storedScheduledBackup, error) {
	stored := storedScheduledBackup{}
	database, err := openDatabaseUnchanged(filepath.Join(folder, dataDatabaseFile))
	if err != nil {
		return stored, err
	}
	defer database.Close()
	err = database.QueryRow(`SELECT enabled, target, folder, webdav_url, webdav_username, webdav_password_cipher, s3_endpoint, s3_region,
		s3_bucket, s3_prefix, s3_access_key, s3_secret_cipher, s3_path_style, replication_enabled
		FROM leafen_scheduled_backups WHERE id = 'default'`).Scan(&stored.Enabled, &stored.Target, &stored.Folder, &stored.WebDAVURL,
		&stored.WebDAVUsername, &stored.WebDAVPassword, &stored.S3Endpoint, &stored.S3Region, &stored.S3Bucket, &stored.S3Prefix,
		&stored.S3AccessKey, &stored.S3Secret, &stored.S3PathStyle, &stored.ReplicationEnabled)
	return withScheduledBackupEnvironment(stored), err
}
