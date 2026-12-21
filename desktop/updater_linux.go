//go:build linux && !android

package main

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/app"
)

// The Linux app says a newer version is out and changes nothing itself: a
// package is the computer's package tool's to change, and an AppImage a file
// of the person's own. It looks as the other systems' apps do (updater.go),
// in the release notice the servers read (release-v1.json) rather than the
// desktop update list, which names the Mac's and Windows' files alone, and
// the window's band opens the version's page (update_place.go).

// updatesByHand: the app says a newer version is out, and no more.
const updatesByHand = true

// placeByHand: the person installs the new version themselves.
const placeByHand = "by-hand"

// updaterPlatform is what the updater keeps of an update: the newer version
// out, for the person to install.
type updaterPlatform struct{ unswitchable *UnswitchableUpdate }

// updateListURL and readUpdateList are the list the app looks in.
func updateListURL() string { return app.ReleaseNoticeURL() }

func readUpdateList(raw []byte, now time.Time) (app.DesktopRelease, error) {
	return app.ReadReleaseNotice(raw, now)
}

// installedApp is where the app is installed.
func installedApp() (string, error) { return installedProgramPath() }

// switchPlace: the app never switches versions itself.
func switchPlace(string) string { return placeByHand }

// StagedUpdate is a version ready to switch to, which the Linux app never has.
type StagedUpdate struct {
	Version  string `json:"version"`
	Security bool   `json:"security"`
}

// RolledBack says a version didn't come up, which the Linux app never has to.
type RolledBack struct {
	Version string `json:"version"`
	Reason  string `json:"reason"`
}

// The window, the tray and the app's server ask the same of each system's
// updater; the Linux app fetches and switches nothing.
func (updater *Updater) Staged() *StagedUpdate       { return nil }
func (updater *Updater) Downloading() (int, bool)    { return 0, false }
func (updater *Updater) TakeRolledBack() *RolledBack { return nil }
func (updater *Updater) RestartNow() error           { return updater.OpenDownload() }
func (updater *Updater) ReadyAtStart() bool          { return false }
func (updater *Updater) HandOffAtStart(bool) bool    { return false }
func (updater *Updater) MarkUpdating()               {}
func (updater *Updater) MarkHealthy()                {}
func (updater *Updater) MarkBroken()                 {}
func (updater *Updater) atStart(string)              {}
func (updater *Updater) menuLine() (string, int)     { return "check", 0 }
func helperWorking(string) bool                      { return false }

// runUpdateHelper is the other systems' helper, which switches versions.
func runUpdateHelper([]string) int { return 1 }

// SetEnabled has the app look for newer versions, or not; turned off, what it
// said of one goes.
func (updater *Updater) SetEnabled(enabled bool) error {
	dir, err := updatesDir()
	if err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, updateSettingsFile), map[string]bool{"enabled": enabled}); err != nil || enabled {
		return err
	}
	updater.mu.Lock()
	told, desktop := updater.unswitchable != nil, updater.app
	updater.unswitchable = nil
	updater.mu.Unlock()
	if told && desktop != nil {
		tellPages(updateEventUnswitchable, nil)
	}
	return nil
}

// updateNow looks for a newer version now, as the person's press asks, even
// while their switch has looking off, and opens the page of one found.
func (updater *Updater) updateNow(ctx context.Context) error {
	if err := updater.check(ctx, true); err != nil {
		return err
	}
	return updater.OpenDownload()
}

// checkNow looks for a newer version at once, as the tray's "업데이트 확인"
// asks: it answers the newer version out, or nil when this one is the latest.
func (updater *Updater) checkNow(ctx context.Context) (*app.DesktopRelease, error) {
	release, err := updater.newerRelease(ctx, &http.Client{Timeout: 30 * time.Second}, false)
	if err == nil && release != nil {
		updater.cannotSwitch(release, placeByHand)
	}
	return release, err
}

// check looks for a newer version and tells the window of it.
func (updater *Updater) check(ctx context.Context, asked bool) error {
	updater.checking.Lock()
	defer updater.checking.Unlock()
	release, err := updater.newerRelease(ctx, &http.Client{Timeout: 30 * time.Second}, asked)
	if err == nil && release != nil {
		updater.cannotSwitch(release, placeByHand)
	}
	return err
}

// waitForExit waits for a process to end, at most limit, and says whether it
// did.
func waitForExit(pid int, limit time.Duration) bool {
	for until := time.Now().Add(limit); processAlive(pid); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(until) {
			return false
		}
	}
	return true
}
