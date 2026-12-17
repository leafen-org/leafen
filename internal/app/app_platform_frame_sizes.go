//go:build !leafen_noapps

package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/webscreens"
)

// A version's files never change at their frame address, so a browser keeps
// them for a year without asking again, and one that ended while it wrote a
// file into its cache keeps the part it had. Chrome keeps nothing a frame with
// no origin reads; Safari's engine, the desktop and phone apps', does, and the
// app's screen stayed broken until its next version. Leafen's own list under
// the frame's address says how large each of them is whole, which the script
// Leafen puts first in each of the app's pages (appframe.KeepWhole) measures
// the copies of what the page read against and fetches anew those cut short.
// Its pages, asked for again each time, and Leafen's own scripts are not in
// it. The frame's files and this list answer every origin alike, as the
// frame, with no origin, asks for them.

// appFrameSizesPath is where that list stands among an app's files.
const appFrameSizesPath = "ui/.leafen/files.json"

// serveAppFrameSizes answers the list for a valid ticket's version: the size
// of each file whole, by the path the frame reads it at.
func serveAppFrameSizes(event *core.RequestEvent, ticket string, install storedAppInstall) error {
	files := []struct {
		Path        string `db:"path"`
		Size        int64  `db:"size"`
		ContentType string `db:"content_type"`
	}{}
	err := event.App.DB().NewQuery(`SELECT [[path]], [[size]], [[content_type]] FROM {{leafen_app_package_files}}
		WHERE [[package_hash]] = {:hash}`).Bind(dbx.Params{"hash": install.PackageHash}).All(&files)
	if err != nil {
		return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, err))
	}
	sizes := map[string]int64{}
	for _, file := range files {
		if strings.HasPrefix(file.Path, appPackageTopFolderUI) && !appFrameHTML(file.ContentType) && !strings.HasPrefix(file.Path, "ui/.leafen/") {
			sizes[appFramePrefix+ticket+"/"+file.Path] = file.Size
		}
	}
	header := event.Response.Header()
	webscreens.AnswerEveryOrigin(header)
	header.Set("X-Content-Type-Options", "nosniff")
	// The address names the version, whose files never change.
	header.Set("Cache-Control", "private, max-age=31536000, immutable")
	return event.JSON(http.StatusOK, map[string]any{"sizes": sizes})
}
