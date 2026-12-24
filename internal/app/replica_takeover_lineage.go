package app

import (
	"slices"
)

// A server that takes the replica over — a standby taking over, a server
// restored from the continuous replica in Settings, at first setup or on the
// command line — goes on as the server it replaced: that server's backups in
// the place are its own from then on, kept and removed by its number kept
// (scheduled_backup_writer.go). Before, they stayed another server's, which
// no run counts or removes, and piled up in the place for good. Its mark
// keeps the servers it goes on as, and the replica's owner.json names them
// too, so a server that takes the replica over from it in turn goes on as
// them all. A server that only backs up to the same place takes nothing
// over, and its snapshots and the others' stay apart.

// succeedReplicaOwner names this server the replica's owner in place of
// previous (nil for none), and keeps, in the owner and in this server's
// mark, that it goes on as previous and the servers previous went on as.
// mark changes the rest of the mark with it, as the takeover needs.
func succeedReplicaOwner(store scheduledBackupStore, dataDir string, previous *replicaOwner, owner replicaOwner,
	mark func(*replicaHolder)) error {
	holder, err := loadReplicaHolder(dataDir)
	if err != nil {
		return err
	}
	owner.Holder = holder.Holder
	owner.Succeeds = replicaSuccession(holder, previous)
	if err := writeReplicaOwner(store, owner); err != nil {
		return err
	}
	_, err = updateReplicaHolder(dataDir, func(current *replicaHolder) error {
		current.Succeeds = replicaSuccession(*current, previous)
		// What another server wrote is gone through as this one goes on from it.
		current.Compared = replicaCompared{}
		if mark != nil {
			mark(current)
		}
		return nil
	})
	return err
}

// replicaSuccession is the servers, as snapshots name their writer, a server
// goes on as once it takes the replica over from previous: the ones it went
// on as already, previous, and the ones previous went on as — never itself.
func replicaSuccession(holder replicaHolder, previous *replicaOwner) []string {
	succeeds := slices.Clone(holder.Succeeds)
	if previous != nil && previous.Holder != "" && previous.Holder != holder.Holder {
		succeeds = append(succeeds, scheduledBackupWriterNamed(previous.Holder))
		succeeds = append(succeeds, previous.Succeeds...)
	}
	own := scheduledBackupWriterNamed(holder.Holder)
	succeeds = slices.DeleteFunc(succeeds, func(writer string) bool { return writer == "" || writer == own })
	slices.Sort(succeeds)
	succeeds = slices.Compact(succeeds)
	if len(succeeds) == 0 {
		return nil
	}
	return succeeds
}

// standbyPredecessor is the primary a standby taking over goes on as: the
// replica's owner, or, taken over already by a takeover cut off before its
// restart, the primary it followed.
func standbyPredecessor(session *standbySession) (*replicaOwner, error) {
	previous, err := readReplicaOwner(session.store)
	if err != nil {
		return nil, err
	}
	if previous == nil || previous.Holder == session.holder {
		previous = &replicaOwner{Holder: session.primary.Holder}
	}
	return previous, nil
}
