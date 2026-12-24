//go:build !leafen_noapps

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/applisting"
)

// What Leafen's list of apps asks of each app it takes (the rules of the
// list), as an entry of a catalog carries it for Browse's details: the
// devices the app is made for, two or more screenshots on each, its source's
// license, what its version changed, and for an app on the app platform why
// it uses each service. A screenshot is named by its address and SHA-256;
// the server fetches it, keeps it if its SHA-256 is the entry's and shows it
// to the administrator itself, as the entry's icon is shown from inside the
// signed index — their browser asks no address a catalog names. A
// catalog given as a file shows none.

// The devices an app may be made for.
const (
	appDeviceMobile  = "mobile"
	appDeviceDesktop = "desktop"
)

// appCatalogScreenshot is one of an app's screenshots as its entry names it.
type appCatalogScreenshot struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// appCatalogScreenshots are an app's screenshots by device. An entry written
// before the list asked for them carries an empty list, read as none.
type appCatalogScreenshots struct {
	Mobile  []appCatalogScreenshot `json:"mobile,omitempty"`
	Desktop []appCatalogScreenshot `json:"desktop,omitempty"`
}

func (shots *appCatalogScreenshots) UnmarshalJSON(raw []byte) error {
	if trimmed := bytes.TrimSpace(raw); bytes.HasPrefix(trimmed, []byte("[")) || bytes.Equal(trimmed, []byte("null")) {
		*shots = appCatalogScreenshots{}
		return nil
	}
	type plain appCatalogScreenshots
	return json.Unmarshal(raw, (*plain)(shots))
}

// of is a device's screenshots.
func (shots appCatalogScreenshots) of(device string) []appCatalogScreenshot {
	if device == appDeviceMobile {
		return shots.Mobile
	}
	if device == appDeviceDesktop {
		return shots.Desktop
	}
	return nil
}

// appCatalogListed fills what Browse's details show of an entry: its
// devices, its screenshots at the server's own addresses, its license,
// what its version changed, why it uses each service and its source's
// repository on GitHub (owner/name; "" for none, or a name GitHub couldn't
// have, which the details link to). Only Leafen's own list reviews the
// versions it takes; another catalog's are shown unreviewed.
func appCatalogListed(wire appCatalogEntryWire, catalog storedAppCatalog, entry appCatalogApp) appCatalogEntryWire {
	wire.Reviewed = catalog.Kind == "official"
	wire.Devices, wire.License, wire.Changes = appCatalogDevices(entry.Devices), entry.License, appTextOrEmpty(entry.Changes)
	wire.Repo = applisting.RepoName(entry.Repo)
	wire.Screenshots = appCatalogScreenshotsWire{Mobile: []appCatalogScreenshotWire{}, Desktop: []appCatalogScreenshotWire{}}
	if catalog.Source != "file" {
		for _, device := range []string{appDeviceMobile, appDeviceDesktop} {
			shown := []appCatalogScreenshotWire{}
			for index, shot := range entry.Screenshots.of(device) {
				if !appDigestPattern.MatchString(shot.SHA256) || shot.URL == "" {
					continue
				}
				shown = append(shown, appCatalogScreenshotWire{Width: shot.Width, Height: shot.Height,
					URL: apiRoot + "/admin/apps/catalogs/" + url.PathEscape(catalog.ID) + "/apps/" + url.PathEscape(entry.ID) +
						"/screenshots/" + device + "/" + strconv.Itoa(index) + "?v=" + shot.SHA256[:16]})
			}
			if device == appDeviceMobile {
				wire.Screenshots.Mobile = shown
			} else {
				wire.Screenshots.Desktop = shown
			}
		}
	}
	why := map[string]map[string]string{}
	for _, use := range entry.Uses {
		why[use.Service] = use.Why
	}
	for index := range wire.Uses {
		wire.Uses[index].Why = appTextOrEmpty(why[wire.Uses[index].Service])
	}
	return wire
}

// appCatalogDevices are the devices an entry names that Leafen knows, in order.
func appCatalogDevices(named []string) []string {
	devices := []string{}
	for _, device := range []string{appDeviceMobile, appDeviceDesktop} {
		for _, each := range named {
			if each == device {
				devices = append(devices, device)
				break
			}
		}
	}
	return devices
}

// appCatalogListingFilled gives every Browse entry its details' fields,
// empty where its catalog names none: the built-in apps' too.
func appCatalogListingFilled(apps []appCatalogEntryWire) {
	for position := range apps {
		app := &apps[position]
		if app.Devices == nil {
			app.Devices = []string{}
		}
		if app.Changes == nil {
			app.Changes = map[string]string{}
		}
		if app.Screenshots.Mobile == nil {
			app.Screenshots.Mobile = []appCatalogScreenshotWire{}
		}
		if app.Screenshots.Desktop == nil {
			app.Screenshots.Desktop = []appCatalogScreenshotWire{}
		}
		for index := range app.Uses {
			if app.Uses[index].Why == nil {
				app.Uses[index].Why = map[string]string{}
			}
		}
	}
}

// appCatalogScreenshotMaxBytes bounds a screenshot; appScreenshotsKept how
// many the server keeps fetched, the oldest going first.
const (
	appCatalogScreenshotMaxBytes = 4 << 20
	appScreenshotsKept           = 300
)

// serveAppCatalogScreenshot shows one of a listed app's screenshots to the
// server's administrator, who alone browses the catalogs and installs:
// fetched from the address its entry names once, kept by its SHA-256 when it
// is the entry's and a picture, and shown from there.
func serveAppCatalogScreenshot(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	catalog, err := loadAppCatalog(event.App, event.Request.PathValue("catalogId"))
	if err != nil {
		return appCatalogFailure(event, err)
	}
	index, ok := readAppCatalogIndex(catalog)
	position, err := strconv.Atoi(event.Request.PathValue("index"))
	if !ok || err != nil || catalog.Source == "file" {
		return apiError(event, http.StatusNotFound, errorCodeAppPlatformInputInvalid, "No such screenshot.")
	}
	var shot *appCatalogScreenshot
	for _, entry := range append(append([]appCatalogApp{}, index.Apps...), index.ServiceApps...) {
		if entry.ID != event.Request.PathValue("appId") || position < 0 {
			continue
		}
		// Of the version Browse shows, which its address names.
		for _, version := range entry.shown() {
			if shots := version.Screenshots.of(event.Request.PathValue("device")); shot == nil && position < len(shots) &&
				strings.HasPrefix(shots[position].SHA256, event.Request.URL.Query().Get("v")) {
				shot = &shots[position]
			}
		}
	}
	if shot == nil || !appDigestPattern.MatchString(shot.SHA256) {
		return apiError(event, http.StatusNotFound, errorCodeAppPlatformInputInvalid, "No such screenshot.")
	}
	// The list's picture comes in its own time the first time, and is kept as a file.
	giveTurnsBack(event.Request)
	data, kind, err := appCatalogScreenshotKept(event.Request.Context(), event.App, catalog, *shot)
	if err != nil {
		return appCatalogFailure(event, err)
	}
	header := event.Response.Header()
	header.Set("Content-Type", kind)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	header.Set("Cache-Control", "private, max-age=604800, immutable")
	return event.Blob(http.StatusOK, kind, data)
}

// appCatalogScreenshotKept is a screenshot by its SHA-256: kept already, or
// fetched now and kept.
func appCatalogScreenshotKept(ctx context.Context, app core.App, catalog storedAppCatalog, shot appCatalogScreenshot) ([]byte, string, error) {
	folder := filepath.Join(app.DataDir(), appScreenshotsFolder)
	path := filepath.Join(folder, shot.SHA256)
	if data, err := os.ReadFile(path); err == nil {
		if kind := appScreenshotKind(data); kind != "" {
			return data, kind, nil
		}
	}
	base, _ := url.Parse(catalog.URL)
	if base == nil {
		base = &url.URL{}
	}
	target, err := base.Parse(shot.URL)
	if err != nil {
		return nil, "", refuse(errAppCatalogInvalid, "the catalog's screenshot address isn't one")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	data, err := fetchAppCatalogBytes(ctx, target.String(), appCatalogScreenshotMaxBytes)
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(data)
	kind := appScreenshotKind(data)
	switch {
	case hex.EncodeToString(digest[:]) != shot.SHA256:
		return nil, "", refuse(errAppCatalogInvalid, "the screenshot isn't the file the catalog names")
	case kind == "":
		return nil, "", refuse(errAppCatalogInvalid, "the screenshot isn't a PNG, JPEG or WebP picture")
	}
	if os.MkdirAll(folder, 0o700) == nil {
		appScreenshotsTrimmed(folder)
		if temporary, err := os.CreateTemp(folder, ".shot-*"); err == nil {
			_, writeErr := temporary.Write(data)
			if closeErr := temporary.Close(); writeErr == nil && closeErr == nil {
				_ = os.Rename(temporary.Name(), path)
			}
			_ = os.Remove(temporary.Name())
		}
	}
	return data, kind, nil
}

// appScreenshotKind is a screenshot's type, "" for one that isn't a picture Leafen shows.
func appScreenshotKind(data []byte) string {
	switch kind := http.DetectContentType(data); kind {
	case "image/png", "image/jpeg", "image/webp":
		return kind
	}
	return ""
}

// appScreenshotsTrimmed lets go of the oldest screenshots kept past appScreenshotsKept.
func appScreenshotsTrimmed(folder string) {
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) < appScreenshotsKept {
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
	for _, file := range files[:len(files)-appScreenshotsKept+1] {
		_ = os.Remove(filepath.Join(folder, file.name))
	}
}

// appCatalogScreenshotProblem is what an entry's screenshots lack, "" for none.
func appCatalogScreenshotProblem(entry appCatalogApp) string {
	for _, device := range []string{appDeviceMobile, appDeviceDesktop} {
		for index, shot := range entry.Screenshots.of(device) {
			if shot.URL == "" || !appDigestPattern.MatchString(shot.SHA256) {
				return fmt.Sprintf("screenshots.%s[%d] names no address or SHA-256", device, index)
			}
		}
	}
	return ""
}
