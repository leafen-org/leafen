package app

import (
	"errors"
	"fmt"
	"io/fs"
)

// A backup place that is a folder may go and come back while files are sent:
// a share or a disk unmounted leaves its mount point, an empty folder that
// takes whatever is written, and mounted again hides it. A file sent in that
// moment was named on the list of the replica that came back, without its
// content there, and a restore of the replica stopped at it: none of it could
// be put back. So what a piece of the list names is looked for at the place
// just before the piece is written, and the piece, with the replica it is of,
// just after; what isn't there wasn't sent, and goes again. Storage reached
// by an address alone never stands empty in its own place.

// errReplicaContentGone is a content sent to the place that isn't there.
var errReplicaContentGone = errors.New("a file sent to the replica isn't at its place")

// contentsHeld is whether the place holds the contents of files.
func (sync *replicaFileSync) contentsHeld(files []scheduledBackupEntry) error {
	if !sync.mayGo {
		return nil
	}
	for _, file := range files {
		path := scheduledBackupBlobStorePath(sync.root, sync.key.blobName(file.SHA256))
		if _, err := sync.store.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s", errReplicaContentGone, file.Path)
		} else if err != nil {
			return err
		}
	}
	return nil
}

// pieceHeld is whether the place holds a piece just written, beside the mark
// of whose replica it is.
func (sync *replicaFileSync) pieceHeld(path string) error {
	if !sync.mayGo {
		return nil
	}
	return replicaWriteHeld(sync.store, path)
}

// replicaWriteHeld is whether what was just written at a path is there, beside
// the mark of whose replica it is: the mark is looked for first, so a place
// that comes back between the two shows its mark and not what went into the
// empty folder.
func replicaWriteHeld(store scheduledBackupStore, path string) error {
	for _, path := range []string{scheduledBackupStoreJoin(replicaRoot(), replicaOwnerName), path} {
		if _, err := store.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return errReplicaMissing
		} else if err != nil {
			return err
		}
	}
	return nil
}
