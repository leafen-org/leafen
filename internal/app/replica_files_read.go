package app

import (
	"errors"
	"io/fs"
	"time"
)

// Reading the replica's file list (replica_files.go): its pieces, from the
// last whole one on, each an entry at a time (replica_list_read.go), gathered
// to be gone through in the order of the paths (replica_files_in_order.go).

// replicaFilePiecesWhole is whether the pieces, as listed, are all of the list.
// Every version that wrote one gave each piece the number after the last, the
// first of all 0, so they go on from a whole one or from 0 with none between
// them gone. One gone — a folder that went for a moment took it, and a version
// before counted it as written — took with it what it said, and nothing else
// told: a restore went well without the files it named.
func replicaFilePiecesWhole(pieces []replicaFilePieceName) bool {
	for at, piece := range pieces {
		if at == 0 && !piece.whole && piece.number != 0 || at > 0 && piece.number != pieces[at-1].number+1 {
			return false
		}
	}
	return true
}

// errReplicaListGap is a list some of whose pieces are gone.
var errReplicaListGap = errors.New("part of the replica's list of files is missing, so which files it held can't all be told")

// replicaPiecesSettle is how long a list that isn't whole is waited for before
// it is listed again: a whole piece written meanwhile, and those before it let
// go, may show in part.
const replicaPiecesSettle = time.Second

// throughReplicaFilePieces has read go through the list's pieces, those
// listed if any are given, and answers them. A piece gone since the pieces
// were listed gave way to a whole one written meanwhile, so they are listed,
// and read from the start, again.
func throughReplicaFilePieces(store scheduledBackupStore, root string, key *scheduledBackupKey,
	listed []replicaFilePieceName, read func(pieces []replicaFilePieceName) error) ([]replicaFilePieceName, error) {
	for try := 1; ; try++ {
		pieces, err := listed, error(nil)
		if listed == nil {
			pieces, err = listReplicaFilePieces(store, root, key)
		}
		listed = nil
		if err == nil && try < 3 && !replicaFilePiecesWhole(pieces) {
			time.Sleep(replicaPiecesSettle)
			continue
		}
		if err == nil {
			err = read(pieces)
		}
		if err == nil {
			return pieces, nil
		}
		if try == 3 || !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
}

var errReplicaFileListInvalid = errors.New("the replica's file list is not valid")

// takeReplicaFilePiece reads a piece of the list an entry at a time
// (replica_list_read.go), each gathered into listed. What says the piece's
// form, and whether it is whole, are written before its entries and known
// before any of them is taken.
func takeReplicaFilePiece(store scheduledBackupStore, key *scheduledBackupKey, path string, listed *replicaFilesListed) error {
	reader, err := key.reader(store, path)
	if err != nil {
		return err
	}
	defer reader.Close()
	list := newReplicaListReader(reader, errReplicaFileListInvalid)
	format, version, whole, began := "", 0, false, false
	begin := func() error {
		if format != replicaFilesFormat || version != replicaFilesVersion {
			return errReplicaFileListInvalid
		}
		if whole && !began {
			listed.whole()
		}
		began = true
		return nil
	}
	err = list.object(func(name string) error {
		switch name {
		case "format":
			return list.value(&format)
		case "version":
			return list.value(&version)
		case "whole":
			if began {
				return errReplicaFileListInvalid
			}
			return list.value(&whole)
		case "set":
			if err := begin(); err != nil {
				return err
			}
			return list.values(func() error {
				entry := scheduledBackupEntry{}
				if err := list.value(&entry); err != nil {
					return err
				}
				if !sha256Pattern.MatchString(entry.SHA256) || !scheduledBackupEntryPathValid(entry.Path) || entry.Bytes < 0 {
					return errors.New("the replica's file list names a file it can't hold")
				}
				return listed.set(entry)
			})
		case "removed":
			if err := begin(); err != nil {
				return err
			}
			return list.values(func() error {
				removed := ""
				if err := list.value(&removed); err != nil {
					return err
				}
				return listed.removed(removed)
			})
		}
		return list.skip()
	})
	if err == nil {
		// One that sets and removes nothing says as much.
		err = begin()
	}
	return err
}
