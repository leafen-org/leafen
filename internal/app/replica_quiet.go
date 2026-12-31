package app

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/superfly/ltx"

	"leafen.org/leafen/internal/datafiles"
)

// What a pair asks its place while nobody writes. Many places count every
// request, and some take money for a listing or a write: a pair nobody used
// asked its place fifty thousand times an hour, nearly all of it for what it had
// been told a second before. What keeps the two apart goes on as it did, every
// two seconds: the primary's beat, the standby's reading of it, and the
// primary's reading of the standby's. Each beat says what else there is, so the
// other looks for itself only where it does: the primary's, up to where each
// database is in the replica (Sent), the last piece of the file list (Listed),
// and which standby it reckons with (Standby); the standby's, that it asks to
// take over (Asks).
//
// A beat is only believed while it goes on, and never by a takeover: a standby
// whose primary's beat is late, or that takes over, lists each database for
// itself, and so follows to the end of what is there. It looks for itself once a
// minute besides. A server of an earlier version says none of it, and is asked
// about as often as it was.

const (
	// replicaTellsFor is how long what a primary's beat says is believed: as
	// long as one that can't beat goes on taking changes.
	replicaTellsFor = replicaPauseAfter
	// replicaChangingFor is how long after a change a standby goes on looking
	// for the next each second, as they come while someone writes.
	replicaChangingFor = 10 * time.Second
	// standbyLooksAnyway is how often a standby lists what the beat says has
	// nothing new all the same.
	standbyLooksAnyway = time.Minute
	// A standby that its primary's beat names beats this often with nothing new
	// to say — a primary's screen says that it is silent after 15 seconds — and
	// reads this often whether the place let it go.
	standbyQuietBeatEvery = 10 * time.Second
	standbyToldEvery      = 10 * time.Second
	// standbyOwnerEvery is how often a standby reads whose the replica is while
	// its owner beats.
	standbyOwnerEvery = 30 * time.Second
	// replicaProbeEvery is how often a primary with a standby looks for another
	// that joins, well within the time that one waits for (replica_pair_check.go);
	// at each beat for replicaJoiningFor after one did, or a code was made.
	replicaProbeEvery = 6 * time.Second
	replicaJoiningFor = 10 * time.Minute
)

// replicaBeatSays is what a primary's beat says besides that it goes on.
type replicaBeatSays struct {
	joinToken string
	reach     []string
	waiting   replicaFilesLeft
	behind    map[string]uint64
	histories []dataHistory
	sent      map[string]uint64
	listed    string
}

// sentUpTo is the last transaction of each database that is in the replica.
func (session *replicationSession) sentUpTo() map[string]uint64 {
	sent := map[string]uint64{}
	for _, database := range session.databases() {
		last := uint64(database.Replica.Pos().TXID)
		if client, ok := database.Replica.Client.(*replicaStoreClient); ok {
			// Litestream says so a moment after the file is there.
			last = max(last, client.last.Load())
		}
		if last > 0 {
			sent[filepath.Base(database.Path())] = last
		}
	}
	return sent
}

// wentThere keeps a file of changes that is there, and has the beat say it.
func (client *replicaStoreClient) wentThere(level int, maxTXID ltx.TXID) {
	if level > 0 {
		return
	}
	client.last.Store(uint64(maxTXID))
	select {
	case client.changed <- struct{}{}:
	default:
	}
}

// saysAtOnce is a change of a database that went to the replica after none of
// that one for a while, whatever goes on in the others: the standby may learn
// of it from the beat alone, so that one goes out at once.
func (lease *primaryLease) saysAtOnce(sent map[string]uint64, now time.Time) bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.standby == nil {
		return false
	}
	for name, last := range sent {
		if last != lease.sent[name] && sinceBoth(lease.sentAt[name], now) >= replicaChangingFor/2 {
			return true
		}
	}
	return false
}

// says keeps what a beat says. The lease's lock is held.
func (lease *primaryLease) says(sent map[string]uint64, now time.Time) {
	if lease.sentAt == nil {
		lease.sentAt = map[string]time.Time{}
	}
	for name, last := range sent {
		if last != lease.sent[name] {
			lease.sentAt[name] = now
		}
	}
	lease.sent = sent
}

// readsProbe is whether this beat looks for a standby that joins: each does
// where there is none and a connection code was made.
func (lease *primaryLease) readsProbe(joinToken string, now time.Time) bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if joinToken != lease.joinToken {
		lease.joinToken, lease.joiningAt = joinToken, now
	}
	reads := lease.standby == nil && joinToken != "" || sinceBoth(lease.joiningAt, now) < replicaJoiningFor ||
		sinceBoth(lease.probeReadAt, now) >= replicaProbeEvery
	if reads {
		lease.probeReadAt = now
	}
	return reads
}

// asked is whether the standby asks to take over, or is of a version whose beat
// doesn't say.
func (standby *replicaStandbyBeat) asked() bool {
	return standby != nil && (standby.Asks || !standby.Tells)
}

// standbyTellings is what the primary's last beat said is in the replica, for
// those that follow it beside the standby's turns.
type standbyTellings struct {
	mu   sync.Mutex
	sent map[string]uint64
	at   time.Time
	// over is a takeover's: from then on each looks for itself.
	over bool
}

func (tellings *standbyTellings) note(sent map[string]uint64, at time.Time) {
	tellings.mu.Lock()
	defer tellings.mu.Unlock()
	tellings.sent, tellings.at = sent, at
}

func (tellings *standbyTellings) end() {
	tellings.mu.Lock()
	defer tellings.mu.Unlock()
	tellings.over = true
}

// endsAt is whether the primary says a database ends at a transaction there.
func (tellings *standbyTellings) endsAt(name string, at ltx.TXID, now time.Time) bool {
	tellings.mu.Lock()
	defer tellings.mu.Unlock()
	return !tellings.over && sinceBoth(tellings.at, now) < replicaTellsFor && tellings.sent[name] == uint64(at)
}

// followedQuiet is a database that is asked for only where there is something new.
type followedQuiet struct {
	name     string
	tellings *standbyTellings
	// at is the transaction nothing came after as it was listed, at listed, and
	// moved when something last did.
	at            ltx.TXID
	listed, moved time.Time
}

// nothingAfter is whether nothing comes after a transaction, without asking.
func (quiet *followedQuiet) nothingAfter(at ltx.TXID, now time.Time) bool {
	return at == quiet.at && sinceBoth(quiet.listed, now) < standbyLooksAnyway && sinceBoth(quiet.moved, now) >= replicaChangingFor &&
		quiet.tellings.endsAt(quiet.name, at, now)
}

// LTXFiles lists a level's files from seek on. A follow asks each second for
// the smallest from the last one it has: where nothing comes after that one,
// it is all there is, unasked.
func (followed *followedReplica) LTXFiles(ctx context.Context, level int, seek ltx.TXID, useMetadata bool) (ltx.FileIterator, error) {
	now, quiet := time.Now(), followed.quiet
	if quiet == nil || level > 0 || seek == 0 {
		return followed.replicaStoreClient.LTXFiles(ctx, level, seek, useMetadata)
	}
	if quiet.nothingAfter(seek, now) {
		return ltx.NewFileInfoSliceIterator([]*ltx.FileInfo{{Level: level, MinTXID: seek, MaxTXID: seek}}), nil
	}
	listed, err := followed.replicaStoreClient.LTXFiles(ctx, level, seek, useMetadata)
	if err != nil {
		return nil, err
	}
	files, err := ltx.SliceFileIterator(listed)
	if err != nil {
		return nil, err
	}
	quiet.at, quiet.listed = seek, now
	for _, file := range files {
		if file.MaxTXID > seek {
			quiet.at, quiet.moved = 0, now
		}
	}
	return ltx.NewFileInfoSliceIterator(files), nil
}

// told is whether what the primary's last beat said is believed now.
func (session *standbySession) told(now time.Time) bool {
	return session.primary.Sent != nil && session.watch.still(now) < replicaTellsFor
}

// reckoned is whether that beat reckons with this standby.
func (session *standbySession) reckoned(now time.Time) bool {
	return session.told(now) && session.pairing.Pairing != "" && session.primary.Standby == session.pairing
}

// stillStandby answers errStandbyDismissed where this server isn't the place's
// standby any more. One that its primary's beat names reads it less often: with
// it let go, or another beating in its place, the beat names it no more.
func (session *standbySession) stillStandby(now time.Time) error {
	reckoned := session.reckoned(now)
	if reckoned && now.Sub(session.lastTold) < standbyToldEvery {
		return nil
	}
	session.lastTold = now
	if err := standbyGone(session.store, session.pairing); err != nil || reckoned {
		return err
	}
	return session.replacedByEarlier(now)
}

// beatIfDue raises the standby's beat; one that its primary's beat names, with
// nothing new to say, does less often.
func (session *standbySession) beatIfDue(followed uint64, now time.Time) error {
	coming := session.receiving.coming.left(now)
	if session.reckoned(now) && followed == session.beatFollowed && coming.Files == 0 && now.Sub(session.beatWrote) < standbyQuietBeatEvery {
		return nil
	}
	return session.beatNow(followed, false, now)
}

func (session *standbySession) beatNow(followed uint64, asks bool, now time.Time) error {
	session.beat++
	if err := writeReplicaJSON(session.store, replicaStandbyName, replicaStandbyBeat{Holder: session.holder, Pairing: session.pairing.Pairing, Beat: session.beat,
		Version: ReleaseVersion(), Origin: configuredPublicOrigin(), Reach: pairReach(session.runner.app), Followed: followed, PairedAt: now.UnixMilli(),
		Tells: true, Asks: asks}); err != nil {
		return err
	}
	session.beatFollowed, session.beatWrote = followed, now
	session.noteBeaten()
	return nil
}

// ownerNow is whose the replica is, read again where that server's beat isn't
// the one there, is late, or a while went by.
func (session *standbySession) ownerNow(lease replicaLease, now time.Time) (*replicaOwner, error) {
	if owner := session.owner; owner != nil && lease.Sent != nil && lease.Holder == owner.Holder &&
		session.watch.still(now) < replicaTellsFor && now.Sub(session.ownerRead) < standbyOwnerEvery {
		return owner, nil
	}
	owner, err := readReplicaOwner(session.store)
	if err == nil {
		session.owner, session.ownerRead = owner, now
	}
	return owner, err
}

// followNewServices follows the services' files the replica holds that aren't
// followed yet, looked for where the primary's beat names one, and now and then.
func (session *standbySession) followNewServices(ctx context.Context, now time.Time) {
	looks := !session.told(now) || now.Sub(session.servicesLooked) >= standbyLooksAnyway
	for name := range session.primary.Sent {
		looks = looks || datafiles.ServiceName(name) && !session.followsService(name)
	}
	if looks {
		session.servicesLooked = now
		_ = session.followServices(ctx, session.runner.app)
	}
}

// listAsSaid is whether every file came that the list names, and its last piece
// is the one the primary's beat does. A receiving under way alone has the list.
func (session *standbySession) listAsSaid() bool {
	pieces := session.listed.pieces
	return session.listed.brought && len(pieces) > 0 && pieces[len(pieces)-1].name == session.primary.Listed
}

// filesDue is whether this turn looks for files: now and then, and soon after
// the beat names a new piece of the list, though with a turn between for a
// takeover that waits for the files to come (filesReceived).
func (session *standbySession) filesDue(now time.Time) bool {
	since := now.Sub(session.lastFiles)
	return since >= standbyFilesEvery ||
		since >= standbyWatchEvery && session.told(now) && session.receiving.ended == nil && session.listed.brought && !session.listAsSaid()
}

// receiveNewFiles is receiveFiles where the list may say something new.
func (session *standbySession) receiveNewFiles(now time.Time) error {
	if session.receiving.ended != nil {
		return nil
	}
	if session.told(now) && now.Sub(session.listLooked) < standbyLooksAnyway && session.receiving.whole && session.listAsSaid() &&
		(session.namedLooked || !session.askNamed.Load()) {
		return nil
	}
	session.listLooked = now
	return session.receiveFiles()
}
