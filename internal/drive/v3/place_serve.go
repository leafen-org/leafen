package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/thumbs"
	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/servedfiles"
)

// An app's files at the app's own screen: which of them a run may hand it, and
// their bytes, to a person who sees the file and to whom the app gave a pass
// for it. The address they go out of opens by itself, so all of them leave as
// such an address's files do (servedfiles.ServeByAddress): nothing that could
// run opens, whoever asks for it.

// PlaceFile is one of an app's files as what tells of it needs it.
type PlaceFile struct {
	ID, Name, MimeType string
	Size               int64
}

func (item *file) inPlace() PlaceFile {
	return PlaceFile{ID: item.ID, Name: item.Name, MimeType: item.MimeType, Size: item.Size.Int64}
}

// runMember is an app's account as a member for one of its runs outside a
// request of the drive's own; sql.ErrNoRows while the app has no place.
func (api *API) runMember(ctx context.Context, run *AppRun) (member, error) {
	person, err := api.appMember(ctx, run)
	person.Identity = account.Identity{UserID: AppAccount(run.App.ID), Name: run.App.Name, App: run.App, AppYes: true}
	return person, err
}

// PlaceFiles are those of some IDs that are files there for a run, in the
// order given: none in the trash, no folder, and none that may not go to whose
// screen the run is for (goesOut).
func (api *API) PlaceFiles(ctx context.Context, run AppRun, ids []string) ([]PlaceFile, error) {
	person, err := api.runMember(ctx, &run)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	found := []PlaceFile{}
	for _, id := range ids {
		item, _, err := api.find(ctx, api.store.DB(), person, id, "reader")
		switch {
		case errors.Is(err, errNotFound):
			continue
		case err != nil:
			return nil, err
		case item.Trashed || item.isFolder() || item.isShortcut():
			continue
		}
		if goes, err := api.goesOut(ctx, run, item); err != nil {
			return nil, err
		} else if goes {
			found = append(found, item.inPlace())
		}
	}
	return found, nil
}

// goesOut says whether a file of an app's place may go to the screen of whose
// run it is by the app's word alone, which stands over who sees it in the
// drive and not over the organization: what a data protection rule keeps a
// reader from taking, or them from seeing, it keeps here too, from someone
// with no account as from anyone outside.
func (api *API) goesOut(ctx context.Context, run AppRun, item *file) (bool, error) {
	if run.Person == "" && run.Guest == nil {
		return true, nil
	}
	if item.Rules.has(ruleProtectedFromReaders | ruleProtectedFromWriters) {
		return false, nil
	}
	if run.Guest != nil {
		return !item.Rules.has(ruleProtectedInside | ruleProtectedBySharing), nil
	}
	kept, err := api.protectedFrom(ctx, api.store.DB(), member{Identity: account.Identity{UserID: run.Person}}, item)
	return !kept, err
}

// PlaceFileSeen says whether a file is in an app's place, and then the file as
// a person sees it at the app's screen, errNotFound where they don't.
func (api *API) PlaceFileSeen(ctx context.Context, appID, userID, fileID string) (seen PlaceFile, in bool, err error) {
	db := api.store.DB()
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files f JOIN drives d ON d.id = f.drive_id WHERE f.id = ? AND d.app_id = ?)`, fileID, appID).Scan(&in)
	if err != nil || !in {
		return PlaceFile{}, in, err
	}
	person, ok := api.appViewer(ctx, appID, userID)
	if !ok {
		return PlaceFile{}, true, errNotFound
	}
	item, _, err := api.find(ctx, db, person, fileID, "reader")
	if err == nil && (item.isFolder() || item.isShortcut()) {
		err = errNotFound
	}
	if err != nil {
		return PlaceFile{}, true, err
	}
	return item.inPlace(), true, nil
}

// ServeAppFile answers a file of an app's place to a person at the app's own
// screen, for as long as they see it there: what the app gave them in the
// drive. A small picture is given with width; with saveAs the file goes to be
// saved under that name.
func (api *API) ServeAppFile(response http.ResponseWriter, request *http.Request, appID, userID, fileID, saveAs string) {
	person, ok := api.appViewer(request.Context(), appID, userID)
	if !ok {
		writeNotFound(response, fileID)
		return
	}
	api.serveAppFile(response, request, person, fileID, saveAs)
}

// ServeAppPass answers a file of an app's place to whom the app gave a pass
// for it: the app says who sees it, there and then, whatever it gave them in
// the drive. The pass is the server's to check before it asks.
func (api *API) ServeAppPass(response http.ResponseWriter, request *http.Request, run AppRun, fileID, saveAs string) {
	person, err := api.runMember(request.Context(), &run)
	if errors.Is(err, sql.ErrNoRows) {
		writeNotFound(response, fileID)
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	api.serveAppFile(response, request, person, fileID, saveAs)
}

// appViewer is a person at an app's own screen, as the drive asks what they
// see of the app's place: whether or not they ever opened the drive.
func (api *API) appViewer(ctx context.Context, appID, userID string) (member, bool) {
	if appID == "" || userID == "" || isAppAccount(userID) {
		return member{}, false
	}
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, userID); err != nil || !may {
			return member{}, false
		}
	}
	return member{Identity: account.Identity{UserID: userID}, apps: &appDoor{app: appID},
		groups: &inGroups{}, domains: &inDomains{}, blocks: &blocks{}}, true
}

func (api *API) serveAppFile(response http.ResponseWriter, request *http.Request, person member, fileID, saveAs string) {
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, fileID, "reader")
	if err == nil && (item.Trashed || item.isFolder() || item.isShortcut()) {
		err = errNotFound
	}
	if !api.answerFind(response, fileID, err) {
		return
	}
	if person.run == nil {
		api.read(person, item)
	} else if goes, err := api.goesOut(ctx, *person.run, item); err != nil || !goes {
		writeNotFound(response, fileID)
		return
	}
	if width, _ := strconv.Atoi(request.URL.Query().Get("width")); saveAs == "" && width > 0 && width <= thumbs.CoverWidth {
		if picture := api.smallInPlace(ctx, item); picture != nil {
			defer picture.Close()
			// It is another file's bytes than its address has with no width: kept apart by its name.
			api.givePlaced(response, request, servedfiles.File{Name: "thumbnail.jpg", Type: "image/jpeg", Version: item.HeadRevision.String + ".small"}, false, picture)
			return
		}
	}
	if !mayTakeContent(item, role) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	}
	served := servedFile(item.Name, item.MimeType, item.Modified)
	if served.Version = item.HeadRevision.String; saveAs != "" {
		served.Name = filenames.Kept(saveAs)
	}
	content, err := api.contentInPlace(ctx, item)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer content.Close()
	api.givePlaced(response, request, served, saveAs != "", content)
}

func (api *API) givePlaced(response http.ResponseWriter, request *http.Request, served servedfiles.File, save bool, content io.ReadSeeker) {
	if err := servedfiles.ServeByAddress(response, request, served, save, content); err != nil {
		writeBackendError(response, err)
	}
}

// smallInPlace is a file's small picture, nil where it has none, or waits for
// its app still: nothing is drawn of it till then.
func (api *API) smallInPlace(ctx context.Context, item *file) io.ReadSeekCloser {
	if !item.hasThumbnail() {
		return nil
	}
	if one, err := readPlaced(ctx, api.store.DB(), item.ID); err != nil || one.waiting {
		return nil
	}
	key, err := api.thumbnailKey(ctx, item)
	if err != nil || key == "" {
		return nil
	}
	picture, err := api.files.Open(ctx, key)
	if err != nil {
		return nil
	}
	return picture
}

// contentInPlace opens a file's content as it is now.
func (api *API) contentInPlace(ctx context.Context, item *file) (io.ReadSeekCloser, error) {
	if !item.HeadRevision.Valid {
		return emptyContent{strings.NewReader("")}, nil
	}
	if api.files == nil {
		return nil, errors.New("v3: no stored files")
	}
	var key string
	if err := api.store.DB().QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&key); err != nil {
		return nil, err
	}
	return api.openContent(ctx, key)
}

// emptyContent is that of a file with none.
type emptyContent struct{ *strings.Reader }

func (emptyContent) Close() error { return nil }

// Refusal is the status and the reason v3 refuses something by, 0 and "" for a
// failure that is none of its refusals.
func Refusal(err error) (status int, reason string) {
	refusal := (*apiError)(nil)
	switch {
	case errors.As(err, &refusal):
		return refusal.status, refusal.reason
	case errors.Is(err, errNotFound):
		return http.StatusNotFound, "notFound"
	case errors.Is(err, errInsufficient):
		return http.StatusForbidden, "insufficientFilePermissions"
	}
	return 0, ""
}
