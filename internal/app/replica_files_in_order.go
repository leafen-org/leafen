package app

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"encoding/hex"
	"io"
	"strings"
)

// Restoring from the replica, pruning beside it, a standby and a server that
// goes on from it elsewhere go through all the files its list names. Held by
// their paths, half a million of them took a server about two hundred
// megabytes, which a small one doesn't have. So what the list's pieces say is
// gathered a few files at a time and read back in the order of the paths
// (records_in_order.go), what a path's last piece says of it first: each file
// is handed over once, as the list has it now.

// replicaFilesListedHeld is how many bytes of what the list says are held at
// once.
const replicaFilesListedHeld = 4 << 20

// replicaFileSaid is what a piece says of a path: the file it holds now, or
// that it is gone.
type replicaFileSaid struct {
	path string
	// piece is the piece's turn in the list, and turn this one's among all
	// that was read.
	piece, turn uint64
	set         bool
	bytes       int64
	content     backupContentName
	// blob is the content's name in a sealed place, if the entry gives it.
	blob   backupContentName
	sealed bool
}

// compare puts what is said of a path together, what holds first: a later
// piece's word before an earlier one's, and in one piece what it sets before
// what it removes, the last word first.
func (said replicaFileSaid) compare(other replicaFileSaid) int {
	order := cmp.Or(strings.Compare(said.path, other.path), cmp.Compare(other.piece, said.piece))
	if order != 0 {
		return order
	}
	if said.set != other.set {
		if said.set {
			return -1
		}
		return 1
	}
	return cmp.Compare(other.turn, said.turn)
}

func (said replicaFileSaid) heldBytes() int { return len(said.path) + 128 }

const (
	replicaFileSaidSet = 1 << iota
	replicaFileSaidSealed
)

func (said replicaFileSaid) writeTo(output *bufio.Writer) error {
	kind := byte(0)
	if said.set {
		kind |= replicaFileSaidSet
	}
	if said.sealed {
		kind |= replicaFileSaidSealed
	}
	head := []byte{kind}
	for _, number := range []uint64{said.piece, said.turn, uint64(said.bytes), uint64(len(said.path))} {
		head = binary.AppendUvarint(head, number)
	}
	_, _ = output.Write(head)
	_, err := output.WriteString(said.path)
	if said.set {
		_, err = output.Write(said.content[:])
	}
	if said.sealed {
		_, err = output.Write(said.blob[:])
	}
	return err
}

func (replicaFileSaid) readFrom(input *bufio.Reader) (replicaFileSaid, error) {
	said := replicaFileSaid{}
	kind, err := input.ReadByte()
	if err != nil {
		return said, err
	}
	said.set, said.sealed = kind&replicaFileSaidSet != 0, kind&replicaFileSaidSealed != 0
	numbers := [4]uint64{}
	for at := range numbers {
		if numbers[at], err = binary.ReadUvarint(input); err != nil {
			return said, err
		}
	}
	said.piece, said.turn, said.bytes = numbers[0], numbers[1], int64(numbers[2])
	path := make([]byte, numbers[3])
	if _, err := io.ReadFull(input, path); err != nil {
		return said, err
	}
	said.path = string(path)
	if said.set {
		if _, err := io.ReadFull(input, said.content[:]); err != nil {
			return said, err
		}
	}
	if said.sealed {
		_, err = io.ReadFull(input, said.blob[:])
	}
	return said, err
}

// replicaFilesListed is the replica's list of files, gathered.
type replicaFilesListed struct {
	dataDir string
	// gap is that pieces of it are gone (replicaFilePiecesWhole): what it
	// names is on the list, but not all that was.
	gap         bool
	piece, turn uint64
	recordsInOrder[replicaFileSaid]
}

// gatherReplicaFiles reads what the replica's list says now, kept beside the
// data in dataDir where it is long; its caller drops it.
func gatherReplicaFiles(store scheduledBackupStore, root string, key *scheduledBackupKey, dataDir string) (*replicaFilesListed, error) {
	listed, _, err := gatherReplicaFilePieces(store, root, key, dataDir, nil)
	return listed, err
}

// gatherReplicaFilePieces is that, with the pieces that say it, read from
// those given if any are.
func gatherReplicaFilePieces(store scheduledBackupStore, root string, key *scheduledBackupKey, dataDir string,
	pieces []replicaFilePieceName) (*replicaFilesListed, []replicaFilePieceName, error) {
	listed := &replicaFilesListed{dataDir: dataDir}
	pieces, err := throughReplicaFilePieces(store, root, key, pieces, func(pieces []replicaFilePieceName) error {
		listed.drop()
		return listed.read(store, root, key, pieces)
	})
	if err != nil {
		listed.drop()
		return nil, nil, err
	}
	listed.gap = !replicaFilePiecesWhole(pieces)
	return listed, pieces, nil
}

// read gathers what pieces say, in their order.
func (listed *replicaFilesListed) read(store scheduledBackupStore, root string, key *scheduledBackupKey, pieces []replicaFilePieceName) error {
	for _, piece := range pieces {
		listed.piece++
		if err := takeReplicaFilePiece(store, key, scheduledBackupStoreJoin(replicaFilesFolder(root), piece.name), listed); err != nil {
			return err
		}
	}
	return nil
}

// whole lets go of what the pieces before one that says all of the list said.
func (listed *replicaFilesListed) whole() { listed.drop() }

func (listed *replicaFilesListed) set(entry scheduledBackupEntry) error {
	said := replicaFileSaid{path: entry.Path, set: true, bytes: entry.Bytes}
	said.content, _ = backupContentNameOf(entry.SHA256)
	said.blob, said.sealed = backupContentNameOf(entry.Blob)
	return listed.say(said)
}

func (listed *replicaFilesListed) removed(path string) error {
	return listed.say(replicaFileSaid{path: path})
}

func (listed *replicaFilesListed) say(said replicaFileSaid) error {
	listed.turn++
	said.piece, said.turn = listed.piece, listed.turn
	return listed.gather(said, replicaFilesListedHeld, listed.dataDir, "replica-files")
}

// each hands over each file the list names now, in the order of their paths;
// it may be gone through again.
func (listed *replicaFilesListed) each(file func(scheduledBackupEntry) error) error {
	return listed.said(func(said replicaFileSaid) error {
		if !said.set {
			return nil
		}
		return file(said.entry())
	})
}

// said hands over what is said of each path last, those removed too, in the
// order of the paths; it may be gone through again.
func (listed *replicaFilesListed) said(path func(replicaFileSaid) error) error {
	read, err := listed.readInOrder()
	if err != nil {
		return err
	}
	last, began := "", false
	for {
		said, more := read.first()
		if !more {
			return nil
		}
		if !began || said.path != last {
			last, began = said.path, true
			if err := path(said); err != nil {
				return err
			}
		}
		if err := read.pass(); err != nil {
			return err
		}
	}
}

// entry is the file a path is said to hold.
func (said replicaFileSaid) entry() scheduledBackupEntry {
	entry := scheduledBackupEntry{Path: said.path, SHA256: hex.EncodeToString(said.content[:]), Bytes: said.bytes}
	if said.sealed {
		entry.Blob = hex.EncodeToString(said.blob[:])
	}
	return entry
}
