//go:build windows

package main

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The window's own page takes no part in sizing the window. Wails has every
// page it runs in say whether the window may be sized from the page's own
// edges, and on Windows sizes it from any press a few pixels inside them; but
// the page stands under the row of tabs, so its top is not the window's: a
// press at the top of the start screen took the window's top edge and sized
// it, and the pointer there showed that it would. The window is sized by its
// own edges, the system's, and by its top edge over the row
// (window_tabs_windows_pane.go), as the tabs' pages are; so the page keeps
// its edges to itself, however often Wails says otherwise as it loads anew.
const pageKeepsEdges = `(() => {
  const wails = window._wails;
  if (!wails || typeof wails.setResizable !== "function" || wails.setResizable.keptToThePage) return;
  const set = wails.setResizable;
  const kept = () => set(false);
  kept.keptToThePage = true;
  wails.setResizable = kept;
  set(false);
})()`

var pageEdgesKept sync.Once

// keepPageEdges has the window's own page keep its edges, now and each time it loads.
func keepPageEdges(window *application.WebviewWindow) {
	pageEdgesKept.Do(func() {
		window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { window.ExecJS(pageKeepsEdges) })
	})
	window.ExecJS(pageKeepsEdges)
}
