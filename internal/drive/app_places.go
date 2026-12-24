package drive

import (
	"context"
	"io"
	"net/http"
	"time"

	v3 "leafen.org/leafen/internal/drive/v3"
)

// What the app platform asks of the drive for an installed app that keeps
// files (v3's place.go), while the drive is on and its file open; ErrOff
// otherwise. An app that is removed leaves its place be; what has to be done
// to one while the drive is off is the platform's to keep and to ask again.

// AppFilesOn says whether apps keep files now: the drive is on, its file open.
func (service *Service) AppFilesOn(ctx context.Context) bool {
	return service.enabled(ctx) && service.ready()
}

// AppRoute says whether a request is one an app may make of the drive for
// itself, guest for a run of someone with no account.
func (service *Service) AppRoute(request *http.Request, guest bool) bool {
	return service.AppFilesOn(request.Context()) && service.api.AppRoute(request, guest)
}

// ServeApp answers a request an app makes of the drive for itself, by the Drive
// API's own shapes: /drive/v3/… and /upload/drive/v3/….
func (service *Service) ServeApp(response http.ResponseWriter, request *http.Request, run v3.AppRun) {
	service.appHandler(func(response http.ResponseWriter, request *http.Request) {
		service.api.ServeApp(response, request, run)
	}).ServeHTTP(response, request)
}

// appHandler answers a request of an app's as the drive's own routes answer:
// nothing while the drive is off, and counted for the server's stop.
func (service *Service) appHandler(answer http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if !service.AppFilesOn(request.Context()) {
			unavailable(response, http.StatusServiceUnavailable, "drive_off", "The drive is off.")
			return
		}
		service.counted(flowing(answer)).ServeHTTP(response, request)
	})
}

// KeepAppUpload keeps a file someone sent an app at its screen, waiting for the
// app to put it in a folder, and answers its ID.
func (service *Service) KeepAppUpload(ctx context.Context, run v3.AppRun, upload v3.AppUpload) (string, error) {
	if !service.AppFilesOn(ctx) {
		return "", ErrOff
	}
	service.inFlight.Add(1)
	defer service.inFlight.Add(-1)
	return service.api.KeepUpload(ctx, run, upload)
}

// AppUses is what each app's files take, those in its trash apart, by the
// app's ID.
func (service *Service) AppUses(ctx context.Context) (map[string]v3.PlaceUse, error) {
	if !service.AppFilesOn(ctx) {
		return nil, ErrOff
	}
	return service.api.PlaceUses(ctx)
}

// AppGuestBytes is what the files people with no account sent an app take, its
// trash counted.
func (service *Service) AppGuestBytes(ctx context.Context, appID string) (int64, error) {
	if !service.AppFilesOn(ctx) {
		return 0, ErrOff
	}
	return service.api.GuestBytes(ctx, appID)
}

// ForgetGuestFiles lets go of what people with no account sent apps and none
// took in a day; ErrOff while the drive is off, which keeps it as it is.
func (service *Service) ForgetGuestFiles(ctx context.Context) error {
	if !service.AppFilesOn(ctx) {
		return ErrOff
	}
	service.inFlight.Add(1)
	defer service.inFlight.Add(-1)
	return service.api.ForgetGuestFiles(ctx, time.Now())
}

// ClearAppFiles deletes all an app keeps in the drive for good, and answers how
// many files a legal matter's hold or a retention rule keeps.
func (service *Service) ClearAppFiles(ctx context.Context, appID string) (kept int, err error) {
	if !service.AppFilesOn(ctx) {
		return 0, ErrOff
	}
	service.inFlight.Add(1)
	defer service.inFlight.Add(-1)
	return service.api.ClearPlace(ctx, appID)
}

// TakeAppFiles reads what an app keeps in the drive, for whoever manages the
// app to take it out: with what the app deleted at since or later, and why
// one's content isn't to be. OpenTakenFile opens one's content.
func (service *Service) TakeAppFiles(ctx context.Context, appID, userID string, since time.Time) ([]v3.TakenFile, error) {
	if !service.AppFilesOn(ctx) {
		return nil, ErrOff
	}
	return service.api.TakenOf(ctx, appID, userID, since)
}

func (service *Service) OpenTakenFile(ctx context.Context, file v3.TakenFile) (io.ReadCloser, error) {
	if !service.AppFilesOn(ctx) {
		return nil, ErrOff
	}
	return service.api.OpenTaken(ctx, file)
}

// RestoreAppFiles puts back what an app deleted since a time, which its own
// data goes back to, and answers how many items came back.
func (service *Service) RestoreAppFiles(ctx context.Context, appID string, since time.Time) (int, error) {
	if !service.AppFilesOn(ctx) {
		return 0, ErrOff
	}
	service.inFlight.Add(1)
	defer service.inFlight.Add(-1)
	return service.api.RestorePlace(ctx, appID, since)
}
