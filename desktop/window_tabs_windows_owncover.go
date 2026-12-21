//go:build windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The window's own page — home, the start screen — draws nothing while a tab
// is over it: WebView2 draws no page out of sight, and as it comes back it
// shows first the last picture it drew. What changed in it meanwhile — the
// account it follows, that account's apps — came a second later, another
// account's start screen seen till then. So the page says when it changes out
// of sight, and as it comes back after that, the tab that was shown stays
// over it till it has drawn anew; one that didn't change shows at once.

const (
	// ownChangedMark and ownDrawnMark start what ownPageDrawnScript hands the app.
	ownChangedMark = `{"ownChanged":true}`
	ownDrawnMark   = `{"ownDrawn":true}`
	// ownCoverMost is how long the tab stays over it at most: a page too busy to say it has drawn.
	ownCoverMost = 1500 * time.Millisecond
)

var (
	// ownChanged: the window's own page changed while out of sight, not drawn since.
	ownChanged bool
	// ownCover is the tab kept over the window's own page till it has drawn; nil for none.
	ownCover *tabView
)

// ownPageDrawnScript has the window's own page say that it changed out of
// sight, once, and that it has drawn again as it is seen after that.
func ownPageDrawnScript(post string) string {
	return `(() => {
  if (window !== window.top) return;
  const post = ` + post + `;
  // What changes the picture; not a field's name or kind, which the browser's own form filling changes out of sight.
  const drawnBy = ["class", "style", "hidden", "src", "data-theme"];
  let changed = false;
  const watch = new MutationObserver(() => {
    watch.disconnect();
    changed = true;
    post('` + ownChangedMark + `');
  });
  const look = () => {
    watch.disconnect();
    if (document.visibilityState === "hidden") {
      changed = false;
      watch.observe(document, { subtree: true, childList: true, characterData: true, attributeFilter: drawnBy });
    } else if (changed) {
      changed = false;
      requestAnimationFrame(() => requestAnimationFrame(() => post('` + ownDrawnMark + `')));
    }
  };
  document.addEventListener("visibilitychange", look);
  look();
})()`
}

// tookOwnPageDrawn takes what the window's own page says of being drawn, and
// says whether the message was that; on the main thread, where WebView2 tells
// of messages.
func tookOwnPageDrawn(window *application.WebviewWindow, text string) bool {
	if window != links.appWindow() {
		return false
	}
	switch text {
	case ownChangedMark:
		ownChanged = true
	case ownDrawnMark:
		ownChanged = false
		uncoverOwnPage(window, ownCover)
	default:
		return false
	}
	return true
}

// coverOwnPage keeps the tab in sight over the window's own page as that
// comes back changed: the one seen till now, if it is still there.
func coverOwnPage(window *application.WebviewWindow, row *tabView) {
	ownCover = nil
	if !ownChanged {
		return
	}
	for _, view := range tabViews {
		if view != row && view.seen && !view.leaving && !view.gone {
			ownCover = view
			break
		}
	}
	if cover := ownCover; cover != nil {
		time.AfterFunc(ownCoverMost, func() { onMain(func() { uncoverOwnPage(window, cover) }) })
	}
}

// uncoverOwnPage lets the window's own page be seen: the tab kept over it
// goes out of sight, and rests as the others do.
func uncoverOwnPage(window *application.WebviewWindow, view *tabView) {
	if view == nil || ownCover != view {
		return
	}
	ownCover = nil
	if view != shownTabView() {
		view.show(false)
		restTabs(window)
	}
}
