package platform

import (
	"context"
	"slices"
	"strings"
)

// What each app takes of the server's disk, told apart: its data, its files
// in the drive, and those of them in its trash.

// appStorage is what an app takes. FilesKept says the app keeps files in the
// drive, or kept some before: without it there is nothing to say of them. What
// they take is left out where it can't be read, the drive off.
type appStorage struct {
	DataBytes  int64  `json:"dataBytes"`
	FilesKept  bool   `json:"filesKept,omitempty"`
	FilesBytes *int64 `json:"filesBytes,omitempty"`
	TrashBytes *int64 `json:"trashBytes,omitempty"`
}

// filesUse is what each app's files take, by its account's ID in the drive;
// nil while the drive is off.
func (service *Service) filesUse(ctx context.Context) map[string]DriveUse {
	if !service.keepsFiles(ctx) || service.drive.Uses == nil {
		return nil
	}
	uses, err := service.drive.Uses(ctx)
	if err != nil {
		return nil
	}
	return uses
}

func (service *Service) storageOf(slug, appID string, packageBytes int64, keeps bool, files map[string]DriveUse) appStorage {
	use, kept := files[actorID(appID)]
	held := appStorage{DataBytes: service.storage(slug, packageBytes), FilesKept: kept || keeps}
	if held.FilesKept && files != nil {
		held.FilesBytes, held.TrashBytes = &use.Bytes, &use.TrashBytes
	}
	return held
}

// AppUse is an app and all it takes of the disk.
type AppUse struct {
	Name  string
	Bytes int64
}

// LargestApps are the installed apps that take most of the disk, their data
// and files together, the largest first, named for a person.
func (service *Service) LargestApps(ctx context.Context, userID string, most int) []AppUse {
	if !service.Answers(ctx) {
		return nil
	}
	language, files := service.language(ctx, userID), service.filesUse(ctx)
	uses := []AppUse{}
	for _, app := range service.installedApps() {
		use := files[actorID(app.manifest.ID)]
		uses = append(uses, AppUse{Name: app.manifest.NameIn(language), Bytes: service.storage(app.manifest.Slug, app.packageBytes) + use.Bytes + use.TrashBytes})
	}
	slices.SortStableFunc(uses, func(a, b AppUse) int {
		if a.Bytes != b.Bytes {
			return int(min(max(b.Bytes-a.Bytes, -1), 1))
		}
		return strings.Compare(a.Name, b.Name)
	})
	return uses[:min(most, len(uses))]
}
