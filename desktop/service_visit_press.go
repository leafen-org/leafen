//go:build (darwin && !ios) || windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The title bar's buttons on a visit (service_visit.go): back to the start
// screen, and the place shown opened in the browser, signed in as the account
// of the visit. Each goes once the page holds nothing unsent — what it would
// ask a browser closing it about (its beforeunload): the window and the
// browser keep their own copies, and a page left with something unsent would
// lose it, or the browser would show it without. Meanwhile the title bar says
// so, the pressed button turned to stop the wait.

// Nothing is unsent only once the page said so twice, this far apart, as the
// pages' own "웹으로 열기" reads it (web/src/components/serviceChooser/useOpenOnWeb.ts).
const visitLookAgain = 250 * time.Millisecond

// A wait longer than this says itself in the title bar.
const visitSayAfter = 400 * time.Millisecond

// visitWait is a press of the title bar's waiting for the page: which
// button (barToServices…).
type visitWait struct {
	button  int
	stopped bool
	said    bool
}

// words are the title bar's while the press waits: what it waits for, and
// the pressed button as the way to stop.
func (wait *visitWait) words(said VisitWords, shown ServiceBarWords) ServiceBarWords {
	if !wait.said {
		return shown
	}
	switch wait.button {
	case barToServices:
		shown.Name, shown.Start, shown.Services = said.Leaving, said.Stop, said.Stop
	case barOpenOnWeb:
		shown.Name, shown.OnWeb = said.Sending, said.Stop
	}
	return shown
}

// pressed takes a press of the title bar's on a visit, one of its buttons
// (barToServices…): a press while one waits stops that wait.
func (v *serviceVisit) pressed(window *application.WebviewWindow, button int) {
	v.mu.Lock()
	if wait := v.waiting; wait != nil {
		wait.stopped = true
		v.waiting = nil
		path := v.shownPath
		v.mu.Unlock()
		onMain(func() { v.draw(window, path) })
		return
	}
	wait := &visitWait{button: button}
	v.waiting = wait
	v.mu.Unlock()
	go v.waitThenGo(window, wait)
}

// leave takes the window back to its own page once the page holds nothing
// unsent, unless a press waits already.
func (v *serviceVisit) leave(window *application.WebviewWindow) {
	v.mu.Lock()
	if v.waiting != nil {
		v.mu.Unlock()
		return
	}
	wait := &visitWait{button: barToServices}
	v.waiting = wait
	v.mu.Unlock()
	go v.waitThenGo(window, wait)
}

// waitThenGo waits for the page as said above, then does what the press asked.
func (v *serviceVisit) waitThenGo(window *application.WebviewWindow, wait *visitWait) {
	pressed := time.Now()
	gone := func() bool {
		v.mu.Lock()
		defer v.mu.Unlock()
		return wait.stopped || v.waiting != wait
	}
	for clear := 0; clear < 2; {
		holds := pageHolds(window)
		if gone() {
			return
		}
		clear++
		if holds {
			clear = 0
			if time.Since(pressed) > visitSayAfter {
				v.mu.Lock()
				first := !wait.said
				wait.said = true
				path := v.shownPath
				v.mu.Unlock()
				if first {
					onMain(func() { v.draw(window, path) })
				}
			}
		}
		if clear < 2 {
			time.Sleep(visitLookAgain)
		}
	}
	v.mu.Lock()
	if wait.stopped || v.waiting != wait {
		v.mu.Unlock()
		return
	}
	v.waiting = nil
	profile, user, path, said := v.profile, v.user, v.shownPath, wait.said
	v.mu.Unlock()
	if said {
		onMain(func() { v.draw(window, path) })
	}
	if wait.button == barToServices {
		onMain(func() { window.SetURL("/") })
		return
	}
	if address := pageAddress(window); address != "" {
		openVisitPlaceOnWeb(profile, user, address)
	}
}
