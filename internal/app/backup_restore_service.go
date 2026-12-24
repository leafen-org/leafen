package app

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/datafiles"
)

// Putting one service's file back from a backup, leaving the rest of the
// server's data as it is, into the data folder of a server that is stopped:
//
//	leafen restore-service messenger --input <backup zip or snapshot folder> --sha256 <its receipt>
//
// The file it replaces goes aside into the backups folder's service-restores
// (data_files.go), with the service's files in the large-file folder when
// it keeps some, which come back as the backup held them; either both are
// switched or neither (backup_restore_service_switch.go). The server's
// audit log keeps a line of it, and the server
// upgrades the restored file as it starts if it needs it. The documents'
// data.db holds every account, login and server setting with the pages:
// it goes back only with a whole restore (restore), which brings those back
// too.

// serviceRestoreReceipt is what restore-service prints: the service, its file
// put back and the step it is at, where what it replaced went — its files
// too, where they stayed on a disk of their own —, and the backup's receipt.
type serviceRestoreReceipt struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Path    string `json:"path"`
	Version int    `json:"version"`
	Before  string `json:"before,omitempty"`
	// FilesBefore is where its files before are when they aren't in Before.
	FilesBefore string `json:"filesBefore,omitempty"`
	SHA256      string `json:"sha256"`
}

func restoreServiceCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var input, expectedSHA256, passwordFile, codeFile string
	command := &cobra.Command{
		Use:          "restore-service <service>",
		Short:        "Restore one service's data from a backup, leaving the rest of the server's data as it is",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(command *cobra.Command, args []string) error {
			secret, err := restoreSecretOf(passwordFile, codeFile)
			if err == nil {
				ctx, said := sayCommandProgress(command.Context(), command.ErrOrStderr(), commandChecksBackup)
				var receipt serviceRestoreReceipt
				receipt, err = restoreServiceFromBackup(ctx, pb, args[0], input, expectedSHA256, secret)
				if said(); err == nil {
					return json.NewEncoder(command.OutOrStdout()).Encode(receipt)
				}
			}
			// A stop gives it up only before the service's file is switched; what
			// fails from there on says so itself.
			if errors.Is(err, context.Canceled) {
				err = commandStoppedSaid(command.Context(), err, "the service's data is as it was")
			}
			return fmt.Errorf("%s: %w", errorCodeRestoreFailed, err)
		},
	}
	command.Flags().StringVar(&input, "input", "", "a Leafen backup zip, or a folder snapshot")
	command.Flags().StringVar(&expectedSHA256, "sha256", "",
		"expected backup SHA-256 receipt (required for a zip; for a folder snapshot, its snapshot.json's)")
	command.Flags().StringVar(&passwordFile, "password-file", "",
		"a file whose first line is an encrypted backup's password (or set "+scheduledBackupPasswordEnv+")")
	command.Flags().StringVar(&codeFile, "recovery-code-file", "",
		"a file whose first line is an encrypted backup's recovery code (or set "+scheduledBackupRecoveryCodeEnv+")")
	_ = command.MarkFlagRequired("input")
	return serverData(command)
}

// restoreSecretOf is a sealed backup's recovery code and password: each a
// file's first line, or the environment's, never an argument others could
// read.
func restoreSecretOf(passwordFile, codeFile string) (scheduledBackupSecret, error) {
	firstLine := func(path, fallback string) (string, error) {
		if path == "" {
			return fallback, nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(strings.SplitN(string(raw), "\n", 2)[0], "\r"), nil
	}
	password, err := firstLine(passwordFile, os.Getenv(scheduledBackupPasswordEnv))
	if err != nil {
		return scheduledBackupSecret{}, err
	}
	code, err := firstLine(codeFile, os.Getenv(scheduledBackupRecoveryCodeEnv))
	return scheduledBackupSecret{Password: password, Code: code}, err
}

// restoreServiceFromBackup puts a service's file from a backup in place of
// the one in the data folder, holding the folder's lock meanwhile so no
// server serves it.
func restoreServiceFromBackup(ctx context.Context, pb *pocketbase.PocketBase, service, input, expectedSHA256 string,
	secret scheduledBackupSecret) (serviceRestoreReceipt, error) {
	if service == datafiles.Documents {
		return serviceRestoreReceipt{}, fmt.Errorf("%w: run restore into a fresh data folder", datafiles.ErrWholeOnly)
	}
	file, ok := datafiles.Lookup(service)
	inputPath, err := filepath.Abs(strings.TrimSpace(input))
	if err != nil || strings.TrimSpace(input) == "" {
		return serviceRestoreReceipt{}, errors.New("input path is required")
	}
	if pathWithin(pb.DataDir(), inputPath) {
		return serviceRestoreReceipt{}, errors.New("input path must be outside the Leafen data root")
	}
	if err := holdServerDataLock(pb.DataDir()); err != nil {
		return serviceRestoreReceipt{}, fmt.Errorf("the data folder %s: %w", pb.DataDir(), err)
	}
	// One restore waits at a time: what waits would undo this one, or take its place.
	if pending, err := waitingStartWork(pb.DataDir()); err != nil {
		return serviceRestoreReceipt{}, err
	} else if pending != nil {
		return serviceRestoreReceipt{}, fmt.Errorf("%s waits for the server's next start: %s, then stop it and run this again; nothing was restored",
			pending.named(), serverStartWords())
	}
	forget := func() {}
	if !ok {
		// An app the platform's records name, whose own data never came here.
		found, undo, err := datafiles.FindNamed(ctx, pb.DataDir(), service)
		if err != nil {
			return serviceRestoreReceipt{}, err
		} else if found.Name == "" {
			return serviceRestoreReceipt{}, fmt.Errorf("no service named %q keeps its data in a file of its own on this server", service)
		}
		file, forget = found, undo
	}
	receipt, err := restoreServiceData(ctx, pb, file, inputPath, strings.ToLower(strings.TrimSpace(expectedSHA256)), secret)
	if err != nil {
		forget()
		return serviceRestoreReceipt{}, serviceAsItWas(service, err)
	}
	// The switch kept its record, which the server's page says too (backup_restore_service_screen.go).
	auditServiceRestores(pb)
	return receipt, nil
}

// restoreServiceData puts the service's file, and its files when it keeps
// some, together from the backup and switches them in. Until the switch,
// which a stop no longer gives up, what fails leaves the service as it was.
func restoreServiceData(ctx context.Context, pb *pocketbase.PocketBase, file datafiles.File, input, expectedSHA256 string,
	secret scheduledBackupSecret) (serviceRestoreReceipt, error) {
	dataDir := pb.DataDir()
	if serviceSwitchWaits(dataDir) {
		return serviceRestoreReceipt{}, errServiceSwitchHalf
	}
	work, err := serverSpoolDir(dataDir, "restore-service")
	if err != nil {
		return serviceRestoreReceipt{}, err
	}
	defer os.RemoveAll(work)
	copied := filepath.Join(work, file.Name)
	files, err := takeServiceFiles(dataDir, file.Service)
	if err != nil {
		return serviceRestoreReceipt{}, err
	}
	sha256, made, err := takeServiceFileFromBackup(ctx, input, expectedSHA256, secret, file, copied, files)
	if err != nil {
		files.drop()
		return serviceRestoreReceipt{}, err
	}
	backupProgressFrom(ctx).step(backupProgressStepFinishing, 0, 0)
	change, version, err := switchServiceIn(ctx, dataDir, file, copied, files, serviceSwitch{Snapshot: filepath.Base(input), Made: made, At: time.Now().UnixMilli(), CommandLine: true}, nil)
	if err != nil {
		return serviceRestoreReceipt{}, err
	}
	return serviceRestoreReceipt{Status: "restored", Service: file.Service, Path: filepath.Join(dataDir, file.Name), Version: version,
		Before: change.beforeIn(dataDir), FilesBefore: change.filesBeforeIn(dataDir), SHA256: sha256}, nil
}

// serviceAsItWas is why a service's restore failed, with what that left: its
// data, and its files, as they were, but where the switch stopped halfway.
func serviceAsItWas(service string, err error) error {
	if errors.Is(err, errServiceSwitchHalf) || errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("%w; %s's data is as it was", err, service)
}

// takeServiceFileFromBackup copies a service's file out of a backup — a zip,
// or a folder snapshot — to target, with its files' bytes when the service
// keeps some (files, nil for one that keeps none), and says the backup's
// receipt, and when it was made where it does (data_moment.go). It is given
// up once ctx ends.
func takeServiceFileFromBackup(ctx context.Context, input, expectedSHA256 string, secret scheduledBackupSecret, file datafiles.File, target string,
	files *serviceFilesTake) (sha256, made string, _ error) {
	holdsNone := fmt.Errorf("the backup holds no file of %s: it was made before %s kept one, or holds the documents alone", file.Service, file.Service)
	info, err := os.Stat(input)
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		source, err := openScheduledBackupSnapshot(input, expectedSHA256, secret)
		if errors.Is(err, errScheduledBackupNotSnapshot) {
			return "", "", restoreFolderNotSnapshot(input)
		}
		if err != nil {
			return "", "", err
		}
		source.store = storeReadUntil{scheduledBackupStore: source.store, ctx: ctx}
		entry, ok := source.manifest.serviceEntry(file.Service)
		if !ok {
			return "", "", holdsNone
		}
		source.progress = backupProgressFrom(ctx)
		source.progress.step(backupProgressStepDatabase, entry.Bytes, 1)
		if err := source.unpackService(entry, target); err != nil {
			return "", "", err
		}
		source.progress.done(0, 1)
		return source.manifestSHA256, source.manifest.CreatedAt, files.fromSnapshot(source)
	}
	if !sha256Pattern.MatchString(expectedSHA256) {
		return "", "", errors.New("a valid backup SHA-256 receipt is required")
	}
	actual, _, err := fileSHA256Until(ctx, input)
	if err != nil {
		return "", "", err
	}
	if actual != expectedSHA256 {
		return "", "", fmt.Errorf("backup SHA-256 receipt does not match: the file's is %s; give --sha256 the one its backup printed, or copy the file again whole", actual)
	}
	manifest, err := readBackupArchive(input)
	if err != nil {
		return "", "", err
	}
	if _, ok := manifest.Entry(file.Service); !ok || manifest.DocumentsOnly() {
		return "", "", holdsNone
	}
	if err := extractBackupArchiveFile(ctx, input, file.Name, target); err != nil {
		return "", "", err
	}
	return actual, momentSaid(manifest.Made), files.fromArchive(ctx, input)
}

// extractBackupArchiveFile copies the entry at a zip's top by name to target.
func extractBackupArchiveFile(ctx context.Context, archivePath, name, target string) error {
	held := false
	if err := eachBackupZipFile(archivePath, func(entry *zip.File) error {
		if entry.Name != name {
			return nil
		}
		held = true
		progress := backupProgressFrom(ctx)
		progress.step(backupProgressStepDatabase, int64(entry.UncompressedSize64), 1)
		source, err := entry.Open()
		if err != nil {
			return err
		}
		defer source.Close()
		output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(output, progress.reader(contextReader{ctx: ctx, source: source}))
		err = errors.Join(copyErr, output.Sync(), output.Close())
		if err != nil {
			return err
		}
		progress.done(0, 1)
		return fs.SkipAll
	}); err != nil || held {
		return err
	}
	return fmt.Errorf("the backup holds no %s", name)
}
