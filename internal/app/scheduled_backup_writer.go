package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Each snapshot names the server that wrote it: "writer" in its folder,
// written as the snapshot starts. A place more than one server backs up to
// — a copy restored on another computer to look at, a server given a folder
// that already holds another's backups — keeps each server's own number of
// snapshots: a run counts, removes and seals only its own, and leaves
// another server's as they are, with the contents they name. Before
// snapshots were named, a run removed the oldest of every server's in the
// place, so a copy restored elsewhere for a test removed the original
// server's backups.

const scheduledBackupWriterName = "writer"

// scheduledBackupWriters are the writers whose snapshots are this server's:
// its own name in its snapshots, drawn from its mark (replica_owner.go) —
// the mark stays with the data folder through a restore in Settings and
// goes with the server when it moves, and a data folder restored on the
// command line makes its own — and the names of the servers it took the
// replica over from, which it goes on as (replica_takeover_lineage.go).
type scheduledBackupWriters struct {
	own       string
	succeeded []string
}

func scheduledBackupWritersOf(dataDir string) (scheduledBackupWriters, error) {
	holder, err := loadReplicaHolder(dataDir)
	if err != nil {
		return scheduledBackupWriters{}, err
	}
	return scheduledBackupWriters{own: scheduledBackupWriterNamed(holder.Holder), succeeded: holder.Succeeds}, nil
}

// scheduledBackupWriterNamed is the name in its snapshots of the server a
// mark names.
func scheduledBackupWriterNamed(holder string) string {
	digest := sha256.Sum256([]byte("leafen snapshot writer\x00" + holder))
	return hex.EncodeToString(digest[:12])
}

// has is whether a snapshot naming writer is this server's.
func (writers scheduledBackupWriters) has(writer string) bool {
	return writer != "" && (writer == writers.own || slices.Contains(writers.succeeded, writer))
}

// readScheduledBackupWriter is the server a snapshot names as its writer,
// "" for one written before snapshots named it. An error is one that names a
// server the place didn't give: whose it is can't be told, which is apart
// from naming none, so no one takes it for this server's.
func readScheduledBackupWriter(store scheduledBackupStore, snapshot string) (string, error) {
	raw, err := scheduledBackupStoreReadAll(store, scheduledBackupStoreJoin(snapshot, scheduledBackupWriterName))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(raw)), err
}

func writeScheduledBackupWriter(store scheduledBackupStore, snapshot, writer string) error {
	return store.Replace(scheduledBackupStoreJoin(snapshot, scheduledBackupWriterName), []byte(writer+"\n"))
}

// scheduledBackupOwnership says which of a place's snapshots a run counts as
// its own.
type scheduledBackupOwnership struct {
	writers scheduledBackupWriters
	// unnamedUpTo is the newest snapshot without a writer that is this
	// server's, "" when none is: the one its schedule last wrote, as the
	// schedule says, and those before it. A schedule that came with
	// restored data names another server's run, so it names none — unless
	// the data came by taking that server's replica over, which goes on as
	// that server.
	unnamedUpTo string
}

// scheduledBackupOwnershipOf reads which snapshots of a place are this
// server's, and names as this server's the ones without a writer that are.
func scheduledBackupOwnershipOf(app core.App, store scheduledBackupStore, root string) (scheduledBackupOwnership, error) {
	writers, err := scheduledBackupWritersOf(app.DataDir())
	if err != nil {
		return scheduledBackupOwnership{}, err
	}
	ownership := scheduledBackupOwnership{writers: writers}
	var last, cause string
	var succeeded, changed int64
	// A schedule or epoch not there names none; a read that failed fails the run.
	scheduled, err := queryRow(app.DB().NewQuery(`SELECT [[last_snapshot]], [[last_success_at]] FROM {{leafen_scheduled_backups}} WHERE [[id]] = 'default'`), &last, &succeeded)
	if err != nil {
		return scheduledBackupOwnership{}, err
	}
	epoch, err := queryRow(app.DB().NewQuery(`SELECT [[changed_at]], [[cause]] FROM {{leafen_data_epoch}} WHERE [[id]] = 'current'`), &changed, &cause)
	if err != nil {
		return scheduledBackupOwnership{}, err
	}
	if !scheduled || !epoch || last == "" || (succeeded < changed && cause != dataEpochCauseTakeover) {
		return ownership, nil
	}
	snapshot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName, last)
	if !scheduledBackupManifestPresent(store, snapshot) {
		return ownership, nil
	}
	if _, err := store.Stat(scheduledBackupStoreJoin(snapshot, scheduledBackupWriterName)); !errors.Is(err, fs.ErrNotExist) {
		return ownership, nil
	}
	ownership.unnamedUpTo = last
	return ownership, nil
}

// own is whether a snapshot is this server's, by the writer it names.
func (ownership scheduledBackupOwnership) own(name, writer string) bool {
	if writer == "" {
		return ownership.unnamedUpTo != "" && name <= ownership.unnamedUpTo
	}
	return ownership.writers.has(writer)
}

// scheduledBackupSnapshotsParted are a place's whole snapshots by the server
// that wrote them: this server's, the oldest first, how many are other
// servers', and how many can't be told, with why the first can't. Those may
// be another server's, so a run leaves them as they are, as it does others'.
type scheduledBackupSnapshotsParted struct {
	own       []string
	others    int
	unread    int
	unreadWhy error
}

// scheduledBackupSnapshotsOf parts a place's whole snapshots, the oldest
// first. A run names as this server's its own that named no writer, so they
// stay its own once its schedule's last snapshot is a newer one.
func scheduledBackupSnapshotsOf(store scheduledBackupStore, root string, names []string, ownership scheduledBackupOwnership, run bool) scheduledBackupSnapshotsParted {
	snapshots := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	parted := scheduledBackupSnapshotsParted{own: []string{}}
	for _, name := range names {
		writer, err := readScheduledBackupWriter(store, scheduledBackupStoreJoin(snapshots, name))
		if err != nil {
			if parted.unread++; parted.unreadWhy == nil {
				parted.unreadWhy = err
			}
			continue
		}
		if !ownership.own(name, writer) {
			parted.others++
			continue
		}
		if writer == "" && run {
			_ = writeScheduledBackupWriter(store, scheduledBackupStoreJoin(snapshots, name), ownership.writers.own)
		}
		parted.own = append(parted.own, name)
	}
	return parted
}

// folderSnapshotsOf counts the whole backups a folder target holds now, as
// folderSnapshotsPresent does, parted into this server's and other
// servers'.
func folderSnapshotsOf(app core.App, folder string) (own int, others int, read bool) {
	if strings.TrimSpace(folder) == "" {
		return 0, 0, false
	}
	counted, answered := readBackupFolderSoon("backups by server", folder, func() *[2]int { return countFolderSnapshotsOf(app, folder) })
	if !answered || counted == nil {
		return 0, 0, false
	}
	return counted[0], counted[1], true
}

// countFolderSnapshotsOf counts this server's and the others', nil for a
// folder it can't read.
func countFolderSnapshotsOf(app core.App, folder string) *[2]int {
	store := newFolderBackupStore(folder)
	names, err := wholeScheduledBackupSnapshotsListed(store, scheduledBackupRootName)
	if errors.Is(err, fs.ErrNotExist) {
		return &[2]int{}
	}
	if err != nil {
		return nil
	}
	ownership, err := scheduledBackupOwnershipOf(app, store, scheduledBackupRootName)
	if err != nil {
		return nil
	}
	parted := scheduledBackupSnapshotsOf(store, scheduledBackupRootName, names, ownership, false)
	return &[2]int{len(parted.own), parted.others}
}

// markOtherServerSnapshots marks the snapshots of a place's list another
// server wrote, by the writer each names, and those whose writer can't be
// read: the restore list shows them apart from this server's, so another
// server's backup isn't taken for one of its own.
func markOtherServerSnapshots(app core.App, store scheduledBackupStore, snapshots []administratorScheduledBackupSnapshot) error {
	ownership, err := scheduledBackupOwnershipOf(app, store, scheduledBackupRootName)
	if err != nil {
		return err
	}
	root := scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName)
	server, err := scheduledBackupServerOf(app)
	if err != nil {
		return err
	}
	for index := range snapshots {
		name := snapshots[index].Name
		path := scheduledBackupStoreJoin(root, name)
		writer, err := readScheduledBackupWriter(store, path)
		snapshots[index].OtherServer = err != nil || !ownership.own(name, writer)
		// Another copy of this server is told apart from a strange server.
		snapshots[index].OtherCopy = snapshots[index].OtherServer && scheduledBackupOfServer(store, path, server)
	}
	return nil
}
