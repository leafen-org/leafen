package app

import (
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file a write lets go of stays a few minutes before it is deleted
// (fileReferenceDeleteGraceSeconds). Meanwhile whoever reads where it was may
// give it back there or elsewhere — an undo, a cut and paste
// (given_file_access.go): the server remembers those places for as long. A
// restart forgets them; the file's uploader still gives it back.

const (
	releasedFilePlacesStoreKey = "leafenReleasedFilePlaces"
	releasedFilePlaceKept      = (fileReferenceDeleteGraceSeconds + 60) * time.Second
)

type releasedFilePlaces struct {
	mu     sync.Mutex
	files  map[string][]releasedFilePlace
	tidied time.Time
}

type releasedFilePlace struct {
	pageID string
	// propertyID is the property of the database page it was a value of, ""
	// for any other place.
	propertyID string
	at         time.Time
}

func releasedFiles(app core.App) *releasedFilePlaces {
	return app.Store().GetOrSet(releasedFilePlacesStoreKey, func() any {
		return &releasedFilePlaces{files: map[string][]releasedFilePlace{}}
	}).(*releasedFilePlaces)
}

// noteReleasedFiles remembers the page, or database page, the files were
// shown on as a write takes them off it, and opens them to whoever reads its
// versions that name them.
func noteReleasedFiles(app core.App, pageID string, fileIDs ...string) error {
	return noteReleasedValueFiles(app, pageID, "", fileIDs...)
}

// noteReleasedValueFiles is noteReleasedFiles of a database page's value in a
// property.
func noteReleasedValueFiles(app core.App, pageID, propertyID string, fileIDs ...string) error {
	if pageID == "" || len(fileIDs) == 0 {
		return nil
	}
	if err := openPageHistoryFiles(app, pageID, fileIDs); err != nil {
		return err
	}
	released, now := releasedFiles(app), time.Now()
	released.mu.Lock()
	defer released.mu.Unlock()
	if now.Sub(released.tidied) > releasedFilePlaceKept {
		for fileID, places := range released.files {
			if places = slices.DeleteFunc(places, func(place releasedFilePlace) bool {
				return now.Sub(place.at) > releasedFilePlaceKept
			}); len(places) == 0 {
				delete(released.files, fileID)
			} else {
				released.files[fileID] = places
			}
		}
		released.tidied = now
	}
	for _, fileID := range fileIDs {
		places := slices.DeleteFunc(released.files[fileID], func(place releasedFilePlace) bool {
			return place.pageID == pageID && place.propertyID == propertyID
		})
		released.files[fileID] = append(places, releasedFilePlace{pageID: pageID, propertyID: propertyID, at: now})
	}
	return nil
}

// releasedFileReadable is whether the person reads a place the file was let
// go from lately.
func releasedFileReadable(app core.App, principalID, workspaceID, fileID string) (bool, error) {
	released, now := releasedFiles(app), time.Now()
	released.mu.Lock()
	places := slices.Clone(released.files[fileID])
	released.mu.Unlock()
	for _, place := range places {
		if now.Sub(place.at) > releasedFilePlaceKept {
			continue
		}
		authorization, err := authorizeReferencedFilePage(app, principalID, place.pageID)
		if isPermissionDenied(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if place.propertyID != "" {
			if shown, err := databaseValueShown(app, principalID, place.pageID, place.propertyID); err != nil {
				return false, err
			} else if !shown {
				continue
			}
		}
		if authorization.Workspace.WorkspaceID == workspaceID {
			return true, nil
		}
	}
	return false, nil
}
