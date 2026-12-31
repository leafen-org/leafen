package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A backup file sent from the browser to a server not set up yet, in parts: a
// part that breaks off leaves what came, and the same file named again goes on
// from there, after the server started anew too. One is kept at a time, in
// Leafen's own work folder, until the restore is together, the server is set
// up another way, or a day has gone by. The first setup's door is before
// every part (admitFirstSetup).

const (
	setupRestoreUploadPath     = apiRoot + "/setup/restore/upload"
	setupRestoreUploadFolder   = "setup-restore-upload"
	setupRestoreUploadPart     = 16 << 20
	setupRestoreUploadMost     = 1 << 40
	setupRestoreUploadCodeSent = "Leafen-Setup-Code"
	setupRestoreUploadsKey     = "leafenSetupRestoreUploads"
)

type setupRestoreUploads struct{ writing sync.Mutex }

// setupRestoreUpload is the file being sent, as its record keeps it.
type setupRestoreUpload struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Bytes    int64  `json:"bytes"`
	Modified int64  `json:"modified"`
}

type setupRestoreUploadInput struct {
	SetupCode string `json:"setupCode"`
	Name      string `json:"name"`
	Bytes     int64  `json:"bytes"`
	// When the file was last changed, in milliseconds: with its name and
	// length, what says it is the same file.
	Modified int64 `json:"modified"`
}

// setupRestoreUploadAnswer is how much of the file is here, how much a part
// may be, and once all of it is, what it is: no file where it is no backup.
type setupRestoreUploadAnswer struct {
	ID       string            `json:"id"`
	Received int64             `json:"received"`
	Part     int64             `json:"part"`
	Whole    bool              `json:"whole,omitzero"`
	File     *setupRestoreFile `json:"file,omitempty"`
}

func setupRestoreUploadsOf(app core.App) *setupRestoreUploads {
	return app.Store().GetOrSet(setupRestoreUploadsKey, func() any { return &setupRestoreUploads{} }).(*setupRestoreUploads)
}

func registerSetupRestoreUploadRoutes(event *core.ServeEvent) {
	event.Router.POST(setupRestoreUploadPath, beginSetupRestoreUpload)
	event.Router.PUT(setupRestoreUploadPath+"/{id}/{at}", takeSetupRestoreUploadPart).Bind(requestBodyLimit(setupRestoreUploadPart))
	event.Router.DELETE(setupRestoreUploadPath+"/{id}", endSetupRestoreUpload)
}

func setupRestoreUploadDir(app core.App) string {
	return filepath.Join(leafenTempDir(app.DataDir()), setupRestoreUploadFolder)
}

func (upload setupRestoreUpload) path(app core.App) string {
	return filepath.Join(setupRestoreUploadDir(app), "sent.zip")
}

// now is the file being sent, and how much of it is here.
func (*setupRestoreUploads) now(app core.App) (setupRestoreUpload, int64, bool) {
	upload := setupRestoreUpload{}
	record, err := os.ReadFile(filepath.Join(setupRestoreUploadDir(app), "sent.json"))
	if err != nil || json.Unmarshal(record, &upload) != nil || upload.ID == "" {
		return setupRestoreUpload{}, 0, false
	}
	info, err := os.Stat(upload.path(app))
	if err != nil {
		return setupRestoreUpload{}, 0, false
	}
	return upload, info.Size(), true
}

// whole is the file sent, once all of it is here.
func (uploads *setupRestoreUploads) whole(app core.App) (setupRestoreUpload, bool) {
	upload, received, sent := uploads.now(app)
	return upload, sent && received == upload.Bytes
}

func (upload setupRestoreUpload) answer(app core.App, received int64) setupRestoreUploadAnswer {
	answer := setupRestoreUploadAnswer{ID: upload.ID, Received: received, Part: setupRestoreUploadPart, Whole: received == upload.Bytes}
	if answer.Whole {
		if file, found := setupRestoreFileNamed(upload.path(app), upload.Name); found {
			answer.File = &file
		}
	}
	return answer
}

func dropSetupRestoreUpload(app core.App) error { return os.RemoveAll(setupRestoreUploadDir(app)) }

func beginSetupRestoreUpload(event *core.RequestEvent) error {
	input := setupRestoreUploadInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Name the backup file.")
	}
	if !admitFirstSetup(event, input.SetupCode) {
		return nil
	}
	if input.Name == "" || input.Name != filepath.Base(input.Name) || len(input.Name) > 255 || !isZipName(input.Name) || input.Bytes < 1 || input.Bytes > setupRestoreUploadMost {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "A backup file is a zip, as Settings makes one.")
	}
	uploads := setupRestoreUploadsOf(event.App)
	if !uploads.writing.TryLock() {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupBusy, "A part of a backup file is being taken.")
	}
	defer uploads.writing.Unlock()
	digest := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", input.Name, input.Bytes, input.Modified))
	upload := setupRestoreUpload{ID: hex.EncodeToString(digest[:12]), Name: input.Name, Bytes: input.Bytes, Modified: input.Modified}
	kept, received, sent := uploads.now(event.App)
	if !sent || kept.ID != upload.ID || received > upload.Bytes {
		received = 0
		if err := dropSetupRestoreUpload(event.App); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't take the backup file.", err)
		}
	}
	// What is still to come, and at least as much again once it is put together.
	if err := roomForRestore(event.App.DataDir(), uint64(upload.Bytes-received)+uint64(upload.Bytes)); err != nil {
		return answerSetupRestoreError(event, err)
	}
	if received == 0 {
		if err := upload.begin(event.App); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't take the backup file.", err)
		}
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, upload.answer(event.App, received))
}

func (upload setupRestoreUpload) begin(app core.App) error {
	if err := os.MkdirAll(setupRestoreUploadDir(app), 0o700); err != nil {
		return err
	}
	record, err := json.Marshal(upload)
	if err != nil {
		return err
	}
	return errors.Join(os.WriteFile(upload.path(app), nil, 0o600), os.WriteFile(filepath.Join(setupRestoreUploadDir(app), "sent.json"), record, 0o600))
}

// takeSetupRestoreUploadPart adds a part to the file where it says it goes;
// one for another place is answered with where the file is at, for the sender
// to go on from.
func takeSetupRestoreUploadPart(event *core.RequestEvent) error {
	if !admitFirstSetup(event, event.Request.Header.Get(setupRestoreUploadCodeSent)) {
		return nil
	}
	uploads := setupRestoreUploadsOf(event.App)
	if !uploads.writing.TryLock() {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupBusy, "A part of a backup file is being taken.")
	}
	defer uploads.writing.Unlock()
	upload, received, sent := uploads.now(event.App)
	at, err := strconv.ParseInt(event.Request.PathValue("at"), 10, 64)
	if !sent || upload.ID != event.Request.PathValue("id") || err != nil {
		return apiError(event, http.StatusNotFound, errorCodeScheduledBackupSnapshotUnavailable, "That backup file isn't being taken: begin again.")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	if at != received {
		return event.JSON(http.StatusOK, upload.answer(event.App, received))
	}
	file, err := os.OpenFile(upload.path(event.App), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't take the backup file.", err)
	}
	// What came of a part that broke off stays.
	came, err := io.Copy(file, io.LimitReader(event.Request.Body, upload.Bytes-received))
	err = errors.Join(err, file.Close())
	// The work folder is cleared of what nobody touched for a day.
	now := time.Now()
	_ = os.Chtimes(setupRestoreUploadDir(event.App), now, now) // dropped error: the file is as it is
	if diskFull(err) {
		return apiErrorFrom(event, http.StatusInsufficientStorage, errorCodeScheduledBackupNoSpace, "There's no room on this server for the backup file.", err)
	} else if err != nil {
		return apiErrorFrom(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "The part broke off.", err)
	}
	return event.JSON(http.StatusOK, upload.answer(event.App, received+came))
}

func endSetupRestoreUpload(event *core.RequestEvent) error {
	if !admitFirstSetup(event, event.Request.Header.Get(setupRestoreUploadCodeSent)) {
		return nil
	}
	uploads := setupRestoreUploadsOf(event.App)
	uploads.writing.Lock()
	defer uploads.writing.Unlock()
	if upload, _, sent := uploads.now(event.App); sent && upload.ID == event.Request.PathValue("id") {
		if err := dropSetupRestoreUpload(event.App); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't clear the backup file.", err)
		}
	}
	return event.NoContent(http.StatusNoContent)
}
