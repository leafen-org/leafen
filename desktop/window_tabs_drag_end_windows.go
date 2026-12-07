//go:build windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// letGoWait is how long a drag WebView2 ended early waits for its button.
const letGoWait = 30 * time.Second

// whenLetGo calls then with where a tab or a group the system dropped
// nowhere was let go (CSS pixels of the screen, as the strip says them).
// WebView2 ends a drag from the strip at once, nothing dropped and the
// button still held, when the drag's first move already lies past the
// strip's own web view — a quick flick down off a tab (seen on the Windows
// VM 2026-12-06: the drag ended 25 px into its way, and the tab left its
// window there, before it was let go). A drag that ended so as it started
// (early, the strip says) with the button still held goes where the button
// is let go, as if dropped there, or nowhere if Escape is pressed first.
// Any other — let go, or called off by Escape — goes where it ended.
func (t *windowTabs) whenLetGo(frame *tabFrame, x, y int, early bool, then func(x, y int)) {
	if !early || !primaryButtonDown() {
		then(x, y)
		return
	}
	hwnd := hwndOf(frame.window)
	go func() {
		deadline := time.Now().Add(letGoWait)
		for primaryButtonDown() && time.Now().Before(deadline) {
			if w32.GetAsyncKeyState(w32.VK_ESCAPE)&0x8000 != 0 {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		px, py, ok := w32.GetCursorPos()
		onMain(func() {
			if !containsFrame(t.frames, frame) {
				return
			}
			if ok && hwnd != 0 {
				scale := dpiScale(hwnd)
				x, y = int(float64(px)/scale), int(float64(py)/scale)
			}
			then(x, y)
		})
	}()
}
