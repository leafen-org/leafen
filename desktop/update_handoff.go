//go:build (darwin && !ios) || windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/app"
)

// How the app hands a switch of versions to its helper
// (update_helper.go) and how the two keep from crossing: one helper at a
// time holds the lock beside the updates; the app notes the version it
// handed off, which the helper clears once it has switched or said why not;
// and both write what happened into the switch's log there.

const (
	// The lock a helper holds while it works; it writes its process into it
	// once it holds it, which the app it took over from waits for.
	updateHelperLock = "helper.lock"
	// updateHandOff notes the version an app handed off to a helper.
	updateHandOff   = "handoff.json"
	updateSwitchLog = "switch.log"
	// A helper that hasn't taken the lock by then didn't start. Its first
	// start can take this long where macOS translates the Intel app
	// (Rosetta): every copy of the program anew, 17 to 34 seconds on a
	// loaded Mac where the app's own program starts in a quarter of a second.
	updateHelperStartWait = 2 * time.Minute
	// A helper waits this long for an app that is only checking the lock.
	updateHelperLockWait = 5 * time.Second
)

// handOff starts the helper that switches to the ready version once this
// app has ended, and waits until it has taken over; when it doesn't, the
// app goes on as it is and the version waits for the next start
// (update_tries.go).
func (updater *Updater) handOff(staged *StagedUpdate, background bool) error {
	dir, err := updatesDir()
	if err != nil {
		return err
	}
	if helperWorking(dir) {
		return errSwitchUnderWay
	}
	if err := claimHandOff(dir, staged.Version); err != nil {
		return err
	}
	if err := startUpdateHelper(dir, background); err != nil {
		updater.putOff(dir, staged, err.Error())
		return err
	}
	switchLog(dir, "handed %s off to the update helper", staged.Version)
	return nil
}

// giveUp drops a version whose switch didn't happen (abandonVersion).
// The window's band lets go of the restart it offered and says the version
// was given up.
func (updater *Updater) giveUp(dir, version, reason string) {
	abandonVersion(dir, version, reason)
	updater.letGo(version)
}

// letGo lets go of a version given up: the window's band and the app menu
// no longer offer its restart.
func (updater *Updater) letGo(version string) {
	updater.mu.Lock()
	if updater.staged != nil && updater.staged.Version == version {
		updater.staged = nil
	}
	desktop := updater.app
	updater.mu.Unlock()
	redrawUpdateLine()
	if desktop != nil {
		desktop.Event.Emit(updateEventStaged, nil)
	}
}

// startUpdateHelper starts the helper that switches versions once the app
// has ended — this program again, from its own copy (copyAppForHelper,
// update_keep_*.go) — and waits until it has taken over.
func startUpdateHelper(dir string, background bool) error {
	command, err := helperCommand(dir, "--pid", fmt.Sprint(os.Getpid()))
	if err != nil {
		return err
	}
	if background {
		command.Args = append(command.Args, "--background")
	}
	if err := startDetached(command); err != nil {
		return err
	}
	return waitForHelper(dir, command)
}

// helperCommand copies the app for a helper and makes its command, which
// names the installed app.
func helperCommand(dir string, args ...string) (*exec.Cmd, error) {
	target, err := installedApp()
	if err != nil {
		return nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	executable, _ = filepath.EvalSymlinks(executable)
	program, err := copyAppForHelper(dir, target, filepath.Base(executable))
	if err != nil {
		return nil, err
	}
	command := exec.Command(program, append([]string{"apply-update", "--target", target}, args...)...)
	command.Env = os.Environ()
	detach(command)
	return command, nil
}

// startUpdateWatcher starts a helper that waits on this version as the one
// that switched to it would have (update_helper.go watch).
func startUpdateWatcher(dir string, background bool) error {
	command, err := helperCommand(dir, "--watch", "--pid", fmt.Sprint(os.Getpid()))
	if err != nil {
		return err
	}
	if background {
		command.Args = append(command.Args, "--background")
	}
	if err := startDetached(command); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	switchLog(dir, "a helper watches %s, whose switch's helper ended before it came up", app.ReleaseVersion())
	return nil
}

// waitedOn says whether this version is the one a switch waits on to come
// up.
func waitedOn(dir string) bool {
	pending := &StagedUpdate{}
	return readJSON(filepath.Join(dir, updatePendingHealth), pending) && pending.Version == app.ReleaseVersion()
}

// waitForHelper waits for a started helper to take the lock, answering why
// not when it ended first or didn't within updateHelperStartWait; one that
// didn't is stopped.
func waitForHelper(dir string, command *exec.Cmd) error {
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	pid := strconv.Itoa(command.Process.Pid)
	deadline := time.After(updateHelperStartWait)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-ended:
			return fmt.Errorf("the update helper ended as it started (%v)", err)
		case <-deadline:
			_ = command.Process.Kill()
			return errors.New("the update helper didn't start")
		case <-tick.C:
			if held, err := os.ReadFile(filepath.Join(dir, updateHelperLock)); err == nil && string(held) == pid && helperWorking(dir) {
				return nil
			}
		}
	}
}

// abandonVersion gives a version up after its switch didn't happen or it
// didn't come up: it is dropped and skipped, and the band says the app went
// back to the version before and its data.
func abandonVersion(dir, version, reason string) {
	switchLog(dir, "%s given up: %s", version, reason)
	_ = os.Remove(filepath.Join(dir, updateStagedFile))
	_ = os.Remove(filepath.Join(dir, updateHandOff))
	_ = os.Remove(filepath.Join(dir, updatePendingHealth))
	_ = os.Remove(filepath.Join(dir, updateTriesFile))
	_ = os.RemoveAll(filepath.Join(dir, version))
	_ = writeJSON(filepath.Join(dir, updateSkipFile), map[string]string{"version": version})
	_ = writeJSON(filepath.Join(dir, updateRolledBack), RolledBack{Version: version, Reason: reason})
}

// handOffNote notes a hand-off: the version, the app that handed it off
// and when.
type handOffNote struct {
	Version string `json:"version"`
	PID     int    `json:"pid"`
	At      int64  `json:"at"`
}

// handOffStarting says whether another app is handing a switch off right
// now: it noted so within the minute and still runs, its helper not holding
// the lock yet.
func handOffStarting(dir string) bool {
	note := handOffNote{}
	return readJSON(filepath.Join(dir, updateHandOff), &note) && note.PID > 0 && note.PID != os.Getpid() &&
		processAlive(note.PID) && time.Since(time.Unix(note.At, 0)) < time.Minute
}

// switchUnderWay says whether a switch is under way that will start the app
// once it is done — a helper works, or an app is handing off to one — so a
// start now leaves the app to it; the version the helper started and waits
// on goes on.
func switchUnderWay(dir string) bool {
	return (helperWorking(dir) && !waitedOn(dir)) || handOffStarting(dir)
}

// handedOffBefore says whether an earlier start handed this version off to a
// helper that never said how its switch ended.
func handedOffBefore(dir, version string) bool {
	note := handOffNote{}
	return readJSON(filepath.Join(dir, updateHandOff), &note) && note.Version == version && !handOffStarting(dir)
}

// switchLog adds a line to the switch's log beside the updates, for the
// person or a supporter to read; a long log starts again.
func switchLog(dir, format string, args ...any) {
	path := filepath.Join(dir, updateSwitchLog)
	if info, err := os.Stat(path); err == nil && info.Size() > 256<<10 {
		_ = os.Remove(path)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	line := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(file, "%s %s [%d] %s\n", time.Now().UTC().Format(time.RFC3339), app.ReleaseVersion(), os.Getpid(), strings.TrimSpace(line))
}

// errSwitchUnderWay: another app hands off, or a helper works, now.
var errSwitchUnderWay = errors.New("a switch is already under way")

// claimHandOff notes the version this app hands off to a helper, unless
// another app noted its own hand-off first — two starts at once hand off
// once.
func claimHandOff(dir, version string) error {
	path := filepath.Join(dir, updateHandOff)
	data, err := json.Marshal(handOffNote{Version: version, PID: os.Getpid(), At: time.Now().Unix()})
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		if handOffStarting(dir) {
			return errSwitchUnderWay
		}
		// A note no hand-off stands behind any more.
		_ = os.Remove(path)
		file, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	}
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}
