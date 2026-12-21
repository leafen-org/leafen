//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"leafen.org/leafen/internal/app"
)

// The Mac app and the Windows zip update themselves: the app fetches a newer
// version the list names in the background and checks it — the list's
// SHA-256, then on macOS the system's own checks of who made it: Leafen's
// team's code signature and notarization (update_publisher_darwin.go); the
// Windows program carries no signature, so there the release key's list and
// its SHA-256 are the checks — and keeps it ready. The switch happens the
// next time the app starts, or now when the person restarts: a helper waits
// for the app to end, keeps a copy of the data and the old app, puts the new
// one in place and starts it (update_helper.go). When the new version doesn't
// come up within two minutes — or within half an hour while its server says
// it is bringing the data up to date — the helper puts the old app and data
// back, starts it and says so, and that version is skipped; a switch that
// failed before the new version ran waits for the next start
// (update_tries.go). A store's app (the Microsoft Store's, the Mac App
// Store's) is its store's to update and takes no part.

const (
	updateHealthWait = 2 * time.Minute
	// A version whose server is bringing its data up to date says so every
	// updateProgressEvery (server.go); the helper waits on while it heard so
	// within updateProgressFresh, up to updateHealthWaitUpdating in all.
	updateProgressFresh      = 30 * time.Second
	updateHealthWaitUpdating = 30 * time.Minute
	updateMaxBytes           = 1 << 30
	updateEventStaged        = "leafen:update-staged"
	updateStagedFile         = "staged.json"
	updateRolledBack         = "rolled-back.json"
	updatePendingHealth      = "pending-health.json"
)

// StagedUpdate is a newer version fetched, checked and ready to switch to.
type StagedUpdate struct {
	Version  string `json:"version"`
	Security bool   `json:"security"`
	From     string `json:"from"`
	Kind     string `json:"kind"`
	// Payload is the new app in the updates folder; Target where the
	// running app is installed.
	Payload string `json:"payload"`
	Target  string `json:"target"`
}

// RolledBack says a version didn't come up and the old one came back.
type RolledBack struct {
	Version string `json:"version"`
	Reason  string `json:"reason"`
}

// updaterPlatform is what the updater keeps of an update: the version ready
// to switch to, and while a newer one downloads, its bytes so far and in all,
// for the update line's "업데이트 다운로드 중(n%)" (app_menu_bar_darwin.go, the
// Windows tray in tray_desktop.go).
type updaterPlatform struct {
	staged         *StagedUpdate
	downloading    bool
	received, size int64
	// unswitchable is a newer version this app can't switch to where it
	// runs (update_place.go).
	unswitchable *UnswitchableUpdate
}

// updatesByHand is a Linux app's (updater_linux.go).
const updatesByHand = false

// updateListURL and readUpdateList are the list the app looks in: the desktop
// update list, which names each system's file.
func updateListURL() string { return app.DesktopReleaseListURL() }

func readUpdateList(raw []byte, now time.Time) (app.DesktopRelease, error) {
	return app.ReadDesktopRelease(raw, now)
}

// SetEnabled turns updating itself on or off; turning it off also lets go
// of a version already fetched, so nothing changes at the next start.
func (updater *Updater) SetEnabled(enabled bool) error {
	dir, err := updatesDir()
	if err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, updateSettingsFile), map[string]bool{"enabled": enabled}); err != nil {
		return err
	}
	// The app menu's update line comes or goes at once.
	defer redrawUpdateLine()
	if enabled {
		return nil
	}
	updater.mu.Lock()
	staged, desktop := updater.staged, updater.app
	updater.staged = nil
	updater.mu.Unlock()
	_ = os.Remove(filepath.Join(dir, updateStagedFile))
	if staged != nil {
		_ = os.RemoveAll(filepath.Join(dir, staged.Version))
	}
	if desktop != nil {
		tellPages(updateEventStaged, nil)
	}
	return nil
}

// Staged is the version ready to switch to, or nil.
func (updater *Updater) Staged() *StagedUpdate {
	updater.mu.Lock()
	defer updater.mu.Unlock()
	return updater.staged
}

// Downloading says how far a newer version has downloaded, in whole
// percent rounded to the nearest, while one is on its way: from
// when the list names it until it is checked and ready, or has failed.
func (updater *Updater) Downloading() (int, bool) {
	updater.mu.Lock()
	defer updater.mu.Unlock()
	return downloadPercent(updater.received, updater.size), updater.downloading
}

func downloadPercent(received, size int64) int {
	if size <= 0 {
		return 0
	}
	return int(min(max((received*200+size)/(size*2), 0), 100))
}

// followDownload keeps how far the download is and draws the app menu's
// update line again when its whole percent moves or the download starts or
// ends.
func (updater *Updater) followDownload(downloading bool, received, size int64) {
	updater.mu.Lock()
	moved := downloading != updater.downloading || downloadPercent(received, size) != downloadPercent(updater.received, updater.size)
	updater.downloading, updater.received, updater.size = downloading, received, size
	updater.mu.Unlock()
	if moved {
		redrawUpdateLine()
	}
}

// menuLine is the app menu's update line while updating is on: "restart"
// once a newer version is ready, "downloading" with its whole percent while
// one is on its way, else "check" (app_menu_desktop.go updateLine).
func (updater *Updater) menuLine() (string, int) {
	if updater.Staged() != nil {
		return "restart", 0
	}
	if percent, downloading := updater.Downloading(); downloading {
		return "downloading", percent
	}
	return "check", 0
}

// TakeRolledBack answers, once, a version that didn't come up.
func (updater *Updater) TakeRolledBack() *RolledBack {
	dir, err := updatesDir()
	if err != nil {
		return nil
	}
	rolled := &RolledBack{}
	if !readJSON(filepath.Join(dir, updateRolledBack), rolled) {
		return nil
	}
	_ = os.Remove(filepath.Join(dir, updateRolledBack))
	return rolled
}

// RestartNow switches to the ready version now: the helper takes over and
// the app ends.
func (updater *Updater) RestartNow() error {
	staged := updater.Staged()
	if staged == nil {
		return errors.New("no new version is ready")
	}
	// Asked before the helper takes over, which waits for the app to end.
	if !tabsLetEnd() {
		return errors.New("the person keeps the app open for now")
	}
	if err := updater.handOff(staged, false); err != nil {
		tabsGoOn()
		return err
	}
	updater.mu.Lock()
	desktop := updater.app
	updater.mu.Unlock()
	if desktop != nil {
		desktop.Quit()
	}
	return nil
}

// updateNow switches to the ready version, or fetches the newer one now and
// keeps it ready, as the six-hourly look does: the band then offers the
// restart (updateEventStaged). It is the person's press, so it fetches even
// while their switch has updating off (newerRelease).
func (updater *Updater) updateNow(ctx context.Context) error {
	if updater.Staged() != nil {
		return updater.RestartNow()
	}
	return updater.check(ctx, true)
}

// ReadyAtStart says a version made ready earlier waits to start instead of
// this one.
func (updater *Updater) ReadyAtStart() bool {
	// A store's app sharing the data folder with a zip's never switches.
	if packagedApp() {
		return false
	}
	dir, err := updatesDir()
	if err != nil {
		return false
	}
	// A switch under way starts the app once it is done; this start leaves
	// it to that switch.
	if switchUnderWay(dir) {
		return true
	}
	staged := &StagedUpdate{}
	if !readJSON(filepath.Join(dir, updateStagedFile), staged) || !app.NewerReleaseVersion(staged.Version, app.ReleaseVersion()) {
		return false
	}
	// An app that can't be switched where it runs hands nothing off
	// (update_place.go).
	if runningPlace() != "" {
		return false
	}
	// Handed off before with no word since (HandOffAtStart): given up now,
	// before the window asks what to say.
	if handedOffBefore(dir, staged.Version) {
		updater.giveUp(dir, staged.Version, "its switch didn't finish")
		return false
	}
	// The start a helper made after putting the switch off goes on as the
	// app; the next one tries again (update_tries.go).
	if sparedStart(dir, staged.Version) {
		return false
	}
	enabled, err := updater.Enabled()
	return err == nil && enabled["enabled"]
}

// HandOffAtStart starts the helper instead of the app, answering whether it
// did; the app then ends. The new version starts as this one was: behind
// its window when it was opened at login. A start while a switch is under
// way (switchUnderWay) ends too, for that switch starts the app. A version
// an earlier start already handed off, with no word since on how its switch
// ended, isn't handed off again: its helper ended before it could say, and
// each start would end the same way. It is given up, as is one whose helper
// doesn't start, and this start goes on as the app.
func (updater *Updater) HandOffAtStart(background bool) bool {
	if packagedApp() {
		return false
	}
	dir, err := updatesDir()
	if err != nil {
		return false
	}
	if switchUnderWay(dir) {
		return true
	}
	staged := &StagedUpdate{}
	if !readJSON(filepath.Join(dir, updateStagedFile), staged) {
		return false
	}
	if handedOffBefore(dir, staged.Version) {
		updater.giveUp(dir, staged.Version, "its switch didn't finish")
		return false
	}
	err = updater.handOff(staged, background)
	return err == nil || errors.Is(err, errSwitchUnderWay)
}

// MarkUpdating tells a helper waiting on this version that its server is
// still bringing the data up to date.
func (updater *Updater) MarkUpdating() { markPending("updating-", "updating") }

// MarkHealthy tells a helper waiting on this version that it came up.
func (updater *Updater) MarkHealthy() { markPending("healthy-", "ok") }

// MarkBroken tells a helper waiting on this version that its server couldn't
// start — the data not brought up to date, the database not opened —: the
// version's own fault, which the helper doesn't wait out.
func (updater *Updater) MarkBroken() { markPending("broken-", "broken") }

// markPending leaves a helper waiting on this version a word, when one does.
func markPending(prefix, word string) {
	dir, err := updatesDir()
	if err != nil {
		return
	}
	pending := &StagedUpdate{}
	if readJSON(filepath.Join(dir, updatePendingHealth), pending) && pending.Version == app.ReleaseVersion() {
		_ = os.WriteFile(filepath.Join(dir, prefix+pending.Version), []byte(word), 0o600)
	}
}

// atStart clears what an earlier switch left and takes up a version
// fetched before, as Run starts.
func (updater *Updater) atStart(dir string) {
	// What an earlier switch left: the helper's copy, and a version that
	// didn't start.
	_, pendingErr := os.Stat(filepath.Join(dir, updatePendingHealth))
	working := helperWorking(dir)
	if errors.Is(pendingErr, os.ErrNotExist) && !working {
		_ = os.RemoveAll(filepath.Join(dir, updateHelperCopy))
		// A switch cut off before its last step leaves its other copy
		// beside the app (swapInto, update_swap_*.go).
		if target, err := installedApp(); err == nil {
			clearSwapLeftovers(target)
		}
		if failed, err := filepath.Glob(filepath.Join(dir, "failed-*")); err == nil {
			for _, path := range failed {
				_ = os.RemoveAll(path)
			}
		}
	}
	// A switch whose helper ended before the new version said it came up —
	// the Mac shut down while the data was brought up to date —: on this
	// version a new helper waits as that one would have; on another, the
	// switch went back partway and its version is given up.
	if pending := (&StagedUpdate{}); pendingErr == nil && !working && readJSON(filepath.Join(dir, updatePendingHealth), pending) {
		if pending.Version == app.ReleaseVersion() {
			if err := startUpdateWatcher(dir, openedAtLogin()); err != nil {
				switchLog(dir, "no helper could watch %s: %v", pending.Version, err)
			}
		} else {
			abandonVersion(dir, pending.Version, "its switch didn't finish")
		}
	}
	staged := &StagedUpdate{}
	enabled, _ := updater.Enabled()
	if !readJSON(filepath.Join(dir, updateStagedFile), staged) {
		return
	}
	// A version this one isn't older than — the new app installed by hand
	// over one whose switch never happened — goes with its files.
	if !app.NewerReleaseVersion(staged.Version, app.ReleaseVersion()) {
		if !working && staged.Version != "" {
			_ = os.Remove(filepath.Join(dir, updateStagedFile))
			_ = os.RemoveAll(filepath.Join(dir, staged.Version))
		}
		return
	}
	// An app that can't be switched where it runs offers no restart: the
	// version stays for the copy that fetched it, or goes when this copy
	// fetched it before it could no longer be switched.
	if runningPlace() != "" {
		if target, err := installedApp(); err == nil && staged.Target == target && !working {
			_ = os.Remove(filepath.Join(dir, updateStagedFile))
			_ = os.RemoveAll(filepath.Join(dir, staged.Version))
		}
		return
	}
	if enabled["enabled"] {
		updater.mu.Lock()
		updater.staged = staged
		updater.mu.Unlock()
	}
}

// checkNow looks for a newer version at once, as the app menu's "업데이트
// 확인" asks (app_menu_desktop.go): it answers the newer version the list
// names, or nil when this one is the latest, and fetches the newer one in the
// background as the six-hourly check does.
func (updater *Updater) checkNow(ctx context.Context) (*app.DesktopRelease, error) {
	release, err := updater.newerRelease(ctx, &http.Client{Timeout: 30 * time.Second}, false)
	if err != nil || release == nil {
		return nil, err
	}
	go func() {
		if err := updater.check(context.Background(), false); err != nil {
			fmt.Fprintln(os.Stderr, "leafen update:", err)
		}
	}()
	return release, nil
}

// check fetches a newer version the list names and keeps it ready, one check
// at a time: the six-hourly one, the menu's, or the band's press (`asked`).
func (updater *Updater) check(ctx context.Context, asked bool) error {
	updater.checking.Lock()
	defer updater.checking.Unlock()
	client := &http.Client{Timeout: 30 * time.Second}
	release, err := updater.newerRelease(ctx, client, asked)
	if err != nil || release == nil {
		return err
	}
	dir, err := updatesDir()
	if err != nil {
		return err
	}
	if staged := updater.Staged(); staged != nil && staged.Version == release.Version {
		return nil
	}
	var asset *app.DesktopAsset
	for index := range release.Assets {
		if release.Assets[index].OS == runtime.GOOS && release.Assets[index].Arch == runtime.GOARCH {
			asset = &release.Assets[index]
		}
	}
	if asset == nil {
		return nil
	}
	target, err := installedApp()
	if err != nil {
		return err
	}
	// Where the app can't be switched it fetches nothing; the band says why
	// (update_place.go).
	if place := switchPlace(target); place != "" {
		updater.cannotSwitch(release, place)
		return nil
	}
	// The menu's line counts the download from here until the version is
	// ready or has failed.
	updater.followDownload(true, 0, asset.Size)
	defer updater.followDownload(false, 0, 0)
	versionDir := filepath.Join(dir, release.Version)
	_ = os.RemoveAll(versionDir)
	if err := os.MkdirAll(versionDir, 0o700); err != nil {
		return err
	}
	download := filepath.Join(versionDir, "download")
	received := func(bytes int64) { updater.followDownload(true, bytes, asset.Size) }
	if err := fetchVerified(ctx, client, asset, download, received); err != nil {
		_ = os.RemoveAll(versionDir)
		return err
	}
	payload, err := unpackUpdate(download, filepath.Join(versionDir, "payload"))
	if err == nil {
		err = verifyPublisher(payload)
	}
	if err != nil {
		_ = os.RemoveAll(versionDir)
		return err
	}
	_ = os.Remove(download)
	staged := &StagedUpdate{Version: release.Version, Security: release.Security, From: app.ReleaseVersion(),
		Kind: asset.Kind, Payload: payload, Target: target}
	if err := writeJSON(filepath.Join(dir, updateStagedFile), staged); err != nil {
		return err
	}
	updater.mu.Lock()
	previous := updater.staged
	updater.staged = staged
	desktop := updater.app
	updater.mu.Unlock()
	// A newer version replaces one fetched before.
	if previous != nil && previous.Version != staged.Version {
		_ = os.RemoveAll(filepath.Join(dir, previous.Version))
	}
	if desktop != nil {
		tellPages(updateEventStaged, staged)
	}
	return nil
}

func copyFile(from, to string, mode os.FileMode) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(target, source); err != nil {
		target.Close()
		return err
	}
	return target.Close()
}
