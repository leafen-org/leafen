package platform

import (
	"context"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
)

// The drive as the apps put files in it: under the apps' line of the disk its
// files are on (disk_room.go) it keeps nothing new of theirs, whoever sends it
// — an app by the drive's API, a person or a guest at a screen, an agent, an
// outside address —, while what is there is read, moved and thrown away as
// ever.

// keepingRoom is the drive so.
func (service *Service) keepingRoom(drive AppDrive) AppDrive {
	if serve := drive.Serve; serve != nil {
		drive.Serve = func(response http.ResponseWriter, request *http.Request, run DriveRun) {
			if putsContent(request) && service.filesDiskLow() {
				response.WriteHeader(http.StatusInsufficientStorage)
				return
			}
			serve(response, request, run)
		}
	}
	if keep := drive.Keep; keep != nil {
		drive.Keep = func(ctx context.Context, run DriveRun, sent DriveSent) (string, error) {
			if service.filesDiskLow() {
				return "", ErrDriveFull
			}
			return keep(ctx, run, sent)
		}
	}
	if drive.Files != nil {
		drive.Files = roomyFiles{Drive: drive.Files, low: service.filesDiskLow}
	}
	return drive
}

// putsContent says a request of an app's brings the drive a file's bytes, or
// makes them again: an upload, or a copy.
func putsContent(request *http.Request) bool {
	path := request.URL.Path
	return request.Method != http.MethodGet && request.Method != http.MethodHead && !asksOfUpload(request) &&
		(strings.HasPrefix(path, "/upload/") || strings.HasPrefix(path, "/drive/upload/") || strings.HasSuffix(path, "/copy"))
}

// asksOfUpload says a piece brings nothing, and asks what of its file came.
func asksOfUpload(request *http.Request) bool {
	return strings.HasPrefix(request.Header.Get("Content-Range"), "bytes */") && request.ContentLength <= 0
}

type roomyFiles struct {
	appfiles.Drive
	low func() bool
}

func (files roomyFiles) StartAppUpload(ctx context.Context, run appfiles.Run, sent appfiles.Sent) (string, error) {
	if files.low() {
		return "", appfiles.ErrFull
	}
	return files.Drive.StartAppUpload(ctx, run, sent)
}

func (files roomyFiles) TakeAppUpload(response http.ResponseWriter, request *http.Request, run appfiles.Run, session string) *appfiles.File {
	if !asksOfUpload(request) && files.low() {
		response.WriteHeader(http.StatusInsufficientStorage)
		return nil
	}
	return files.Drive.TakeAppUpload(response, request, run, session)
}

func (files roomyFiles) SendAppFile(ctx context.Context, run appfiles.Run, sent appfiles.Sent) (appfiles.File, error) {
	if files.low() {
		return appfiles.File{}, appfiles.ErrFull
	}
	return files.Drive.SendAppFile(ctx, run, sent)
}

func (files roomyFiles) CopyIntoApp(ctx context.Context, run appfiles.Run, person account.Identity, fileID string) (appfiles.File, error) {
	if files.low() {
		return appfiles.File{}, appfiles.ErrFull
	}
	return files.Drive.CopyIntoApp(ctx, run, person, fileID)
}

func (files roomyFiles) PutAppFile(ctx context.Context, run appfiles.Run, sent appfiles.Sent, folder string) (appfiles.File, error) {
	if files.low() {
		return appfiles.File{}, appfiles.ErrFull
	}
	return files.Drive.PutAppFile(ctx, run, sent, folder)
}
