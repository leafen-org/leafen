package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// A replica older than what its standby has of it: its place was put back to
// an earlier moment, or lost its last pieces, as the primary went. The
// standby's copy is the newest there is then. Following from such a place
// began with letting that copy go, and its files went as an earlier list
// didn't name them; the standby took over with the older data, no word said.
//
// So a copy newer than the replica stays as it is, the files its databases
// name with it. Where the primary still runs it sends on, and the following
// goes on by itself. Where it doesn't, the standby doesn't take over by
// itself: its screen says how far either goes, and an administrator chooses
// which this server goes on with. Whatever is read anew comes beside the copy
// first, and the copy it takes the place of is kept standbyCopyKept.

const (
	standbyKeptFolderName = ".leafen-standby-kept"
	standbyCopyKept       = replicaAsideKept
	// standbyOlderAsked is how often a place found older is asked again.
	standbyOlderAsked = 10 * time.Second
	// standbyListedName keeps the last piece of the replica's file list the
	// files here were brought to.
	standbyListedName = "listed.json"
	// standbyAnewRoom is what stays free beside a copy read anew.
	standbyAnewRoom = 256 << 20

	takeoverFromHere    = "here"
	takeoverFromReplica = "replica"
)

// errStandbyNoRoom is a disk without room for a second copy beside the first.
var errStandbyNoRoom = errors.New("this server's disk has no room to read the replica again beside the copy it has")

// errStandbyReadingAnew is a replica begun anew whose databases aren't here yet.
var errStandbyReadingAnew = errors.New("the primary started its replica over, and it is being read again")

// errStandbyFromReplica has the standby begin again, from the replica as chosen.
var errStandbyFromReplica = errors.New("going on from the replica, as chosen")

// standbyOlder is how far the copy here and the replica go, each to the time
// of its last change.
type standbyOlder struct{ here, replica time.Time }

func (older *standbyOlder) project() *administratorStandbyOlder {
	if older == nil {
		return nil
	}
	return &administratorStandbyOlder{HereAt: older.here.UTC().Format(time.RFC3339), ReplicaAt: older.replica.UTC().Format(time.RFC3339)}
}

// standbyCopyNewer answers how far the two go where a followed copy holds
// changes later than the replica's last, nil where the replica has them all.
// Transactions are numbered from one again in a replica begun anew, so a
// number the replica doesn't have yet says it only with the time: with later
// changes there it was begun anew, and no following leads there from the copy.
// A replica that holds nothing of it, as one its primary was about to send
// whole, leaves the copy the only one there is, which goes on as it stands.
func standbyCopyNewer(ctx context.Context, client *replicaStoreClient, path string) (older *standbyOlder, anew bool, err error) {
	here, txid := followedChangedAt(path), ltx.TXID(0)
	if here.IsZero() {
		return nil, false, nil
	}
	if read, err := litestream.ReadTXIDFile(path); err == nil {
		txid = read
	}
	last, err := replicaLastFile(ctx, client, txid)
	if err != nil {
		return nil, false, err
	} else if last != nil && txid > 0 && last.MaxTXID >= txid {
		return nil, false, nil
	}
	if last == nil {
		// A place that is away lists nothing either, its owner's mark gone too.
		if err := replicaWriteHeld(client.store, replicaRoot()); err != nil {
			return nil, false, err
		}
		return nil, false, nil
	}
	at, err := replicaFileChangedAt(ctx, client, last)
	if err != nil {
		return nil, false, err
	}
	if at.Before(here) {
		return &standbyOlder{here: here, replica: at}, false, nil
	}
	return nil, true, nil
}

// standbyCopyAge is whether the place was found older, and when it was asked.
type standbyCopyAge struct {
	// asking is had while the place is asked, mu only to read or keep the
	// answer: the screen doesn't wait for a place that is slow to answer.
	asking, mu sync.Mutex
	older      *standbyOlder
	asked      time.Time
	// noRoom are the databases waiting for room to be read beside their copy.
	noRoom map[string]bool
	// again tells a database's follower that its replica was begun anew.
	again sync.Map
}

// followAgain is what a database's follower hears that by.
func (age *standbyCopyAge) followAgain(name string) chan struct{} {
	again, _ := age.again.LoadOrStore(name, make(chan struct{}, 1))
	return again.(chan struct{})
}

func (age *standbyCopyAge) known() *standbyOlder {
	age.mu.Lock()
	defer age.mu.Unlock()
	return age.older
}

func (age *standbyCopyAge) keep(older *standbyOlder) {
	age.mu.Lock()
	defer age.mu.Unlock()
	age.older, age.asked = older, time.Now()
}

func (age *standbyCopyAge) waitsForRoom(name string, waits bool) {
	age.mu.Lock()
	defer age.mu.Unlock()
	if age.noRoom == nil {
		age.noRoom = map[string]bool{}
	}
	age.noRoom[name] = waits
}

// waitingForRoom is whether any does.
func (age *standbyCopyAge) waitingForRoom() bool {
	age.mu.Lock()
	defer age.mu.Unlock()
	for _, waits := range age.noRoom {
		if waits {
			return true
		}
	}
	return false
}

// placeOlder asks whether the replica in store is older than any database
// followed of it, one found so lately not again. One begun anew is
// errStandbyReadingAnew, until its follower has read it.
func (session *standbySession) placeOlder(ctx context.Context, store scheduledBackupStore) (*standbyOlder, error) {
	age := &session.age
	age.asking.Lock()
	defer age.asking.Unlock()
	before := age.known()
	if before != nil && time.Since(age.asked) < standbyOlderAsked {
		return before, nil
	}
	older, reading := (*standbyOlder)(nil), false
	for _, name := range session.copiesHere() {
		client := serviceReplicaClient(store, session.key, name)
		if name == dataDatabaseFile {
			client.root = scheduledBackupStoreJoin(replicaRoot(), replicaDatabaseName)
		}
		one, anew, err := standbyCopyNewer(ctx, client, filepath.Join(session.folder, name))
		if err != nil {
			return nil, err
		}
		if anew {
			reading = true
			select {
			case age.followAgain(name) <- struct{}{}:
			default:
			}
		}
		if one == nil {
			continue
		}
		if older == nil {
			older = &standbyOlder{}
		}
		older.here, older.replica = later(older.here, one.here), later(older.replica, one.replica)
	}
	if older != nil && before == nil {
		session.runner.app.Logger().Warn("standby: the replica is older than this server's copy of it; keeping the copy, and not taking over by itself",
			"here", older.here, "replica", older.replica)
	}
	age.keep(older)
	if older == nil && reading {
		return nil, errStandbyReadingAnew
	}
	return older, nil
}

func later(one, other time.Time) time.Time {
	if other.After(one) {
		return other
	}
	return one
}

// copiesHere is the databases followed whole once, by their files' names: one
// of a service the replica holds nothing of now is among them.
func (session *standbySession) copiesHere() []string {
	found, _ := filepath.Glob(filepath.Join(session.folder, "*-txid"))
	names := []string{}
	for _, path := range found {
		if name := strings.TrimSuffix(filepath.Base(path), "-txid"); !strings.HasPrefix(name, followedAnew) {
			names = append(names, name)
		}
	}
	return names
}

// servicesToStage is the services' databases a takeover goes on with: those
// followed, and those the replica holds nothing of now that are here; on the
// replica chosen over the copies, these are put by with the rest of them.
func (session *standbySession) servicesToStage() ([]string, error) {
	services := session.followedServices()
	for _, name := range session.copiesHere() {
		if name == dataDatabaseFile || slices.Contains(services, name) {
			continue
		}
		if !session.fromReplica {
			services = append(services, name)
		} else if err := keepStandbyCopy(session.runner.app, filepath.Join(session.folder, name)); err != nil {
			return nil, err
		}
	}
	return services, nil
}

// readyToTakeOver is whether a takeover asked for, or due by itself, may begin:
// what is on its way is here, nothing lacks that nobody said to go without
// (replica_standby_lacks.go), and the replica isn't older than the copy here,
// which is looked at last.
func (runner *replicationRunner) readyToTakeOver(ctx context.Context, session *standbySession, due bool) (bool, error) {
	status := runner.standbyStatus()
	ready := session.takesOver() || session.takesOverWithout() && (session.owned || status.TakeoverAsked && status.TakeoverWithout)
	if session.owned || !due && !status.TakeoverAsked {
		return ready, nil
	}
	if status.TakeoverFrom == takeoverFromReplica && !session.fromReplica && session.age.known() != nil {
		return false, errStandbyFromReplica
	}
	if !ready {
		runner.tellHeldBack(session, due)
		return false, nil
	}
	older, err := session.placeOlder(ctx, session.store)
	if errors.Is(err, errStandbyReadingAnew) {
		return false, nil
	}
	ready = err == nil && (older == nil || status.TakeoverFrom == takeoverFromHere)
	runner.tellHeldBack(session, due && err == nil && !ready)
	return ready, err
}

// bringNamed has the files here be those the databases here name, on a replica
// older than they are: its list lets none go, and what isn't here is looked for
// by its contents. Done once, it is done again only a while on.
func (session *standbySession) bringNamed(store scheduledBackupStore, coming *standbyComing) error {
	if session.named.at.IsZero() || time.Since(session.named.at) >= standbyDatabasesAsked {
		bringing := &standbyBringing{session: session, store: store, coming: coming, gap: true, lacking: &replicaLacks{}}
		err := bringing.askRecords(session.ctx, &replicaFilesListed{dataDir: session.runner.app.DataDir()})
		if err = errors.Join(err, bringing.bring()); err != nil {
			return err
		}
		session.named.at, session.named.lacked = time.Now(), bringing.lacked(session.ctx)
	}
	return session.named.lacked
}

// standbyNamed is how the last look at the files the databases here name ended.
type standbyNamed struct {
	at     time.Time
	lacked error
}

// standbyListed is the last piece of the file list the files were brought to.
type standbyListed struct {
	Number int64 `json:"number"`
}

// listWentBack is whether the replica's file list ends before one the files
// here were brought to: its last pieces are gone, with the names in them.
func (session *standbySession) listWentBack(pieces []replicaFilePieceName) bool {
	listed := standbyListed{}
	return readRestoreFile(filepath.Join(session.folder, standbyListedName), &listed) == nil && lastFilePiece(pieces) < listed.Number
}

func (session *standbySession) noteListed(pieces []replicaFilePieceName) error {
	if number := lastFilePiece(pieces); number >= 0 && !session.listWentBack(pieces) {
		return writeRestoreFile(session.folder, standbyListedName, standbyListed{Number: number})
	}
	return nil
}

func lastFilePiece(pieces []replicaFilePieceName) int64 {
	last := int64(-1)
	for _, piece := range pieces {
		last = max(last, piece.number)
	}
	return last
}

func standbyKeptFolder(app core.App) string {
	return filepath.Join(dataDiskWorkFolder(app.DataDir()), standbyKeptFolderName)
}

// keepStandbyCopy puts a followed database by, with what is beside it.
func keepStandbyCopy(app core.App, path string) error {
	kept := filepath.Join(standbyKeptFolder(app), strconv.FormatInt(time.Now().UnixMilli(), 10))
	if err := os.MkdirAll(kept, 0o700); err != nil {
		return err
	}
	for _, suffix := range followedCopySuffixes {
		if err := os.Rename(path+suffix, filepath.Join(kept, filepath.Base(path)+suffix)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	app.Logger().Warn("standby: goes on from the replica's database; the copy from before is kept for a while", "database", filepath.Base(path), "kept", kept)
	return nil
}

// keepDismissedCopy puts by all that a standby followed where the replica that
// says it isn't one any more is older than that: the place was put back to
// before the two were paired. Its following has ended.
func (runner *replicationRunner) keepDismissedCopy(stored storedScheduledBackup) error {
	ctx, cancel := context.WithTimeout(context.Background(), standbyFinalWait)
	defer cancel()
	store, err := openScheduledBackupStore(ctx, runner.app, stored)
	if err != nil {
		return err
	}
	defer closeScheduledBackupStore(store)
	secret, err := scheduledBackupSecretOf(runner.app, stored)
	if err != nil {
		return err
	}
	source, err := readReplicaSource(store, secret)
	if err != nil || source.owner == nil || !source.readable {
		return err
	}
	session := &standbySession{runner: runner, key: source.key, folder: standbyFolder(runner.app)}
	if older, err := session.placeOlder(ctx, store); err != nil || older == nil {
		return err
	}
	standbyFolderTurn.Lock()
	defer standbyFolderTurn.Unlock()
	if err := os.MkdirAll(standbyKeptFolder(runner.app), 0o700); err != nil {
		return err
	}
	return os.Rename(session.folder, filepath.Join(standbyKeptFolder(runner.app), strconv.FormatInt(time.Now().UnixMilli(), 10)))
}

// forgetStandbyCopies lets go of the copies kept long enough.
func forgetStandbyCopies(app core.App, now time.Time) error {
	entries, err := os.ReadDir(standbyKeptFolder(app))
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	failures := []error{}
	for _, entry := range entries {
		if at, err := strconv.ParseInt(strings.TrimSpace(entry.Name()), 10, 64); err == nil && now.Sub(time.UnixMilli(at)) >= standbyCopyKept {
			failures = append(failures, os.RemoveAll(filepath.Join(standbyKeptFolder(app), entry.Name())))
		}
	}
	return errors.Join(failures...)
}
