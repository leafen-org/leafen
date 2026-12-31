package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"

	"leafen.org/leafen/internal/datafiles"
)

// Each service's file goes into the continuous replica beside the
// documents' database, through the same Litestream store: its LTX files
// under "Leafen backups/replica/services/<file name>/", sealed as the
// database's. The documents' database leads — the handover's transaction,
// the place's check that it didn't go back, the replica's state on the
// screen are its — and a service's file goes along: sent as it changes, all
// of it before a handover is answered, restored and followed with it, and a
// standby taking over follows it up to where the handover's answer says
// before it stops.
//
// A file a service registers while the server runs (an app the platform
// installs keeps one) joins the sending session at its next turn, once the
// file is made (datafiles.Watch). A server reading the replica — a standby
// following it, a restore putting it together — takes each service's file
// the replica holds, the ones it registered itself first: the primary's
// apps keep files this server never registered.

const replicaServicesName = "services"

// replicaServiceRoot is a service's file's folder in the replica.
func replicaServiceRoot(name string) string {
	return scheduledBackupStoreJoin(replicaRoot(), replicaServicesName, name)
}

// serviceReplicaClient reads or writes a service's file's replica.
func serviceReplicaClient(store scheduledBackupStore, key *scheduledBackupKey, name string) *replicaStoreClient {
	return &replicaStoreClient{store: store, root: replicaServiceRoot(name), key: key}
}

// replicaServices are a sending session's services' files' replicas, and
// its watch of the files registered while it goes.
type replicaServices struct {
	// mu holds databases, which a turn adds to while the screen is told how
	// far they are.
	mu        sync.Mutex
	databases []*litestream.DB
	// stopWatch ends the watch (datafiles.Watch), nil until the session's
	// first turn; registered is a file registered since its last look.
	stopWatch  func()
	registered atomic.Bool
}

// serviceDatabases are the replicas of each service's file there is, for a
// session sending to its place; its store gives each the server's log and
// the close's wait (newReplicaStore).
func (session *replicationSession) serviceDatabases(dataDir string) []*litestream.DB {
	databases := []*litestream.DB{}
	for _, file := range datafiles.Services() {
		if database := session.serviceDatabase(dataDir, file); database != nil {
			databases = append(databases, database)
		}
	}
	session.services.add(databases...)
	return databases
}

func (services *replicaServices) add(databases ...*litestream.DB) {
	services.mu.Lock()
	defer services.mu.Unlock()
	services.databases = append(services.databases, databases...)
}

// sent are those the session sends.
func (services *replicaServices) sent() []*litestream.DB {
	services.mu.Lock()
	defer services.mu.Unlock()
	return slices.Clone(services.databases)
}

// serviceDatabase is the replica of a service's file, nil while the service
// hasn't made the file: Litestream has nothing to send of it yet, and its
// waiting would hold a handover's sending back. One halfway through its
// restore stays in the replica as it was (service_restored_halfway.go).
func (session *replicationSession) serviceDatabase(dataDir string, file datafiles.File) *litestream.DB {
	path := filepath.Join(dataDir, file.Name)
	if _, err := os.Stat(path); err != nil || serviceWaitsWhole(dataDir, file.Service) {
		return nil
	}
	client := serviceReplicaClient(session.store, session.key, file.Name)
	client.spool, client.guard, client.mayGo, client.changed = leafenTempDir(dataDir), session.guard, session.files.mayGo, session.changed
	client.kept = session.aside.kept(file.Name, time.Now())
	database := litestream.NewDB(path)
	database.DiskFree = replicaDiskFree
	database.Replica = litestream.NewReplicaWithClient(database, client)
	return database
}

// addServices sends, from now on, each service's file registered since the
// session started: the session watches the set from its first turn on, and
// looks at it then and after each registration, the runner woken for it. A
// file registered and not made yet is looked for again at each turn until
// it is there.
func (session *replicationSession) addServices() error {
	services := &session.services
	if services.stopWatch == nil {
		services.registered.Store(true)
		services.stopWatch = datafiles.Watch(func(datafiles.File) {
			services.registered.Store(true)
			session.runner.notify()
		})
	}
	if !services.registered.Swap(false) {
		return nil
	}
	dataDir := session.runner.app.DataDir()
	for _, file := range datafiles.Services() {
		if slices.ContainsFunc(services.sent(), func(database *litestream.DB) bool {
			return filepath.Base(database.Path()) == file.Name
		}) {
			continue
		}
		database := session.serviceDatabase(dataDir, file)
		if database == nil {
			services.registered.Store(true)
			continue
		}
		// The replica says it is to hold it before any of it goes.
		if err := session.sayContents(database); err != nil {
			services.registered.Store(true)
			return err
		}
		// The store gives it the session's logger and closing wait, as it
		// gave the files it started with (newReplicaStore), and starts
		// sending it.
		if err := session.litestream.RegisterDB(database); err != nil {
			services.registered.Store(true)
			return fmt.Errorf("starting the replica of %s: %w", file.Name, err)
		}
		services.add(database)
	}
	return nil
}

// stopWatchingServices ends the session's watch of the set, as it closes.
func (session *replicationSession) stopWatchingServices() {
	if session.services.stopWatch != nil {
		session.services.stopWatch()
	}
}

// servicePositions says up to which transaction each service's file is
// sent, by its name, for a handover's answer.
func (session *replicationSession) servicePositions() (map[string]uint64, error) {
	positions := map[string]uint64{}
	for _, database := range session.services.sent() {
		position, err := database.Pos()
		if err != nil {
			return nil, err
		}
		positions[filepath.Base(database.Path())] = uint64(position.TXID)
	}
	return positions, nil
}

// removeReplicaStates takes away the replica's working state of each file
// of the set, so the next session starts each from the replica again.
func removeReplicaStates(dataDir string) error {
	removals := []error{}
	for _, name := range datafiles.Names() {
		removals = append(removals, os.RemoveAll(filepath.Join(dataDir, datafiles.ReplicaState(name))))
	}
	return errors.Join(removals...)
}

// replicaServiceNames are the services' files a server reading a replica
// takes: those it registered itself first, then each the replica holds that
// it didn't, every name once. A name read from the place is taken only
// when it is a service's file's (datafiles.ServiceName) — never one leading
// out of the data folder, nor the documents' file or the log — so every
// path a server makes of the names here stays a service's file in it. The
// error is the replica's folder not read; the registered names come with
// it all the same.
func replicaServiceNames(store scheduledBackupStore) ([]string, error) {
	names := []string{}
	for _, file := range datafiles.Services() {
		names = append(names, file.Name)
	}
	there, err := replicaServicesThere(store)
	for _, name := range there {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, err
}

// replicaServicesThere are those the replica holds something of.
func replicaServicesThere(store scheduledBackupStore) ([]string, error) {
	entries, err := store.List(scheduledBackupStoreJoin(replicaRoot(), replicaServicesName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		if entry.Dir && datafiles.ServiceName(entry.Name) {
			names = append(names, entry.Name)
		}
	}
	return names, nil
}

// assembleReplicaServices writes the replica of each service's file it
// holds into target, each as of its last change, noting in app's log
// (readingReplica) and in lacks as of when, and what is lacking.
func assembleReplicaServices(ctx context.Context, app core.App, store scheduledBackupStore, key *scheduledBackupKey, target string,
	contents *replicaContents, lacks *replicaLacks) (int, int64, error) {
	files, bytes, there := 0, int64(0), map[string]bool{}
	names, err := replicaServiceNames(store)
	if err != nil {
		return 0, 0, err
	}
	for _, name := range names {
		client := serviceReplicaClient(store, key, name)
		if _, txid, err := replicaLatestChange(ctx, client); err != nil {
			return 0, 0, err
		} else if txid == 0 {
			continue
		}
		there[name] = true
		output := filepath.Join(target, name)
		reach, err := restoreReplicaDatabase(ctx, app, client, name, output)
		if err != nil {
			return 0, 0, err
		}
		if err := lacks.asOfRestored(ctx, client, name, contents, reach); err != nil {
			return 0, 0, err
		}
		files++
		if info, err := os.Stat(output); err == nil {
			bytes += info.Size()
		}
	}
	// What the replica was to hold and has nothing of (replica_contents.go).
	sentBy, err := replicaSentBy(store)
	if err != nil {
		return 0, 0, err
	}
	expected, unsaid, err := replicaExpects(ctx, contents, target, sentBy)
	if err != nil {
		return 0, 0, err
	}
	for _, name := range expected {
		if there[name] {
			continue
		}
		lacks.reaches(&replicaReach{name: name, unsaid: unsaid})
	}
	return files, bytes, nil
}

// replicaServiceFile is whether a path of a replica's file list is a
// service's file, or one kept beside it.
func replicaServiceFile(path string) bool {
	return serviceDataFileEntry(strings.SplitN(path, "/", 2)[0])
}

// standbyService is a standby following one service's file's replica.
type standbyService struct {
	name   string
	cancel context.CancelFunc
	done   chan error
}

// followServices starts following each service's file the replica holds
// that the standby doesn't follow yet: one the primary began sending after
// the standby paired — a service's file the primary registered while it
// ran, an app it installed — is followed from then on. One nobody used yet has
// nothing there, and nothing of it is asked for. It answers what couldn't be
// read: a turn reads that again at the next, and a takeover, after which
// nothing of it comes, doesn't go on without it.
func (session *standbySession) followServices(ctx context.Context, app core.App) error {
	names, err := replicaServicesThere(session.store)
	unread := []error{err}
	for _, name := range names {
		if session.followsService(name) {
			continue
		}
		client := serviceReplicaClient(session.store, session.key, name)
		if _, txid, err := replicaLatestChange(ctx, client); err != nil || txid == 0 {
			unread = append(unread, err)
			continue
		}
		followCtx, cancel := context.WithCancel(context.Background())
		follower := standbyService{name: name, cancel: cancel, done: make(chan error, 1)}
		session.services = append(session.services, follower)
		go func() {
			// A defect in following ends the follow with its error (panic_guard.go).
			follower.done <- guardedError(app, "standby service follow", func() error {
				return session.followReplicaDatabase(followCtx, app, client, name)
			})
		}()
	}
	return errors.Join(unread...)
}

// servicesFollowedTo says whether the standby has followed each service's
// file a primary handed it over with up to the transaction its answer says;
// one it doesn't follow yet it starts following. Each name is one the
// standby follows (followServices), never a path taken from the answer.
func (session *standbySession) servicesFollowedTo(ctx context.Context, app core.App, handed map[string]uint64) bool {
	reached, missing := true, false
	for name, txid := range handed {
		switch {
		case txid == 0:
		case !session.followsService(name):
			reached, missing = false, true
		default:
			if followed, err := litestream.ReadTXIDFile(filepath.Join(session.folder, name)); err != nil || uint64(followed) < txid {
				reached = false
			}
		}
	}
	if missing {
		_ = session.followServices(ctx, app)
	}
	return reached
}

func (session *standbySession) followsService(name string) bool {
	for _, follower := range session.services {
		if follower.name == name {
			return true
		}
	}
	return false
}

// servicesStopped is a service's follower that stopped by itself, nil while
// all follow.
func (session *standbySession) servicesStopped() error {
	for _, follower := range session.services {
		select {
		case err := <-follower.done:
			follower.done <- err
			if err == nil {
				err = errors.New("following a service's file stopped")
			}
			return err
		default:
		}
	}
	return nil
}

// stopServices stops following the services' files, and says why one had
// stopped before, if one had.
func (session *standbySession) stopServices() error {
	failures := []error{}
	for _, follower := range session.services {
		follower.cancel()
		if err := <-follower.done; err != nil && !errors.Is(err, context.Canceled) {
			failures = append(failures, err)
		}
	}
	session.services = nil
	return errors.Join(failures...)
}

// followedServices are the names of the services' files the standby
// follows.
func (session *standbySession) followedServices() []string {
	names := []string{}
	for _, follower := range session.services {
		names = append(names, follower.name)
	}
	return names
}

// stageServices moves the services' files the standby followed (by their
// names, from followedServices before it stopped), with what SQLite kept
// beside them, into the folder the next start switches in.
func (session *standbySession) stageServices(staged string, followed []string) error {
	for _, file := range followed {
		for _, name := range datafiles.Sidecars(file)[:3] {
			if err := os.Rename(filepath.Join(session.folder, name), filepath.Join(staged, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
