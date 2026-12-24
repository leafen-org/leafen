package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
)

// A file copied from Notion is kept in two steps: its bytes go into the
// large-file folder first, a window at a time (stored_file_write_pace.go),
// and then one transaction keeps its record with what the import notes of it.
// Copied inside that transaction, a file held the server's one write
// connection for as long as its copy took, and everyone's edits waited: nine
// seconds for a gigabyte. Bytes whose record wasn't kept are let go again, as
// those of a save that failed are.

// notionStoredFile is a file copied from Notion whose bytes are stored, and
// whose record isn't yet.
type notionStoredFile struct {
	app         core.App
	collection  *core.Collection
	id, blob    string
	workspaceID string
	ownerID     string
	name        string
	fetched     notionFetchedFile
}

// storeNotionFile writes a fetched file's bytes into the large-file folder.
// Its caller keeps it in a transaction (keep) and then has bytes no record
// was kept for let go (letGoUnkept).
func storeNotionFile(
	app core.App,
	job storedJob,
	payload notionImportJobPayload,
	task storedNotionFileTask,
	fetched notionFetchedFile,
) (*notionStoredFile, error) {
	collection, err := app.FindCollectionByNameOrId(filesCollection)
	if err != nil {
		return nil, err
	}
	upload, err := filesystem.NewFileFromPath(fetched.Path)
	if err != nil {
		return nil, err
	}
	stored := &notionStoredFile{
		app: app, collection: collection, id: core.GenerateDefaultRandomId(), blob: upload.Name,
		workspaceID: job.WorkspaceID, ownerID: payload.AuthorityOwnerID,
		name: notionImportFileName(task, fetched), fetched: fetched,
	}
	// What a save would refuse is refused before a byte is written.
	record := stored.record()
	record.Set("blob", upload)
	if err := errors.Join(requireStoredFilesThere(app), app.Validate(record)); err != nil {
		return nil, err
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	defer fsys.Close()
	if err := fsys.UploadFile(pacedStoredFile(app, upload), productFileStorageKey(stored.record())); err != nil {
		return nil, errors.Join(err, reclaimUncommittedProductFileRecordStorage(app, record))
	}
	return stored, nil
}

// record is the file's record, new, its blob the bytes by their name.
func (stored *notionStoredFile) record() *core.Record {
	record := core.NewRecord(stored.collection)
	record.Id = stored.id
	setWorkspaceFileRecordAuthority(record, stored.workspaceID, stored.ownerID)
	record.Set("original_name", stored.name)
	record.Set("content_type", stored.fetched.ContentType)
	record.Set("size", stored.fetched.Size)
	record.Set("sha256", stored.fetched.SHA256)
	record.Set("blob", stored.blob)
	return record
}

// keep keeps the file's record in a transaction, with its room in the
// organization's storage.
func (stored *notionStoredFile) keep(txApp core.App, nowMillis int64) (*core.Record, error) {
	if _, err := reserveProductOrganizationStorage(
		context.Background(), txApp, stored.workspaceID, stored.id, stored.fetched.Size, nowMillis,
	); err != nil {
		return nil, err
	}
	// Validated before its bytes were stored (storeNotionFile): a new record
	// naming its bytes, rather than bringing them, is one no save takes from
	// outside.
	record := stored.record()
	if err := txApp.SaveNoValidate(record); err != nil {
		return nil, err
	}
	if err := settleProductFileStorageIdentity(txApp, record); err != nil {
		return nil, err
	}
	return record, nil
}

// letGoUnkept lets the file's bytes go when no record names them once the
// transaction that was to keep it is over: it failed, the import stopped
// meanwhile, or the file came another way. The record itself says so, not how
// the work ended, as work after the transaction may fail too; while it can't
// be read, the bytes stay.
func (stored *notionStoredFile) letGoUnkept() {
	_, err := stored.app.FindRecordById(filesCollection, stored.id)
	if errors.Is(err, sql.ErrNoRows) {
		err = reclaimUncommittedProductFileRecordStorage(stored.app, stored.record())
	}
	if err != nil {
		stored.app.Logger().Warn("notion import: whether a file's bytes are still wanted couldn't be settled", "file", stored.id, "error", err)
	}
}
