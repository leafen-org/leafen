package app

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"
)

// Restoring the continuous replica from the command line, into a fresh data
// folder (replica_restore.go): taken over, or, while the server that writes
// it still sends to it, or with --test, a copy kept apart that writes
// nothing to the place it came from.

// replicaRestoreFlags are the restore command's flags for a replica.
type replicaRestoreFlags struct{ on, copyApart, takeOver bool }

func (flags *replicaRestoreFlags) add(command *cobra.Command) {
	command.Flags().BoolVar(&flags.on, "replica", false,
		"restore the continuous replica: from the \""+scheduledBackupRootName+"\" folder given as --input, or from the place the backup environment names; "+
			"it is taken over unless the server that writes it still sends to it, which keeps the restored data a copy apart")
	command.Flags().BoolVar(&flags.copyApart, "test", false,
		"with --replica: restore a copy kept apart, with backups and replication off, never taking the replica over")
	command.Flags().BoolVar(&flags.takeOver, "take-over", false,
		"with --replica: take the replica over even while the server that writes it still sends to it; that server then saves no more changes")
}

// given is whether any of them was.
func (flags replicaRestoreFlags) given() bool { return flags.on || flags.copyApart || flags.takeOver }

// restore restores the replica as the flags say.
func (flags replicaRestoreFlags) restore(ctx context.Context, pb *pocketbase.PocketBase, input string, secret scheduledBackupSecret) (replicaRestoreReceipt, error) {
	switch {
	case !flags.on:
		return replicaRestoreReceipt{}, errors.New("--test and --take-over go with --replica")
	case flags.copyApart && flags.takeOver:
		return replicaRestoreReceipt{}, errors.New("give --test or --take-over, not both")
	case flags.copyApart:
		return restoreReplicaIntoFreshRoot(ctx, pb, input, secret, replicaRestoreCopy)
	case flags.takeOver:
		return restoreReplicaIntoFreshRoot(ctx, pb, input, secret, replicaRestoreTakeOver)
	}
	return restoreReplicaIntoFreshRoot(ctx, pb, input, secret, replicaRestoreAsFound)
}

// replicaRestoreReceipt is a restore's receipt, saying whether it took the
// replica over or keeps a copy apart, and why, in words.
type replicaRestoreReceipt struct {
	restoreReceipt
	Replica string `json:"replica"`
	Note    string `json:"note"`
}

// replicaRestoreMode is how a restore from the command line takes the replica.
type replicaRestoreMode int

const (
	// replicaRestoreAsFound takes it over, unless its server still sends to
	// it: then the restored data is a copy kept apart.
	replicaRestoreAsFound replicaRestoreMode = iota
	// replicaRestoreCopy keeps the restored data apart (--test).
	replicaRestoreCopy
	// replicaRestoreTakeOver takes it over all the same (--take-over).
	replicaRestoreTakeOver
)

// What the receipt says of the replica after a restore from the command line.
const (
	replicaRestoredTakenOver = "taken-over"
	replicaRestoredCopy      = "copy"
)

// restoreReplicaIntoFreshRoot restores a replica from the command line: from
// a "Leafen backups" folder given, or else from the place the backup
// environment names, into a fresh data folder, then takes it over or keeps
// the copy apart, as mode says.
func restoreReplicaIntoFreshRoot(ctx context.Context, pb *pocketbase.PocketBase, input string, secret scheduledBackupSecret, mode replicaRestoreMode) (replicaRestoreReceipt, error) {
	var store scheduledBackupStore
	place, folderGiven := "", ""
	if strings.TrimSpace(input) != "" {
		folder, err := filepath.Abs(strings.TrimSpace(input))
		if err != nil {
			return replicaRestoreReceipt{}, err
		}
		if pathWithin(pb.DataDir(), folder) {
			return replicaRestoreReceipt{}, errors.New("input path must be outside the Leafen data root")
		}
		// The folder given is "Leafen backups" itself; the store is the
		// folder holding it.
		if filepath.Base(folder) != scheduledBackupRootName {
			folder = filepath.Join(folder, scheduledBackupRootName)
		}
		if _, err := os.Stat(filepath.Join(folder, replicaFolderName)); errors.Is(err, fs.ErrNotExist) {
			// A data folder given says so, and how to start on it.
			if said := dataFolderNotBackup(filepath.Clean(strings.TrimSpace(input))); said != "" {
				return replicaRestoreReceipt{}, errors.New(said)
			}
			return replicaRestoreReceipt{}, errors.New("the folder holds no replica")
		}
		store = newAnsweringBackupFolder(pb, newFolderBackupStore(filepath.Dir(folder)))
		folderGiven = filepath.Dir(folder)
		place = replicaPlace(storedScheduledBackup{Target: scheduledBackupTargetFolder, Folder: filepath.Dir(folder)})
	} else {
		// Before the start, into a folder with no database, the environment's place alone.
		stored, err := withScheduledBackupEnvironment(storedScheduledBackup{}), error(nil)
		if pb.IsBootstrapped() {
			stored, err = loadScheduledBackup(pb)
		}
		if err != nil {
			return replicaRestoreReceipt{}, err
		}
		if !stored.SetByEnvironment {
			return replicaRestoreReceipt{}, errors.New("give the backup folder with --input, or name the place in the backup environment")
		}
		// A takeover is written whole, whenever a stop comes.
		if store, err = openScheduledBackupStore(context.WithoutCancel(ctx), pb, stored); err != nil {
			return replicaRestoreReceipt{}, err
		}
		place = replicaPlace(stored)
	}
	defer closeScheduledBackupStore(store)
	source, err := readReplicaSource(store, secret)
	if err != nil {
		return replicaRestoreReceipt{}, err
	}
	if source.owner == nil {
		return replicaRestoreReceipt{}, errors.New("there's no replica in this place")
	}
	if !source.readable {
		if secret.empty() {
			return replicaRestoreReceipt{}, errScheduledBackupSealed
		}
		return replicaRestoreReceipt{}, scheduledBackupNotOpened(store, scheduledBackupRootName, secret)
	}
	if err := requireFreshRestoreTarget(pb); err != nil {
		return replicaRestoreReceipt{}, err
	}
	// Watched from before the replica is put together, so a large one waits
	// no longer for it.
	watch := watchReplicaPrimary(ctx, source, "")
	var bytes int64
	replica, note := replicaRestoredTakenOver, ""
	// Its audit line names it as a replica's restore in the app is named (replicaRestoreName).
	// A stop gives it up as it is put together: past that it may have taken the replica over.
	dataRoot, err := restoreDataRoot(context.WithoutCancel(ctx), pb, replicaRestoreName(time.Now()), func(extractedRoot string) error {
		var assembleErr error
		reading := *source
		reading.store = storeReadUntil{scheduledBackupStore: store, ctx: ctx}
		_, bytes, assembleErr = reading.assemble(ctx, pb, extractedRoot)
		if assembleErr != nil {
			return restoreStoppedSaid(assembleErr, restoreDamagedReplicaMessage)
		}
		if folderGiven != "" {
			if err := keepBackupFolderAfterRestore(filepath.Join(extractedRoot, dataDatabaseFile), folderGiven); err != nil {
				return err
			}
		}
		switch mode {
		case replicaRestoreCopy:
			replica, note = replicaRestoredCopy, "Restored as a copy kept apart: it doesn't take the replica over, and its backups and replication are off, so it writes nothing to the place it came from."
		case replicaRestoreAsFound:
			sending, err := watch.sending(ctx)
			if err != nil {
				return err
			}
			if sending {
				replica, note = replicaRestoredCopy, "The server that writes this replica is still sending changes to it, so it wasn't taken over — that server would save no more changes. "+
					"This is a copy kept apart, with its backups and replication off. To take the replica over, stop that server and restore again, or restore with --take-over."
			}
		}
		if replica == replicaRestoredCopy {
			return keepReplicaCopyApart(filepath.Join(extractedRoot, dataDatabaseFile))
		}
		note = "This server took the replica over: the server that wrote it takes no more changes once it reads that, and this one replicates there from its start."
		// The restored folder carries this server's mark, now the owner's.
		return source.takeOver(extractedRoot, place)
	})
	if err != nil {
		return replicaRestoreReceipt{}, err
	}
	return replicaRestoreReceipt{restoreReceipt{Status: "restored", Path: dataRoot, Bytes: bytes}, replica, note}, nil
}

// keepReplicaCopyApart turns off, in a restored database, what would write to
// the place it came from — its backups and its replication — so a copy made
// to look at leaves the server that writes the replica as it was.
func keepReplicaCopyApart(database string) error {
	db, err := sql.Open("sqlite", "file:"+database+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE leafen_scheduled_backups SET enabled = 0, replication_enabled = 0, standby_enabled = 0,
		revision = revision + 1 WHERE id = 'default'`)
	return errors.Join(err, db.Close())
}
