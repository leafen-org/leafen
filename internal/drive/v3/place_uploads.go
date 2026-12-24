package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/guarded"
)

// A file someone sends an app at its screen comes in pieces, as the Drive
// API's resumable upload takes one (upload_resumable.go): a request cut short
// goes on from what came, and a file of any size passes a proxy that lets no
// long request through. The session is of whoever sends it, at that app: no
// one else's request adds to it, or learns that it is there. Once whole it is
// a file that waits in the app's place (KeepUpload), and the session says
// which for a day, to one whose last answer was lost on its way. What never
// becomes whole goes as its screen closes, or a day after it began.

// sentMark stands between an app and who sends it a file in the ID a session
// of theirs is kept by, which is no one's account's and not the app's own.
const sentMark = "\n"

func sentBy(appID, sender string) string { return AppAccount(appID) + sentMark + sender }

// sender is who sends the app files in a run, "" for the app's own.
func (run AppRun) sender() string {
	switch {
	case run.Guest != nil && run.Guest.Visit != "":
		return sentBy(run.App.ID, "guest:"+run.Guest.Visit)
	case run.Guest == nil && run.Person != "":
		return sentBy(run.App.ID, run.Person)
	}
	return ""
}

// errNoUpload is a session that isn't the sender's, or is over.
var errNoUpload = &apiError{status: http.StatusNotFound, reason: "notFound", message: "No such upload."}

// StartPlaceUpload begins a file someone sends an app, of the size it says, and
// answers its session.
func (api *API) StartPlaceUpload(ctx context.Context, run AppRun, upload AppUpload) (string, error) {
	sender := run.sender()
	if run.App.ID == "" || sender == "" || upload.Size < 0 {
		return "", errors.New("v3: an upload is someone's who sends it to an app, and says its size")
	}
	raw, err := json.Marshal(map[string]string{"name": upload.Name})
	if err != nil {
		return "", err
	}
	session := NewID()
	_, err = api.store.DB().ExecContext(ctx, `INSERT INTO uploads (id, user_id, metadata, content_type, content_length, created_time) VALUES (?, ?, ?, ?, ?, ?)`,
		session, sender, string(raw), upload.MimeType, upload.Size, Now())
	return session, err
}

// sessionsUnder are the uploads to apps at work now, by session: one a request
// adds to, or one whose pieces are all in and are being made its file.
type sessionsUnder struct {
	mutex sync.Mutex
	held  map[string]*uploadWork
}

// uploadWork is what goes on with an upload. Its file is made apart from the
// request that brought its last piece: a large one takes a slow disk longer
// than a screen, or a proxy on the way, waits for an answer, and begun anew at
// each asking it would never be done.
type uploadWork struct {
	// made is nil while a request adds to it, and closes once its file is made
	// or can't be; then id or err says so.
	made chan struct{}
	id   string
	err  error
}

const (
	// uploadAnswersIn is how long a request waits for a file being made before
	// it answers that all of it is in, to be asked after again.
	uploadAnswersIn = 20 * time.Second
	// uploadMadeIn is how long one may take to be made.
	uploadMadeIn = 6 * time.Hour
)

// enter takes a session up for a request, or gives the work that is going on
// with it.
func (under *sessionsUnder) enter(session string) (work *uploadWork, entered bool) {
	under.mutex.Lock()
	defer under.mutex.Unlock()
	if work, taken := under.held[session]; taken {
		return work, false
	}
	if under.held == nil {
		under.held = map[string]*uploadWork{}
	}
	work = &uploadWork{}
	under.held[session] = work
	return work, true
}

// leave ends the work on a session.
func (under *sessionsUnder) leave(session string) {
	under.mutex.Lock()
	defer under.mutex.Unlock()
	delete(under.held, session)
}

// makes says that the file is being made from now on; making gives what closes
// once it is, nil while it isn't yet.
func (under *sessionsUnder) makes(work *uploadWork) {
	under.mutex.Lock()
	defer under.mutex.Unlock()
	work.made = make(chan struct{})
}

func (under *sessionsUnder) making(work *uploadWork) chan struct{} {
	under.mutex.Lock()
	defer under.mutex.Unlock()
	return work.made
}

// placeUpload is a session of the sender's as it is kept.
type placeUpload struct {
	raw, contentType string
	made             sql.NullString
	length, received int64
}

func (api *API) placeUploadOf(ctx context.Context, run AppRun, session string) (one placeUpload, err error) {
	var owner string
	err = api.store.DB().QueryRowContext(ctx, `SELECT user_id, file_id, metadata, content_type, content_length, received FROM uploads WHERE id = ?`, session).
		Scan(&owner, &one.made, &one.raw, &one.contentType, &one.length, &one.received)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (run.sender() == "" || owner != run.sender()) {
		err = errNoUpload
	}
	return one, err
}

// TakePlaceUpload takes a session's next bytes. While its file isn't made it
// writes the answer itself — 308 with what the session has, all of it once the
// file is being made, or why the bytes weren't taken — and gives nil; then it
// gives the file, waiting in the app's place.
func (api *API) TakePlaceUpload(response http.ResponseWriter, request *http.Request, run AppRun, session string) *PlaceFile {
	ctx := request.Context()
	if _, err := api.placeUploadOf(ctx, run, session); err != nil {
		writeFailure(response, err)
		return nil
	}
	work, entered := api.placeUploads.enter(session)
	if !entered {
		if api.placeUploads.making(work) != nil {
			return api.awaitUpload(response, request, run, session, work)
		}
		// The request before it, whose answer was lost, isn't done yet.
		response.Header().Set("Retry-After", "1")
		writeError(response, http.StatusServiceUnavailable, "backendError", "The upload's last piece is still being kept.")
		return nil
	}
	making := false
	defer func() {
		if !making {
			api.placeUploads.leave(session)
		}
	}()
	// As the request before left it.
	one, err := api.placeUploadOf(ctx, run, session)
	if err != nil {
		writeFailure(response, err)
		return nil
	}
	if one.made.Valid {
		return api.keptUpload(response, ctx, run, one.made.String)
	}
	// It said how large it is as it began, and says no other.
	if _, _, total, err := contentRange(request.Header.Get("Content-Range"), request.ContentLength); err == nil && total >= 0 && total != one.length {
		writeInvalid(response, "The content's length isn't the one the upload began with.")
		return nil
	}
	if _, whole := api.takePart(response, request, session, one.received, sql.NullInt64{Int64: one.length, Valid: true}); !whole {
		return nil
	}
	making = true
	api.placeUploads.makes(work)
	go func() {
		apart, cancel := context.WithTimeout(context.WithoutCancel(ctx), uploadMadeIn)
		defer cancel()
		// Whoever waits holds the work and hears of it; one who asks later finds the file kept, or has it tried again.
		defer close(work.made)
		defer api.placeUploads.leave(session)
		defer func() {
			if guarded.Note("making a file sent to an app", recover()); work.id == "" && work.err == nil {
				work.err = errors.New("v3: the upload's file wasn't made")
			}
		}()
		work.id, work.err = api.makeUpload(apart, run, session, one)
	}()
	return api.awaitUpload(response, request, run, session, work)
}

// awaitUpload answers a request about a session whose file is being made: with
// the file, or why there is none, once that is known, and before then that all
// of it is in.
func (api *API) awaitUpload(response http.ResponseWriter, request *http.Request, run AppRun, session string, work *uploadWork) *PlaceFile {
	ctx, wait := request.Context(), time.NewTimer(uploadAnswersIn)
	defer wait.Stop()
	select {
	case <-work.made:
	case <-ctx.Done():
		return nil
	case <-wait.C:
		one, err := api.placeUploadOf(ctx, run, session)
		if err != nil {
			writeFailure(response, err)
			return nil
		}
		incomplete(response, request, one.length)
		return nil
	}
	if work.err != nil {
		writeFailure(response, roomless(work.err))
		return nil
	}
	return api.keptUpload(response, ctx, run, work.id)
}

// makeUpload makes a session whose pieces are all in the file it is, and gives
// its ID.
func (api *API) makeUpload(ctx context.Context, run AppRun, session string, one placeUpload) (string, error) {
	db := api.store.DB()
	parts, err := api.uploadParts(ctx, session)
	if err != nil {
		return "", err
	}
	in := &partsReader{ctx: ctx, api: api, parts: parts}
	defer in.Close()
	var named struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(one.raw), &named); err != nil {
		return "", err
	}
	// The pieces stay till the file is kept: a server with no room for it now has them for the next try.
	id, err := api.KeepUpload(ctx, run, AppUpload{Name: named.Name, MimeType: one.contentType, Content: in, Size: one.length})
	if err != nil {
		return "", err
	}
	// Kept: said again where this answer is lost, and the pieces go.
	said, err := db.ExecContext(ctx, `UPDATE uploads SET file_id = ? WHERE id = ?`, id, session)
	if err != nil {
		return id, nil
	}
	if count, _ := said.RowsAffected(); count == 0 {
		// Let go of meanwhile, as its screen closed: the file goes too.
		if err := api.dropWaiting(ctx, `w.file_id = ?`, id); err != nil {
			return "", err
		}
		return "", errNoUpload
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM upload_parts WHERE upload_id = ?`, session); err == nil {
		for _, part := range parts {
			_ = api.files.Delete(ctx, part.key)
		}
	}
	return id, nil
}

func (api *API) keptUpload(response http.ResponseWriter, ctx context.Context, run AppRun, id string) *PlaceFile {
	found, err := api.PlaceFiles(ctx, run, []string{id})
	switch {
	case err != nil:
		writeBackendError(response, err)
		return nil
	case len(found) == 0:
		writeFailure(response, errNoUpload)
		return nil
	}
	return &found[0]
}

// DropPlaceUpload lets go of a session of the sender's, and of its file where
// that is whole and no action took it yet: its screen wants none of it.
func (api *API) DropPlaceUpload(ctx context.Context, run AppRun, session string) error {
	db := api.store.DB()
	var owner string
	var made sql.NullString
	err := db.QueryRowContext(ctx, `SELECT user_id, file_id FROM uploads WHERE id = ?`, session).Scan(&owner, &made)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (run.sender() == "" || owner != run.sender()) {
		return nil
	}
	if err != nil {
		return err
	}
	parts, err := api.uploadParts(ctx, session)
	if err != nil {
		return err
	}
	api.dropUpload(ctx, session, parts)
	if made.Valid {
		return api.dropWaiting(ctx, `w.file_id = ?`, made.String)
	}
	return nil
}
