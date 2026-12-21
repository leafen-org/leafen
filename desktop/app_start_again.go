//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A request to open the app that comes while it ends — its Dock icon,
// `open` or a link on a Mac, the icon's Open, a second start on Windows (a
// shortcut, the Start menu, a leafen: link) — opens it again once it has
// ended, as a start made after it ended does, a second start's link with it. Taken by the app ending, the request found
// its windows going and was lost with them: no window was left on a Mac
// opened again within 2 s of ⌘Q (2 of 2), nor on Windows started again 1 s
// after 파일 › 나가기, the second start handing its request to the app still
// ending (the Windows VM, 2026-12-08, 2 of 2). The app doesn't turn back:
// its window's page is on its way out by then (pagesLeaveFirst).
//
// The app ending says so beside its data (noteEnding), and a start made
// meanwhile waits for it to end before it goes on (waitForAppBefore): a
// second start — the person's own, which may bring its window in front —
// becomes the app, rather than handing its request to the one ending. A
// request that reaches the app ending all the same (the Dock icon, or a
// second start made just before the note) starts the app again as it ends
// (startAgainIfAsked), and that start waits the same way.

// endingNote is the note beside the app's data that it ends: its process
// and when it was asked to.
const endingNote = "ending.txt"

// endingWaitAtMost is the longest a start waits for the app before it to
// end, and the oldest note it waits on: an app ends within pageLeaveWait
// and the moment its data is written after.
const endingWaitAtMost = 30 * time.Second

var startAgain struct {
	mu    sync.Mutex
	asked bool
	args  []string
	// ended: the app's last step has run (startAgainIfAsked); a request
	// coming after starts it again at once.
	ended bool
}

// noteEnding says beside the app's data that it ends (pagesLeaveFirst).
func noteEnding() {
	if path, err := besideData(endingNote); err == nil {
		_ = os.WriteFile(path, fmt.Appendf(nil, "%d %d", os.Getpid(), time.Now().Unix()), 0o600)
	}
}

// waitForAppBefore has a start wait for the app on the same data to end,
// if it noted it ends.
func waitForAppBefore() {
	path, err := besideData(endingNote)
	if err != nil {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var pid int
	var at int64
	if _, err := fmt.Sscan(string(data), &pid, &at); err != nil || pid <= 0 || pid == os.Getpid() ||
		time.Since(time.Unix(at, 0)) > endingWaitAtMost {
		return
	}
	waitForExit(pid, endingWaitAtMost)
}

// startAgainOnceEnded takes a request to open the app — with the arguments
// of the start that asked, a link among them — while the app ends, and says
// whether it did.
func startAgainOnceEnded(args []string) bool {
	if !appEnding() {
		return false
	}
	startAgain.mu.Lock()
	startAgain.asked = true
	if len(args) > 0 {
		startAgain.args = args
	}
	late := startAgain.ended
	startAgain.mu.Unlock()
	if late {
		startAgainIfAsked()
	}
	return true
}

// startAgainIfAsked starts the app again as it ends (ending), if it was
// asked to while it ended: this program, which waits for this one to end
// first (waitForAppBefore). An update's helper switching versions starts
// the app itself.
func startAgainIfAsked() {
	startAgain.mu.Lock()
	asked, args := startAgain.asked, startAgain.args
	startAgain.asked, startAgain.ended = false, true
	startAgain.mu.Unlock()
	if !asked {
		return
	}
	if dir, err := updatesDir(); err == nil && helperWorking(dir) {
		return
	}
	program, err := startedProgramPath()
	if err != nil {
		log.Printf("couldn't start the app again: %v", err)
		return
	}
	command := exec.Command(program, args...)
	command.Env = os.Environ()
	detach(command)
	if err := startDetached(command); err != nil {
		log.Printf("couldn't start the app again: %v", err)
		return
	}
	// It may bring its window in front, as the request it answers asked
	// (app_take_front_windows.go).
	letTakeFront(command.Process.Pid)
}

// startAgainAtEnd has the app start again as it ends, when it was opened
// meanwhile (startAgainIfAsked).
func startAgainAtEnd(desktop *application.App) {
	desktop.OnShutdown(startAgainIfAsked)
}
