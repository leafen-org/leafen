package app

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"time"
)

// The contents the replica's list names against those at the place
// (replica_files_compare.go), a folder of them at a time: a folder's listing
// answers for hundreds of contents at once, a thousand a request where storage
// is reached by an address, instead of a request for each. The names are
// gathered beside the data and read back in order (records_in_order.go).

// replicaContentNamed is a content the list names: its name in the place, and
// the file it is.
type replicaContentNamed struct {
	name  backupContentName
	entry scheduledBackupEntry
}

func (named replicaContentNamed) compare(other replicaContentNamed) int {
	return named.name.compare(other.name)
}

func (named replicaContentNamed) heldBytes() int { return len(named.entry.Path) + 192 }

func (named replicaContentNamed) writeTo(output *bufio.Writer) error {
	content, _ := backupContentNameOf(named.entry.SHA256)
	_, _ = output.Write(named.name[:])
	_, _ = output.Write(content[:])
	head := binary.AppendUvarint(binary.AppendUvarint(nil, uint64(named.entry.Bytes)), uint64(len(named.entry.Path)))
	_, _ = output.Write(head)
	_, err := output.WriteString(named.entry.Path)
	return err
}

func (replicaContentNamed) readFrom(input *bufio.Reader) (replicaContentNamed, error) {
	named, content := replicaContentNamed{}, backupContentName{}
	if _, err := io.ReadFull(input, named.name[:]); err != nil {
		return named, err
	}
	if _, err := io.ReadFull(input, content[:]); err != nil {
		return named, err
	}
	bytes, err := binary.ReadUvarint(input)
	if err != nil {
		return named, err
	}
	length, err := binary.ReadUvarint(input)
	if err != nil {
		return named, err
	}
	path := make([]byte, length)
	_, err = io.ReadFull(input, path)
	named.entry = scheduledBackupEntry{Path: string(path), SHA256: content.String(), Bytes: int64(bytes)}
	return named, err
}

// compareContents goes through the folders of contents from the one it was
// left at. What it finds is handed over some at a time, as the data folder is
// gone through for it each time, and how far it has come is kept with it.
func (sync *replicaFileSync) compareContents(ctx context.Context, pace *replicaComparePace, compared *replicaCompared) error {
	names, dataDir := recordsInOrder[replicaContentNamed]{}, sync.app.DataDir()
	defer names.drop()
	if err := sync.sent.each(ctx, func(path string, state replicaFileState) error {
		// One found lacking already goes again without being looked for.
		name, ok := backupContentNameOf(sync.key.blobName(state.SHA256))
		if !ok || int(name[0]) < compared.Folders || state.ModifiedNS == replicaFileLacking {
			return nil
		}
		if err := names.gather(replicaContentNamed{name, scheduledBackupEntry{Path: path, SHA256: state.SHA256, Bytes: state.Bytes}},
			replicaFilesListedHeld, dataDir, "replica-contents"); err != nil {
			return err
		}
		return pace.rest()
	}); err != nil {
		return err
	}
	read, err := names.readInOrder()
	if err != nil {
		return err
	}
	folder, found, given := compared.Folders, &replicaCompareFound{}, time.Now()
	// give hands over what was found so far, and keeps how far that is: what
	// wasn't taken is found again.
	give := func() error {
		if err := sync.give(ctx, pace, found); err != nil {
			return err
		}
		compared.Folders, found, given = folder, &replicaCompareFound{}, time.Now()
		return sync.keepCompared(*compared)
	}
	for folder < replicaContentFolders {
		if err := sync.compareFolder(ctx, byte(folder), read, found); err != nil {
			return err
		}
		folder++
		sync.comparing.goneThrough(min(folder, replicaContentFolders-1))
		if len(found.lacking) >= replicaCompareGiven || time.Since(given) >= replicaCompareEvery {
			if err := give(); err != nil {
				return err
			}
		}
		if err := pace.rest(); err != nil {
			return err
		}
	}
	if err := give(); err != nil {
		return err
	}
	sync.comparing.goneThrough(compared.Folders)
	return nil
}

// compareFolder finds the files whose contents aren't, or aren't whole, in the
// folder there for them. A folder no file's content is in isn't asked about.
func (sync *replicaFileSync) compareFolder(ctx context.Context, folder byte, names *recordsRead[replicaContentNamed], found *replicaCompareFound) error {
	var there map[backupContentName]scheduledBackupStoreEntry
	lacked := len(found.lacking)
	for {
		named, more := names.first()
		if !more || named.name[0] != folder {
			// A place that went meanwhile holds nothing: it is gone through
			// from here again once it is back.
			if len(found.lacking) > lacked {
				return sync.guard(ctx)
			}
			return nil
		}
		if there == nil {
			var err error
			if there, err = sync.contentsIn(ctx, folder); err != nil {
				return err
			}
		}
		if entry, ok := there[named.name]; !ok || !scheduledBackupContentWhole(entry, named.entry.Bytes, sync.key) {
			found.lacking = append(found.lacking, named.entry)
		}
		if err := names.pass(); err != nil {
			return err
		}
	}
}

// contentsIn are the contents in a folder of the place, by their names; none
// is there only of a place that still shows it is this server's.
func (sync *replicaFileSync) contentsIn(ctx context.Context, folder byte) (map[backupContentName]scheduledBackupStoreEntry, error) {
	listed, err := sync.store.List(scheduledBackupBlobFolder(sync.root, folder))
	if errors.Is(err, fs.ErrNotExist) {
		err = sync.guard(ctx)
	}
	if err != nil {
		return nil, err
	}
	there := make(map[backupContentName]scheduledBackupStoreEntry, len(listed))
	for _, entry := range listed {
		if name, ok := backupContentNameOf(entry.Name); ok && !entry.Dir {
			there[name] = entry
		}
	}
	return there, nil
}
