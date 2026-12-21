//go:build windows

package main

import (
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// A new tab's web view is kept out of its window's sight till its page has
// drawn, the window's own ground seen meanwhile (window_tabs_windows_ground.go):
// before a page draws, WebView2 shows a ground of its own by Windows' light
// or dark, whatever ground it is given, so a tab opened black in a person's
// light app where their Windows is dark.

// tabCoverMost is how long after its first page came a web view stays so at
// most: a page that says nothing of being drawn, or one a sign-in stops at.
const tabCoverMost = 1500 * time.Millisecond

// drawnMark starts what tabDrawnScript hands the app.
const drawnMark = `{"drawn":`

// tabDrawnScript has a page say it has drawn. A service's that still asks
// how the person reads shows nothing till then (shared-web/classic/first-look.js).
func tabDrawnScript(post string) string {
	return `(() => {
  if (window !== window.top) return;
  const post = ` + post + `;
  const drawn = () => requestAnimationFrame(() => requestAnimationFrame(() =>
    document.documentElement?.dataset.look === undefined ? post('` + drawnMark + `true}') : drawn()));
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", drawn, { once: true });
  else drawn();
})()`
}

// inPane is where the web view is in its window: all over it, or beside it
// while it is kept out of sight.
func (view *tabView) inPane() w32.RECT {
	width, height := max(0, view.placed.Right-view.placed.Left), max(0, view.placed.Bottom-view.placed.Top)
	if view.covered {
		return w32.RECT{Left: width, Right: 2 * width, Bottom: height}
	}
	return w32.RECT{Right: width, Bottom: height}
}

// uncover puts the web view in sight.
func (view *tabView) uncover() {
	if !view.covered || view.gone {
		return
	}
	view.covered = false
	if view.controller != nil {
		putBounds(view.controller, view.inPane())
	}
}

// uncoverSoon puts it in sight in time, whatever its page says.
func (view *tabView) uncoverSoon() {
	if view.covered && view.entered == 1 {
		time.AfterFunc(tabCoverMost, func() { onMain(view.uncover) })
	}
}

// tookDrawn takes a text of a page's that says it has drawn: a page of the
// tab's own place, not one a sign-in passes through, is shown then.
func (view *tabView) tookDrawn(text string) bool {
	if !strings.HasPrefix(text, drawnMark) {
		return false
	}
	if view.hasPage {
		view.uncover()
	}
	return true
}
