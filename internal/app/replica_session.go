package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"
)

// The replica going to one place (replica_runner.go): the place's replica
// taken or checked, Litestream sending the database, the files' list
// following, and the owner read again before writes; its close sends the
// last of both (replica_session_stop.go).

// replicationSession is the replica going to one place.
type replicationSession struct {
	runner      *replicationRunner
	destination string
	holder      string
	store       scheduledBackupStore
	key         *scheduledBackupKey
	client      *replicaStoreClient
	litestream  *litestream.Store
	database    *litestream.DB
	// services are the services' files' replicas (replica_services.go).
	services replicaServices
	// aside is what is kept of the replica it took over (replica_set_aside.go).
	aside *replicaAside
	// files go on their own goroutine (replica_files_send.go).
	files     *replicaFileSync
	stopFiles context.CancelFunc
	filing    sync.WaitGroup
	// ending is when the place stops answering (replica_session_stop.go).
	ending *replicaSessionEnding
	// heard is when the place last answered, and placeBeating the beat's part
	// that still waits for it (replica_place_silent.go).
	heard        *replicaPlaceHeard
	placeBeating chan replicaPlaceBeat

	mu             sync.Mutex
	ownerCheckedAt time.Time
	movedErr       error
	// beatPaused is the last beat's answer: paired, and cut off from both
	// the place and the standby. handoverPaused is handing over to the
	// standby that asked since handingOver.
	beatPaused     atomic.Bool
	handoverPaused atomic.Bool
	handingOver    time.Time
	askedAt        time.Time
	// handedOver is a ready answer written: from then on the server takes
	// no changes until the standby's ownership reaches it.
	handedOver bool
	// The beat goes on its own clock (beatLoop); pairSecret is what the
	// pair signs their direct checks with.
	stopBeat   context.CancelFunc
	beating    sync.WaitGroup
	pairSecret string
	// The screen's direct check of the standby: when it was last asked, and
	// whether one is under way (replica_pair_check.go).
	lookedAtStandby time.Time
	looking         atomic.Bool
	// verifiedAt is when the place was last found to hold the replica up
	// to where it was sent; verifyMisses counts the times in a row it didn't.
	verifiedAt   time.Time
	verifyMisses int
	// compareAgain has the replica compared with its place anew (verifyPlace).
	compareAgain chan struct{}
	// databaseBehindSince is since when the databases' change waiting
	// longest waits, and waiting what of each waits (noteDatabaseBehind); a turn
	// reads them while the screen is told of its waiting
	// (replica_place_silent.go).
	behindMu            sync.Mutex
	databaseBehindSince time.Time
	waiting             map[*litestream.DB]replicaWaiting
	// wentOnce are the databases that were in the replica whole once.
	wentOnce map[string]bool
	// contents is what the replica says it is to hold (replica_contents.go).
	contents replicaContents
	// catching sends what waits once the place answers again (replica_session_catch_up.go).
	catching replicaCatchUp
}

// paused is whether the server takes no changes for this session.
func (session *replicationSession) paused() bool {
	return session.beatPaused.Load() || session.handoverPaused.Load()
}

// startSession takes or checks the place's replica and starts sending; heard
// is told of the place's answers.
func (runner *replicationRunner) startSession(ctx context.Context, stored storedScheduledBackup, heard *replicaPlaceHeard) (session *replicationSession, err error) {
	app := runner.app
	dataDir := app.DataDir()
	opened, err := openReplicaSessionPlace(ctx, app, stored)
	if err != nil {
		return nil, err
	}
	store := heard.over(opened.store)
	defer func() {
		if err != nil {
			opened.close()
		}
	}()
	secret, err := sealingBackupSecretOf(app, stored)
	if err != nil {
		return nil, err
	}
	var key *scheduledBackupKey
	if !secret.empty() {
		if err := store.MakeDir(scheduledBackupRootName); err != nil {
			return nil, err
		}
		if key, err = scheduledBackupKeyIn(store, scheduledBackupRootName, secret, true); err != nil {
			return nil, err
		}
	}
	keyID := ""
	if key != nil {
		keyID = key.id
	}
	holder, err := loadReplicaHolder(dataDir)
	if err != nil {
		return nil, err
	}
	destination, place, afresh := replicaDestination(app, stored), replicaPlace(stored), false
	owner, err := readReplicaOwner(store)
	if err != nil {
		return nil, err
	}
	switch {
	case owner != nil && owner.Holder == holder.Holder && owner.KeyID == keyID:
		// This server's replica, named by another place before (as a
		// folder mounted elsewhere): the database's working state starts
		// from the replica again rather than from the other place's.
		if holder.Claimed != place {
			if err := removeReplicaStates(dataDir); err != nil {
				return nil, err
			}
		}
		// Taken over moments ago: the server replaced reads the new owner
		// before this one writes; a clock set back never makes it wait
		// longer than that.
		if wait := min(replicaTakeOverWait-time.Since(time.UnixMilli(owner.Since)), replicaTakeOverWait); wait > 0 {
			waited := heard.excuse()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			waited()
		}
	case owner != nil && owner.Holder != holder.Holder:
		if holder.Claimed == place {
			return nil, errReplicaMoved{origin: owner.Origin}
		}
		return nil, errReplicaOwnedElsewhere
	case owner == nil && holder.Claimed == place:
		return nil, errReplicaMissing
	default:
		// A replica of its own sealed another way, or none: it starts
		// afresh here.
		afresh = true
		// What a place that went for a moment didn't show isn't cleared.
		if again, err := readReplicaOwner(store); err != nil {
			return nil, err
		} else if owner == nil && again != nil {
			return nil, errReplicaMissing
		}
		if err := resetReplica(app, store); err != nil {
			return nil, err
		}
		// Naming the servers it went on as, for one that takes it over in
		// turn (replica_takeover_lineage.go).
		if err := writeReplicaOwner(store, replicaOwner{Holder: holder.Holder, Origin: configuredPublicOrigin(),
			KeyID: keyID, Since: time.Now().UnixMilli(), Succeeds: holder.Succeeds}); err != nil {
			return nil, err
		}
		// Two servers given the same empty place at once both write their
		// claim, and the later one holds it: the other steps back as from a
		// place another server holds, rather than finding itself taken over
		// and stopping (2026-10-18: it told its people their data had moved
		// to the other server).
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(replicaClaimSettle):
		}
		claimed, err := readReplicaOwner(store)
		if err != nil {
			return nil, err
		}
		if claimed == nil || claimed.Holder != holder.Holder {
			return nil, errReplicaOwnedElsewhere
		}
	}
	// The mark as it is now: a connection code made while the claim settled
	// gave it a pair secret and join token this copy lacks.
	if holder, err = updateReplicaHolder(dataDir, func(holder *replicaHolder) error {
		holder.Compared = holder.comparedAsClaimed(place, afresh)
		holder.Claimed = place
		return nil
	}); err != nil {
		return nil, err
	}
	// Opening the database and the files to send may take a large server long:
	// the first changes don't wait for it (replica_start_hold.go).
	runner.ownerKnown()
	files, compared, err := openReplicaSessionFiles(ctx, app, store, key, holder.Compared, afresh, stored.Target != scheduledBackupTargetS3)
	if err != nil {
		return nil, err
	}
	files.comparing.goneThrough(compared.Folders)
	session = &replicationSession{runner: runner, destination: destination, holder: holder.Holder, store: store, key: key, heard: heard,
		files: files, ownerCheckedAt: time.Now(), pairSecret: holder.PairSecret, aside: holder.Aside, compareAgain: make(chan struct{}, 1)}
	session.client = &replicaStoreClient{store: store, root: scheduledBackupStoreJoin(replicaRoot(), replicaDatabaseName),
		key: key, spool: leafenTempDir(dataDir), guard: session.guard, mayGo: files.mayGo, kept: holder.Aside.kept(dataDatabaseFile, time.Now())}
	session.database = litestream.NewDB(filepath.Join(dataDir, dataDatabaseFile))
	replica := litestream.NewReplicaWithClient(session.database, session.client)
	session.database.Replica = replica
	// The store gives each file the server's log and the close's wait (replica_store.go).
	quiet := replicaLogger(app)
	databases := append([]*litestream.DB{session.database}, session.serviceDatabases(dataDir)...)
	said, err := readReplicaContents(store)
	if err != nil {
		return nil, err
	}
	session.wentOnce = map[string]bool{}
	if said != nil && said.Holder == holder.Holder {
		session.contents.Files = said.Files
		for _, name := range said.Went {
			session.wentOnce[name] = true
		}
	}
	if err := errors.Join(session.noteDatabasesGone(ctx, databases, said), session.sayContents()); err != nil {
		return nil, err
	}
	session.litestream = newReplicaStore(databases, quiet)
	// From here the place outlives the runner, for the close's last sends.
	if !opened.outlive(ctx) {
		return nil, ctx.Err()
	}
	session.ending = opened.ending
	opening := heard.excuse() // This server's own work, not the place's.
	err = session.litestream.Open(ctx)
	opening()
	if err != nil {
		return nil, fmt.Errorf("starting the database replica: %w", err)
	}
	// Litestream reads the log from here on: the checkpoints go on (replica_log_kept.go).
	releaseReplicaLog(app, true)
	beatCtx, stopBeat := context.WithCancel(context.Background())
	session.stopBeat = stopBeat
	session.beating.Add(1)
	go session.beatLoop(beatCtx)
	files.guard, files.databases = session.guard, session.compareDatabases
	filesCtx, stopFiles := context.WithCancel(context.Background())
	session.stopFiles = stopFiles
	runner.sending.Store(&files.sending)
	session.filing.Go(func() { files.run(filesCtx) })
	session.filing.Go(func() { session.compare(filesCtx, compared) })
	session.filing.Go(func() { session.takeLeftBehind(filesCtx) })
	return session, nil
}

// beatLoop raises the beat on its own clock, apart from the files' sending,
// which may take long: in the same loop, a long file held the beat back for
// ten times as long as it took, long enough for the standby to take over a
// primary that was there (2026-10-18).
func (session *replicationSession) beatLoop(ctx context.Context) {
	defer session.beating.Done()
	ticker := time.NewTicker(replicaBeatEvery / 2)
	defer ticker.Stop()
	for {
		// A defect in one beat is logged; the beat goes on (panic_guard.go).
		runGuarded(session.runner.app, "replica beat", func() { session.beatOnce(ctx, time.Now()) })
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// beatOnce beats while the replica is this server's; a primary whose beat
// is late asks its standby directly (replica_pair_check.go).
func (session *replicationSession) beatOnce(ctx context.Context, now time.Time) {
	lease := &session.runner.lease
	beat := session.placeBeat(ctx, now)
	err, paused := beat.err, beat.paused
	if paired := lease.pairedNow(); err == nil {
		session.notePaired(paired)
	}
	// Asked even when the place can't be read — the place failing alone
	// mustn't stop the primary — but not once another server holds the
	// replica.
	var moved errReplicaMoved
	if err == nil && lease.pairedNow() && replicaPairRecheckDue(session.runner.directCheck(), session.lookedAtStandby, now) {
		// Once paired, the screen says whether the pair reach each other,
		// and follows once they do.
		session.lookedAtStandby = now
		session.lookAtStandby(ctx)
	}
	if !errors.As(err, &moved) && lease.beatLate(now) {
		if session.askStandby(ctx) {
			lease.hear(time.Now())
		}
		paused = lease.settle(time.Now())
	}
	session.beatPaused.Store(paused)
	session.runner.notePause(session)
}

// resetReplica clears a place's replica and what this server kept of one,
// so the next start sends everything.
func resetReplica(app core.App, store scheduledBackupStore) error {
	for _, part := range []string{replicaDatabaseName, replicaFilesName, replicaServicesName} {
		if err := store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), part)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := removeReplicaStates(app.DataDir()); err != nil {
		return err
	}
	if err := ensureReplicaFileTable(app); err != nil {
		return err
	}
	_, err := app.AuxDB().NewQuery(`DELETE FROM {{leafen_replica_files}}`).Execute()
	return err
}

// guard tells, before a write, whether the replica is still this server's:
// read again once the last read is a few seconds old.
func (session *replicationSession) guard(context.Context) error {
	session.mu.Lock()
	defer session.mu.Unlock()
	if session.movedErr != nil {
		return session.movedErr
	}
	if sinceBoth(session.ownerCheckedAt, time.Now()) < replicaOwnerCheckEvery {
		// Between reads, the owner file is at least still there: a place
		// that went empty (an unmounted share) takes no write.
		if _, err := session.store.Stat(scheduledBackupStoreJoin(replicaRoot(), replicaOwnerName)); errors.Is(err, fs.ErrNotExist) {
			session.ownerCheckedAt = time.Time{}
			return errReplicaMissing
		} else if err != nil {
			return err
		}
		return nil
	}
	owner, err := readReplicaOwner(session.store)
	if err != nil {
		return err
	}
	session.ownerCheckedAt = time.Now()
	switch {
	case owner == nil:
		// Checked again at the next write, not kept: a place that comes
		// back as it was goes on.
		session.ownerCheckedAt = time.Time{}
		return errReplicaMissing
	case owner.Holder != session.holder:
		moved := errReplicaMoved{origin: owner.Origin}
		session.movedErr = moved
		select {
		case session.runner.moved <- moved:
		default:
		}
	default:
		session.runner.lease.ownerRead(session.ownerCheckedAt)
	}
	return session.movedErr
}

// tick is the session's turn: whether the replica is still this server's
// and its place still holds it, what waits there for a place that came
// back, how its files' sending goes, and a standby that asks to take over.
// The beat (beatLoop) and the files go by themselves, so nothing here waits
// for a file on its way.
func (session *replicationSession) tick(ctx context.Context) error {
	if err := session.guard(ctx); err != nil {
		return err
	}
	if err := errors.Join(session.addServices(), session.sayContents()); err != nil {
		return err
	}
	session.catchUp(ctx, time.Now())
	if sinceBoth(session.verifiedAt, time.Now()) >= replicaVerifyEvery {
		session.verifiedAt = time.Now()
		if err := session.verifyPlace(ctx); err != nil {
			return err
		}
	}
	// A standby is answered whatever keeps a file from going.
	return errors.Join(session.files.sending.state(time.Now()).err, session.handOverIfAsked(ctx, time.Now()))
}

// handOverIfAsked answers a standby that asks to take over while this
// server still answers: no more changes, everything sent, and up to which
// transaction the replica holds them, of the documents' database and of
// each service's file.
func (session *replicationSession) handOverIfAsked(ctx context.Context, now time.Time) error {
	if session.handingOver.IsZero() && now.Sub(session.askedAt) < replicaBeatEvery {
		return nil
	}
	session.askedAt = now
	asked := replicaHandover{}
	present, err := readReplicaJSON(session.store, replicaHandoverName, &asked)
	if err != nil {
		return err
	}
	standby, _, _ := session.runner.lease.snapshot(now)
	switch {
	case session.handedOver && now.Sub(session.handingOver) <= 2*replicaHandoverWait:
		// Handed over: the standby takes the replica; this server waits for
		// its owner read to say so, taking nothing meanwhile.
		session.handoverPaused.Store(true)
		return nil
	case !present || standby == nil || asked.Holder != standby.Holder:
		session.handingOver, session.handedOver = time.Time{}, false
		session.handoverPaused.Store(false)
		return nil
	}
	if session.handingOver.IsZero() {
		session.handingOver = now
		session.runner.app.Logger().Warn("replica: the standby asks to take over; taking no more changes")
	}
	if now.Sub(session.handingOver) > 2*replicaHandoverWait {
		// The standby that asked never took over: go on, and leave no
		// answer behind for a later asking.
		session.handingOver, session.handedOver = time.Time{}, false
		session.handoverPaused.Store(false)
		_ = session.store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), replicaHandoverName))
		_ = session.store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), replicaHandoverReadyName))
		return nil
	}
	session.handoverPaused.Store(true)
	// Requests that began before the pause finish first; then the
	// database's last changes and the files go out at once, and only once
	// every file of then is there is the answer ready, but built-in apps',
	// which the standby puts back itself: until then each turn looks again.
	paused := session.handingOver.Add(time.Second)
	if now.Before(paused) {
		return nil
	}
	if err := errors.Join(session.database.SyncAndWait(ctx), session.syncServices(ctx)); err != nil {
		return err
	}
	if session.files.sending.state(now).handedAt.Before(paused) {
		session.files.sending.lookSoon()
		return nil
	}
	if session.behind() {
		return nil
	}
	position, err := session.database.Pos()
	if err != nil {
		return err
	}
	services, err := session.servicePositions()
	if err != nil {
		return err
	}
	if err := writeReplicaJSON(session.store, replicaHandoverReadyName, replicaHandoverReady{Holder: session.holder, TXID: uint64(position.TXID),
		Services: services, Nonce: asked.Nonce}); err != nil {
		return err
	}
	session.handedOver = true
	return nil
}

// notePaired keeps, in this server's mark, whether a standby follows it.
func (session *replicationSession) notePaired(paired bool) {
	_, _ = updateReplicaHolder(session.runner.app.DataDir(), func(holder *replicaHolder) error {
		holder.Paired = paired
		return nil
	})
}
