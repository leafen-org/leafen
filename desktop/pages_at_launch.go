//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"encoding/json"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The pages as the app starts (the preferences' "열 때 바로 페이지 열기", off
// until turned on): a start of the person's opens them in this computer's
// browser, logged in, as the start screen's "페이지" card does, in place of
// the window's start screen — the window starts hidden, its page opens them
// (web/src/components/serviceChooser/pagesAtLaunch.tsx), and the window
// shows where they didn't open or the page didn't come to them in time. The
// Dock icon, the menu bar's or tray's "리펜 열기" and a second start open the
// window as ever. The choice is the person's, kept beside the app's data,
// and changes only from the app's preferences.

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

// pagesOpenAtLaunch says whether the pages open on the web as the app starts.
func pagesOpenAtLaunch() bool {
	pagesAtLaunchMu.Lock()
	defer pagesAtLaunchMu.Unlock()
	return readPagesAtLaunch().AtLaunch
}

// PagesAtLaunch says whether the pages open on the web as the app starts, as
// the app's preferences ask.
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

// pagesAtLaunchShowWithin is how long the window stays hidden as the app
// starts for its page to take the pages' opening (TakePagesAtLaunch): one
// that comes to a sign-in or doesn't start shows the window past it.
const pagesAtLaunchShowWithin = 10 * time.Second

// pagesAtLaunchAsked holds this start's ask until the window's page takes it.
var pagesAtLaunchAsked atomic.Bool

// pagesAtLaunchAsTab has the pages at launch open in a tab of the app's
// window, where it has tabs, as everything else opens there; false has them
// open on the web as where it has none.
const pagesAtLaunchAsTab = windowHasTabs

// pagesAtLaunchHides says whether this start opens the pages on the web and
// starts the window hidden: the person's choice, on a start of theirs
// (personStart: not at login, not a new version taking over, the first
// screen behind them). In a tab, the window shows with them.
func pagesAtLaunchHides(personStart bool) bool {
	opens := personStart && pagesOpenAtLaunch()
	if opens && pagesAtLaunchAsTab {
		pagesAtLaunchTab.Do(func() { tabs.ask(TabOpen{Address: pagesEntrance, From: "app"}) })
		return false
	}
	return opens
}

// pagesEntrance is where the pages start on a server (web/src/lib/pagesEntrance.ts).
const pagesEntrance = "/pages"

// pagesAtLaunchTab asks for the pages once a run.
var pagesAtLaunchTab sync.Once

// askPagesAtLaunch asks the hidden window's page to open the pages on the
// web, and shows the window where the page doesn't take the ask in time.
func askPagesAtLaunch(window *application.WebviewWindow) {
	pagesAtLaunchAsked.Store(true)
	time.AfterFunc(pagesAtLaunchShowWithin, func() {
		if pagesAtLaunchAsked.CompareAndSwap(true, false) {
			onMain(func() { showAppWindow(window) })
		}
	})
}

// TakePagesAtLaunch says, once in the app's run, that its start asks the
// window's start screen to open the pages on the web; the page shows the
// window itself where they don't open.
func (*LocalBrowser) TakePagesAtLaunch() bool {
	return pagesAtLaunchAsked.CompareAndSwap(true, false)
}

// Before the window showed the services itself, the app kept beside its data
// what it did with pages outside it: the tabs of a version that had them
// (tabs.json), their hand-over to the browser (browser-handoff.json), and in
// this choice's file whether pages opened in a browser's app window and the
// server's address that window was for. The browser opens them now, the
// window each service the person opens in it, and each sends its own unsent
// changes before the other takes over, so none of that is read:
// retireEarlierWindowKeeping takes it away once, as the app starts, and keeps
// the choice alone.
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
