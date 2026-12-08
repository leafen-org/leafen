//go:build darwin && !ios

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"leafen.org/leafen/internal/app"
)

// Where the Mac app is installed and who made a new version of it, for the
// updater (updater_switch.go): the app's bundle, and macOS's own checks of
// the bundle a list named.

// leafenMacPublisher is the code requirement a new version from Leafen's
// lists meets on macOS: a Developer ID Application signature of Leafen's own
// team, the requirement macOS itself writes for such an app. Notarization
// alone takes an app any developer had notarized.
const leafenMacPublisher = `anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] exists` +
	` and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = "C2J8SUQ5M5"`

// verifyPublisher runs macOS's own checks of who made the new app. It is
// the second lock beside the list's: the list is signed by the release key
// and names each file's SHA-256 (app.ReadDesktopRelease), and the file must
// also be signed by Leafen's team and notarized, so neither a stolen release
// key nor a file put up beside a release alone changes the app. Lists from a
// development address skip the team and notarization, which only Leafen's
// published builds carry.
func verifyPublisher(payload string) error {
	if output, err := exec.Command("codesign", "--verify", "--deep", "--strict", payload).CombinedOutput(); err != nil {
		return fmt.Errorf("the new version's signature doesn't hold: %s", strings.TrimSpace(string(output)))
	}
	if app.DesktopReleaseFromDevelopmentList() {
		return nil
	}
	if output, err := exec.Command("codesign", "--verify", "-R="+leafenMacPublisher, payload).CombinedOutput(); err != nil {
		return fmt.Errorf("the new version isn't signed by Leafen: %s", strings.TrimSpace(string(output)))
	}
	if output, err := exec.Command("spctl", "--assess", "--type", "execute", payload).CombinedOutput(); err != nil {
		return fmt.Errorf("the new version isn't notarized: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

// installedApp is where the running app is installed: its bundle.
func installedApp() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	executable, _ = filepath.EvalSymlinks(executable)
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(executable)))
	if !strings.HasSuffix(bundle, ".app") {
		return "", errors.New("the app isn't running from its bundle")
	}
	return bundle, nil
}

// installedProgram is the program of the app installed at target, which the
// helper starts.
func installedProgram(target string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(target, "Contents", "MacOS"))
	if err != nil || len(entries) == 0 {
		return "", errors.New("the app holds no program")
	}
	return filepath.Join(target, "Contents", "MacOS", entries[0].Name()), nil
}
