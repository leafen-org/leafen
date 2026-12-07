//go:build (darwin && !ios) || windows

package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"net/http"
)

// The strip's page and its scripts (tab_strip.html), which the app serves
// to its frames.

var (
	//go:embed tab_strip.html
	tabStripHTML []byte
	//go:embed tab_strip.js
	tabStripJS []byte
	//go:embed tab_strip_drag.js
	tabStripDragJS []byte
	//go:embed tab_strip_groups.js
	tabStripGroupsJS []byte
	//go:embed tab_strip_motion.js
	tabStripMotionJS []byte
	//go:embed tab_strip_menu.js
	tabStripMenuJS []byte
	//go:embed tab_strip_group_menu.js
	tabStripGroupMenuJS []byte
	//go:embed tab_strip_ring.js
	tabStripRingJS []byte
	//go:embed tab_strip_hover.js
	tabStripHoverJS []byte
	//go:embed tab_strip_tips.js
	tabStripTipsJS []byte
	//go:embed tab_strip_press.js
	tabStripPressJS []byte
	//go:embed tab_strip_keys.js
	tabStripKeysJS []byte
	//go:embed tab_strip_edge.js
	tabStripEdgeJS []byte
	//go:embed tab_strip_pointer.js
	tabStripPointerJS []byte
	//go:embed tab_strip_typing.js
	tabStripTypingJS []byte
	//go:embed tab_strip_grips.js
	tabStripGripsJS []byte
)

// tabStripFiles serves the strip's page to the frames (server.go).
func tabStripFiles() http.Handler {
	files := map[string][2]any{
		stripPage:                               {"text/html; charset=utf-8", stripHTMLWithMark()},
		"/desktop-tabs/tab_strip.js":            {"text/javascript; charset=utf-8", tabStripJS},
		"/desktop-tabs/tab_strip_drag.js":       {"text/javascript; charset=utf-8", tabStripDragJS},
		"/desktop-tabs/tab_strip_groups.js":     {"text/javascript; charset=utf-8", tabStripGroupsJS},
		"/desktop-tabs/tab_strip_motion.js":     {"text/javascript; charset=utf-8", tabStripMotionJS},
		"/desktop-tabs/tab_strip_menu.js":       {"text/javascript; charset=utf-8", tabStripMenuJS},
		"/desktop-tabs/tab_strip_group_menu.js": {"text/javascript; charset=utf-8", tabStripGroupMenuJS},
		"/desktop-tabs/tab_strip_ring.js":       {"text/javascript; charset=utf-8", tabStripRingJS},
		"/desktop-tabs/tab_strip_hover.js":      {"text/javascript; charset=utf-8", tabStripHoverJS},
		"/desktop-tabs/tab_strip_tips.js":       {"text/javascript; charset=utf-8", tabStripTipsJS},
		"/desktop-tabs/tab_strip_press.js":      {"text/javascript; charset=utf-8", tabStripPressJS},
		"/desktop-tabs/tab_strip_keys.js":       {"text/javascript; charset=utf-8", tabStripKeysJS},
		"/desktop-tabs/tab_strip_edge.js":       {"text/javascript; charset=utf-8", tabStripEdgeJS},
		"/desktop-tabs/tab_strip_pointer.js":    {"text/javascript; charset=utf-8", tabStripPointerJS},
		"/desktop-tabs/tab_strip_typing.js":     {"text/javascript; charset=utf-8", tabStripTypingJS},
		"/desktop-tabs/tab_strip_grips.js":      {"text/javascript; charset=utf-8", tabStripGripsJS},
	}
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		file, ok := files[request.URL.Path]
		if !ok {
			http.NotFound(response, request)
			return
		}
		response.Header().Set("Content-Type", file[0].(string))
		response.Header().Set("Cache-Control", "no-store")
		_, _ = response.Write(file[1].([]byte))
	})
}

// stripHTMLWithMark is the strip's page with the app's mark for the Windows
// strip's app menu button in it, drawn as a mask: the menu bar's leaf
// (background_desktop.go). Fetched apart as mark.png, it came after the
// new window's strip was first drawn — the strip without its leaf for one
// to a dozen frames (30–600 ms, the Windows VM at 100%, 2026-12-06) — while
// a picture in the page itself is there as the strip is first drawn.
func stripHTMLWithMark() []byte {
	mark := "url(data:image/png;base64," + base64.StdEncoding.EncodeToString(trayMenuBar) + ")"
	return bytes.ReplaceAll(tabStripHTML, []byte("url(mark.png)"), []byte(mark))
}
