package app

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"

	"leafen.org/leafen/internal/datafiles"
)

// How a takeover has the databases' last changes. A primary that runs is asked
// to hand over: it takes no more changes, sends what it has, and says up to
// where. A change of the last seconds is there in a moment, but one of hundreds
// of megabytes is put together for half a minute, goes for as long as the line
// takes, and is as long in coming here. The standby waited half a minute for
// each, and took over without it, saying nothing.
//
// So what the primary's beat says is on its way comes first, as files on their
// way to the standby do (databasesHere): the primary goes on taking changes
// meanwhile, and is asked once it has little left. One found to have more after
// all is let go on, and asked again. And what is in the replica is followed to
// its end, for as long as it comes.

// databasesBehind are the databases here that end before a change their
// primary, while it runs, says is on its way.
func (session *standbySession) databasesBehind() []string {
	if session.watch.still(time.Now()) >= replicaTakeOverAfter/2 {
		return nil
	}
	return session.endBefore(session.primary.Behind)
}

// endBefore are those of the databases that end here before a transaction, or
// aren't here at all; one named at the place that is no database's is none.
func (session *standbySession) endBefore(transactions map[string]uint64) []string {
	before := []string{}
	for name, txid := range transactions {
		if name != dataDatabaseFile && !datafiles.ServiceName(name) {
			continue
		}
		if followed, err := litestream.ReadTXIDFile(filepath.Join(session.folder, name)); err != nil || uint64(followed) < txid {
			before = append(before, name)
		}
	}
	slices.Sort(before)
	return before
}

// errHandoverUnsaid is a primary that ran as it was asked to hand over, and
// didn't say in time that all it took is in the replica.
var errHandoverUnsaid = errors.New("the primary didn't say all it took is in the replica")

// askHandover asks the primary to hand over and waits for its answer. One that
// doesn't come in time leaves the primary as it is, taking changes again: a
// takeover without it would lose, without a word, what the primary answered as
// kept a moment before. It is said to who asked for it (errHandoverUnsaid), who
// may ask again; where the primary has changes of a database that aren't here
// it is asked for still. A primary that stopped isn't asked at all (takeOver).
func (session *standbySession) askHandover(ctx context.Context) (replicaHandoverReady, error) {
	nonce, err := randomHex(16)
	if err != nil {
		return replicaHandoverReady{}, err
	}
	// An answer left from an earlier asking goes first: what comes after
	// answers this one, carrying its nonce, or none from a primary of a
	// version before nonces (a pair updates the standby first).
	if err := store404(session.store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), replicaHandoverReadyName))); err != nil {
		return replicaHandoverReady{}, err
	}
	if err := writeReplicaJSON(session.store, replicaHandoverName, replicaHandover{Holder: session.holder, Nonce: nonce}); err != nil {
		return replicaHandoverReady{}, err
	}
	// Its beat has the primary look there.
	if err := session.beatNow(session.followed, true, time.Now()); err != nil {
		return replicaHandoverReady{}, errors.Join(err, forgetHandover(session.store))
	}
	for asked := time.Now(); ; {
		// Let go while it asks, it takes nothing over.
		if err := session.stillPaired(); errors.Is(err, errStandbyDismissed) {
			return replicaHandoverReady{}, err
		}
		answer := replicaHandoverReady{}
		if present, err := readReplicaJSON(session.store, replicaHandoverReadyName, &answer); err == nil && present &&
			answer.Holder == session.primary.Holder && (answer.Nonce == nonce || answer.Nonce == "") {
			return answer, nil
		}
		lease := replicaLease{}
		if present, err := readReplicaJSON(session.store, replicaLeaseName, &lease); err == nil && present && lease.Holder == session.primary.Holder {
			session.primary = lease
			session.watch.see(lease.Holder, lease.Beat, time.Now())
		}
		// Files that wait come afterwards (replica_left_behind.go), and a
		// database's changes wouldn't: with no file waiting it is those a
		// primary that beats takes so long over, also one of an earlier
		// version, whose beat doesn't say.
		sending := session.endBefore(session.primary.Behind)
		busy := session.watch.still(time.Now()) < replicaPauseAfter && (len(sending) > 0 || session.primary.Waiting.Files == 0)
		if waited := time.Since(asked); waited >= 2*replicaHandoverWait || waited >= replicaHandoverWait && !busy {
			// Gone on with knowingly without what the replica lacks, or already
			// this server's, it is taken over as it stands.
			if session.lacks != nil || session.owned {
				return replicaHandoverReady{}, nil
			}
			if len(sending) == 0 {
				session.runner.app.Logger().Warn("standby: the primary didn't say all it took is here; it goes on, and isn't taken over")
				return replicaHandoverReady{}, errors.Join(errHandoverUnsaid, forgetHandover(session.store))
			}
			session.runner.app.Logger().Warn("standby: the primary still sends changes; it goes on, and is taken over once they are here", "databases", sending)
			session.runner.askTakeover(false, "")
			return replicaHandoverReady{}, errors.Join(errReplicaStaysBehind, forgetHandover(session.store))
		}
		select {
		case <-ctx.Done():
			return replicaHandoverReady{}, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// standbyFollowStuck is how long a takeover waits for a database's last changes
// with nothing of it coming: the disk is given its time with a large one.
const standbyFollowStuck = 5 * time.Minute

// followToLast follows the databases on, once the replica is this server's, to
// where the primary handed them over at; or, from one that didn't answer, to
// what is in the replica once it has had the time to read the new owner. One
// that doesn't get there, for a gap in the replica or as nothing more of it
// comes, ends where it is, and is said to: neither server takes changes
// meanwhile.
func (session *standbySession) followToLast(ctx context.Context, ready replicaHandoverReady) error {
	app := session.runner.app
	last := map[string]uint64{dataDatabaseFile: ready.TXID}
	for name, txid := range ready.Services {
		last[name] = txid
	}
	if ready.TXID == 0 {
		if !waited(ctx, standbyFinalWait) {
			return ctx.Err()
		}
		// One first used as its primary stopped is there, and neither a beat nor
		// a look since may have told of it (replica_quiet.go).
		if err := session.followServices(ctx, app); err != nil {
			return err
		}
		for _, name := range append(session.followedServices(), dataDatabaseFile) {
			_, txid, err := replicaLatestChange(ctx, session.databaseClient(name))
			if err != nil {
				return err
			}
			last[name] = uint64(txid)
		}
	}
	services := map[string]uint64{}
	for name, txid := range last {
		if name != dataDatabaseFile {
			services[name] = txid
		}
	}
	began, looked, gapped := time.Now(), time.Now(), 0
	here, moved := session.followedState(last), time.Now()
	for {
		arrived := session.servicesFollowedTo(ctx, app, services)
		if arrived && len(session.endBefore(last)) == 0 {
			return nil
		}
		if err := session.servicesStopped(); err != nil {
			return err
		}
		if session.age.waitingForRoom() {
			return errStandbyNoRoom
		}
		select {
		case err := <-session.done:
			session.done <- err
			return errors.Join(errors.New("following the replica stopped"), err)
		default:
		}
		if now := time.Now(); now.Sub(session.heard.silentSince(began, now)) >= replicaFailingAfter {
			return errReplicaPlaceSilent
		}
		if time.Since(looked) >= standbyFilesEvery {
			looked = time.Now()
			gaps, err := session.gapsBefore(ctx, last)
			if err != nil {
				return err
			}
			// Found twice: nothing was being put together as it was looked at.
			if gapped++; len(gaps) == 0 || len(gaps) < len(session.endBefore(last)) {
				gapped = 0
			}
			if gapped == 2 {
				session.lackGaps(gaps)
				return nil
			}
			if now := session.followedState(last); now != here {
				here, moved = now, time.Now()
			} else if time.Since(moved) >= standbyFollowStuck {
				session.lackGaps(session.endingHere(last))
				return nil
			}
		}
		if !waited(ctx, 250*time.Millisecond) {
			return ctx.Err()
		}
	}
}

// gapsBefore are those of the databases that end before a transaction which
// the replica doesn't lead to from there.
func (session *standbySession) gapsBefore(ctx context.Context, last map[string]uint64) ([]replicaReach, error) {
	gaps := []replicaReach{}
	for _, name := range session.endBefore(last) {
		reach, err := standbyDatabaseReach(ctx, session.databaseClient(name), filepath.Join(session.folder, name))
		if err != nil {
			return nil, err
		}
		if reach != nil {
			reach.name = name
			gaps = append(gaps, *reach)
		}
	}
	return gaps, nil
}

// followedState is another once anything of the databases came.
func (session *standbySession) followedState(last map[string]uint64) string {
	state := strconv.FormatInt(session.heard.came.Load(), 10)
	for _, name := range slices.Sorted(maps.Keys(last)) {
		if datafiles.ServiceName(name) || name == dataDatabaseFile {
			followed, _ := litestream.ReadTXIDFile(filepath.Join(session.folder, name)) // dropped read: one not here is none yet
			state += " " + followed.String()
		}
	}
	return state
}

// endingHere are the databases that end before a transaction, each where it does.
func (session *standbySession) endingHere(last map[string]uint64) []replicaReach {
	ending := []replicaReach{}
	for _, name := range session.endBefore(last) {
		ending = append(ending, replicaReach{name: name, at: followedChangedAt(filepath.Join(session.folder, name)), last: ltx.TXID(last[name])})
	}
	return ending
}

// lackGaps keeps databases that end before their last change among what is
// lacking.
func (session *standbySession) lackGaps(gaps []replicaReach) {
	files, databases := []replicaLackedFile{}, slices.Clone(session.lackedDatabases())
	if session.lacks != nil {
		files = session.lacks.files
	}
	for _, gap := range gaps {
		if !slices.ContainsFunc(databases, func(one replicaReach) bool { return one.name == gap.name }) {
			databases = append(databases, gap)
		}
	}
	session.noteLacks(files, databases)
}

// databaseClient reads a database's replica.
func (session *standbySession) databaseClient(name string) *replicaStoreClient {
	client := serviceReplicaClient(session.store, session.key, name)
	if name == dataDatabaseFile {
		client.root = scheduledBackupStoreJoin(replicaRoot(), replicaDatabaseName)
	}
	return client
}
