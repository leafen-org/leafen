//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// The app reads the signed desktop update list when it starts and every six
// hours. The Mac app and the Windows zip update themselves
// (updater_switch.go); the Linux app only says one is out
// (updater_linux.go): the first two fetch a newer version in the background, check it
// and switch to it the next time they start, or now when the person
// restarts. The Microsoft Store's app is the store's to update
// (packaged_windows.go), as the Mac App Store's is; servers in Docker or on a
// NAS never update themselves. LEAFEN_DESKTOP_AUTO_UPDATE=off, or the
// person's switch, keeps the app as it is and says nothing; with the
// person's switch off, a server newer than the app still has the band offer
// an update, which a press fetches (update_server_newer.go).

const (
	autoUpdateEnv      = "LEAFEN_DESKTOP_AUTO_UPDATE"
	updateCheckEvery   = 6 * time.Hour
	updatesFolder      = "updates"
	updateSettingsFile = "settings.json"
	updateSkipFile     = "skip.json"
)

// Updater is the app's own updater, bound for the window. What it keeps
// besides the lock and the app is the update's (updaterPlatform).
type Updater struct {
	mu  sync.Mutex
	app *application.App
	// Held while a check reads the list, so the menu's and the six-hourly
	// one never run at once.
	checking sync.Mutex
	updaterPlatform
}

func newUpdater() *Updater { return &Updater{} }

// runningUpdater is the app's updater, for its menu's "업데이트 확인"
// (app_menu_desktop.go).
var runningUpdater *Updater

func (updater *Updater) setApp(desktop *application.App) {
	updater.mu.Lock()
	updater.app = desktop
	updater.mu.Unlock()
	runningUpdater = updater
	// The app's server answers an agent for it (update_agent.go).
	app.UseDesktopUpdater(updater.agentUpdater())
}

func updatesDir() (string, error) {
	data, err := localDataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(data, updatesFolder)
	return dir, os.MkdirAll(dir, 0o700)
}

func readJSON(path string, target any) bool {
	data, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(data, target) == nil
}

func writeJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Enabled says whether the app looks for newer versions, and whether the
// environment decides it (a company's deployment) or a store updates the app,
// which leaves the window no switch to show; and whether the app only says a
// newer version is out, which the person installs (byHand).
func (updater *Updater) Enabled() (map[string]bool, error) {
	if packagedApp() {
		return map[string]bool{"enabled": false, "managed": true, "store": true}, nil
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv(autoUpdateEnv)), "off") {
		return map[string]bool{"enabled": false, "managed": true}, nil
	}
	dir, err := updatesDir()
	if err != nil {
		return nil, err
	}
	settings := map[string]bool{"enabled": true}
	readJSON(filepath.Join(dir, updateSettingsFile), &settings)
	return map[string]bool{"enabled": settings["enabled"], "managed": false, "byHand": updatesByHand}, nil
}

// UpdateNow is the app band's button while the app's own server has found a
// security release this app hasn't taken yet (web AppUpdateNotice): it does
// what this install can do now. A store's app opens its page in the store,
// which updates it once it has the version; the others fetch it now, or
// switch to it when it is ready (updateNow).
func (updater *Updater) UpdateNow() error {
	if packagedApp() {
		return updater.openURL(storePageURL())
	}
	return updater.updateNow(context.Background())
}

// openURL opens an address in the browser, or the app that takes its scheme.
func (updater *Updater) openURL(address string) error {
	updater.mu.Lock()
	desktop := updater.app
	updater.mu.Unlock()
	if desktop == nil {
		return errors.New("the app's window isn't up yet")
	}
	return openInBrowser(address)
}

// Run looks for a newer version now and every six hours.
func (updater *Updater) Run(ctx context.Context) {
	if packagedApp() {
		return
	}
	if dir, err := updatesDir(); err == nil {
		updater.atStart(dir)
	}
	for {
		err := updater.check(ctx, false)
		if err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "leafen update:", err)
		}
		// The last check and why it failed stay beside the updates, for the
		// person or a supporter to read.
		if dir, dirErr := updatesDir(); dirErr == nil {
			last := map[string]string{"at": time.Now().UTC().Format(time.RFC3339)}
			if err != nil {
				last["error"] = err.Error()
			}
			_ = writeJSON(filepath.Join(dir, "last-check.json"), last)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateCheckEvery):
		}
	}
}

// updateUnreachable is a check that got no update list at all: no answer
// from the list's host, or one cut off on the way — the connection's doing,
// where a list that came and didn't hold (an answer other than the list, a
// signature or a form that doesn't hold) is the list's (checkForUpdates).
type updateUnreachable struct{ err error }

func (unreachable updateUnreachable) Error() string { return unreachable.err.Error() }

func (unreachable updateUnreachable) Unwrap() error { return unreachable.err }

// newerRelease reads the update list and answers its version when it is newer
// than this one and not one that didn't come up here, or nil. While the
// person's switch has updating off it reads nothing, unless the person asked
// for an update with a press (`asked`); a company's deployment that turned it
// off keeps it off.
func (updater *Updater) newerRelease(ctx context.Context, client *http.Client, asked bool) (*app.DesktopRelease, error) {
	if enabled, err := updater.Enabled(); err != nil || !enabled["enabled"] && (!asked || enabled["managed"]) {
		return nil, err
	}
	listURL := updateListURL()
	if listURL == "" {
		return nil, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, updateUnreachable{err}
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	response.Body.Close()
	if err != nil {
		return nil, updateUnreachable{err}
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the update list didn't answer (%d)", response.StatusCode)
	}
	// The list host's time stands in for a clock set back (app.ReleaseListNow).
	release, err := readUpdateList(raw, app.ReleaseListNow(time.Now(), response))
	if err != nil {
		return nil, err
	}
	if !app.NewerReleaseVersion(release.Version, app.ReleaseVersion()) {
		return nil, nil
	}
	dir, err := updatesDir()
	if err != nil {
		return nil, err
	}
	skip := map[string]string{}
	if readJSON(filepath.Join(dir, updateSkipFile), &skip) && skip["version"] == release.Version {
		return nil, nil
	}
	return &release, nil
}
