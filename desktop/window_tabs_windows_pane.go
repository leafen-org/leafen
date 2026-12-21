//go:build windows

package main

import (
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The windows the tabs' web views are in, under the app's window
// (window_tabs_windows_view.go), and the window's top edge over the row: a
// web view takes the pointer as its own browser's window, so the edge a
// title bar is sized by is a window of the app's over it, seen through.

// tabPanes are the web views by the window each is in.
var tabPanes = map[w32.HWND]*tabView{}

// topEdge is the window's top edge over the row, and topEdgeOf that window.
var topEdge, topEdgeOf w32.HWND

var (
	tabPaneClass = windows.StringToUTF16Ptr("LeafenTab")
	topEdgeClass = windows.StringToUTF16Ptr("LeafenTopEdge")
	tabPaneProc  uintptr
	topEdgeProc  uintptr

	tabPaneClasses = sync.OnceValue(func() bool {
		made := true
		for name, procedure := range map[*uint16]uintptr{tabPaneClass: tabPaneProc, topEdgeClass: topEdgeProc} {
			class := w32.WNDCLASSEX{WndProc: procedure, Instance: w32.GetModuleHandle(""), ClassName: name}
			class.Size = uint32(unsafe.Sizeof(class))
			made = w32.RegisterClassEx(&class) != 0 && made
		}
		return made
	})
)

func init() {
	tabPaneProc = systemCallback(func(hwnd w32.HWND, message uint32, wparam, lparam uintptr) uintptr {
		if message == w32.WM_ERASEBKGND {
			// The ground of the person's screens, till the web view draws.
			if view, area := tabPanes[hwnd], clientRect(hwnd); view != nil && area != nil {
				fillRect(w32.HDC(wparam), *area, view.ground())
			}
			return 1
		}
		return w32.DefWindowProc(hwnd, message, wparam, lparam)
	})
	topEdgeProc = systemCallback(func(hwnd w32.HWND, message uint32, wparam, lparam uintptr) uintptr {
		switch message {
		case w32.WM_NCHITTEST:
			return w32.HTCLIENT
		case w32.WM_SETCURSOR:
			cursor := uint16(w32.IDC_SIZENS)
			if topEdgeHit(hwnd) == w32.HTTOPLEFT {
				cursor = w32.IDC_SIZENWSE
			}
			w32.SetCursor(w32.LoadCursorWithResourceID(0, cursor))
			return 1
		case w32.WM_LBUTTONDOWN:
			// The window sizes itself from here, as by its own edge.
			x, y, _ := w32.GetCursorPos()
			hit := topEdgeHit(hwnd)
			w32.ReleaseCapture()
			w32.PostMessage(topEdgeOf, w32.WM_NCLBUTTONDOWN, hit, uintptr(uint16(x))|uintptr(uint16(y))<<16)
			return 0
		}
		return w32.DefWindowProc(hwnd, message, wparam, lparam)
	})
}

// topEdgeHit is what the pointer is over of the window's top edge: its
// corner, or the edge.
func topEdgeHit(hwnd w32.HWND) uintptr {
	if x, y, ok := w32.GetCursorPos(); ok {
		if at, _, ok := w32.ScreenToClient(hwnd, x, y); ok && int32(at) < scaled(hwnd, barSizingCorner) {
			return w32.HTTOPLEFT
		}
	}
	return w32.HTTOP
}

// newTabPane makes a window for a web view under the app's, out of sight.
func newTabPane(parent w32.HWND) w32.HWND {
	if !tabPaneClasses() {
		return 0
	}
	return w32.CreateWindowEx(0, tabPaneClass, nil, w32.WS_CHILD|w32.WS_CLIPSIBLINGS|w32.WS_CLIPCHILDREN,
		0, 0, 0, 0, parent, 0, w32.GetModuleHandle(""), nil)
}

// layTopEdge puts the top edge over the row where the window can be sized.
func layTopEdge(parent w32.HWND, width int32) {
	if w32.IsZoomed(parent) || width <= 0 || barHeight(parent) == 0 {
		if topEdge != 0 {
			w32.ShowWindow(topEdge, w32.SW_HIDE)
		}
		return
	}
	if topEdge == 0 {
		topEdgeOf = parent
		topEdge = w32.CreateWindowEx(w32.WS_EX_LAYERED, topEdgeClass, nil, w32.WS_CHILD, 0, 0, 0, 0, parent, 0, w32.GetModuleHandle(""), nil)
		w32.SetLayeredWindowAttributes(topEdge, 0, 1, w32.LWA_ALPHA)
	}
	w32.SetWindowPos(topEdge, w32.HWND_TOP, 0, 0, int(width), int(scaled(parent, barSizingEdge)), w32.SWP_NOACTIVATE|w32.SWP_SHOWWINDOW)
}

// layTabs puts the window's web views as it is now: the row in the title
// bar's place, the tab shown under it, or the window's own page, or neither,
// the window's ground seen. The page shown is told so and has the keys, where
// that is new or it is to have them (keys); then the rest go out of sight,
// and are told later (restTabs): each is told only what changed.
func layTabs(window *application.WebviewWindow, keys bool) {
	hwnd := hwndOf(window)
	client := clientRect(hwnd)
	if client == nil {
		return
	}
	// A window minimized or put away shows none, and keeps their places.
	inSight := windowInSight(hwnd)
	row, shown := tabViews[tabRow], shownTabView()
	if client.Right > 0 && client.Bottom > 0 && !w32.IsWindowMinimised(uintptr(hwnd)) {
		top := min(barHeight(hwnd), client.Bottom)
		width := max(0, client.Right-scaled(hwnd, captionWidth))
		if row != nil {
			row.place(w32.RECT{Right: width, Bottom: top})
			row.show(top > 0)
		}
		if shown != nil {
			shown.place(w32.RECT{Top: top, Right: client.Right, Bottom: client.Bottom})
			shown.show(true)
		}
		if row != nil {
			layTopEdge(hwnd, width)
		}
	}
	if row != nil {
		row.tell(inSight && row.seen)
	}
	changed := false
	if shown != nil {
		ownCover = nil
		changed = shown.tell(inSight)
	} else if inSight {
		changed = tellOwnPage(window, tabShown == "")
		if changed && tabShown == "" {
			// Changed out of sight, it is seen once it has drawn (window_tabs_windows_owncover.go).
			coverOwnPage(window, row)
		}
	}
	if inSight && (changed || keys) {
		keysAfterPress(window)
	}
	for _, view := range tabViews {
		if view != row && view != shown && view != ownCover {
			view.show(false)
		}
	}
}

// restTabs tells the web views out of sight so, each keeping as little
// memory as it can, as all do while the window is put away; the one shown
// has all it likes.
func restTabs(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if clientRect(hwnd) == nil {
		return
	}
	away, shown := !w32.IsWindowVisible(hwnd), shownTabView()
	for _, view := range tabViews {
		switch {
		case view.leaving, view == ownCover:
		case view == shown || view.id == tabRow:
			view.keepLittle(away)
		default:
			view.tell(false)
			view.keepLittle(true)
		}
	}
	// Wails shows the window's own page again as it shows the window.
	if windowInSight(hwnd) {
		tellOwnPage(window, tabShown == "")
	}
}

func windowInSight(hwnd w32.HWND) bool {
	return w32.IsWindowVisible(hwnd) && !w32.IsWindowMinimised(uintptr(hwnd))
}

// tellOwnPage tells the window's own page whether it shows, and says whether
// that changed: it says itself at once what it was told.
func tellOwnPage(window *application.WebviewWindow, visible bool) bool {
	own := controllerOf(window)
	if own == nil || (own.comNumber(controllerGetIsVisible) != 0) == visible {
		return false
	}
	own.call(controllerPutIsVisible, comBool(visible))
	return true
}
