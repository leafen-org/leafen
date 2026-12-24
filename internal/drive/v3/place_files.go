package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"time"

	"leafen.org/leafen/internal/drive/mediafacts"
)

// The files of an app's place: how one shows to a person, and what someone
// sent the app, which waits for it.

// asAppFile puts right what a file of an app's place says to whom it shows: the
// app's name, as they have it, on the place itself and where the app's account
// did something, and none of the app's own
// properties but to the app and who manages it. To the app, what its account
// doesn't do isn't among what it can.
func (api *API) asAppFile(ctx context.Context, person member, item *file, resource *fileWire) error {
	app, manages, err := api.managedPlace(ctx, api.store.DB(), person, item)
	if err != nil || app == "" {
		return err
	}
	if person.run == nil && !manages {
		resource.AppProperties = nil
	}
	name := api.appAboutOf(ctx, person, app).Name
	if name != "" && item.ID == item.Drive.String {
		resource.Name = name
	}
	for _, user := range []*driveUserWire{resource.LastModifyingUser, resource.TrashingUser} {
		if user == nil || !isAppAccount(user.PermissionID) || user.DisplayName != "" {
			continue
		}
		if user.DisplayName = name; name != "" {
			continue
		}
		if err := api.store.DB().QueryRowContext(ctx, `SELECT name FROM drives WHERE id = ?`, item.Drive.String).Scan(&user.DisplayName); err != nil {
			return err
		}
	}
	if person.run != nil {
		may := &resource.Capabilities
		may.CanDelete, may.CanComment, may.CanReadRevisions, may.CanStartApproval, may.CanModifyLabels, may.CanReadLabels = false, false, false, false, false, false
		may.CanMoveItemOutOfDrive, may.CanMoveChildrenOutOfDrive, may.CanAddFolderFromAnotherDrive = false, false, false
	}
	return nil
}

// copiedAs is a file as a copy of it is made: one of an app's place takes none
// of the app's own properties out of it, and its history doesn't name what it
// was made of to who reads it by another door (ofApp).
func (api *API) copiedAs(ctx context.Context, q querier, person member, source *file) (*file, error) {
	if person.run != nil {
		return source, nil
	}
	app, err := api.appPlaceOf(ctx, q, source)
	if err != nil || app == "" {
		return source, err
	}
	copied := *source
	copied.AppProperties, copied.ofApp = sql.NullString{}, true
	return &copied, nil
}

// waitsFor is how long what someone sent an app waits for it: past it, the
// app didn't want it, and it goes for good.
const waitsFor = 24 * time.Hour

// AppUpload is a file someone sent an app at its screen.
type AppUpload struct {
	Name, MimeType string
	Content        io.Reader
	// Size is how long it is, below zero where that isn't known.
	Size int64
}

// KeepUpload keeps a file sent to an app in its place, waiting: until the app
// puts it in a folder (files.update with addParents) it is there for the runs
// of whoever sent it alone — the person, or the visit of someone with no
// account —, and a day later it goes. It answers the file's ID. No picture is
// drawn of it and nothing of it read while it waits.
func (api *API) KeepUpload(ctx context.Context, run AppRun, upload AppUpload) (string, error) {
	if run.App.ID == "" || run.Person == "" && (run.Guest == nil || run.Guest.Visit == "") {
		return "", errors.New("v3: an upload is someone's who sends it to an app")
	}
	place, err := api.PlaceOf(ctx, run.App)
	if err != nil {
		return "", err
	}
	person, err := api.runMember(ctx, &run)
	if err != nil {
		return "", err
	}
	return api.keepInPlace(ctx, person, upload, metadata{waits: true, unseen: true, fileChangeWire: fileChangeWire{Name: &upload.Name, Parents: []string{place}}})
}

// keepInPlace puts a content in the stored files and writes its file, or
// leaves nothing of it.
func (api *API) keepInPlace(ctx context.Context, person member, upload AppUpload, wanted metadata) (string, error) {
	if api.files == nil {
		return "", errors.New("v3: no stored files")
	}
	body, err := api.putPieces(ctx, upload.Content, upload.Size)
	if err != nil {
		return "", err
	}
	body.mimeType, body.originalName = upload.MimeType, upload.Name
	if body.mimeType == "" {
		body.mimeType = typeFor(upload.Name, nil)
	}
	id, err := func() (string, error) {
		tx, err := api.store.DB().BeginTx(ctx, nil)
		if err != nil {
			return "", err
		}
		defer tx.Rollback()
		id, err := api.insertFile(ctx, tx, person, wanted, body)
		if err != nil {
			return "", err
		}
		return id, tx.Commit()
	}()
	if err != nil {
		api.dropPieces(context.WithoutCancel(ctx), body.pieces)
		return "", err
	}
	api.indexSoon()
	return id, nil
}

// putInPlace keeps who an item of an app's place is from: whose run made it,
// or who sent it. What waits is read by nothing till the app takes it.
func putInPlace(ctx context.Context, q querier, run *AppRun, id string, waits bool) error {
	visit := ""
	if run.Guest != nil {
		visit = run.Guest.Visit
	}
	if run.Person == "" && visit == "" {
		return nil
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO place_files (file_id, person_id, visit, waiting, created_time) VALUES (?, ?, ?, ?, ?)`,
		id, run.Person, visit, boolInt(waits), Now()); err != nil || !waits {
		return err
	}
	for _, statement := range []string{`DELETE FROM text_pending WHERE file_id = ?`, `DELETE FROM film_parts WHERE file_id = ?`,
		`DELETE FROM media_facts WHERE facts IS NULL AND blob IN (SELECT blob FROM revisions WHERE file_id = ?)`} {
		if _, err := q.ExecContext(ctx, statement, id); err != nil {
			return err
		}
	}
	return nil
}

// settleInPlace ends an item's waiting, as the app puts it in a folder: it is
// one of its files then, read as any is.
func settleInPlace(ctx context.Context, q querier, item *file) error {
	ended, err := q.ExecContext(ctx, `UPDATE place_files SET waiting = 0 WHERE file_id = ? AND waiting = 1`, item.ID)
	if err != nil {
		return err
	}
	if count, _ := ended.RowsAffected(); count == 0 {
		return nil
	}
	if err := wantParts(ctx, q, item.ID, item.MimeType); err != nil {
		return err
	}
	if mediafacts.Reads(item.MimeType) {
		var blob string
		if err := q.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&blob); err != nil {
			return ignoring(err, sql.ErrNoRows)
		}
		if err := wantMedia(ctx, q, blob, item.MimeType); err != nil {
			return err
		}
	}
	if item.HeadRevision.Valid {
		_, err = q.ExecContext(ctx, `INSERT INTO text_pending (file_id) VALUES (?) ON CONFLICT DO NOTHING`, item.ID)
	}
	return err
}
