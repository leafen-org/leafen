package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/datafiles"
)

// backupFormat and backupFormatVersion name what a backup job and its kept
// file record are; the file's own list is datafiles.Manifest's.
const (
	backupFormat           = "leafen.backup"
	backupFormatVersion    = 1
	errorCodeBackupFailed  = "LEAFEN_BACKUP_FAILED"
	errorCodeRestoreFailed = "LEAFEN_RESTORE_FAILED"
)

var sha256Pattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type backupReceipt struct {
	Status string `json:"status"`
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type restoreReceipt struct {
	Status string `json:"status"`
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func backupCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var output string
	before := &restoreTargetBefore{}
	command := &cobra.Command{
		Use:          "backup",
		Short:        "Create a complete Leafen backup",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(command *cobra.Command, _ []string) error {
			// A folder that held no data.db before the start is no server's:
			// the start made an empty one there, and its backup read as made
			// and restored as a first setup (2026-11-03 audit, --dir given an
			// empty folder or the data folder's parent). It is turned away,
			// and what the start made goes — all of it, even where the folder
			// held other Leafen entries (a backup's staging beside its zip).
			if before.noted && !before.entries["data.db"] {
				refusal := fmt.Errorf("no Leafen data in %s: give --dir the server's data folder, the one holding data.db", pb.DataDir())
				made := *before
				made.leafen = false
				return fmt.Errorf("%s: %w", errorCodeBackupFailed, errors.Join(refusal, removeRefusedRestoreTraces(pb, &made, refusal)))
			}
			ctx, said := sayCommandProgress(command.Context(), command.ErrOrStderr(), commandCountsFiles)
			receipt, err := createExternalBackup(ctx, pb, output)
			said()
			if err != nil {
				return fmt.Errorf("%s: %w%s", errorCodeBackupFailed,
					commandStoppedSaid(command.Context(), err, "no backup was made"), folderRefusalSaid(err))
			}
			return json.NewEncoder(command.OutOrStdout()).Encode(receipt)
		},
	}
	noteRestoreTargetBeforeStart(pb, command, before, nil)
	command.Flags().StringVar(&output, "output", "", "external backup zip path")
	_ = command.MarkFlagRequired("output")
	return command
}

func restoreCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var input string
	var expectedSHA256 string
	var passwordFile string
	var codeFile string
	var replica replicaRestoreFlags
	var given restoreGiven
	before := &restoreTargetBefore{}
	command := &cobra.Command{
		Use:          "restore",
		Short:        "Restore a complete Leafen backup into a fresh data root",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(command *cobra.Command, _ []string) error {
			line := restoreCommandLine{input: input, sha256: expectedSHA256, passwordFile: passwordFile, codeFile: codeFile, replica: replica}
			ctx, said := sayCommandProgress(command.Context(), command.ErrOrStderr(), commandChecksBackup)
			defer said()
			// Into a folder that holds no database it runs without the start,
			// the folder noted and what it's given checked first, as the start's
			// hook does (restore_before_start_run.go).
			if !pb.IsBootstrapped() {
				// A folder whose data is aside halfway through a restore holds none, but isn't empty (server_start_work.go).
				if _, err := waitingStartWork(pb.DataDir()); err != nil {
					return fmt.Errorf("%s: %w", errorCodeRestoreFailed, err)
				}
				noteRestoreTarget(pb.DataDir(), before)
				if err := checkRestoreCommandLine(ctx, pb.DataDir(), line, &given); err != nil {
					return err
				}
			}
			receipt, err := runRestore(ctx, pb, &given, line)
			if err != nil {
				// A refused restore leaves its target as it found it.
				return refusedRestore(command.Context(), pb, before, err)
			}
			return json.NewEncoder(command.OutOrStdout()).Encode(receipt)
		},
	}
	noteRestoreTargetBeforeStart(pb, command, before, restoreGivenBeforeStart(pb, command, &given))
	command.Flags().StringVar(&input, "input", "", "external Leafen backup zip path, or a folder snapshot")
	command.Flags().StringVar(&expectedSHA256, "sha256", "",
		"expected backup SHA-256 receipt (required for a zip; for a folder snapshot, its snapshot.json's)")
	command.Flags().StringVar(&passwordFile, "password-file", "",
		"a file whose first line is an encrypted backup's password (or set "+scheduledBackupPasswordEnv+")")
	command.Flags().StringVar(&codeFile, "recovery-code-file", "",
		"a file whose first line is an encrypted backup's recovery code (or set "+scheduledBackupRecoveryCodeEnv+")")
	replica.add(command)
	return command
}

func createExternalBackup(ctx context.Context, pb *pocketbase.PocketBase, output string) (backupReceipt, error) {
	outputPath, err := filepath.Abs(strings.TrimSpace(output))
	if err != nil || strings.TrimSpace(output) == "" {
		return backupReceipt{}, errors.New("output path is required")
	}
	if pathWithin(pb.DataDir(), outputPath) {
		return backupReceipt{}, errors.New("output path must be outside the Leafen data root")
	}
	if err := requireServicesWhole(pb); err != nil {
		return backupReceipt{}, err
	}
	return writeLeafenBackup(ctx, pb, outputPath)
}

// writeLeafenBackup writes the backup at a path outside the data folder that
// isn't there yet.
func writeLeafenBackup(ctx context.Context, pb *pocketbase.PocketBase, output string) (backupReceipt, error) {
	outputPath, err := filepath.Abs(output)
	if err != nil {
		return backupReceipt{}, err
	}
	if pathWithin(pb.DataDir(), outputPath) {
		return backupReceipt{}, errors.New("output path must be outside the Leafen data root")
	}
	if _, err := os.Stat(outputPath); err == nil {
		return backupReceipt{}, errors.New("output path already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return backupReceipt{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		return backupReceipt{}, err
	}
	destinationLease, err := acquireBackupDestinationLease(filepath.Dir(outputPath))
	if err != nil {
		return backupReceipt{}, err
	}
	defer destinationLease.Close()

	rawTemporary, err := os.CreateTemp(destinationLease.stagingRoot, backupRawTemporaryPattern)
	if err != nil {
		return backupReceipt{}, err
	}
	rawTemporaryPath := rawTemporary.Name()
	defer os.Remove(rawTemporaryPath)
	progress := backupProgressFrom(ctx)
	if progress != nil {
		bytes, files := countBackupArchiveFiles(ctx, pb.DataDir())
		progress.restart(backupProgressStepArchive, bytes, files)
	}
	made := time.Now()
	entries, packErr := packBackupArchive(ctx, pb, rawTemporary)
	rawInfo, statErr := rawTemporary.Stat()
	if err := errors.Join(packErr, statErr, rawTemporary.Close()); err != nil {
		return backupReceipt{}, err
	}

	versionedTemporary, err := os.CreateTemp(destinationLease.stagingRoot, backupVersionedTemporaryPattern)
	if err != nil {
		return backupReceipt{}, err
	}
	versionedTemporaryPath := versionedTemporary.Name()
	defer os.Remove(versionedTemporaryPath)
	progress.restart(backupProgressStepWrite, rawInfo.Size(), 0)
	writeErr := writeVersionedBackupArchive(rawTemporaryPath, entries, made, contextWriter{ctx: ctx, target: progress.writer(versionedTemporary)})
	closeErr := errors.Join(versionedTemporary.Sync(), versionedTemporary.Close())
	if err := errors.Join(writeErr, closeErr); err != nil {
		return backupReceipt{}, err
	}
	progress.restart(backupProgressStepCheck, 0, 0)
	// Only a backup a restore would take gets its name and its receipt.
	if err := validateBackupArchive(versionedTemporaryPath); err != nil {
		return backupReceipt{}, fmt.Errorf("the backup just written can't be restored, so it isn't kept: %w", err)
	}
	backupSHA256, bytesWritten, err := fileSHA256Until(ctx, versionedTemporaryPath)
	if err != nil {
		return backupReceipt{}, err
	}
	if err := errors.Join(ctx.Err(), requireOpenedData(pb.DataDir())); err != nil {
		return backupReceipt{}, err
	}
	if _, err := os.Stat(outputPath); err == nil {
		return backupReceipt{}, errors.New("output path was created during backup")
	} else if !errors.Is(err, os.ErrNotExist) {
		return backupReceipt{}, err
	}
	if err := publishNoReplace(versionedTemporaryPath, outputPath); err != nil {
		return backupReceipt{}, err
	}
	if err := syncDirectory(filepath.Dir(outputPath)); err != nil {
		return backupReceipt{}, err
	}
	return backupReceipt{
		Status: "created", Path: outputPath, Bytes: bytesWritten,
		SHA256: backupSHA256,
	}, nil
}

func restoreExternalBackup(ctx context.Context, pb *pocketbase.PocketBase, given *restoreGiven, input, expectedSHA256 string, secret scheduledBackupSecret) (restoreReceipt, error) {
	// What the start checked is taken as it was, unless the zip changed since.
	if !given.stillSo() {
		checked, err := checkRestoreGiven(ctx, pb.DataDir(), input, expectedSHA256, secret)
		if err != nil {
			return restoreReceipt{}, err
		}
		*given = checked
	}
	if given.snapshot != nil {
		return restoreScheduledBackupSnapshot(ctx, pb, given.path, *given.snapshot)
	}
	inputPath, manifest := given.path, given.manifest
	if err := requireFreshRestoreTarget(pb); err != nil {
		return restoreReceipt{}, err
	}
	dataRoot, err := restoreDataRoot(ctx, pb, &restoreEpochMarker{Backup: filepath.Base(inputPath), Made: momentSaid(manifest.Made)}, func(extractedRoot string) error {
		if err := extractBackupArchive(ctx, inputPath, extractedRoot); err != nil {
			return restoreStoppedSaid(err, restoreDamagedMessage)
		}
		// One from before its list named files holds the documents alone.
		if err := dropUnlistedDataFiles(extractedRoot, manifest); err != nil {
			return err
		}
		manifestOutput := filepath.Join(extractedRoot, filepath.FromSlash(datafiles.ManifestPath))
		if err := os.Remove(manifestOutput); err != nil {
			return err
		}
		manifestDirectory := filepath.Dir(manifestOutput)
		manifestSiblings, err := os.ReadDir(manifestDirectory)
		if err != nil {
			return err
		}
		if len(manifestSiblings) == 0 {
			if err := os.Remove(manifestDirectory); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return restoreReceipt{}, err
	}
	return restoreReceipt{Status: "restored", Path: dataRoot, Bytes: given.bytes, SHA256: given.sha256}, nil
}

// restoreDataRoot fills a folder with fill, which has the disk hold the
// stored files it puts there (restoredFiles), then puts its content in the
// data folder's place; what the data folder held, if that can't settle,
// stays as the recovery point. Both folders are in Leafen's own work folder
// in the data folder, which stays put: the data folder's parent may be a
// place the server can't write, "/" for the image's own --dir=/data
// (2026-11-12), or another disk than a data folder mounted on its own, where
// nothing renames across. The backups folder moves with the data, as it
// carries the restored data's note to take a new epoch. A restore goes only
// into a fresh folder, so the recovery point holds what its start made, and
// the work folder clears it a day on as it does what other work left. It is
// given up once ctx ends, until the backup is whole on the disk: from there
// it goes into its place. note is what it leaves for the data's first start,
// which fill may add to.
func restoreDataRoot(ctx context.Context, pb *pocketbase.PocketBase, note *restoreEpochMarker, fill func(extractedRoot string) error) (string, error) {
	dataRoot, err := filepath.Abs(pb.DataDir())
	if err != nil {
		return "", err
	}
	parent := leafenTempDir(dataRoot)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	extractedRoot, err := os.MkdirTemp(parent, "restore-extracted-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(extractedRoot)
	oldRoot, err := os.MkdirTemp(parent, "restore-old-")
	if err != nil {
		return "", err
	}
	discardOldRoot := false
	defer func() {
		if discardOldRoot {
			_ = os.RemoveAll(oldRoot)
		}
	}()
	staying, err := restoreEntriesStaying(dataRoot)
	if err != nil {
		discardOldRoot = true
		return "", err
	}
	mounted, err := stageMountedFolders(dataRoot, extractedRoot)
	if err != nil {
		discardOldRoot = true
		return "", err
	}
	// Taken back out but not all the way, what was there stays (below).
	dropMounted := mounted.drop
	defer func() { dropMounted() }()
	if err := fill(extractedRoot); err != nil {
		discardOldRoot = true
		return "", err
	}
	if err := checkRestoredDataRoot(extractedRoot); err != nil {
		discardOldRoot = true
		return "", err
	}
	// Its first start gives it a new epoch (data_epoch.go), and names the backup in its audit line; its server's
	// addresses it takes then (restore_server_facts.go).
	if err := errors.Join(markRestoredDataRootForNewEpoch(extractedRoot, *note), dropServerAddresses(extractedRoot),
		mounted.settle(extractedRoot)); err != nil {
		discardOldRoot = true
		return "", err
	}
	if err := pb.ClearBootstrap(); err != nil {
		discardOldRoot = true
		return "", err
	}
	backupProgressFrom(ctx).step(backupProgressStepFinishing, 0, 0)
	settle := func(path string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return syncWritten(path)
	}
	synchronize := func(path string) error {
		if pathWithin(extractedRoot, path) {
			return settle(path)
		}
		return syncPath(path)
	}
	publishErr := mounted.place(settle)
	if publishErr == nil {
		if publishErr = publishRestoredDataRoot(dataRoot, extractedRoot, oldRoot, synchronize, append(mounted.names(), staying...)...); publishErr != nil {
			publishErr = errors.Join(publishErr, mounted.takeBack())
		}
	}
	if err := publishErr; err != nil {
		settled, inspectErr := restorePublicationRecoverySettled(oldRoot)
		if settled = settled && mounted.settled(); !settled {
			dropMounted = func() {}
		}
		discardOldRoot = inspectErr == nil && settled
		if !discardOldRoot {
			return "", restorePublicationError{errors.Join(
				err,
				inspectErr,
				fmt.Errorf("restore recovery point retained at %s", oldRoot),
			)}
		}
		return "", err // settled back: refused as any other (restore_refusal_traces.go)
	}
	discardOldRoot = true
	return dataRoot, nil
}

func requireFreshRestoreTarget(pb *pocketbase.PocketBase) error {
	// Before the start, the folder holds no database (restore_before_start_run.go).
	for _, table := range restoreFreshTables {
		if !pb.IsBootstrapped() {
			break
		}
		var held int
		if err := pb.DB().NewQuery(restoreHeldQuery(table)).Row(&held); err != nil {
			return err
		}
		if held == 1 {
			return errRestoreTargetNotFresh
		}
	}
	// No server starts on it until this command ends.
	if pb.IsBootstrapped() {
		if err := holdServerDataLock(pb.DataDir()); errors.Is(err, errServerDataInUse) {
			return restoreTargetServed(pb.DataDir())
		} else if err != nil {
			return fmt.Errorf("the data folder %s: %w%s", pb.DataDir(), err, folderRefusalSaid(err))
		}
	}
	// A fresh database says nothing about files beside it: the target folder
	// may hold the operator's own files that the restore would move away and
	// then discard with the old root. Refuse before anything moves when the
	// folder holds an entry Leafen did not make.
	if foreign, err := restoreTargetForeignEntry(pb.DataDir()); err != nil {
		return err
	} else if foreign != "" {
		return restoreTargetForeign(foreign)
	}
	return nil
}

func restoreTargetForeign(foreign string) error {
	return fmt.Errorf("restore target is not fresh: it holds %q, which Leafen did not make; restore into an empty folder", foreign)
}

// restoreTargetForeignEntry names the first top-level entry in the data folder
// that Leafen did not create, or "" when the folder holds only Leafen's own.
// A fresh data root holds the two databases (with their -wal/-shm/-journal
// sidecars), the .notify and .secrets folders, the storage folder, and the
// temporary folders a restore makes; one a server started on, what its starts
// keep there too (restoreStartedEntries). What a computer keeps in a folder for
// itself is no one's (diskOwnEntry).
func restoreTargetForeignEntry(dataRoot string) (string, error) {
	entries, err := os.ReadDir(dataRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	_, err = os.Lstat(filepath.Join(dataRoot, dataDatabaseFile))
	started := err == nil
	for _, entry := range entries {
		name := entry.Name()
		if !restoreLeafenEntry(name, restoreEntryIsDir(dataRoot, entry)) && !diskOwnEntry(name) && !(started && restoreStartedEntries[name]) {
			return name, nil
		}
	}
	return "", nil
}

func fileSHA256(path string) (string, int64, error) {
	return fileSHA256Until(context.Background(), path)
}

// fileSHA256Until is a file's SHA-256 and size, read until ctx ends.
func fileSHA256Until(ctx context.Context, path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hasher := sha256.New()
	bytesRead, err := io.Copy(hasher, contextReader{ctx: ctx, source: file})
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), bytesRead, nil
}

// pathWithin says whether a path is root or in it, each named whole first:
// a data folder given by a relative path (--dir data) had what was in it, by
// a path as short, taken for a place outside it.
func pathWithin(root string, candidate string) bool {
	rootPath, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	candidatePath, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(rootPath, candidatePath)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
}
