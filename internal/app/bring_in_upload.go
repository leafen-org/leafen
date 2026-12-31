package app

import (
	"context"
	"errors"
	"io"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"leafen.org/leafen/internal/outbound"
)

// A file shared from a Leafen that a person has on their own computer comes by
// the uploads there are: they send all its parts and, instead of ending the
// upload in a file of a workspace, name it here. Its parts are read one after
// another as any file on its way, and let go of once it was read.

// openBringInUpload opens an upload all of whose parts are in, from its first byte.
func openBringInUpload(ctx context.Context, app core.App, owner, uploadID string) (*outbound.Taken, error) {
	upload, err := bringInUpload(app, owner, uploadID)
	if err != nil {
		return nil, err
	}
	files, err := app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	return &outbound.Taken{Size: upload.TotalSize, Body: &bringInUploadReader{ctx: ctx, app: app, files: files, upload: upload}}, nil
}

// bringInUpload is an upload of a person's own whose parts are all here.
func bringInUpload(app core.App, owner, uploadID string) (storedProductFileUpload, error) {
	upload, err := loadAuthorizedProductFileUpload(app, owner, uploadID)
	if errors.Is(err, errFileUploadNotFound) {
		return upload, errBringInFileLost
	}
	if err != nil {
		return upload, err
	}
	if upload.Kind != fileUploadKindResumable || upload.Status != fileUploadStatusPending || upload.ReceivedBytes != upload.TotalSize || upload.TotalSize == 0 {
		return upload, errBringInFileLost
	}
	return upload, nil
}

type bringInUploadReader struct {
	ctx    context.Context
	app    core.App
	files  *filesystem.System
	upload storedProductFileUpload
	next   int
	part   io.ReadCloser
}

func (reader *bringInUploadReader) Read(into []byte) (int, error) {
	for {
		if err := reader.ctx.Err(); err != nil {
			return 0, err
		}
		if reader.part == nil {
			if reader.next >= reader.upload.NextPart {
				return 0, io.EOF
			}
			part, err := loadProductFileUploadPart(reader.app, reader.upload.UploadID, reader.next)
			if err != nil {
				return 0, err
			}
			if reader.part, err = reader.files.GetReader(part.StorageKey); err != nil {
				return 0, err
			}
			reader.next++
		}
		read, err := reader.part.Read(into)
		if errors.Is(err, io.EOF) {
			err = reader.part.Close()
			reader.part = nil
		}
		if read > 0 || err != nil {
			return read, err
		}
	}
}

func (reader *bringInUploadReader) Close() error {
	var err error
	if reader.part != nil {
		err = reader.part.Close()
	}
	return errors.Join(err, reader.files.Close())
}

// dropBringInUpload lets go of an upload that was read.
func dropBringInUpload(app core.App, owner, uploadID string) error {
	now := time.Now().UTC().UnixMilli()
	_, err := app.DB().Update(productFileUploadsTable, dbx.Params{"status": fileUploadStatusCleanupPending, "cleanup_due_at": now, "updated_at": now},
		dbx.HashExp{"actor_id": owner, "upload_id": uploadID, "kind": fileUploadKindResumable, "status": fileUploadStatusPending}).Execute()
	if err == nil {
		notifyProductFileUploadCleanupAfterCommit(app)
	}
	return err
}
