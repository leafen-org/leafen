package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy of a server — its data restored on another computer to try the
// backups out — carries the server's own number (server_identity.go) and
// writes its backups under a name of its own (scheduled_backup_writer.go). In
// a place both use, each other's backups aren't one's own, and aren't a
// strange server's either: the restore screen says they are another copy's of
// this server. So a snapshot names the server too, by a digest of its number,
// beside its writer.

const scheduledBackupServerName = "server"

// scheduledBackupServerOf is the name in its snapshots of the server this one
// is, which each of its copies has too.
func scheduledBackupServerOf(app core.App) (string, error) {
	serverID, err := loadServerID(app)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte("leafen snapshot server\x00" + serverID))
	return hex.EncodeToString(digest[:12]), nil
}

func writeScheduledBackupServer(store scheduledBackupStore, snapshot, server string) error {
	return store.Replace(scheduledBackupStoreJoin(snapshot, scheduledBackupServerName), []byte(server+"\n"))
}

// scheduledBackupOfServer is whether a snapshot names server. One from before
// they named it names none, until the server that wrote it backs up again
// (nameServerOfScheduledBackups).
func scheduledBackupOfServer(store scheduledBackupStore, snapshot, server string) bool {
	raw, err := scheduledBackupStoreReadAll(store, scheduledBackupStoreJoin(snapshot, scheduledBackupServerName))
	return err == nil && strings.TrimSpace(string(raw)) == server
}

// nameServerOfScheduledBackups names the server in those of its own snapshots
// from before they named it. One it can't write stays as it is: the run is
// done, and the next tries again.
func nameServerOfScheduledBackups(store scheduledBackupStore, root string, own []string, server string) {
	for _, name := range own {
		snapshot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName, name)
		if _, err := store.Stat(scheduledBackupStoreJoin(snapshot, scheduledBackupServerName)); errors.Is(err, fs.ErrNotExist) {
			_ = writeScheduledBackupServer(store, snapshot, server)
		}
	}
}
