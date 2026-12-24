package app

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"io"
)

// A pruning keeps every content that a whole snapshot, or the replica, names:
// as many names as the place keeps contents — half a million for half a
// million files, a name for each in every snapshot that names it. They are
// gathered a few at a time and read back in order (records_in_order.go), and
// the place's contents are gone through in the order of their names, folder by
// folder, beside them.

// backupContentNamesHeld is how many names are held at once.
const backupContentNamesHeld = 64 << 10

// backupContentName is a content's name as it is held: its SHA-256.
type backupContentName [32]byte

func (name backupContentName) compare(other backupContentName) int {
	return bytes.Compare(name[:], other[:])
}

func (name backupContentName) heldBytes() int { return len(name) }

func (name backupContentName) String() string { return hex.EncodeToString(name[:]) }

func (name backupContentName) writeTo(output *bufio.Writer) error {
	_, err := output.Write(name[:])
	return err
}

func (backupContentName) readFrom(input *bufio.Reader) (backupContentName, error) {
	name := backupContentName{}
	_, err := io.ReadFull(input, name[:])
	return name, err
}

// backupContentNameOf is a content's name held, from its name in the place.
func backupContentNameOf(name string) (backupContentName, bool) {
	held := backupContentName{}
	if !sha256Pattern.MatchString(name) {
		return held, false
	}
	_, err := hex.Decode(held[:], []byte(name))
	return held, err == nil
}

// backupContentNames are the names gathered for a pruning.
type backupContentNames struct {
	dataDir string
	recordsInOrder[backupContentName]
}

// add gathers a name, as a list gives it (scheduledBackupEntry); one that is
// no SHA-256 names no content.
func (names *backupContentNames) add(name string) error {
	held, ok := backupContentNameOf(name)
	if !ok {
		return nil
	}
	return names.gather(held, backupContentNamesHeld*len(held), names.dataDir, "backup-names")
}

// read gives the names gathered back in order; nothing is added after.
func (names *backupContentNames) read() (*backupContentNamesRead, error) {
	read, err := names.readInOrder()
	return &backupContentNamesRead{read}, err
}

// backupContentNamesRead are the names read back.
type backupContentNamesRead struct {
	*recordsRead[backupContentName]
}

// named is whether a name was gathered. Asked of names in their order, it
// passes those before each as it goes.
func (read *backupContentNamesRead) named(name backupContentName) (bool, error) {
	for {
		first, more := read.first()
		if !more || first.compare(name) >= 0 {
			return more && first == name, nil
		}
		if err := read.pass(); err != nil {
			return false, err
		}
	}
}
