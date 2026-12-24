package app

import (
	"database/sql"
	"errors"
)

// What restoring and pruning read of the replica's file list
// (replica_files.go).

// replicaFileNames hands over the name of each content the replica's list
// names, for the snapshots' pruning to keep.
func replicaFileNames(store scheduledBackupStore, root string, key *scheduledBackupKey, dataDir string, name func(string) error) error {
	listed, err := gatherReplicaFiles(store, root, key, dataDir)
	if err != nil {
		return err
	}
	defer listed.drop()
	// What a piece that is gone named is kept with the rest: the server that
	// writes the replica lists it again.
	if listed.gap {
		return errReplicaListGap
	}
	return listed.each(func(file scheduledBackupEntry) error {
		if file.Blob != "" {
			return name(file.Blob)
		}
		return name(file.SHA256)
	})
}

// keepBackupFolderAfterRestore gives a restored database the backup folder
// this server reached the replica at, where the server that wrote it named
// another: a folder may be mounted at another path on each machine. Places
// with an address (WebDAV, S3) are the same everywhere and stay as they
// are, with their keys.
func keepBackupFolderAfterRestore(database, folder string) error {
	if folder == "" {
		return nil
	}
	db, err := sql.Open("sqlite", "file:"+database+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE leafen_scheduled_backups SET folder = ? WHERE id = 'default' AND target = ? AND folder <> ?`,
		folder, scheduledBackupTargetFolder, folder)
	return errors.Join(err, db.Close())
}
