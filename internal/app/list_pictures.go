package app

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pictures a signed list names — the screenshots of the app catalog's apps
// (app_platform_catalog_listing.go), and those of what Leafen reviewed of what
// else people share (shared_list_pictures.go) — are fetched by the server once
// and kept by their SHA-256 in one folder, so whoever looks through a list
// isn't told to where its pictures are. Anyone of them goes and is fetched again.

// listPicturesKept is how many the server keeps fetched, the oldest going first.
const listPicturesKept = 300

// keptListPicture is one fetched before and its type, "" for none kept.
func keptListPicture(app core.App, digest string) ([]byte, string) {
	data, err := os.ReadFile(filepath.Join(app.DataDir(), appScreenshotsFolder, digest))
	if err != nil {
		return nil, ""
	}
	return data, listPictureKind(data)
}

// keepListPicture keeps one whose digest was found to be this.
func keepListPicture(app core.App, digest string, data []byte) {
	folder := filepath.Join(app.DataDir(), appScreenshotsFolder)
	if os.MkdirAll(folder, 0o700) != nil {
		return
	}
	trimListPictures(folder)
	temporary, err := os.CreateTemp(folder, ".shot-*")
	if err != nil {
		return
	}
	_, writeErr := temporary.Write(data)
	if closeErr := temporary.Close(); writeErr == nil && closeErr == nil {
		_ = os.Rename(temporary.Name(), filepath.Join(folder, digest))
	}
	_ = os.Remove(temporary.Name())
}

// listPictureKind is a picture's type, "" for one that isn't a picture Leafen shows.
func listPictureKind(data []byte) string {
	switch kind := http.DetectContentType(data); kind {
	case "image/png", "image/jpeg", "image/webp":
		return kind
	}
	return ""
}

// trimListPictures lets go of the oldest kept past listPicturesKept.
func trimListPictures(folder string) {
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) < listPicturesKept {
		return
	}
	type kept struct {
		name string
		at   time.Time
	}
	files := []kept{}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			files = append(files, kept{entry.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(a, b int) bool { return files[a].at.Before(files[b].at) })
	for _, file := range files[:len(files)-listPicturesKept+1] {
		_ = os.Remove(filepath.Join(folder, file.name))
	}
}
