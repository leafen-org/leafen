//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/app"
)

// The app's own server answers an agent for its updater, as the band and
// Settings → Server → Updates answer the person (internal/app's
// desktop_updates.go): where it stands, and applying it — the band's Restart
// now into the version ready, or the app menu's look for one now.

// agentUpdater is the updater as the app's server takes it.
func (updater *Updater) agentUpdater() app.DesktopUpdater {
	return app.DesktopUpdater{Read: updater.agentUpdate, Apply: updater.agentApply}
}

// agentUpdate says where the updater stands: a store's app, updating off,
// a version ready, one downloading, one this app can't switch to where it
// runs, or none newer as of its last look.
func (updater *Updater) agentUpdate() app.DesktopUpdate {
	if packagedApp() {
		return app.DesktopUpdate{State: "store"}
	}
	enabled, err := updater.Enabled()
	switch {
	case err != nil:
		return app.DesktopUpdate{State: "unchecked", CheckError: err.Error()}
	case enabled["managed"]:
		return app.DesktopUpdate{State: "managed"}
	case !enabled["enabled"]:
		return app.DesktopUpdate{State: "off"}
	}
	update := app.DesktopUpdate{State: "unchecked"}
	if dir, err := updatesDir(); err == nil {
		last := map[string]string{}
		if readJSON(filepath.Join(dir, "last-check.json"), &last) {
			update.State, update.CheckError = "latest", last["error"]
			update.CheckedAt, _ = time.Parse(time.RFC3339, last["at"])
		}
	}
	if staged := updater.Staged(); staged != nil {
		update.State, update.Version, update.Security = "ready", staged.Version, staged.Security
		return update
	}
	if percent, downloading := updater.Downloading(); downloading {
		update.State, update.Percent = "downloading", percent
		return update
	}
	if unswitchable := updater.Unswitchable(); unswitchable != nil {
		update.State, update.Version, update.Security, update.Place = "cannot_switch", unswitchable.Version, unswitchable.Security, unswitchable.Place
	}
	return update
}

// agentApply takes the newer version as the person would: a version ready
// restarts the app into it, a moment after the server answered, as the
// band's Restart now does; otherwise it looks for one now, as the app menu's
// look does, and fetches the newer one in the background. What it does is
// the answer: restarting, downloading, or as it stood.
func (updater *Updater) agentApply() app.DesktopUpdate {
	update := updater.agentUpdate()
	switch update.State {
	case "ready":
		update.State = "restarting"
		go func() {
			time.Sleep(time.Second)
			if err := updater.RestartNow(); err != nil {
				fmt.Fprintln(os.Stderr, "leafen update:", err)
			}
		}()
	case "latest", "unchecked":
		release, err := updater.checkNow(context.Background())
		looked := map[string]string{"at": time.Now().UTC().Format(time.RFC3339)}
		if err != nil {
			looked["error"] = err.Error()
		}
		if dir, dirErr := updatesDir(); dirErr == nil {
			_ = writeJSON(filepath.Join(dir, "last-check.json"), looked)
		}
		update = updater.agentUpdate()
		if release == nil || update.State == "ready" || update.State == "cannot_switch" {
			break
		}
		update.State, update.Version, update.Security = "downloading", release.Version, release.Security
		// One it can't switch to where it runs it doesn't fetch (update_place.go).
		if target, err := installedApp(); err == nil {
			if place := switchPlace(target); place != "" {
				update.State, update.Place = "cannot_switch", place
			}
		}
	}
	return update
}
