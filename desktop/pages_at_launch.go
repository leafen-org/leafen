//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"encoding/json"
	"os"
	"sync"
)

// The pages as the app starts (the preferences' "열 때 바로 페이지 열기", off
// until turned on): a start of the person's opens them in a tab of the app's
// window, in place of its start screen, the window showing with them; a new
// tab shows the start screen. The Dock icon, the menu bar's or tray's
// "리펜 열기" and a second start open the window as ever. The choice is the
// person's, kept beside the app's data, and changes only from the app's
// preferences and its settings.

// pagesAtLaunchFile keeps the choice.
const pagesAtLaunchFile = "page-windows.json"

// pagesAtLaunchChoice is what the file keeps.
type pagesAtLaunchChoice struct {
	AtLaunch bool `json:"atLaunch,omitempty"`
}

var pagesAtLaunchMu sync.Mutex

// readPagesAtLaunch reads the choice, under pagesAtLaunchMu.
func readPagesAtLaunch() pagesAtLaunchChoice {
	choice := pagesAtLaunchChoice{}
	path, err := besideData(pagesAtLaunchFile)
	if err != nil {
		return choice
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &choice)
	}
	return choice
}

// writePagesAtLaunch writes the choice, under pagesAtLaunchMu.
func writePagesAtLaunch(choice pagesAtLaunchChoice) error {
	path, err := besideData(pagesAtLaunchFile)
	if err != nil {
		return err
	}
	data, err := json.Marshal(choice)
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// pagesOpenAtLaunch says whether the pages open as the app starts.
func pagesOpenAtLaunch() bool {
	pagesAtLaunchMu.Lock()
	defer pagesAtLaunchMu.Unlock()
	return readPagesAtLaunch().AtLaunch
}

// PagesAtLaunch says whether the pages open as the app starts, as the app's
// preferences ask.
func (*LocalBrowser) PagesAtLaunch() bool {
	return pagesOpenAtLaunch()
}

// SetPagesAtLaunch keeps the person's choice of the pages as the app starts,
// and says it as kept.
func (*LocalBrowser) SetPagesAtLaunch(atLaunch bool) (bool, error) {
	pagesAtLaunchMu.Lock()
	defer pagesAtLaunchMu.Unlock()
	if readPagesAtLaunch().AtLaunch == atLaunch {
		return atLaunch, nil
	}
	if err := writePagesAtLaunch(pagesAtLaunchChoice{AtLaunch: atLaunch}); err != nil {
		return !atLaunch, err
	}
	return atLaunch, nil
}

// openPagesAtLaunch opens the pages in a tab of the app's window where this
// start is the person's (personStart: not at login, not a new version taking
// over, the first screen behind them) and they chose so, once a run.
func openPagesAtLaunch(personStart bool) {
	if personStart && pagesOpenAtLaunch() {
		pagesAtLaunchTab.Do(func() { tabs.ask(TabOpen{Address: pagesEntrance, From: "app"}) })
	}
}

// pagesEntrance is where the pages start on a server (web/src/lib/pagesEntrance.ts).
const pagesEntrance = "/pages"

// pagesAtLaunchTab asks for the pages once a run.
var pagesAtLaunchTab sync.Once

// Before the window showed the services itself, the app kept beside its data
// what it did with pages outside it: the tabs of a version that had them
// (tabs.json), their hand-over to the browser (browser-handoff.json), and in
// this choice's file whether pages opened in a browser's app window and the
// server's address that window was for. The window's own tabs open them now
// (window_tabs_kept.go keeps those in a file of its own), so none of that is
// read: retireEarlierWindowKeeping takes it away once, as the app starts, and
// keeps the choice alone.
var earlierWindowFiles = []string{"tabs.json", "browser-handoff.json"}

func retireEarlierWindowKeeping() {
	for _, name := range earlierWindowFiles {
		if path, err := besideData(name); err == nil {
			_ = os.Remove(path)
		}
	}
	pagesAtLaunchMu.Lock()
	defer pagesAtLaunchMu.Unlock()
	path, err := besideData(pagesAtLaunchFile)
	if err != nil {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var kept map[string]json.RawMessage
	if json.Unmarshal(data, &kept) != nil {
		return
	}
	for name := range kept {
		if name != "atLaunch" {
			_ = writePagesAtLaunch(readPagesAtLaunch())
			return
		}
	}
}
