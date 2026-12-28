package app

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/benbjohnson/litestream"
)

// What going through a replica found (replica_files_compare.go), told to the
// server's administrators in their inbox: a replica an earlier version left
// without some of what it was to hold is made whole by itself, and nobody would
// have known that it hadn't been, or that a file neither it nor the server has
// won't come back. One found whole says nothing.

const (
	replicaRefilledActivityPrefix = "replica-refilled:"
	replicaLostActivityPrefix     = "replica-lost:"
	// replicaRefillLook is how often it is looked whether what was lacking went.
	replicaRefillLook = 5 * time.Second
)

// replicaCompareTally is what a going through found lacking.
type replicaCompareTally struct {
	mu        sync.Mutex
	files     int
	databases map[string]bool
}

func (tally *replicaCompareTally) addFiles(count int) {
	tally.mu.Lock()
	defer tally.mu.Unlock()
	tally.files += count
}

func (tally *replicaCompareTally) addDatabase(database *litestream.DB) {
	tally.mu.Lock()
	defer tally.mu.Unlock()
	if tally.databases == nil {
		tally.databases = map[string]bool{}
	}
	tally.databases[filepath.Base(database.Path())] = true
}

// lacked are the databases found lacking.
func (tally *replicaCompareTally) lacked() []string {
	tally.mu.Lock()
	defer tally.mu.Unlock()
	return slices.Collect(maps.Keys(tally.databases))
}

// take answers what was found since it was last taken.
func (tally *replicaCompareTally) take() (files, databases int) {
	tally.mu.Lock()
	defer tally.mu.Unlock()
	files, databases = tally.files, len(tally.databases)
	tally.files, tally.databases = 0, nil
	return files, databases
}

// noteDatabasesGone notes the databases none of which is in a replica that was
// to hold them, before they go there: Litestream sends them whole without a
// word. A replica that has just begun, without the documents' database either,
// lacks none.
func (session *replicationSession) noteDatabasesGone(ctx context.Context, databases []*litestream.DB, said *replicaContents) error {
	names := said.wentNames()
	if said == nil {
		if begun, err := replicaLastFile(ctx, session.client, 1); err != nil || begun == nil {
			return err
		}
		lease := replicaLease{}
		if _, err := readReplicaJSON(session.store, replicaLeaseName, &lease); err != nil || lease.Holder != session.holder {
			return err
		}
		expected, _, err := replicaExpects(ctx, nil, session.runner.app.DataDir(), lease.Version)
		if err != nil {
			return err
		}
		names = expected
	} else if said.Holder != session.holder {
		// One taken over lacks what its server hadn't sent, as the takeover said.
		return nil
	}
	for _, database := range databases {
		name := filepath.Base(database.Path())
		client, ok := database.Replica.Client.(*replicaStoreClient)
		if !ok || !slices.Contains(names, name) {
			continue
		}
		if there, err := replicaLastFile(ctx, client, 1); err != nil {
			return err
		} else if there == nil {
			delete(session.wentOnce, name)
			session.files.comparing.tally.addDatabase(database)
		}
	}
	return nil
}

// wentAgain is whether every database found lacking is there.
func (session *replicationSession) wentAgain() bool {
	return !slices.ContainsFunc(session.files.comparing.tally.lacked(), func(name string) bool { return !session.went(name) })
}

// tellCompared tells what was found, once what was lacking went again or was
// found gone for good.
func (session *replicationSession) tellCompared(ctx context.Context) {
	sending := &session.files.sending
	for {
		if state := sending.state(time.Now()); state.lacking == 0 && state.err == nil && session.wentAgain() {
			break
		}
		if !waited(ctx, replicaRefillLook) {
			return
		}
	}
	files, databases := session.files.comparing.tally.take()
	lost := min(sending.state(time.Now()).lost, files)
	at := strconv.FormatInt(time.Now().UnixMilli(), 10)
	if again := files - lost + databases; again > 0 {
		notifyAdministratorsOfServer(session.runner.app, replicaRefilledActivityPrefix, at, strconv.Itoa(again), "", "/server/data", false)
	}
	if lost > 0 {
		notifyAdministratorsOfServer(session.runner.app, replicaLostActivityPrefix, at, strconv.Itoa(lost), "", "/server/data", false)
	}
}
