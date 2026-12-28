package servicemount

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/platformmount"
	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/leafen-drive/drive"
	v3 "leafen.org/leafen/leafen-drive/drive/v3"
)

// The installed apps' own files, which the drive keeps (its app_places.go) and
// the platform asks for (its app_files.go): each is handed the other here, as
// neither imports the other.

// driveForApps is the drive once it is mounted, and platformUsesApp and
// platformManagesApp what the platform says of a person and an app, and
// platformHandedApps which apps were passed on to someone else, set as it
// is mounted: nil in a build without it (leafen_noapps), where no one uses any.
var (
	driveForApps                        *drive.Service
	platformUsesApp, platformManagesApp func(ctx context.Context, appID, userID string) (bool, error)
	platformHandedApps                  func(ctx context.Context, reader string) (map[string]string, error)
	platformAboutApp                    func(ctx context.Context, appID, userID string) (name, path, icon string)
	platformTakesFiles                  func(appID string) bool
)

// drivePeople is who may use and who manages an app, for the drive: read at
// each call, as the drive is mounted before the platform.
var drivePeople = v3.AppPeople{
	Uses: func(ctx context.Context, appID, userID string) (bool, error) {
		if platformUsesApp == nil {
			return false, nil
		}
		return platformUsesApp(ctx, appID, userID)
	},
	Manages: func(ctx context.Context, appID, userID string) (bool, error) {
		if platformManagesApp == nil {
			return false, nil
		}
		return platformManagesApp(ctx, appID, userID)
	},
	Takes: func(appID string) bool { return platformTakesFiles != nil && platformTakesFiles(appID) },
	Handed: func(ctx context.Context, reader string) (map[string]string, error) {
		if platformHandedApps == nil {
			return nil, errors.New("this Leafen has no apps to say who manages them")
		}
		return platformHandedApps(ctx, reader)
	},
	About: func(ctx context.Context, appID, userID string) (about v3.AppAbout) {
		if platformAboutApp != nil {
			about.Name, about.Path, about.Icon = platformAboutApp(ctx, appID, userID)
		}
		return about
	},
}

// appDrive hands the platform the drive.
func appDrive(service *drive.Service) platformmount.AppDrive {
	return platformmount.AppDrive{On: service.AppFilesOn, Route: service.AppRoute, Clear: service.ClearAppFiles, Restore: service.RestoreAppFiles, Files: service, GuestBytes: service.AppGuestBytes,
		ForgetGuests: service.ForgetGuestFiles,
		Keep: func(ctx context.Context, run platformmount.DriveRun, sent platformmount.DriveSent) (string, error) {
			id, err := service.KeepAppUpload(ctx, driveRun(run), v3.AppUpload{Name: sent.Name, MimeType: sent.Type, Content: sent.Content, Size: sent.Size})
			if errors.Is(err, storedfiles.ErrNoRoom) {
				err = platformmount.ErrDriveFull
			}
			return id, err
		},
		Serve: func(response http.ResponseWriter, request *http.Request, run platformmount.DriveRun) {
			service.ServeApp(response, request, driveRun(run))
		},
		Uses: func(ctx context.Context) (map[string]platformmount.DriveUse, error) {
			found, err := service.AppUses(ctx)
			uses := make(map[string]platformmount.DriveUse, len(found))
			for app, use := range found {
				uses[app] = platformmount.DriveUse{Bytes: use.Bytes, TrashBytes: use.TrashBytes, Files: use.Files + use.TrashFiles + use.GoneFiles}
			}
			return uses, err
		},
		Take: func(ctx context.Context, appID, userID string, since time.Time) ([]platformmount.DriveFile, error) {
			found, err := service.TakeAppFiles(ctx, appID, userID, since)
			taken := make([]platformmount.DriveFile, len(found))
			for at, file := range found {
				taken[at] = platformmount.DriveFile{ID: file.ID, Path: file.Path, Folder: file.Folder, Size: file.Size, Left: file.Left, Person: file.Person,
					Visit: file.Visit, Added: file.Added, Modified: file.Modified, Packed: file.Packed,
					Open: func(ctx context.Context) (io.ReadCloser, error) { return service.OpenTakenFile(ctx, file) }}
			}
			return taken, err
		}}
}

// driveRun is a run of an app as the drive takes it.
func driveRun(run platformmount.DriveRun) v3.AppRun {
	asks := v3.AppRun{App: account.App{ID: run.AppID, Name: run.AppName}, Person: run.Person}
	if run.Guest {
		asks.Guest = &v3.AppGuest{Visit: run.Visit, Open: run.Open}
	}
	return asks
}
