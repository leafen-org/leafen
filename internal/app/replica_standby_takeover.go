package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A standby taking the replica over (replica_standby.go): the primary's
// handover, the followed data left for the next start to switch in, and the
// administrators told once it has.

// standbySnapshotPrefix starts the name of the data a takeover leaves.
const standbySnapshotPrefix = "standby-"

// takeOver makes the standby the primary: it names itself the replica's
// owner, follows long enough for the primary it replaces to stop, brings the
// files along, and leaves the followed data for the next start to switch in.
func (runner *replicationRunner) takeOver(ctx context.Context, session *standbySession, stored storedScheduledBackup) error {
	app := runner.app
	if NewerReleaseVersion(session.primary.Version, ReleaseVersion()) {
		return errStandbyOlder
	}
	// The primary's data from before the schema baseline isn't taken over:
	// this server wouldn't start on it, after the primary had stopped.
	if err := schemaHistoryRefusal(session.folder); errors.Is(err, errSchemaHistoryBeforeBaseline) {
		return err
	}
	// Nor is one this server couldn't switch in at its next start: it would
	// stay down, the primary stopped.
	if err := errors.Join(requireRestoreSwitch(app.DataDir()), requireStoragePart(app.DataDir(), session.files())); err != nil {
		return err
	}
	session.tellings.end()
	// A primary that still runs hands over first, so nothing it took is lost,
	// and isn't taken over until it says so (askHandover); one that stopped is
	// taken over as it stands.
	var ready replicaHandoverReady
	still := session.watch.still(time.Now())
	if session.primary.Holder != "" && still < replicaPauseAfter {
		var err error
		if ready, err = session.askHandover(ctx); err != nil {
			return err
		}
	}
	previous, err := standbyPredecessor(session)
	if err != nil {
		return err
	}
	// What the primary hadn't sent by now is on its disk alone; it sends it
	// once this server has taken over, while it runs (replica_left_behind.go).
	// Of the databases' changes one of an earlier version doesn't say it.
	left, taken := replicaFilesLeft{}, session.takenFrom()
	untold := ready.TXID == 0 && taken.untold()
	if ready.TXID == 0 {
		left = session.primaryWaiting()
	}
	// The last thing read before the replica is this server's.
	if err := session.stillPaired(); err != nil {
		return err
	}
	if err := succeedReplicaOwner(session.store, app.DataDir(), previous, replicaOwner{Origin: configuredPublicOrigin(),
		KeyID: session.keyID, Since: time.Now().UnixMilli()}, func(holder *replicaHolder) {
		holder.Claimed, holder.Paired = replicaPlace(stored), false
		holder.Aside = (&replicaLacks{databases: session.lackedDatabases()}).aside(time.Now())
	}); err != nil {
		return err
	}
	_ = forgetHandover(session.store)
	if err := session.followToLast(ctx, ready); err != nil {
		return err
	}
	session.cancel()
	if err := <-session.done; err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("following the replica: %w", err)
	}
	session.cancel = nil
	services, err := session.servicesToStage()
	if err != nil {
		return err
	}
	if err := session.stopServices(); err != nil {
		return fmt.Errorf("following the replica: %w", err)
	}
	// From here the replica is this server's, and no primary sends what it
	// lacks: the rest goes on without.
	lacks := &replicaLacks{databases: session.lackedDatabases(), asOf: session.asOfHere()}
	if err := session.syncFiles(session.store, &standbyComing{}); err != nil {
		lacking := lacksOnly(err)
		if lacking == nil {
			return err
		}
		lacks.files = lacking.files
	}
	if lacks.gap = session.listGap; lacks.gap {
		if err := session.makeAttributes(); err != nil {
			return err
		}
	}
	_ = store404(session.store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), replicaStandbyName)))
	work := restoreWorkDir(app.DataDir())
	staged := filepath.Join(work, restoreStagedName)
	if err := errors.Join(dropRestoreFolder(staged), os.MkdirAll(work, 0o700)); err != nil {
		return err
	}
	if err := os.Rename(session.files(), staged); err != nil {
		return err
	}
	if err := nameStoragePart(app.DataDir(), staged); err != nil {
		return err
	}
	for _, name := range []string{dataDatabaseFile, dataDatabaseFile + "-wal", dataDatabaseFile + "-shm"} {
		if err := os.Rename(filepath.Join(session.folder, name), filepath.Join(staged, name)); err != nil &&
			(name == dataDatabaseFile || !errors.Is(err, fs.ErrNotExist)) {
			return err
		}
	}
	if err := session.stageServices(staged, services); err != nil {
		return err
	}
	if err := session.keepLeftBehind(ctx, staged); err != nil {
		return fmt.Errorf("keeping the files this server holds alone: %w", err)
	}
	if stored.Target == scheduledBackupTargetFolder {
		if err := keepBackupFolderAfterRestore(filepath.Join(staged, dataDatabaseFile), stored.Folder); err != nil {
			return err
		}
	}
	if err := lacks.leave(staged); err != nil {
		return err
	}
	handed, err := nothingAlone(app)
	if err != nil {
		return err
	}
	// What came is read here, before this server changes any of it.
	asOf, held := takeoverAsOf(lacks.asOf), map[string]replicaHeld(nil)
	if ready.TXID == 0 {
		if held, err = heldAsTakenOver(ctx, staged, asOf); err != nil {
			app.Logger().Warn("standby: what the databases that came hold of the last minutes wasn't read; what stayed on the primary is told by the time", "error", err)
			held = nil
		}
	}
	now := time.Now()
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Without: lacks.project(),
		Kind:    restoreKindRestore, Phase: restorePhaseReady, Snapshot: standbySnapshotPrefix + now.UTC().Format("20060102T150405Z"),
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(), TakesOver: true, Handed: handed,
		GoesOn: session.goesOnFrom(ready, lacks.asOf, still),
	}, func() error {
		note := map[string]any{"at": now.UnixMilli(), "from": session.primary.Origin, "reach": session.primary.Reach,
			"leftFiles": left.Files, "leftBytes": left.Bytes, "leftBy": scheduledBackupWriterNamed(previous.Holder)}
		// One that said it sent all it had left nothing: only the rest are asked what else they took (replica_left_changes.go).
		if ready.TXID == 0 {
			note["asOf"], note[takeoverHeldName] = asOf, held
		}
		if untold {
			note["untold"] = takeoverUntold{Version: taken.Version, AsOf: projectReplicaReaches(lacks.asOf)}
		}
		return writeRestoreFile(work, standbyTakeoverName, note)
	}); err != nil {
		return err
	}
	_ = session.applied.close()
	_ = os.RemoveAll(session.folder)
	app.Logger().Warn("standby: took the replica over; starting again as the primary", "from", session.primary.Origin)
	go func() {
		time.Sleep(restoreRestartDelay)
		// A defect in starting again is its error (panic_guard.go).
		if err := guardedError(app, "standby takeover restart", func() error { return restartForRestore(app) }); err != nil {
			app.Logger().Error("standby: couldn't start again to take over", "error", err)
		}
	}()
	return nil
}

// primaryWaiting is the files the primary hadn't sent at its last beat.
func (session *standbySession) primaryWaiting() replicaFilesLeft {
	lease := replicaLease{}
	if present, err := readReplicaJSON(session.store, replicaLeaseName, &lease); err == nil && present && lease.Holder == session.primary.Holder {
		return lease.Waiting
	}
	return session.primary.Waiting
}

var errStandbyOlder = errors.New("this standby is older than the primary")

func store404(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// takeoverMailOrigin is the primary's address in brackets after "the
// primary", lead before them, or nothing for a primary with no outside
// address (2026-11-11: the mail said "(no address)").
func takeoverMailOrigin(lead, from string) string {
	if from == "" {
		return ""
	}
	return lead + "(" + from + ")"
}

// announceTakeover tells administrators, once, after a standby took over.
func announceTakeover(app core.App) {
	work := restoreWorkDir(app.DataDir())
	marker := filepath.Join(work, standbyTakeoverName)
	takeover := map[string]any{}
	if readRestoreFile(marker, &takeover) != nil {
		return
	}
	if err := os.Rename(marker, filepath.Join(work, "announced-"+standbyTakeoverName)); err != nil {
		return
	}
	recordStandbyTakeoverAudit(app, takeoverFrom(takeover))
	untold := takeoverUntoldOf(takeover)
	if untold != nil {
		at, _ := takeover["at"].(float64)
		notifyAdministratorsOfServer(app, takeoverUntoldActivityPrefix, strconv.FormatInt(int64(at), 10), untold.Version, "", "/server/restore", false)
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil || !notificationEmailConfigured(settings) { // dropped read: a mail only; unread, none is sent this time and the takeover stands
		return
	}
	from, left := takeoverFrom(takeover), takeoverLeft(takeover)
	_ = mailServerAdministrators(app, settings, "standby-takeover-alert-failed", func(recipient, language string) []byte {
		var subject, body string
		if language == accountLanguageKo {
			subject = "리펜 예비 서버로 전환했습니다"
			body = "주 서버" + takeoverMailOrigin("", from) + "가 응답하지 않아 예비 서버로 전환했습니다. 마지막 몇 초의 변경이 빠졌을 수 있습니다.\r\n"
			if untold != nil {
				body += takeoverUntoldMail(app, untold, recipient, true)
			}
			body += "옛 주 서버는 다시 켜져도 변경을 받지 않습니다. 서버 관리 → 예비 서버에서 새 예비 서버를 추가하세요.\r\n"
			if left.Files > 0 {
				body += fmt.Sprintf("파일 %d개는 전환할 때까지 다 오지 못해 옛 주 서버에만 있습니다. 옛 주 서버를 켜 두면 이 서버로 마저 옵니다.\r\n", left.Files)
			}
		} else {
			subject = "Leafen’s standby server took over"
			body = "The primary" + takeoverMailOrigin(" ", from) + " stopped answering, so the standby took over. Changes from the last few seconds may be missing.\r\n"
			if untold != nil {
				body += takeoverUntoldMail(app, untold, recipient, false)
			}
			body += "The old primary takes no changes if it comes back. Pair a new standby in Server admin → Standby server.\r\n"
			if left.Files == 1 {
				body += "One file hadn’t come over by then and is on the old primary alone. It follows while the old primary runs.\r\n"
			} else if left.Files > 1 {
				body += fmt.Sprintf("%d files hadn’t come over by then and are on the old primary alone. They follow while the old primary runs.\r\n", left.Files)
			}
		}
		if origin := configuredPublicOrigin(); origin != "" {
			body += "\r\n" + origin + "\r\n"
		}
		return serverAdministratorMail(settings, recipient, subject, body)
	})
}
