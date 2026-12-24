package drive

import (
	"context"
	"errors"
	"io"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
	v3 "leafen.org/leafen/internal/drive/v3"
	"leafen.org/leafen/internal/storedfiles"
)

// The drive as the app platform asks it for an app's files at the app's screen
// (appfiles.Drive): each asked of v3 while the drive is on, counted for the
// server's stop, and why not told by the names both have.

var _ appfiles.Drive = (*Service)(nil)

// AppRunOf is a run of an app's as v3 hears of it.
func AppRunOf(run appfiles.Run) v3.AppRun {
	asks := v3.AppRun{App: account.App{ID: run.AppID, Name: run.AppName}, Person: run.Person}
	if run.Guest {
		asks.Guest = &v3.AppGuest{Visit: run.Visit, Open: run.Open}
	}
	return asks
}

func appFile(file v3.PlaceFile) appfiles.File {
	return appfiles.File{ID: file.ID, Name: file.Name, Type: file.MimeType, Size: file.Size}
}

// asked begins something asked of the drive for an app, ErrOff while it is off.
func (service *Service) asked(ctx context.Context) (done func(), err error) {
	if !service.AppFilesOn(ctx) {
		return nil, appfiles.ErrOff
	}
	service.inFlight.Add(1)
	return func() { service.inFlight.Add(-1) }, nil
}

// whyNot tells v3's no by the names the platform knows.
func whyNot(err error) error {
	why := error(nil)
	switch status, reason := v3.Refusal(err); {
	case err == nil:
		return nil
	case errors.Is(err, storedfiles.ErrNoRoom) || reason == "storageQuotaExceeded":
		why = appfiles.ErrFull
	case errors.Is(err, storedfiles.ErrSize):
		why = appfiles.ErrSize
	case status == http.StatusNotFound:
		why = appfiles.ErrGone
	case status == http.StatusForbidden:
		why = appfiles.ErrKept
	case status == http.StatusBadRequest || status == http.StatusConflict:
		why = appfiles.ErrAsked
	default:
		return err
	}
	return errors.Join(why, err)
}

func (service *Service) AppFiles(ctx context.Context, run appfiles.Run, ids []string) ([]appfiles.File, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	found, err := service.api.PlaceFiles(ctx, AppRunOf(run), ids)
	files := make([]appfiles.File, 0, len(found))
	for _, each := range found {
		files = append(files, appFile(each))
	}
	return files, whyNot(err)
}

func (service *Service) AppFileSeen(ctx context.Context, appID, userID, fileID string) (appfiles.File, bool, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return appfiles.File{}, false, err
	}
	defer done()
	found, in, err := service.api.PlaceFileSeen(ctx, appID, userID, fileID)
	return appFile(found), in, whyNot(err)
}

func (service *Service) ServeAppFile(response http.ResponseWriter, request *http.Request, appID, userID, fileID, saveAs string) {
	service.appHandler(func(response http.ResponseWriter, request *http.Request) {
		service.api.ServeAppFile(response, request, appID, userID, fileID, saveAs)
	}).ServeHTTP(response, request)
}

func (service *Service) ServeAppPass(response http.ResponseWriter, request *http.Request, run appfiles.Run, fileID, saveAs string) {
	service.appHandler(func(response http.ResponseWriter, request *http.Request) {
		service.api.ServeAppPass(response, request, AppRunOf(run), fileID, saveAs)
	}).ServeHTTP(response, request)
}

func (service *Service) StartAppUpload(ctx context.Context, run appfiles.Run, sent appfiles.Sent) (string, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	session, err := service.api.StartPlaceUpload(ctx, AppRunOf(run), upload(sent))
	return session, whyNot(err)
}

func upload(sent appfiles.Sent) v3.AppUpload {
	return v3.AppUpload{Name: sent.Name, MimeType: sent.Type, Size: sent.Size, Content: sent.Content}
}

func (service *Service) TakeAppUpload(response http.ResponseWriter, request *http.Request, run appfiles.Run, session string) *appfiles.File {
	var made *appfiles.File
	service.appHandler(func(response http.ResponseWriter, request *http.Request) {
		if found := service.api.TakePlaceUpload(response, request, AppRunOf(run), session); found != nil {
			file := appFile(*found)
			made = &file
		}
	}).ServeHTTP(response, request)
	return made
}

func (service *Service) DropAppUpload(ctx context.Context, run appfiles.Run, session string) error {
	done, err := service.asked(ctx)
	if err != nil {
		return err
	}
	defer done()
	return whyNot(service.api.DropPlaceUpload(ctx, AppRunOf(run), session))
}

func (service *Service) CopyIntoApp(ctx context.Context, run appfiles.Run, person account.Identity, fileID string) (appfiles.File, error) {
	return service.oneFile(ctx, func() (v3.PlaceFile, error) {
		return service.api.CopyIntoPlace(ctx, AppRunOf(run), person, fileID)
	})
}

func (service *Service) CopyOutOfApp(ctx context.Context, run appfiles.Run, person account.Identity, fileID string, to appfiles.Kept) (appfiles.File, error) {
	return service.oneFile(ctx, func() (v3.PlaceFile, error) {
		return service.api.CopyOutOfPlace(ctx, AppRunOf(run), person, fileID, to.Name, to.Folder, to.Seen)
	})
}

func (service *Service) PutAppFile(ctx context.Context, run appfiles.Run, sent appfiles.Sent, folder string) (appfiles.File, error) {
	return service.oneFile(ctx, func() (v3.PlaceFile, error) {
		return service.api.PutInPlace(ctx, AppRunOf(run), upload(sent), folder)
	})
}

func (service *Service) SendAppFile(ctx context.Context, run appfiles.Run, sent appfiles.Sent) (appfiles.File, error) {
	return service.oneFile(ctx, func() (v3.PlaceFile, error) { return service.api.SendToPlace(ctx, AppRunOf(run), upload(sent)) })
}

func (service *Service) oneFile(ctx context.Context, does func() (v3.PlaceFile, error)) (appfiles.File, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return appfiles.File{}, err
	}
	defer done()
	made, err := does()
	return appFile(made), whyNot(err)
}

func (service *Service) OpenAppFile(ctx context.Context, run appfiles.Run, fileID string) (appfiles.File, io.ReadCloser, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return appfiles.File{}, nil, err
	}
	defer done()
	found, content, err := service.api.OpenInPlace(ctx, AppRunOf(run), fileID)
	return appFile(found), content, whyNot(err)
}
