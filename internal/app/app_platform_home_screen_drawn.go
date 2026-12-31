//go:build !leafen_noapps

package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app whose home screen picture is an SVG — its own, or the first letter
// Leafen draws for one without a picture — has a PNG of it kept too, drawn by
// an administrator's browser as the app's screen opens: the server draws no
// SVG and holds no fonts for every script, and Safari's share sheet and home
// screen take only a PNG at a web address, heading the sheet with the
// server's own icon otherwise. A PNG is kept by the picture it was drawn
// from, so an update that changes the picture, its color or its name's
// letter waits for one drawn anew; until then the app's SVG stands alone.

const (
	appHomeScreenDrawnPrefix   = "leafen_app_home_icons/"
	appHomeScreenDrawnMaxBytes = 256 << 10
	// The square Safari's touch icons are.
	appHomeScreenDrawnSize = 180
)

// appHomeScreenDrawnKey is where the PNG drawn from an SVG is kept, by the
// SVG's fingerprint.
func appHomeScreenDrawnKey(svg []byte) string {
	sum := sha256.Sum256(svg)
	return appHomeScreenDrawnPrefix + hex.EncodeToString(sum[:]) + ".png"
}

// loadAppHomeScreenDrawn is the PNG kept for the app's SVG picture now, if
// one is.
func loadAppHomeScreenDrawn(app core.App, install storedAppInstall, manifest appManifest) ([]byte, bool) {
	svg, kind := appHomeScreenIcon(app, install, manifest)
	if kind != "image/svg+xml" {
		return nil, false
	}
	fsys, err := app.NewFilesystem()
	// dropped read: a drawn icon only; unread, the app's SVG stands alone
	if err != nil {
		return nil, false
	}
	defer fsys.Close()
	reader, err := fsys.GetReader(appHomeScreenDrawnKey(svg))
	if err != nil {
		return nil, false
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, appHomeScreenDrawnMaxBytes+1))
	if err != nil || len(data) > appHomeScreenDrawnMaxBytes {
		return nil, false
	}
	return data, true
}

// appHomeScreenIconToDraw is whether a server administrator opening the app
// is asked to draw its picture as a PNG for the server to keep: home screen
// apps are on (an address for its manifest), its picture is an SVG and none
// is kept for it yet. Only Leafen's screen reads it, never the app.
func appHomeScreenIconToDraw(app core.App, userID, manifestURL string, install storedAppInstall, manifest appManifest) (bool, error) {
	if manifestURL == "" {
		return false, nil
	}
	if _, kind := appHomeScreenIcon(app, install, manifest); kind != "image/svg+xml" {
		return false, nil
	}
	if _, kept := loadAppHomeScreenDrawn(app, install, manifest); kept {
		return false, nil
	}
	return isAdministrator(app, userID)
}

// keepAppHomeScreenDrawnRoute keeps the PNG an administrator's browser drew
// of the app's SVG picture: a 180px square PNG, kept for the picture the app
// has now.
func keepAppHomeScreenDrawnRoute(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	install, err := loadAppInstall(event.App, event.Request.PathValue("installId"))
	if err != nil {
		return appPlatformFailure(event, err)
	}
	_, manifest, err := loadAppPackage(event.App, install.PackageHash)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	svg, kind := appHomeScreenIcon(event.App, install, manifest)
	if kind != "image/svg+xml" {
		return apiError(event, http.StatusConflict, errorCodeAppPlatformInputInvalid, "The app's picture is one a home screen takes as it is.")
	}
	data, err := io.ReadAll(io.LimitReader(event.Request.Body, appHomeScreenDrawnMaxBytes+1))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, "Send the picture as a PNG.")
	}
	if len(data) > appHomeScreenDrawnMaxBytes {
		return apiError(event, http.StatusRequestEntityTooLarge, errorCodeAppPlatformInputInvalid, "The picture is larger than 256 KB.")
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil || picture.Bounds() != image.Rect(0, 0, appHomeScreenDrawnSize, appHomeScreenDrawnSize) {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, "Send a 180 by 180 PNG.")
	}
	fsys, err := event.App.NewFilesystem()
	if err != nil {
		return appPlatformFailure(event, err)
	}
	defer fsys.Close()
	key := appHomeScreenDrawnKey(svg)
	giveBack, err := takeStoredFileTurn(event.Request.Context(), key)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	defer giveBack()
	// Drawn by another administrator's browser meanwhile, it is kept already.
	if _, kept := loadAppHomeScreenDrawn(event.App, install, manifest); kept {
		return event.NoContent(http.StatusNoContent)
	}
	if err := fsys.Upload(data, key); err != nil {
		return appPlatformFailure(event, err)
	}
	return event.NoContent(http.StatusNoContent)
}
