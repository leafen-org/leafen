package app

import (
	"context"
	"errors"
	"time"

	"github.com/superfly/ltx"
)

// Whether the server that writes a replica still runs, as a restore from the
// replica elsewhere tells it. Taking the replica over stops that server: it
// reads the new owner and takes no more changes. A restore run only to see
// that the replica comes back took it over from a server people were still
// working on, which then saved none of their changes, and with no word. A
// primary raises its beat at the place every few seconds, with or without a
// standby (replica_lease.go), and sends its changes each second; a restore
// watches both by its own clock, never comparing it with the primary's, for
// as long as a beat from a primary without a standby takes to come twice.
// Either moving means the primary still runs, and the replica isn't taken
// over from it unless asked to (replica_restore.go).

// errReplicaPrimarySending is a replica whose server still sends to it,
// which a restore doesn't take over unless asked to.
var errReplicaPrimarySending = errors.New("the server that writes this replica is still sending changes to it")

// replicaPrimarySendingMessage is how a restore asked for on a screen or by
// an agent refuses it, saying what to do instead.
const replicaPrimarySendingMessage = "The server that writes this replica is still sending changes to it, so it wasn't taken over: " +
	"that server would save no more changes. Stop it first, or restore again choosing to take the replica over all the same."

const (
	// replicaPrimaryWatchFor is how long a restore watches, from before it
	// puts the replica together: a lone primary's beat comes twice in it.
	replicaPrimaryWatchFor = 2*replicaAloneBeatEvery + 3*time.Second
	// The beat is read this often meanwhile; the newest change, a listing of
	// the replica, only at the watch's start, once the replica is put
	// together, and at its end.
	replicaPrimaryLookEvery = 2 * time.Second
)

// replicaPrimaryWatch is a restore watching the server that writes a replica.
type replicaPrimaryWatch struct {
	store   scheduledBackupStore
	client  *replicaStoreClient
	holder  string
	started time.Time
	// The beat and the newest change as the watch began.
	beat     int64
	beatSeen bool
	txid     ltx.TXID
	txidSeen bool
	// own is a replica this server writes itself: nothing to watch.
	own bool
}

// watchReplicaPrimary starts watching the replica's writer; ownHolder is this
// server's mark ("" for a fresh data folder, which writes no replica).
func watchReplicaPrimary(ctx context.Context, source *replicaSource, ownHolder string) *replicaPrimaryWatch {
	watch := &replicaPrimaryWatch{store: source.store, client: source.client(), started: time.Now()}
	if source.owner == nil || (ownHolder != "" && source.owner.Holder == ownHolder) {
		watch.own = true
		return watch
	}
	watch.holder = source.owner.Holder
	watch.beat, watch.beatSeen = watch.readBeat()
	if source.readable {
		if _, txid, err := replicaLatestChange(ctx, watch.client); err == nil {
			watch.txid, watch.txidSeen = txid, true
		}
	}
	return watch
}

// readBeat is the writer's beat at the place now, if it is there and its.
func (watch *replicaPrimaryWatch) readBeat() (int64, bool) {
	lease := replicaLease{}
	present, err := readReplicaJSON(watch.store, replicaLeaseName, &lease)
	if err != nil || !present || lease.Holder != watch.holder {
		return 0, false
	}
	return lease.Beat, true
}

// changed is whether the replica's newest change moved since the watch began.
func (watch *replicaPrimaryWatch) changed(ctx context.Context) bool {
	if !watch.txidSeen {
		return false
	}
	_, txid, err := replicaLatestChange(ctx, watch.client)
	return err == nil && txid > watch.txid
}

// sending answers whether the replica's writer still sends to it: its beat or
// its newest change moved since the watch began. It watches on until
// replicaPrimaryWatchFor has passed since then, or one moves; a place that
// can't be read meanwhile tells nothing.
func (watch *replicaPrimaryWatch) sending(ctx context.Context) (bool, error) {
	if watch.own {
		return false, nil
	}
	if watch.changed(ctx) {
		return true, nil
	}
	for {
		if beat, seen := watch.readBeat(); seen && (!watch.beatSeen || beat != watch.beat) {
			return true, nil
		}
		left := replicaPrimaryWatchFor - time.Since(watch.started)
		if left <= 0 {
			return watch.changed(ctx), nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(min(left, replicaPrimaryLookEvery)):
		}
	}
}

// refuseIfSending answers errReplicaPrimarySending while the replica's writer
// still sends to it; a nil watch is a restore asked to take it over all the
// same.
func (watch *replicaPrimaryWatch) refuseIfSending(ctx context.Context) error {
	if watch == nil {
		return nil
	}
	sending, err := watch.sending(ctx)
	if err != nil {
		return err
	}
	if sending {
		return errReplicaPrimarySending
	}
	return nil
}
