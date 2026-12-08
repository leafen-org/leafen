//go:build darwin && !ios

package main

import (
	"os"
)

// How the Mac's version switch (update_helper.go) puts the new app in the old
// one's place: the bundle as a whole, by renames beside it.

// The copies a switch keeps beside the app for a moment.
const (
	updateSiblingNew = ".leafen-new"
	updateSiblingOld = ".leafen-old"
)

// swapInto puts incoming in target's place and moves what was there to
// outgoing. Whatever has to be copied between disks is copied while the app
// is still whole: incoming goes beside target first, the switch itself is
// two renames in one folder, and the old app leaves after (2026-10-18: moved
// out first, a power cut while the new app was copied in from another disk
// left no app at all). When the last step fails, incoming is in place and
// what was there is still beside it.
func swapInto(target, incoming, outgoing string) error {
	coming, going := target+updateSiblingNew, target+updateSiblingOld
	_ = os.RemoveAll(coming)
	_ = os.RemoveAll(going)
	if err := moveAside(incoming, coming); err != nil {
		return err
	}
	if err := os.Rename(target, going); err != nil {
		_ = moveAside(coming, incoming)
		return err
	}
	if err := os.Rename(coming, target); err != nil {
		_ = os.Rename(going, target)
		_ = moveAside(coming, incoming)
		return err
	}
	return moveAside(going, outgoing)
}

// undoSwap puts the app that was at target back after swapInto failed:
// when its last step failed, the new app is in place and the old one beside
// it.
func undoSwap(target, incoming string) {
	going := target + updateSiblingOld
	if _, err := os.Stat(going); err != nil {
		return
	}
	if _, err := os.Stat(target); err == nil && moveAside(target, incoming) != nil {
		_ = os.RemoveAll(target)
	}
	_ = os.Rename(going, target)
}

// restoreApp puts the old app back in target's place, the new one going to
// aside, whatever the swap back meets.
func restoreApp(target, old, aside string) error {
	if _, err := os.Stat(old); err != nil {
		return err
	}
	err := swapInto(target, old, aside)
	if err == nil {
		return nil
	}
	// The last step failed: the old app is in place, the new one beside it,
	// which the next start clears.
	if _, oldThere := os.Stat(old); oldThere != nil {
		if _, newBeside := os.Stat(target + updateSiblingOld); newBeside == nil {
			return nil
		}
	}
	// Otherwise the new app is still in place: it goes, the old one comes.
	if _, there := os.Stat(target); there == nil && moveAside(target, aside) != nil && os.RemoveAll(target) != nil {
		return err
	}
	return moveAside(old, target)
}

// clearSwapLeftovers removes what a switch cut off before its last step left
// beside the app (swapInto), once no switch is under way.
func clearSwapLeftovers(target string) {
	_ = os.RemoveAll(target + updateSiblingNew)
	_ = os.RemoveAll(target + updateSiblingOld)
}
