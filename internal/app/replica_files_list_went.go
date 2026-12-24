package app

import (
	"context"
	"errors"
	"io/fs"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The replica's list where its place holds none of it. A place that goes for
// a moment — a share unmounted, a disk unplugged — reads as an empty folder
// does, and a replica begun again on a list read just then forgot all it had
// sent: what is gone from the data folder and only the replica still had was
// on no list from then on. So a list isn't gone until the place, showing
// whose replica it is, was asked for it again; and where it is, this server's
// own note of what it sent is the list.

// replicaFilePiecesHere lists the pieces of the list, none of a place that
// shows whose replica it holds before and after, and errReplicaMissing of one
// that doesn't.
func replicaFilePiecesHere(store scheduledBackupStore, root string, key *scheduledBackupKey) ([]replicaFilePieceName, error) {
	for try := 0; ; try++ {
		pieces, err := listReplicaFilePieces(store, root, key)
		if err != nil || len(pieces) > 0 || try == 2 {
			return pieces, err
		}
		if owner, err := readReplicaOwner(store); err != nil {
			return nil, err
		} else if owner == nil {
			return nil, errReplicaMissing
		}
	}
}

// reopenReplicaFileSync opens the files of a replica this server goes on
// with. again says that its list was gone and is written anew, so all of the
// replica is to be compared with its place.
func reopenReplicaFileSync(ctx context.Context, app core.App, store scheduledBackupStore, root string, key *scheduledBackupKey, mayGo bool) (files *replicaFileSync, again bool, err error) {
	pieces, err := replicaFilePiecesHere(store, root, key)
	if err != nil {
		return nil, false, err
	}
	if len(pieces) == 0 {
		sent, err := openReplicaFilesSent(app)
		if err != nil {
			return nil, false, err
		}
		if again = len(sent.held) > 0; again {
			app.Logger().Warn("replica: its list of files is gone from its place; writing it again", "files", len(sent.held))
			went := &replicaFileSync{app: app, store: store, root: root, key: key, sent: sent, mayGo: mayGo}
			if err := went.writeWhole(ctx); err != nil {
				return nil, false, err
			}
			if pieces, err = replicaFilePiecesHere(store, root, key); err != nil {
				return nil, false, err
			}
			if len(pieces) == 0 {
				return nil, false, errReplicaMissing
			}
		}
	}
	files, err = openReplicaFileSyncOn(app, store, root, key, pieces)
	if err != nil {
		return nil, false, err
	}
	files.mayGo = mayGo
	return files, again, nil
}

// openReplicaSessionFiles opens the files of a session's replica, one written
// afresh or gone on with, and says how far it was compared with its place.
func openReplicaSessionFiles(ctx context.Context, app core.App, store scheduledBackupStore, key *scheduledBackupKey, compared replicaCompared,
	afresh, mayGo bool) (*replicaFileSync, replicaCompared, error) {
	if afresh {
		files, err := openReplicaFileSync(app, store, scheduledBackupRootName, key)
		if err == nil {
			files.mayGo = mayGo
		}
		return files, compared, err
	}
	files, again, err := reopenReplicaFileSync(ctx, app, store, scheduledBackupRootName, key, mayGo)
	if again {
		compared = replicaCompared{Place: compared.Place}
		err = files.keepCompared(compared)
	}
	return files, compared, err
}

// replicaNone is whether a place holds no replica with a list of files, asked
// between two sights of the newest of its whole snapshots: a place that went
// for a moment shows neither.
func replicaNone(store scheduledBackupStore, root string, whole []string) bool {
	if len(whole) == 0 {
		return false
	}
	newest := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName, whole[len(whole)-1])
	for range 2 {
		if !scheduledBackupManifestPresent(store, newest) {
			return false
		}
		if _, err := store.Stat(scheduledBackupStoreJoin(root, replicaFolderName, replicaOwnerName)); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return scheduledBackupManifestPresent(store, newest)
}
