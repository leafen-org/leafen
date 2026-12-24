package app

import (
	"errors"
	"io/fs"
)

// A standby looks at the replica's file list on every turn of its files, every
// few seconds (replica_standby_files.go). Read whole each time, a list of half
// a million files took about a second and a half of a core a turn, though
// nothing had changed. Once a turn has brought every file the list names, the
// files brought say all the list does, so a standby keeps only the pieces that
// turn read: the next lists the pieces again and reads only those after them,
// and looks only at the paths they set or remove. A new whole piece, a piece
// read before that the place lists otherwise now, or a turn that failed has
// the list read whole, and every path looked at, again.

// replicaFilesFollowed is what of the replica's file list a standby read.
type replicaFilesFollowed struct {
	// pieces are those the last turn read, which brought every file they
	// name and left none they don't; brought says there was one.
	pieces  []replicaFilePieceName
	brought bool
}

// replicaFilesTurn is what of the list a turn reads: the pieces there now,
// and what they say — all of the list, or only what the pieces after the last
// turn's do (replica_files_in_order.go).
type replicaFilesTurn struct {
	pieces []replicaFilePieceName
	listed *replicaFilesListed
	all    bool
}

// readOn reads what of the list this turn looks at, kept beside the data in
// dataDir where it is long; its caller drops it.
func (followed *replicaFilesFollowed) readOn(store scheduledBackupStore, root string, key *scheduledBackupKey, dataDir string) (replicaFilesTurn, error) {
	pieces, err := listReplicaFilePieces(store, root, key)
	if err != nil {
		return replicaFilesTurn{}, err
	}
	if followed.brought && replicaFilePiecesWhole(pieces) && replicaFilePiecesGoOn(followed.pieces, pieces) {
		turn := replicaFilesTurn{pieces: pieces, listed: &replicaFilesListed{dataDir: dataDir}}
		if err = turn.listed.read(store, root, key, pieces[len(followed.pieces):]); err == nil {
			return turn, nil
		}
		turn.drop()
		// A piece gone meanwhile gave way to a whole one, read below.
		if !errors.Is(err, fs.ErrNotExist) {
			return replicaFilesTurn{}, err
		}
		pieces = nil
	}
	listed, read, err := gatherReplicaFilePieces(store, root, key, dataDir, pieces)
	return replicaFilesTurn{pieces: read, listed: listed, all: true}, err
}

func (turn replicaFilesTurn) drop() {
	if turn.listed != nil {
		turn.listed.drop()
	}
}

// done keeps the pieces of a turn that brought every file, and forgets them
// after one that didn't.
func (followed *replicaFilesFollowed) done(turn replicaFilesTurn, brought bool) {
	followed.pieces, followed.brought = turn.pieces, brought
	if !brought {
		followed.pieces = nil
	}
}

// replicaFilePiecesGoOn is whether the pieces listed now are those read before
// as they were, in the same order, and perhaps more after them.
func replicaFilePiecesGoOn(read, now []replicaFilePieceName) bool {
	if len(now) < len(read) {
		return false
	}
	for at, piece := range read {
		listed := now[at]
		if listed.name != piece.name || listed.size != piece.size || !listed.modified.Equal(piece.modified) {
			return false
		}
	}
	return true
}

// unchanged is a turn whose list says nothing new.
func (turn replicaFilesTurn) unchanged() bool {
	return !turn.all && turn.listed.turn == 0
}

// standbyFileChange is a file a turn brings, or with none on the list one it
// takes away.
type standbyFileChange struct {
	path   string
	entry  scheduledBackupEntry
	listed bool
	// had is that there is one at its path, or part of one.
	had bool
}

// changes hands over what is to be done, in the order of the paths, to have
// what the list says where applied is. Those handed over may be changed
// meanwhile.
func (turn replicaFilesTurn) changes(applied *standbyApplied, change func(standbyFileChange) error) error {
	if !turn.all {
		return turn.listed.said(func(said replicaFileSaid) error {
			if replicaServiceFile(said.path) {
				return nil
			}
			content, had, err := applied.content(said.path)
			if err != nil {
				return err
			}
			entry := said.entry()
			if said.set && content != entry.SHA256 || !said.set && had {
				return change(standbyFileChange{path: said.path, entry: entry, listed: said.set, had: had})
			}
			return nil
		})
	}
	rows := applied.rows()
	// Those there before a path on the list, "" for all of them, are on it no more.
	gone := func(before string) error {
		for {
			file, more, err := rows.first()
			if err != nil || !more || before != "" && file.path >= before {
				return err
			}
			rows.pass()
			if err := change(standbyFileChange{path: file.path, had: true}); err != nil {
				return err
			}
		}
	}
	if err := turn.listed.each(func(entry scheduledBackupEntry) error {
		if replicaServiceFile(entry.Path) {
			return nil
		}
		if err := gone(entry.Path); err != nil {
			return err
		}
		file, more, err := rows.first()
		if err != nil {
			return err
		}
		had := more && file.path == entry.Path
		if had {
			rows.pass()
			if file.content == entry.SHA256 {
				return nil
			}
		}
		return change(standbyFileChange{path: entry.Path, entry: entry, listed: true, had: had})
	}); err != nil {
		return err
	}
	return gone("")
}
