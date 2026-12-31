package app

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// A backup folder holds "Leafen backups/snapshots/<time>/", one folder per
// snapshot: the database as it was at one moment (data.db.gz), each
// service's file the same way (scheduled_backup_snapshot_services.go), and
// snapshot.json, which names every other kept file of the data folder by its
// content. Contents sit once in "Leafen backups/blobs/sha256/<ab>/<hash>",
// shared by every snapshot that has them, so a run adds only what is new. A
// snapshot is written as ".incomplete-<time>" and takes its name only when
// whole, and a file's content takes its name only once copied, so a folder
// another program syncs never shows a part as the whole.
const (
	scheduledBackupRootName      = "Leafen backups"
	scheduledBackupSnapshotsName = "snapshots"
	// scheduledBackupSnapshotLayout names a snapshot by when it was begun, so they sort by it.
	scheduledBackupSnapshotLayout   = "20060102T150405Z"
	scheduledBackupBlobsName        = "blobs"
	scheduledBackupManifestName     = "snapshot.json"
	scheduledBackupDatabaseName     = "data.db.gz"
	scheduledBackupFormat           = "leafen.folder-snapshot"
	scheduledBackupFormatVersion    = 1
	scheduledBackupIncompletePrefix = ".incomplete-"
	scheduledBackupIncomingPrefix   = ".incoming-"
	// A part a run left behind when it stopped is cleared once this old.
	scheduledBackupAbandonedAge = 24 * time.Hour
)

// What of the data folder a snapshot leaves out: the database, written apart
// at one moment; the log database; what PocketBase leaves out of its own
// backups; and the work folders of exports, which make again. Of the
// imports' it holds the files of those under way (import_files_carried.go).
var scheduledBackupLeftOut = map[string]bool{
	"data.db": true, "data.db-wal": true, "data.db-shm": true, "data.db-journal": true,
	"auxiliary.db": true, "auxiliary.db-wal": true, "auxiliary.db-shm": true, "auxiliary.db-journal": true,
	core.LocalBackupsDirName: true, core.LocalTempDirName: true, leafenTempDirName: true, core.LocalNotifyDirName: true,
	core.LocalAutocertCacheDirName: true, "lost+found": true,
	workspaceExportDirectory: true, instanceProductExportDirectory: true, workspaceImportFormerDirectory: true, "tmp": true,
}

type scheduledBackupManifest struct {
	Format        string                 `json:"format"`
	FormatVersion int                    `json:"formatVersion"`
	CreatedAt     string                 `json:"createdAt"`
	SchemaVersion int                    `json:"schemaVersion"`
	Release       string                 `json:"release"`
	Database      scheduledBackupEntry   `json:"database"`
	Files         []scheduledBackupEntry `json:"files"`
	// Services are the services' files, each packed beside the database;
	// a snapshot from before they were holds the documents alone.
	Services []scheduledBackupServiceEntry `json:"services,omitempty"`
}

// scheduledBackupEntry is one file of the data folder: where it goes, and its
// content's SHA-256 and size. The database's is that of data.db unpacked. In
// a sealed folder, blob names the content.
type scheduledBackupEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	Blob   string `json:"blob,omitempty"`
}

type scheduledBackupOutcome struct {
	Snapshot       string
	ManifestSHA256 string
	AddedBytes     int64
	Snapshots      int
	// Earlier snapshots it found unsealed and sealed (scheduled_backup_reseal.go).
	SealedEarlier int
	// Snapshots there whose writer couldn't be read, which it left as they
	// are, and why the first couldn't (scheduled_backup_writer.go).
	WritersUnread    int
	WritersUnreadWhy error
	// The damaged keys kept at the place since this server's last backup
	// there, "" for none (scheduled_backup_keys_damaged.go).
	KeysKeptAside string
}

func scheduledBackupBlobPath(root, digest string) string {
	return filepath.Join(root, scheduledBackupBlobsName, "sha256", digest[:2], digest)
}

// scheduledBackupBlobStorePath is a content's place in a store, under root.
func scheduledBackupBlobStorePath(root, digest string) string {
	return scheduledBackupStoreJoin(root, scheduledBackupBlobsName, "sha256", digest[:2], digest)
}

// scheduledBackupBlobFolder is the folder of the contents whose names begin
// with a byte.
func scheduledBackupBlobFolder(root string, first byte) string {
	return scheduledBackupStoreJoin(root, scheduledBackupBlobsName, "sha256", hex.EncodeToString([]byte{first}))
}

// writeScheduledBackupSnapshot writes one snapshot of the data folder into
// a backup folder, then keeps the newest `keep` snapshots and the contents
// they name.
func writeScheduledBackupSnapshot(ctx context.Context, app core.App, folder string, keep int, password string, now time.Time) (scheduledBackupOutcome, error) {
	return writeScheduledBackupSnapshotWith(ctx, app, newFolderBackupStore(folder), keep, passwordBackupSecret(password), now)
}

// writeScheduledBackupSnapshotTo writes a snapshot sealed by a password
// alone, or unsealed with none.
func writeScheduledBackupSnapshotTo(ctx context.Context, app core.App, store scheduledBackupStore, keep int, password string, now time.Time) (scheduledBackupOutcome, error) {
	return writeScheduledBackupSnapshotWith(ctx, app, store, keep, passwordBackupSecret(password), now)
}

// writeScheduledBackupSnapshotTo writes one snapshot into a store, then
// keeps the newest `keep` snapshots and the contents they name.
func writeScheduledBackupSnapshotWith(ctx context.Context, app core.App, store scheduledBackupStore, keep int, secret scheduledBackupSecret,
	now time.Time) (outcome scheduledBackupOutcome, err error) {
	root := scheduledBackupRootName
	snapshots := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	if err := store.MakeDir(snapshots); err != nil {
		return scheduledBackupOutcome{}, err
	}
	if secret.Opened {
		return scheduledBackupOutcome{}, errScheduledBackupPlaceOpened
	}
	if err := mendScheduledBackupKeys(ctx, app, store, root); err != nil {
		return scheduledBackupOutcome{}, err
	}
	if foreign, err := scheduledBackupPlaceForeign(app, store, root, secret); err != nil {
		return scheduledBackupOutcome{}, err
	} else if foreign {
		return scheduledBackupOutcome{}, errScheduledBackupPlaceForeign
	}
	// With a secret, everything the snapshot writes is sealed.
	var key *scheduledBackupKey
	if !secret.empty() {
		found, err := scheduledBackupKeyIn(store, root, secret, true)
		if err != nil {
			return scheduledBackupOutcome{}, err
		}
		key = found
		settleBackupKeyRecord(ctx, app)
	}
	name := now.UTC().Format(scheduledBackupSnapshotLayout)
	for suffix := 2; scheduledBackupStoreExists(store, scheduledBackupStoreJoin(snapshots, name)); suffix++ {
		name = fmt.Sprintf("%s-%d", now.UTC().Format(scheduledBackupSnapshotLayout), suffix)
	}
	// Which snapshots are this server's, read before its own is written
	// (scheduled_backup_writer.go).
	ownership, err := scheduledBackupOwnershipOf(app, store, root)
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	incomplete := scheduledBackupStoreJoin(snapshots, scheduledBackupIncompletePrefix+name)
	// What a run left under this name as its place went (scheduled_backup_place_went.go).
	if err := store404(store.RemoveAll(incomplete)); err != nil {
		return scheduledBackupOutcome{}, err
	}
	if err := store.MakeDir(incomplete); err != nil {
		return scheduledBackupOutcome{}, err
	}
	published := false
	defer func() {
		if !published {
			_ = store.RemoveAll(incomplete)
			err = backupPlaceWentMidway(err)
		}
	}()
	if err := writeScheduledBackupWriter(store, incomplete, ownership.writers.own); err != nil {
		return scheduledBackupOutcome{}, err
	}
	server, err := scheduledBackupServerOf(app)
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	if err := writeScheduledBackupServer(store, incomplete, server); err != nil {
		return scheduledBackupOutcome{}, err
	}

	dataRoot, err := filepath.Abs(app.DataDir())
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	// What it goes through in all, for the run's progress: the files, and
	// the SQLite files as they are before they are copied.
	progress := backupProgressFrom(ctx)
	if progress != nil {
		progress.total(countScheduledBackupFiles(ctx, app, dataRoot))
		progress.total(countScheduledBackupDataFiles(dataRoot))
	}
	progress.step(backupProgressStepFiles, 0, 0)
	kept := &scheduledBackupFiles{app: app, store: store, root: root, key: key, seen: now.UnixMilli(), progress: progress,
		found: scheduledBackupFilesFound{dataDir: app.DataDir()}, held: scheduledBackupHeldBeside(store, incomplete)}
	defer kept.found.drop()
	database, services := scheduledBackupEntry{}, []scheduledBackupServiceEntry{}
	// Each file is asked of the store once, whatever times the folder is
	// gone through.
	err = readDataFolder(ctx, app, dataRoot, dataFolderWalk{leavesOut: dataFolderLeftOut, keep: kept.keep}, func() error {
		// Each service's file, packed beside the database (scheduled_backup_snapshot_services.go).
		if services, err = writeScheduledBackupServices(ctx, app, store, incomplete, key); err != nil {
			return err
		}
		if database, err = writeScheduledBackupDatabase(ctx, app, store, scheduledBackupStoreJoin(incomplete, key.fileName(scheduledBackupDatabaseName)), key); err != nil {
			return err
		}
		progress.step(backupProgressStepFiles, 0, 0)
		return nil
	})
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	if err := kept.forgetGone(); err != nil {
		return scheduledBackupOutcome{}, err
	}
	progress.step(backupProgressStepFinishing, 0, 0)
	// A restore reads the backup by it: one not read makes no backup.
	schemaVersion, err := dataSchemaVersion(app)
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	// The list goes there a file at a time (scheduled_backup_manifest_write.go).
	digest, err := writeScheduledBackupManifestAt(store, scheduledBackupStoreJoin(incomplete, key.fileName(scheduledBackupManifestName)), key,
		scheduledBackupManifest{
			Format: scheduledBackupFormat, FormatVersion: scheduledBackupFormatVersion,
			CreatedAt: now.UTC().Format(time.RFC3339), SchemaVersion: schemaVersion, Release: leafenReleaseVersion,
			Database: database, Services: services,
		}, kept.found.each)
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	if err := store.Sync(incomplete); err != nil {
		return scheduledBackupOutcome{}, err
	}
	if err := store.Rename(incomplete, scheduledBackupStoreJoin(snapshots, name)); err != nil {
		return scheduledBackupOutcome{}, err
	}
	published = true
	if err := store.Sync(snapshots); err != nil {
		return scheduledBackupOutcome{}, err
	}
	// Sealed, it seals the unsealed snapshots it keeps before the prune
	// clears their unsealed contents.
	sealedEarlier := 0
	if key != nil {
		sealedEarlier = sealEarlierScheduledBackups(ctx, app, store, root, keep, key, ownership, now)
	}
	pruned, err := pruneScheduledBackups(store, root, app.DataDir(), name, keep, key, ownership, now)
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	nameServerOfScheduledBackups(store, root, pruned.own, server)
	packed, err := scheduledBackupPackedBytes(store, scheduledBackupStoreJoin(snapshots, name), key, services)
	if err != nil {
		return scheduledBackupOutcome{}, err
	}
	return scheduledBackupOutcome{
		Snapshot: name, ManifestSHA256: digest, AddedBytes: kept.added + packed, Snapshots: len(pruned.own),
		SealedEarlier: sealedEarlier, WritersUnread: pruned.unread, WritersUnreadWhy: pruned.unreadWhy,
		KeysKeptAside: backupKeysKeptAsideSinceLast(app, store, root),
	}, nil
}

// writeScheduledBackupDatabase copies the database as it is at one moment
// (VACUUM INTO, which leaves writers working) and packs it into target,
// sealed with a key.
func writeScheduledBackupDatabase(ctx context.Context, app core.App, store scheduledBackupStore, target string, key *scheduledBackupKey) (scheduledBackupEntry, error) {
	progress := backupProgressFrom(ctx)
	progress.step(backupProgressStepDatabase, 0, 0)
	entry, err := packScheduledBackupDataFile(ctx, app, store, target, key, datafiles.DocumentsFile, copyDocuments(app))
	if err != nil {
		return scheduledBackupEntry{}, err
	}
	progress.done(0, 1)
	entry.Path = datafiles.DocumentsFile
	return entry, nil
}

// packScheduledBackupDataFile packs the file of the data set called name,
// copied at one moment by copy, into target, sealed with a key
// (datafiles.Pack).
func packScheduledBackupDataFile(ctx context.Context, app core.App, store scheduledBackupStore, target string, key *scheduledBackupKey,
	name string, copy func(context.Context, string) error) (scheduledBackupEntry, error) {
	progress := backupProgressFrom(ctx)
	counted := dataFileBytes(app.DataDir(), name)
	output, err := store.Create(target)
	if err != nil {
		return scheduledBackupEntry{}, err
	}
	sealed, err := key.writer(output)
	if err != nil {
		return scheduledBackupEntry{}, errors.Join(err, output.Close())
	}
	digest, bytes, packErr := datafiles.Pack(ctx, copy, leafenTempDir(app.DataDir()), sealed, func(source io.Reader, size int64) io.Reader {
		// Counted as it was before its copy, which is as large or smaller.
		progress.total(size-counted, 0)
		return progress.reader(source)
	})
	if err := errors.Join(packErr, sealed.Close(), output.Close()); err != nil {
		return scheduledBackupEntry{}, err
	}
	return scheduledBackupEntry{SHA256: digest, Bytes: bytes}, nil
}

// readScheduledBackupManifest reads the list of a snapshot folder on the
// server's own file system.
func readScheduledBackupManifest(snapshot string, key *scheduledBackupKey) (scheduledBackupManifest, error) {
	return readScheduledBackupManifestIn(newFolderBackupStore(snapshot), "", key)
}

// readScheduledBackupManifestIn reads a snapshot's list, opening a sealed
// one with the key; a key that isn't its own refuses it.
func readScheduledBackupManifestIn(store scheduledBackupStore, snapshot string, key *scheduledBackupKey) (scheduledBackupManifest, error) {
	return visitScheduledBackupManifestIn(store, snapshot, key, nil)
}

// visitScheduledBackupManifestIn reads a snapshot's list as
// readScheduledBackupManifestIn does, each file it names handed to file
// (scheduled_backup_manifest_read.go).
func visitScheduledBackupManifestIn(store scheduledBackupStore, snapshot string, key *scheduledBackupKey,
	file func(scheduledBackupEntry) error) (scheduledBackupManifest, error) {
	manifest, _, err := readScheduledBackupManifestAt(store, scheduledBackupStoreJoin(snapshot, scheduledBackupManifestName), nil, file)
	if !errors.Is(err, fs.ErrNotExist) {
		return manifest, err
	}
	if key == nil {
		return scheduledBackupManifest{}, errScheduledBackupPassword
	}
	manifest, _, err = readScheduledBackupManifestAt(store, scheduledBackupStoreJoin(snapshot, key.fileName(scheduledBackupManifestName)), key, file)
	return manifest, err
}

// decodeScheduledBackupManifest checks a snapshot's list as it is kept,
// opening a sealed one with the key.
func decodeScheduledBackupManifest(raw []byte, key *scheduledBackupKey) (scheduledBackupManifest, error) {
	manifest, _, err := readScheduledBackupManifestFrom(bytes.NewReader(raw), key, nil)
	return manifest, err
}

// A file's place is inside the data folder: relative, with no step out and
// none of the parts a snapshot leaves out.
func scheduledBackupEntryPathValid(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || filepath.IsAbs(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return !scheduledBackupLeftOut[strings.SplitN(path, "/", 2)[0]]
}
