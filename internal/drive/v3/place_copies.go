package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/storedfiles"
)

// Files that go between a person's drive and an app's place, as the person
// chooses in a window of Leafen's: a copy each time, whose content the two
// share, so neither has a hold on the other's. Whoever reads the file and
// whoever keeps the copy are asked apart, each by the drive's own rules: a
// person's file is copied where that person may take its content, and one of
// the app's where they were given it. Beside them, what the app's worker has
// brought from outside or sends there goes in and out here.

// roomless is a write's failure, told as the drive tells it where the server's
// disk has no room.
func roomless(err error) error {
	if errors.Is(err, storedfiles.ErrNoRoom) {
		return forbidden("storageQuotaExceeded", "The server's storage is full.")
	}
	return err
}

// CopyIntoPlace copies a file of a person's drive for an app, waiting in its
// place for a run of that person's to put it in a folder.
func (api *API) CopyIntoPlace(ctx context.Context, run AppRun, identity account.Identity, fileID string) (PlaceFile, error) {
	if run.sender() == "" || run.Guest != nil {
		return PlaceFile{}, errors.New("v3: what a person gives an app is copied in a run of theirs")
	}
	person, err := api.atOwnDrive(ctx, identity)
	if err != nil {
		return PlaceFile{}, err
	}
	place, err := api.PlaceOf(ctx, run.App)
	if err != nil {
		return PlaceFile{}, err
	}
	maker, err := api.runMember(ctx, &run)
	if err != nil {
		return PlaceFile{}, err
	}
	return api.copyAcross(ctx, person, maker, fileID, metadata{waits: true, unseen: true, fileChangeWire: fileChangeWire{Parents: []string{place}}})
}

// CopyOutOfPlace copies one of an app's files to a folder of a person's drive,
// "" for its top: the file as a run finds it, or with seen as the person sees it.
func (api *API) CopyOutOfPlace(ctx context.Context, run AppRun, identity account.Identity, fileID, name, folder string, seen bool) (PlaceFile, error) {
	person, err := api.atOwnDrive(ctx, identity)
	if err != nil {
		return PlaceFile{}, err
	}
	reader := member{}
	if seen {
		viewer, ok := api.appViewer(ctx, run.App.ID, identity.UserID)
		if !ok {
			return PlaceFile{}, errNotFound
		}
		reader = viewer
	} else if reader, err = api.runMember(ctx, &run); errors.Is(err, sql.ErrNoRows) {
		return PlaceFile{}, errNotFound
	} else if err != nil {
		return PlaceFile{}, err
	}
	wanted := metadata{}
	if name != "" {
		wanted.Name = &name
	}
	if folder != "" {
		wanted.Parents = []string{folder}
	}
	return api.copyAcross(ctx, reader, person, fileID, wanted)
}

// atOwnDrive is a person at one of Leafen's windows as the drive has them,
// which shows no app's files: what they choose from, and where they put it, is
// their drive as it is, while it is on for them.
func (api *API) atOwnDrive(ctx context.Context, identity account.Identity) (member, error) {
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, identity.UserID); err != nil || !may {
			return member{}, errNotFound
		}
	}
	person, err := api.join(ctx, identity)
	if err != nil {
		return member{}, err
	}
	return person, api.serviceAllows(ctx, person.UserID, identity.Key())
}

// copyAcross makes, of a file one member reads, a copy another keeps, with its
// content and small picture alone: no property written on it goes along, and
// neither history names the other's file.
func (api *API) copyAcross(ctx context.Context, reader, maker member, id string, wanted metadata) (PlaceFile, error) {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return PlaceFile{}, err
	}
	defer tx.Rollback()
	source, role, err := api.find(ctx, tx, reader, id, "reader")
	if err == nil && source.isShortcut() && source.ShortcutTarget.Valid {
		source, role, err = api.find(ctx, tx, reader, source.ShortcutTarget.String, "reader")
	}
	switch {
	case err != nil:
		return PlaceFile{}, err
	case source.Trashed:
		return PlaceFile{}, errNotFound
	case source.isFolder() || source.isShortcut() || !mayTakeContent(source, role):
		return PlaceFile{}, forbidden("cannotCopyFile", "This file can't be copied by the user.")
	}
	if wanted.Name == nil {
		wanted.Name = &source.Name
	}
	wanted.MimeType = &source.MimeType
	of := *source
	of.Properties, of.AppProperties, of.ofApp = sql.NullString{}, sql.NullString{}, true
	wanted.copyOf = &of
	var body *content
	if source.HeadRevision.Valid {
		found, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, source.ID, source.HeadRevision.String))
		if err != nil {
			return PlaceFile{}, err
		}
		body = found.content(source.MimeType)
	}
	made, err := api.insertFile(ctx, tx, maker, wanted, body)
	if err == nil && body != nil {
		err = api.roomFor(ctx, tx, made, body.size)
	}
	if err == nil && !wanted.waits {
		err = copyThumbnail(ctx, tx, source.ID, made)
	}
	if err == nil && body == nil {
		_, err = tx.ExecContext(ctx, `UPDATE files SET size = 0 WHERE id = ?`, made)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return PlaceFile{}, err
	}
	api.indexSoon()
	return PlaceFile{ID: made, Name: nameOr(*wanted.Name, source.MimeType), MimeType: source.MimeType, Size: source.Size.Int64}, nil
}

// SendToPlace keeps a file someone sends an app whole (KeepUpload), and answers it.
func (api *API) SendToPlace(ctx context.Context, run AppRun, upload AppUpload) (PlaceFile, error) {
	id, err := api.KeepUpload(ctx, run, upload)
	if err != nil {
		return PlaceFile{}, roomless(err)
	}
	return api.oneOfPlace(ctx, run, id)
}

func (api *API) oneOfPlace(ctx context.Context, run AppRun, id string) (PlaceFile, error) {
	found, err := api.PlaceFiles(ctx, run, []string{id})
	if err == nil && len(found) == 0 {
		err = errNotFound
	}
	if err != nil {
		return PlaceFile{}, err
	}
	return found[0], nil
}

// PutInPlace keeps a content as a file of the app's own, in a folder of its
// place, "" for the place's top.
func (api *API) PutInPlace(ctx context.Context, run AppRun, upload AppUpload, folder string) (PlaceFile, error) {
	place, err := api.PlaceOf(ctx, run.App)
	if err != nil {
		return PlaceFile{}, err
	}
	person, err := api.runMember(ctx, &run)
	if err != nil {
		return PlaceFile{}, err
	}
	if folder == "" || folder == "root" {
		folder = place
	}
	// Asked before the content comes, which may be long on its way.
	if _, err := api.parentFor(ctx, api.store.DB(), person, []string{folder}); err != nil {
		return PlaceFile{}, err
	}
	id, err := api.keepInPlace(ctx, person, upload, metadata{fileChangeWire: fileChangeWire{Name: &upload.Name, Parents: []string{folder}}})
	if err != nil {
		return PlaceFile{}, roomless(err)
	}
	return api.oneOfPlace(ctx, run, id)
}

// OpenInPlace opens the content of a file a run finds in the app's place, to
// send to a service outside: one that may leave the organization alone.
func (api *API) OpenInPlace(ctx context.Context, run AppRun, id string) (PlaceFile, io.ReadCloser, error) {
	person, err := api.runMember(ctx, &run)
	if errors.Is(err, sql.ErrNoRows) {
		return PlaceFile{}, nil, errNotFound
	}
	if err != nil {
		return PlaceFile{}, nil, err
	}
	item, _, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if err == nil && (item.Trashed || item.isFolder() || item.isShortcut()) {
		err = errNotFound
	}
	if err == nil {
		err = api.mayLeave(ctx, api.store.DB(), item, MailTo{})
	}
	if err != nil {
		return PlaceFile{}, nil, err
	}
	content, err := api.contentInPlace(ctx, item)
	return item.inPlace(), content, err
}
