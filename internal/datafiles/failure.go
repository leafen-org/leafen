package datafiles

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A service's file that didn't upgrade or open at a start is said where its
// administrator looks, not only in the server's log: the server's page reads
// why the service is under maintenance from the start that serves (Failed),
// and `leafen update-failure`, which opens nothing beside a server that
// serves, reads the note that start leaves beside the service's copies from
// before its upgrades (ReadFailure). A start that upgrades and opens the
// file takes the note away.

// The kinds of reason a service's file fails to upgrade by.
const (
	// FailureNoRoom is a disk too full for the upgrade.
	FailureNoRoom = "no-room"
	// FailureNoWrite is a data folder the server can't write to.
	FailureNoWrite = "no-write"
	// FailureNoCopy is a copy from before the upgrade the server couldn't keep.
	FailureNoCopy = "no-copy"
	// FailureNewer is a file a newer Leafen upgraded.
	FailureNewer = "newer"
	// FailureStep is a step of the upgrade, or the opening, that stopped.
	FailureStep = "step"
)

// failureNote is the note, in the service's folder of copies from before its
// upgrades, of the last start that couldn't upgrade or open its file.
const failureNote = "upgrade-failed.json"

// Failure is a service's file that didn't upgrade or open at a start.
type Failure struct {
	Service string `json:"service"`
	File    string `json:"file"`
	// Kind is the kind of reason (Failure*), Error the error as it came.
	Kind  string `json:"kind"`
	Error string `json:"error"`
	// From is the step the file held, To the newest this program knows.
	From     int       `json:"from"`
	To       int       `json:"to"`
	FailedAt time.Time `json:"failedAt"`
}

// noCopy is a copy from before an upgrade that couldn't be kept.
type noCopy struct{ err error }

func (failure noCopy) Error() string {
	return "copying it aside before its upgrade: " + failure.err.Error()
}
func (failure noCopy) Unwrap() error { return failure.err }

func failureOf(file File, from int, err error, now time.Time) Failure {
	return Failure{Service: file.Service, File: file.Name, Kind: kindOf(err), Error: err.Error(), From: from, To: file.Newest,
		FailedAt: now.UTC()}
}

// kindOf is the kind of reason an upgrade failed by: the disk and the folder
// first, as a copy that couldn't be kept is most often for want of room.
func kindOf(err error) string {
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, ErrNewer):
		return FailureNewer
	case strings.Contains(text, "no space left"), strings.Contains(text, "disk is full"), strings.Contains(text, "not enough space"),
		strings.Contains(text, "disk quota"):
		return FailureNoRoom
	case strings.Contains(text, "permission denied"), strings.Contains(text, "access is denied"),
		strings.Contains(text, "read-only file system"), strings.Contains(text, "readonly database"):
		return FailureNoWrite
	case errors.As(err, new(noCopy)):
		return FailureNoCopy
	}
	return FailureStep
}

// Failed is why a service's file didn't upgrade or open at the start of the
// server that serves, false for one that did.
func Failed(service string) (Failure, bool) {
	maintenance.Lock()
	defer maintenance.Unlock()
	failure, found := maintenance.failures[service]
	return failure, found
}

// noteFailure leaves the failure's note in keep, the folder of a service's
// copies from before its upgrades, whole or not at all.
func noteFailure(keep string, failure Failure) error {
	folder := filepath.Join(keep, failure.Service)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(failure, "", "  ")
	if err != nil {
		return err
	}
	partial := filepath.Join(folder, "."+failureNote+".partial")
	if err := os.WriteFile(partial, raw, 0o600); err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	return os.Rename(partial, filepath.Join(folder, failureNote))
}

// forgetFailure takes a service's note away once its file upgraded and opened.
func forgetFailure(keep, service string) error {
	if err := os.Remove(filepath.Join(keep, service, failureNote)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ReadFailure is the note the last start left of a service's file it
// couldn't upgrade or open, false when its last start did.
func ReadFailure(keep, service string) (Failure, bool, error) {
	raw, err := os.ReadFile(filepath.Join(keep, service, failureNote))
	if errors.Is(err, os.ErrNotExist) {
		return Failure{}, false, nil
	} else if err != nil {
		return Failure{}, false, err
	}
	failure := Failure{}
	if err := json.Unmarshal(raw, &failure); err != nil {
		return Failure{}, false, err
	}
	return failure, true, nil
}
