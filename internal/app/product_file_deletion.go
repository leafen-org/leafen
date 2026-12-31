package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
)

const (
	fileDeleteMaxBodyBytes = 4096
)

var (
	errFileDeleteInvalid         = errors.New(errorCodeFileDeleteInvalid)
	errFileReferenced            = errors.New(errorCodeFileReferenced)
	errFileDeleteRequestIDReused = errors.New(errorCodeFileDeleteRequestIDReused)
	errFileDeleteUnavailable     = errors.New(errorCodeFileDeleteUnavailable)
)

type storedProductFileDeleteReceipt struct {
	ActorID     string `db:"actor_id"`
	RequestID   string `db:"request_id"`
	RequestHash string `db:"request_hash"`
	WorkspaceID string `db:"workspace_id"`
	FileID      string `db:"file_id"`
	Status      string `db:"status"`
}

type productFileDeleteAdmission struct {
	Receipt storedProductFileDeleteReceipt
	Record  *core.Record
}

func deleteFile(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	fileID := strings.TrimSpace(event.Request.PathValue("id"))
	input := fileDeleteInput{}
	if err := event.BindBody(&input); err != nil {
		return fileDeleteError(event, bodyRefusal(errFileDeleteInvalid, "file deletion", err), "bind")
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	if fileID == "" || len(fileID) > maxWorkspacePermissionIdentifierLength ||
		input.RequestID == "" || len([]rune(input.RequestID)) > maxFileDeleteRequestIDRunes {
		return fileDeleteError(event, refuse(errFileDeleteInvalid, "%s", firstNonempty(newIDProblem("requestId", input.RequestID, maxFileDeleteRequestIDRunes), queryPathProblem)), "validate")
	}
	receipt, stage, err := deleteProductFileAs(event.Request.Context(), event.App, user.Id, fileID, input.RequestID)
	if err != nil {
		return fileDeleteError(event, err, stage)
	}
	return event.JSON(http.StatusOK, productFileDeleteResponse(receipt))
}

// deleteProductFileAs deletes a workspace's file as principalID asks, by
// their authority; a failure names the stage it stopped at.
func deleteProductFileAs(
	ctx context.Context, app core.App, principalID, fileID, requestID string,
) (storedProductFileDeleteReceipt, string, error) {
	if err := holdEveryFileVersionsName(ctx, app); err != nil {
		return storedProductFileDeleteReceipt{}, "history-files", errors.Join(errFileDeleteUnavailable, err)
	}
	fileRelease := acquireProductFileOperationLock(productFileOperationReferenceCleanup, fileID)
	defer fileRelease()

	release := acquireProductFileOperationLock(
		productFileOperationScopedNamespace(productFileOperationDeleteRequest, principalID),
		requestID,
	)
	defer release()

	admission, err := admitProductFileDelete(app, principalID, fileID, requestID)
	if err != nil {
		return storedProductFileDeleteReceipt{}, "admit", err
	}
	if admission.Receipt.Status == fileDeleteStatusCompleted {
		return admission.Receipt, "", nil
	}
	quotaRelease, err := prepareProductOrganizationStorageAdmission(
		ctx, app, admission.Receipt.WorkspaceID, time.Now().UTC().UnixMilli(),
	)
	if err != nil {
		return storedProductFileDeleteReceipt{}, "quota-ready", err
	}
	defer quotaRelease()
	if err := deleteProductFileStorage(app, admission.Record); err != nil {
		return storedProductFileDeleteReceipt{}, "delete-storage", errors.Join(errFileDeleteUnavailable, err)
	}
	receipt, err := completeProductFileDelete(app, admission.Receipt)
	if err != nil {
		return storedProductFileDeleteReceipt{}, "complete", err
	}
	return receipt, "", nil
}

func admitProductFileDelete(
	app core.App,
	actorID, fileID, requestID string,
) (productFileDeleteAdmission, error) {
	result := productFileDeleteAdmission{}
	requestHash := productFileDeleteRequestHash(fileID)
	err := app.RunInTransaction(func(txApp core.App) error {
		receipt, err := loadProductFileDeleteReceipt(txApp, actorID, requestID)
		if err == nil {
			if receipt.FileID != fileID || receipt.RequestHash != requestHash {
				return errFileDeleteRequestIDReused
			}
			authorization, err := authorizeWorkspace(
				txApp, actorID, receipt.WorkspaceID, permissionWorkspaceWrite,
			)
			if err != nil {
				return err
			}
			result.Receipt = receipt
			if receipt.Status == fileDeleteStatusCompleted {
				return nil
			}
			record, err := txApp.FindRecordById(filesCollection, fileID)
			if err != nil || !workspaceFileRecordBelongsTo(record, receipt.WorkspaceID) {
				return errors.Join(errFileDeleteUnavailable, err)
			}
			if err := authorizeProductFileDeletePolicy(txApp, authorization, record); err != nil {
				return err
			}
			result.Record = record
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		record, authorization, err := authorizeWorkspaceFile(
			txApp, actorID, fileID, permissionWorkspaceWrite,
		)
		if err != nil {
			return err
		}
		if err := authorizeProductFileDeletePolicy(txApp, authorization, record); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		_, err = txApp.DB().Insert(productFileDeleteReceiptsTable, dbx.Params{
			"actor_id": actorID, "request_id": requestID, "request_hash": requestHash,
			"workspace_id": authorization.WorkspaceID, "file_id": fileID,
			"status": fileDeleteStatusPending, "created_at": now, "updated_at": now,
			"completed_at": 0,
		}).Execute()
		if err != nil {
			return err
		}
		result = productFileDeleteAdmission{
			Receipt: storedProductFileDeleteReceipt{
				ActorID: actorID, RequestID: requestID, RequestHash: requestHash,
				WorkspaceID: authorization.WorkspaceID, FileID: fileID,
				Status: fileDeleteStatusPending,
			},
			Record: record,
		}
		return nil
	})
	return result, err
}

func authorizeProductFileDeletePolicy(
	app core.App,
	authorization workspaceAuthorization,
	record *core.Record,
) error {
	if err := assertNoActiveLegalHoldForPermanentDelete(
		app, authorization.Organization.OrganizationID,
		legalHoldDeletionTarget{
			WorkspaceID:      authorization.WorkspaceID,
			CustodianUserIDs: []string{record.GetString("created_by")},
		},
	); err != nil {
		return err
	}
	if held, err := heldCommentFileKeptNow(app, record.Id); err != nil {
		return err
	} else if held && authorization.Role != workspaceRoleOwner {
		// A hold isn't anyone else's to know of (page_trash_legal_holds.go).
		return errFileReferenced
	} else if held {
		return errLegalHoldPreventsPermanentDelete
	}
	referenced, err := findActiveProductFileReference(app, record.Id)
	if err != nil {
		return err
	}
	if !referenced {
		return nil
	}
	// On no page now, it isn't seen to be in use: say what holds it.
	if live, err := findLiveProductFileReference(app, record.Id); err != nil {
		return err
	} else if !live {
		return refuse(errFileReferenced, "a page's version history still names it; the workspace's owner can delete it in Settings, Usage, Pages and files")
	}
	return errFileReferenced
}

func findActiveProductFileReference(app core.App, fileID string) (bool, error) {
	return findProductFileReference(app, fileID, true)
}

// findLiveProductFileReference is whether anything but a page's version
// history still uses a file: a page, a database item, an emoji, an icon or a
// cover (a teamspace's or a group's icon and a profile's cover too), a value
// a database page kept while it is a page, an upload in progress.
func findLiveProductFileReference(app core.App, fileID string) (bool, error) {
	return findProductFileReference(app, fileID, false)
}

// findProductFileReference asks everything that uses a file: what is found by
// its ID (productFileUsedSQL), then the records naming it in their text.
func findProductFileReference(app core.App, fileID string, history bool) (bool, error) {
	used, err := findUsedProductFile(app, fileID, history)
	if err != nil || used {
		return used, err
	}
	named := 0
	err = app.DB().NewQuery(`SELECT ` + productFileNamedInRecordsSQL("{:fileId}",
		"(SELECT [[workspace]] FROM {{leafen_files}} WHERE [[id]] = {:fileId})")).Bind(dbx.Params{"fileId": fileID}).Row(&named)
	return named == 1, err
}

// findHeldProductFile asks the holders found by the file's own ID, as a write
// that people wait for, or that lets many files go, does.
func findHeldProductFile(app core.App, fileID string, history bool) (bool, error) {
	return askProductFile(app, fileID, history, productFileHeldSQL)
}

// findUsedProductFile is findHeldProductFile by who uses the file.
func findUsedProductFile(app core.App, fileID string, history bool) (bool, error) {
	return askProductFile(app, fileID, history, productFileUsedSQL)
}

func askProductFile(app core.App, fileID string, history bool, asked func(fileID, address, workspaceID string, history bool) string) (bool, error) {
	var found int
	err := app.DB().NewQuery(`SELECT ` + asked("{:fileId}", "{:fileAddress}",
		"(SELECT [[workspace]] FROM {{leafen_files}} WHERE [[id]] = {:fileId})", history)).Bind(dbx.Params{
		"fileId": fileID, "fileAddress": productFilePresentationWithID(productFilePresentationPrefix, fileID),
	}).Row(&found)
	return found == 1, err
}

func deleteProductFileStorage(app core.App, record *core.Record) error {
	if record == nil {
		return errFileDeleteUnavailable
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return err
	}
	defer fsys.Close()
	if err := fsys.Delete(productFileStorageKey(record)); err != nil &&
		!errors.Is(err, filesystem.ErrNotFound) {
		return err
	}
	return deleteProductFilePreviews(fsys, record)
}

func completeProductFileDelete(
	app core.App,
	expected storedProductFileDeleteReceipt,
) (storedProductFileDeleteReceipt, error) {
	result := storedProductFileDeleteReceipt{}
	err := app.RunInTransaction(func(txApp core.App) error {
		receipt, err := loadProductFileDeleteReceipt(txApp, expected.ActorID, expected.RequestID)
		if err != nil {
			return err
		}
		if receipt.FileID != expected.FileID || receipt.RequestHash != expected.RequestHash ||
			receipt.WorkspaceID != expected.WorkspaceID {
			return errFileDeleteRequestIDReused
		}
		if receipt.Status == fileDeleteStatusCompleted {
			result = receipt
			return nil
		}
		referenced, err := findUsedProductFile(txApp, receipt.FileID, true)
		if err == nil && !referenced {
			referenced, err = heldCommentFileKeptNow(txApp, receipt.FileID)
		}
		if err != nil {
			return err
		}
		if referenced {
			return errFileReferenced
		}
		now := time.Now().UTC().UnixMilli()
		if err := releaseProductOrganizationStorage(
			context.Background(), txApp, receipt.FileID, now,
		); err != nil {
			return err
		}
		if _, err := txApp.DB().Delete(filesCollection, dbx.HashExp{
			"id": receipt.FileID, "workspace": receipt.WorkspaceID,
		}).Execute(); err != nil {
			return err
		}
		updated, err := txApp.DB().Update(productFileDeleteReceiptsTable, dbx.Params{
			"status": fileDeleteStatusCompleted, "updated_at": now, "completed_at": now,
		}, dbx.HashExp{
			"actor_id": receipt.ActorID, "request_id": receipt.RequestID,
			"status": fileDeleteStatusPending,
		}).Execute()
		if err != nil {
			return err
		}
		count, err := updated.RowsAffected()
		if err != nil || count != 1 {
			return errors.Join(errFileDeleteUnavailable, err)
		}
		receipt.Status = fileDeleteStatusCompleted
		result = receipt
		return nil
	})
	if err == nil {
		notifyProductFileReferenceCleanupAfterCommit(app)
	}
	return result, err
}

func loadProductFileDeleteReceipt(
	app core.App,
	actorID, requestID string,
) (storedProductFileDeleteReceipt, error) {
	receipt := storedProductFileDeleteReceipt{}
	err := app.DB().NewQuery(`
		SELECT [[actor_id]], [[request_id]], [[request_hash]], [[workspace_id]],
			[[file_id]], [[status]]
		FROM {{leafen_file_delete_receipts}}
		WHERE [[actor_id]] = {:actorId} AND [[request_id]] = {:requestId}
		LIMIT 1
	`).Bind(dbx.Params{"actorId": actorID, "requestId": requestID}).One(&receipt)
	return receipt, err
}

func productFileDeletionPending(app core.App, fileID string) (bool, error) {
	var found int
	err := app.DB().NewQuery(`
		SELECT EXISTS(
			SELECT 1 FROM {{leafen_file_delete_receipts}}
			WHERE [[file_id]] = {:fileId} AND [[status]] = {:status}
			LIMIT 1
		)
	`).Bind(dbx.Params{"fileId": fileID, "status": fileDeleteStatusPending}).Row(&found)
	return found == 1, err
}

func pendingProductFileDeletionIDs(
	app core.App,
	fileIDs []string,
) (map[string]struct{}, error) {
	result := map[string]struct{}{}
	for start := 0; start < len(fileIDs); start += graphFileAuthorityBatchSize {
		end := min(start+graphFileAuthorityBatchSize, len(fileIDs))
		params := dbx.Params{"status": fileDeleteStatusPending}
		placeholders := make([]string, 0, end-start)
		for index, fileID := range fileIDs[start:end] {
			key := "file" + strconv.Itoa(index)
			params[key] = fileID
			placeholders = append(placeholders, "{:"+key+"}")
		}
		rows := []struct {
			FileID string `db:"file_id"`
		}{}
		err := app.DB().NewQuery(`
			SELECT DISTINCT [[file_id]] FROM {{leafen_file_delete_receipts}}
			WHERE [[status]] = {:status} AND [[file_id]] IN (` + strings.Join(placeholders, ",") + `)
		`).Bind(params).All(&rows)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			result[row.FileID] = struct{}{}
		}
	}
	return result, nil
}

func productFileDeleteRequestHash(fileID string) string {
	digest := sha256.Sum256([]byte(fileID))
	return hex.EncodeToString(digest[:])
}

func productFileDeleteResponse(receipt storedProductFileDeleteReceipt) fileDeleteResponse {
	return fileDeleteResponse{FileID: receipt.FileID, Status: fileDeleteStatusCompleted}
}

func fileDeleteError(event *core.RequestEvent, err error, stage string) error {
	if quotaError, ok := organizationStorageAPIError(event, err, "file_delete", stage); ok {
		return quotaError
	}
	if storageError, ok := fileOperationalStorageAPIError(event, err, "file_delete", stage); ok {
		return storageError
	}
	status, code, message := http.StatusServiceUnavailable,
		errorCodeFileDeleteUnavailable, "Couldn't delete the file."
	switch {
	case errors.Is(err, errFileDeleteInvalid):
		status, code, message = http.StatusBadRequest,
			errorCodeFileDeleteInvalid, refusalMessage("Check the file deletion request.", refusalReason(err))
	case errors.Is(err, errFileReferenced):
		status, code, message = http.StatusConflict,
			errorCodeFileReferenced, refusalMessage("A file in use can't be deleted.", refusalReason(err))
	case errors.Is(err, errFileDeleteRequestIDReused):
		status, code, message = http.StatusConflict,
			errorCodeFileDeleteRequestIDReused, "This request ID was used for a different file deletion."
	case errors.Is(err, errLegalHoldPreventsPermanentDelete):
		status, code, message = http.StatusPreconditionFailed,
			errorCodeLegalHoldPreventsPermanentDelete,
			"Release the active legal hold, then delete the file."
	case isPermissionDenied(err):
		status, code, message = http.StatusNotFound,
			errorCodeFileNotFound, "File not found."
	}
	return writeAPIError(
		event, status, code, message, "file_delete", stage, code, err,
		diagnosticSourcePosition(1),
	)
}
