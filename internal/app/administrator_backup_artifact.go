package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"leafen.org/leafen/internal/servedfiles"
)

const administratorBackupContentType = "application/zip"

type expiredAdministratorBackupArtifact struct {
	JobID    string `db:"job_id"`
	Filename string `db:"filename"`
}

func (r *durableJobRunner) createAdministratorBackupArtifact(
	ctx context.Context,
	job storedJob,
	payload administratorBackupJobPayload,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := requireAdministrator(r.app, job.Owner); err != nil {
		return err
	}
	progress := startBackupProgress(r.app, backupFileProgressStoreKey, backupProgressKindFile, job.ID)
	artifact, err := buildAdministratorBackupArtifact(withBackupProgress(ctx, progress), r.app, job)
	endBackupProgress(r.app, backupFileProgressStoreKey, progress)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = deleteAdministratorBackupFile(r.app, artifact.Filename)
		}
	}()
	err = keepWhatWasBuilt(ctx, r.app, func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, "")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current.Status != durableJobStatusQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := requireAdministrator(txApp, current.Owner); err != nil {
			return err
		}
		currentPayload := administratorBackupJobPayload{}
		if json.Unmarshal([]byte(current.PayloadJSON), &currentPayload) != nil ||
			currentPayload.Phase != administratorBackupPhasePublish ||
			currentPayload.FormatVersion != backupFormatVersion {
			return errors.New("administrator backup publication state changed")
		}
		now := r.clock.now()
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_administrator_backup_artifacts}}
				([[job_id]], [[owner]], [[format]], [[format_version]], [[filename]],
				 [[content_type]], [[bytes]], [[sha256]], [[created_at]])
			VALUES
				({:jobId}, {:owner}, {:format}, {:formatVersion}, {:filename},
				 {:contentType}, {:bytes}, {:sha256}, {:createdAt})
			ON CONFLICT ([[job_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"jobId": current.ID, "owner": current.Owner,
			"format": backupFormat, "formatVersion": backupFormatVersion,
			"filename": artifact.Filename, "contentType": administratorBackupContentType,
			"bytes": artifact.Bytes, "sha256": artifact.SHA256, "createdAt": now.UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
		currentPayload.Phase = administratorBackupPhaseCompleted
		encoded, err := json.Marshal(currentPayload)
		if err != nil {
			return err
		}
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}}
			SET [[status]] = 'completed', [[payload_json]] = {:payload},
				[[processed_items]] = [[total_items]], [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[status]] = 'queued'
		`).Bind(dbx.Params{"id": current.ID, "payload": string(encoded), "updated": now.UnixMilli()}).Execute()
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err == nil && updated == 1 {
			keep = true
		}
		return err
	})
	return err
}

func buildAdministratorBackupArtifact(
	ctx context.Context,
	app core.App,
	job storedJob,
) (storedAdministratorBackupArtifact, error) {
	filename := "leafen_administrator_backup_" + job.ID + ".zip"
	progress := backupProgressFrom(ctx)
	backups, err := app.NewBackupsFilesystem()
	if err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	defer backups.Close()
	backups.SetContext(ctx)
	if exists, err := backups.Exists(filename); err != nil {
		return storedAdministratorBackupArtifact{}, err
	} else if exists {
		progress.restart(backupProgressStepCheck, 0, 0)
		return inspectAdministratorBackupFile(ctx, app.DataDir(), backups, filename, job)
	}

	staging, err := serverSpoolDir(app.DataDir(), "administrator-backup")
	if err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	defer os.RemoveAll(staging)
	rawPath := filepath.Join(staging, "raw.zip")
	rawFile, err := os.OpenFile(rawPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	// How much it packs in all can't be told: it compresses. What the file
	// takes counts, not what goes into it as the command line's does.
	progress.restart(backupProgressStepArchive, 0, 0)
	made := time.Now()
	entries, packErr := packBackupArchive(withBackupProgress(ctx, nil), app, progress.writer(rawFile))
	rawInfo, statErr := rawFile.Stat()
	if err := errors.Join(packErr, statErr, rawFile.Close()); err != nil {
		return storedAdministratorBackupArtifact{}, err
	}

	versionedPath := filepath.Join(staging, filename)
	versioned, err := os.OpenFile(versionedPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	progress.restart(backupProgressStepWrite, rawInfo.Size(), 0)
	writeErr := writeVersionedBackupArchive(rawPath, entries, made, contextWriter{ctx: ctx, target: progress.writer(versioned)})
	closeErr := errors.Join(versioned.Sync(), versioned.Close())
	if err := errors.Join(writeErr, closeErr); err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	if err := syncDirectory(staging); err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	progress.restart(backupProgressStepCheck, 0, 0)
	if err := validateBackupArchive(versionedPath); err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	digest, bytes, err := fileSHA256Until(ctx, versionedPath)
	if err != nil || bytes <= 0 {
		return storedAdministratorBackupArtifact{}, errors.Join(err, errors.New(errorCodeAdministratorBackupArtifactInvalid))
	}
	if exists, err := backups.Exists(filename); err != nil {
		return storedAdministratorBackupArtifact{}, err
	} else if exists {
		return inspectAdministratorBackupFile(ctx, app.DataDir(), backups, filename, job)
	}
	progress.restart(backupProgressStepKeep, 0, 0)
	upload, err := filesystem.NewFileFromPath(versionedPath)
	if err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	if err := backups.UploadFile(upload, filename); err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	return storedAdministratorBackupArtifact{
		JobID: job.ID, Owner: job.Owner, Filename: filename, Bytes: bytes, SHA256: digest,
	}, nil
}

func inspectAdministratorBackupFile(
	ctx context.Context,
	dataDir string,
	backups *filesystem.System,
	filename string,
	job storedJob,
) (storedAdministratorBackupArtifact, error) {
	path, cleanup, err := copyAdministratorBackupToTemporary(ctx, dataDir, backups, filename)
	if err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	defer cleanup()
	if err := validateBackupArchive(path); err != nil {
		return storedAdministratorBackupArtifact{}, err
	}
	digest, bytes, err := fileSHA256(path)
	if err != nil || bytes <= 0 {
		return storedAdministratorBackupArtifact{}, errors.Join(err, errors.New(errorCodeAdministratorBackupArtifactInvalid))
	}
	return storedAdministratorBackupArtifact{
		JobID: job.ID, Owner: job.Owner, Filename: filename, Bytes: bytes, SHA256: digest,
	}, nil
}

func copyAdministratorBackupToTemporary(
	ctx context.Context,
	dataDir string,
	backups *filesystem.System,
	filename string,
) (string, func(), error) {
	backups.SetContext(ctx)
	reader, err := backups.GetReader(filename)
	if err != nil {
		return "", func() {}, err
	}
	defer reader.Close()
	directory, err := serverSpoolDir(dataDir, "administrator-backup-read")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(directory) }
	path := filepath.Join(directory, "backup.zip")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	_, copyErr := io.Copy(file, reader)
	closeErr := errors.Join(file.Sync(), file.Close())
	if err := errors.Join(copyErr, closeErr); err != nil {
		cleanup()
		return "", func() {}, err
	}
	if err := syncDirectory(directory); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return path, cleanup, nil
}

func deleteAdministratorBackupFile(app core.App, filename string) error {
	backups, err := app.NewBackupsFilesystem()
	if err != nil {
		return err
	}
	defer backups.Close()
	err = backups.Delete(filename)
	if errors.Is(err, filesystem.ErrNotFound) {
		return nil
	}
	return err
}

func cleanupExpiredAdministratorBackups(app core.App, now time.Time, retention time.Duration) error {
	expired := []expiredAdministratorBackupArtifact{}
	if err := app.DB().NewQuery(`
		SELECT [[job_id]], [[filename]] FROM {{leafen_administrator_backup_artifacts}}
		WHERE [[created_at]] < {:cutoff}
		ORDER BY [[created_at]], [[job_id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"cutoff": now.Add(-retention).UnixMilli(), "limit": instanceProductExportCleanupRows,
	}).All(&expired); err != nil {
		return err
	}
	for _, artifact := range expired {
		if !validAdministratorBackupFilename(artifact.JobID, artifact.Filename) {
			return errors.New(errorCodeAdministratorBackupArtifactInvalid)
		}
		if err := deleteAdministratorBackupFile(app, artifact.Filename); err != nil {
			return err
		}
		if err := app.RunInTransaction(func(txApp core.App) error {
			if _, err := txApp.DB().NewQuery(`
				DELETE FROM {{leafen_administrator_backup_artifacts}} WHERE [[job_id]] = {:jobId}
			`).Bind(dbx.Params{"jobId": artifact.JobID}).Execute(); err != nil {
				return err
			}
			_, err := txApp.DB().NewQuery(`
				DELETE FROM {{leafen_jobs}} WHERE [[id]] = {:jobId} AND [[kind]] = {:kind}
			`).Bind(dbx.Params{"jobId": artifact.JobID, "kind": administratorBackupJobKind}).Execute()
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *durableJobRunner) downloadAdministratorBackup(event *core.RequestEvent) error {
	user, ok := authorizeAdministratorBackupRequest(event)
	if !ok {
		return nil
	}
	jobID := strings.TrimSpace(event.Request.PathValue("jobId"))
	job, err := r.administratorBackupResponse(jobID, user.Id)
	if errors.Is(err, sql.ErrNoRows) {
		return apiError(event, http.StatusNotFound, errorCodeAdministratorBackupNotFound, "Backup not found.")
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorBackupReadFailed, "Couldn't read the backup state.", err)
	}
	if job.Status != administratorBackupStatusCompleted {
		return apiError(event, http.StatusConflict, errorCodeAdministratorBackupNotReady, "Only a completed backup can be downloaded.")
	}
	artifact, err := loadAdministratorBackupArtifact(event.App, jobID, user.Id)
	if storageFailure(err) {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorBackupReadFailed, "Couldn't read the backup state.", err)
	}
	if err != nil || !validAdministratorBackupFilename(jobID, artifact.Filename) {
		return apiError(event, http.StatusConflict, errorCodeAdministratorBackupArtifactInvalid, "Couldn't check the backup file.")
	}
	backups, err := event.App.NewBackupsFilesystem()
	if err != nil {
		return apiError(event, http.StatusConflict, errorCodeAdministratorBackupArtifactInvalid, "Couldn't check the backup file.")
	}
	defer backups.Close()
	path, cleanup, err := copyAdministratorBackupToTemporary(event.Request.Context(), r.app.DataDir(), backups, artifact.Filename)
	if err != nil {
		return apiError(event, http.StatusConflict, errorCodeAdministratorBackupArtifactInvalid, "Couldn't check the backup file.")
	}
	defer cleanup()
	digest, bytes, err := fileSHA256(path)
	if err != nil || bytes != artifact.Bytes || digest != artifact.SHA256 || validateBackupArchive(path) != nil {
		return apiError(event, http.StatusConflict, errorCodeAdministratorBackupArtifactInvalid, "Couldn't check the backup file.")
	}
	file, err := os.Open(path)
	if err != nil {
		return apiError(event, http.StatusConflict, errorCodeAdministratorBackupArtifactInvalid, "Couldn't check the backup file.")
	}
	defer file.Close()
	event.Response.Header().Set("Content-Type", administratorBackupContentType)
	event.Response.Header().Set("Content-Disposition", servedfiles.Disposition("attachment", artifact.Filename))
	event.Response.Header().Set("Content-Length", strconv.FormatInt(artifact.Bytes, 10))
	event.Response.Header().Set("ETag", fmt.Sprintf("\"sha256:%s\"", artifact.SHA256))
	event.Response.Header().Set("X-Content-Type-Options", "nosniff")
	event.Response.Header().Set("Cache-Control", "private, no-store")
	event.Response.WriteHeader(http.StatusOK)
	_, err = io.Copy(event.Response, file)
	return err
}

// administratorBackupUnfinished names a backup file on its way into the backups
// folder, as the folder's writer calls it until it is whole.
var administratorBackupUnfinished = regexp.MustCompile(`^leafen_administrator_backup_administrator-backup-[0-9A-Za-z]+\.zip\.[0-9a-f]+\.tmp$`)

// dropUnfinishedAdministratorBackups clears the backup files a server stopped
// while it put them in the backups folder: each holds all of the server's data,
// in no list, and the days a backup is kept never ended for it. Only the server
// that holds the data folder makes one, which this start is; while another
// process reads the folder for a backup it leaves them for the next, as it does
// that one's spool (dropServerSpools). Its job, taken up again, makes it anew.
func dropUnfinishedAdministratorBackups(dataDir string) {
	folder := filepath.Join(dataDir, core.LocalBackupsDirName)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	entries = slices.DeleteFunc(entries, func(entry fs.DirEntry) bool {
		return !entry.Type().IsRegular() || !administratorBackupUnfinished.MatchString(entry.Name())
	})
	if len(entries) == 0 {
		return
	}
	release, alone, err := tryStoredFilesClearLease(dataDir)
	if err != nil || !alone {
		return
	}
	defer release()
	for _, entry := range entries {
		_ = os.Remove(filepath.Join(folder, entry.Name()))
	}
}

func validAdministratorBackupFilename(jobID, filename string) bool {
	return filename == "leafen_administrator_backup_"+jobID+".zip" && filepath.Base(filename) == filename
}
