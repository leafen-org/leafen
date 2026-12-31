package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"

	"leafen.org/leafen/internal/storedfiles"
)

// A standby server: a second Leafen server given the
// primary's connection code follows the primary's continuous replica — the
// database through Litestream's following restore, the files through the
// replica's list — into a folder of its own, beats beside it, and watches the
// primary's beat (replica_lease.go). When that beat stands still long
// enough, or when an administrator says so, it takes the replica over and
// switches the followed data in at its next start, the way a restore does;
// it then goes on as the primary. Its version must not be older than the
// primary's: a newer one takes over and upgrades the data as it starts,
// which is how a pair updates with only a moment's pause. Migration 547
// keeps the standby's settings beside the backup place's.

const (
	standbyCodePrefix   = "leafen-standby-1:"
	standbyFolderName   = ".leafen-standby"
	standbyTakeoverName = "takeover.json"
	// The standby beats, reads the primary's beat and its file list this
	// often; while taking over it goes on following long enough for the
	// primary it replaces to read the new owner.
	standbyBeatEvery  = replicaBeatEvery
	standbyWatchEvery = 2 * time.Second
	standbyFilesEvery = 5 * time.Second
	standbyFinalWait  = replicaOwnerCheckEvery + 2*time.Second
)

// standbyCode is what the connection code carries: the place, its keys,
// the backups' password, and the primary's address.
type standbyCode struct {
	Target         string `json:"target"`
	Folder         string `json:"folder,omitempty"`
	WebDAVURL      string `json:"webdavUrl,omitempty"`
	WebDAVUsername string `json:"webdavUsername,omitempty"`
	WebDAVPassword string `json:"webdavPassword,omitempty"`
	S3Endpoint     string `json:"s3Endpoint,omitempty"`
	S3Region       string `json:"s3Region,omitempty"`
	S3Bucket       string `json:"s3Bucket,omitempty"`
	S3Prefix       string `json:"s3Prefix,omitempty"`
	S3AccessKey    string `json:"s3AccessKey,omitempty"`
	S3SecretKey    string `json:"s3SecretKey,omitempty"`
	S3PathStyle    bool   `json:"s3PathStyle,omitzero"`
	Password       string `json:"password,omitempty"`
	// BackupKey and BackupKeyRecord are the primary's backup key and its
	// record (scheduled_backup_protection.go), in place of the password of
	// backups a password alone seals.
	BackupKey       string `json:"backupKey,omitempty"`
	BackupKeyRecord string `json:"backupKeyRecord,omitempty"`
	PrimaryOrigin   string `json:"primaryOrigin,omitempty"`
	PrimaryVersion  string `json:"primaryVersion"`
	// PairSecret signs the pair's direct checks (replica_pair_check.go).
	PairSecret string `json:"pairSecret,omitempty"`
	// JoinToken is this code's; a newer code closes it (replica_pair_check.go).
	JoinToken string `json:"joinToken,omitempty"`
}

func standbyFolder(app core.App) string {
	return filepath.Join(dataDiskWorkFolder(app.DataDir()), standbyFolderName)
}

// dropStandbyFolder takes away what a standby followed.
func dropStandbyFolder(app core.App) error {
	return errors.Join(dropRestoreFolder(filepath.Join(standbyFolder(app), "files")), os.RemoveAll(standbyFolder(app)))
}

// standbyStatus is what the screen shows of the pair on either side.
type standbyStatus struct {
	PrimaryOrigin  string
	PrimaryVersion string
	Followed       uint64
	FollowedAt     time.Time
	PrimaryStill   time.Duration
	SeenPrimary    bool
	ErrorCode      string
	TakingOver     bool
	// TakeoverAsked is an administrator having asked to take over now, until
	// it begins, or this server is let go, joins anew or starts again.
	TakeoverAsked bool
	// HandoverUnsaid is that the takeover asked for last didn't go on, the
	// primary not having said that all it took is here: said until another is
	// asked for, or this server follows another.
	HandoverUnsaid bool
	// TakeoverWithout is that they asked for it without what the replica
	// lacks, which Lacks says.
	TakeoverWithout bool
	Lacks           *administratorReplicaLacks
	// TakeoverFrom is which they chose to go on with, takeoverFromHere or
	// takeoverFromReplica, where the replica is older than the copy here, as
	// Older says.
	TakeoverFrom string
	Older        *administratorStandbyOlder
	// ComingDatabases are the services' whose databases aren't here yet.
	ComingDatabases []string
	DirectCheck     string
	// PrimaryWaiting is the files that hadn't reached the replica at the
	// primary's last beat.
	PrimaryWaiting replicaFilesLeft
	// PrimaryUntold is a primary that doesn't say what of its databases waits
	// (replica_standby_untold.go).
	PrimaryUntold bool
	// Coming is the replica's files this server has still to receive, before
	// which it doesn't take over (replica_standby_files.go).
	Coming replicaFilesLeft
}

// standbySession follows one primary's replica.
type standbySession struct {
	runner *replicationRunner
	stored storedScheduledBackup
	place  string
	holder string
	// pairing is the joining this server follows by, and beaten whether it is
	// kept that it beat (replica_standby_pairing.go).
	pairing standbyPairing
	beaten  bool
	store   scheduledBackupStore
	// heard is told of the place's answers, and end ends what it is asked,
	// within ctx (replica_standby_waits.go).
	heard   *replicaPlaceHeard
	ctx     context.Context
	end     context.CancelFunc
	key     *scheduledBackupKey
	keyID   string
	folder  string
	cancel  context.CancelFunc
	done    chan error
	watch   beatWatch
	beat    int64
	primary replicaLease
	// followed is the last transaction followed, and when it changed.
	followed   uint64
	followedAt time.Time

	lastBeat  time.Time
	lastWatch time.Time
	lastFiles time.Time
	// tellings are what its primary's beat last said, and the rest when each
	// was last asked, or said, that isn't at each turn (replica_quiet.go).
	tellings                              standbyTellings
	lastTold, ownerRead                   time.Time
	owner                                 *replicaOwner
	beatFollowed                          uint64
	beatWrote, servicesLooked, listLooked time.Time
	// lastBeatLook is when the place's standby beat was last read
	// (replacedByEarlier).
	lastBeatLook time.Time
	// applied is what of the replica's files is here (replica_standby_applied.go).
	applied *standbyApplied
	// lacks is what the replica turned out to lack, nil for nothing, and
	// askedDatabases when its databases were last asked for it
	// (replica_standby_lacks.go).
	lacks          *replicaLacks
	askedDatabases time.Time
	// listGap is that the list the files were last brought to had a gap.
	listGap bool
	// age says whether the replica is older than the copies here, named how
	// the files those name were last looked at then, and fromReplica that the
	// replica was chosen over them (replica_standby_older.go).
	age         standbyCopyAge
	named       standbyNamed
	fromReplica bool
	// expected is what of what the replica is to hold isn't here
	// (replica_standby_expected.go).
	expected standbyExpected
	// askNamed has the files the databases here name looked for as well, for a
	// primary lost before every file was in its replica once, and namedLooked is
	// that they were.
	askNamed    atomic.Bool
	namedLooked bool
	// heldTold is that its administrators were told it doesn't take over.
	heldTold bool
	// listed is what of the replica's file list the files were last brought
	// to (replica_files_followed.go).
	listed replicaFilesFollowed
	// receiving brings the files along beside the turns, and alone has
	// applied and listed meanwhile (replica_standby_files.go).
	receiving standbyReceiving
	// The pair's direct check (replica_pair_check.go): the secret, the
	// primary's address from the code, the last check and what it found.
	pairSecret        string
	primaryOrigin     string
	lastAsk           time.Time
	direct, primaryAt string
	// services follow the services' files (replica_services.go).
	services []standbyService
	// owned is that the place names this server the replica's owner already:
	// a takeover cut off before its restart — the server stopped, or killed,
	// after it named itself — which goes on whether or not taking over by
	// itself is on, and whoever asked: the primary it replaced, reading the
	// owner, takes no changes any more, so left there, neither server took
	// any (2026-12-16, a "take over now" cut off with taking over by itself
	// off).
	owned bool
}

// startStandby begins to follow the primary; heard is told of its place's
// answers, and end ends what the place is asked, which ctx does too.
func (runner *replicationRunner) startStandby(ctx context.Context, stored storedScheduledBackup, heard *replicaPlaceHeard, end context.CancelFunc) (*standbySession, error) {
	app := runner.app
	store, err := openScheduledBackupStore(ctx, app, stored)
	if err != nil {
		return nil, err
	}
	store = heard.over(store)
	secret, err := scheduledBackupSecretOf(app, stored)
	if err != nil {
		closeScheduledBackupStore(store)
		return nil, err
	}
	holder, err := loadReplicaHolder(app.DataDir())
	if err != nil {
		closeScheduledBackupStore(store)
		return nil, err
	}
	// One let go while it was off stops before it follows anything.
	pairing, err := runner.startingPairing(store, replicaPlace(stored), holder)
	if err != nil {
		closeScheduledBackupStore(store)
		return nil, err
	}
	if err := forgetStandbyCopies(app, time.Now()); err != nil {
		app.Logger().Warn("standby: couldn't let go of the copies kept long enough", "error", err)
	}
	source, err := readReplicaSource(store, secret)
	if err != nil || source.owner == nil || !source.readable {
		closeScheduledBackupStore(store)
		if err == nil {
			err = errStandbyReplicaUnreadable
		}
		return nil, err
	}
	session := &standbySession{runner: runner, stored: stored, place: replicaPlace(stored), holder: holder.Holder, pairing: pairing, store: store,
		heard: heard, ctx: ctx, end: end, key: source.key,
		keyID: source.keyID, folder: standbyFolder(app), beat: time.Now().UnixMilli(),
		pairSecret: holder.PairSecret, primaryOrigin: stored.StandbyPrimaryOrigin, fromReplica: runner.standbyStatus().TakeoverFrom == takeoverFromReplica}
	// A copy left from before may still be going (replica_standby_left.go), or
	// goes now.
	waited := heard.excuse()
	standbyFolderTurn.Lock()
	if err = session.keepFollowedBy(); err == nil {
		if session.applied, err = openStandbyApplied(session.folder); err == nil {
			err = session.makeFiles(app.DataDir())
		}
	}
	standbyFolderTurn.Unlock()
	waited()
	if err != nil {
		session.close()
		return nil, err
	}
	followCtx, cancel := context.WithCancel(context.Background())
	session.cancel, session.done = cancel, make(chan error, 1)
	go func() {
		// A defect in following ends the follow with its error (panic_guard.go).
		session.done <- guardedError(app, "standby follow", func() error {
			return session.followReplicaDatabase(followCtx, app, source.client(), dataDatabaseFile)
		})
	}()
	_ = session.followServices(ctx, app)
	return session, nil
}

// files is the folder the replica's files are followed into.
func (session *standbySession) files() string {
	return filepath.Join(session.folder, "files")
}

// makeFiles makes that folder, its stored files on the disk they are switched
// in on (restore_storage_disk.go). Those followed onto the data folder's disk
// while the large-file folder was no disk of its own, or by a version before,
// are read again, as all are where a takeover cut off took the folder away;
// files there with none known to be are no one's, and go.
func (session *standbySession) makeFiles(dataDir string) error {
	files := session.files()
	none, err := session.applied.empty()
	if err != nil {
		return err
	}
	if _, err := os.Stat(files); errors.Is(err, fs.ErrNotExist) {
		if err := session.applied.forgetUnder(""); err != nil {
			return err
		}
	} else if none {
		if err := dropRestoreFolder(files); err != nil {
			return err
		}
	}
	if storagePart(dataDir, files) == "" && storageStays(dataDir) {
		if err := errors.Join(os.RemoveAll(filepath.Join(files, storedfiles.Folder)), os.RemoveAll(ownStoragePart(dataDir, files)),
			session.applied.forgetUnder(storedfiles.Folder+"/")); err != nil {
			return err
		}
	}
	return errors.Join(os.MkdirAll(files, 0o700), makeStoragePart(dataDir, files), requireStoragePart(dataDir, files))
}

// tick beats, watches the primary, and has the files brought along; it
// answers whether the primary is gone long enough to take over.
func (session *standbySession) tick(ctx context.Context, now time.Time) (bool, error) {
	select {
	case err := <-session.done:
		// Following stopped by itself: start again.
		session.done <- err
		if err == nil {
			err = errors.New("following stopped")
		}
		return false, err
	default:
	}
	if err := errors.Join(session.servicesStopped(), session.filesReceived(0)); err != nil {
		return false, err
	}
	watching := now.Sub(session.lastWatch) >= standbyWatchEvery
	if watching {
		if err := session.stillStandby(now); err != nil {
			return false, err
		}
	}
	if now.Sub(session.lastBeat) >= standbyBeatEvery {
		session.lastBeat = now
		followed, _ := litestream.ReadTXIDFile(filepath.Join(session.folder, dataDatabaseFile))
		if uint64(followed) != session.followed {
			session.followed, session.followedAt = uint64(followed), now
		}
		if err := session.beatIfDue(uint64(followed), now); err != nil {
			return false, err
		}
	}
	gone := false
	if watching {
		session.lastWatch = now
		lease := replicaLease{}
		present, err := readReplicaJSON(session.store, replicaLeaseName, &lease)
		if err != nil {
			return false, err
		}
		owner, err := session.ownerNow(lease, now)
		if err != nil {
			return false, err
		}
		if owner != nil && owner.Holder == session.holder {
			// Taken over already (owned).
			session.owned = true
			return true, nil
		}
		// The primary's beat, by this server's clock: standing still from
		// when this server first saw it, or since it last moved.
		if present && owner != nil && lease.Holder == owner.Holder {
			session.primary = lease
			still := session.watch.see(lease.Holder, lease.Beat, now)
			gone = still >= replicaTakeOverAfter
			session.tellings.note(lease.Sent, now.Add(-still))
		}
		if !present {
			// It goes as a standby is let go.
			session.lastTold = time.Time{}
		}
	}
	// A primary whose beat is late hears from its standby directly, and
	// goes on through a place's outage while it does; the first check, as
	// the standby starts, says on the screen whether the pair reach each
	// other at all, and one unanswered is asked again now and then.
	late := session.watch.still(now) >= 2*replicaBeatEvery && now.Sub(session.lastAsk) >= replicaBeatEvery
	if session.primary.Holder != "" && (late || replicaPairRecheckDue(session.direct, session.lastAsk, now)) {
		session.lastAsk = now
		session.askPrimary(ctx, session.primaryOrigin)
	}
	if session.filesDue(now) {
		session.lastFiles = now
		session.followNewServices(ctx, now)
		if err := errors.Join(session.receiveNewFiles(now), session.lookForExpected(ctx, now), session.askDatabases(ctx, now)); err != nil {
			return gone, err
		}
	}
	return gone, nil
}

var errStandbyDismissed = errors.New("the primary let this standby go, or another joined in its place")

// errStandbyReplicaUnreadable is a place with no primary's replica a standby
// can open.
var errStandbyReplicaUnreadable = errors.New("the primary's replica isn't there, or doesn't open")

func (session *standbySession) close() {
	// What the place hasn't answered ends with it, rather than being waited for.
	if session.cancel != nil {
		session.cancel()
		session.end()
		<-session.done
		session.cancel = nil
	}
	session.end()
	session.stopReceiving()
	_ = session.stopServices()
	_ = session.applied.close()
	closeScheduledBackupStore(session.store)
}
