//go:build (darwin && !ios) || windows

package main

import (
	"os"
	"path/filepath"
)

// Which failed switches give a version up (update_helper.go,
// update_handoff.go): a version that didn't come up is at fault itself and is
// skipped at once (abandonVersion). A switch that failed before the new
// version ran — its helper slow to take over, as a Mac translating the Intel
// app's fresh copy (Rosetta) under load makes it; the data or the app not
// copied or moved while another program held a file — may go through the
// next time: the version stays ready, the old app goes on as it is, and the
// person's next start tries again. Only the same version failing so
// updateSwitchTries times is given up.

const (
	// updateTriesFile counts the version's switches put off so far.
	updateTriesFile   = "tries.json"
	updateSwitchTries = 3
)

// switchTries is the version's switches put off so far; Spare says the next
// start goes on as the app, which the helper starts after putting a switch
// off — the start the person asked for, not a new one.
type switchTries struct {
	Version string `json:"version"`
	Count   int    `json:"count"`
	Spare   bool   `json:"spare"`
}

// putOff keeps a version whose switch failed before it ran ready for the
// next start, or gives it up when this was its last try or the fetched
// version is no longer whole; spare leaves the start right after this to
// the app. It answers whether the version stays.
func putOff(dir string, staged *StagedUpdate, reason string, spare bool) bool {
	path := filepath.Join(dir, updateTriesFile)
	tries := switchTries{}
	if !readJSON(path, &tries) || tries.Version != staged.Version {
		tries = switchTries{Version: staged.Version}
	}
	tries.Count++
	if _, err := installedProgram(staged.Payload); err != nil || tries.Count >= updateSwitchTries {
		abandonVersion(dir, staged.Version, reason)
		return false
	}
	tries.Spare = spare
	_ = writeJSON(path, tries)
	_ = os.Remove(filepath.Join(dir, updateHandOff))
	switchLog(dir, "%s put off to the next start (try %d of %d): %s", staged.Version, tries.Count, updateSwitchTries, reason)
	return true
}

// sparedStart says, once, whether this start is the one a helper started
// after putting the version's switch off, which goes on as the app.
func sparedStart(dir, version string) bool {
	path := filepath.Join(dir, updateTriesFile)
	tries := switchTries{}
	if !readJSON(path, &tries) || tries.Version != version || !tries.Spare {
		return false
	}
	tries.Spare = false
	_ = writeJSON(path, tries)
	return true
}

// putOff is the app's side of a switch put off: a version given up leaves
// the band's restart, as giveUp does; one kept stays offered.
func (updater *Updater) putOff(dir string, staged *StagedUpdate, reason string) {
	if !putOff(dir, staged, reason, false) {
		updater.letGo(staged.Version)
	}
}
