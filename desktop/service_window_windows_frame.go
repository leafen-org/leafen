//go:build windows

package main

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The app window's title bar on Windows, the app's own: the window's client
// takes the system's title bar and keeps its sizing edges, and in the bar's
// place are the row of tabs, a web view (window_tabs_windows.go), and the
// window's three buttons, minimize, maximize or restore and close, which
// the window draws itself on the row's ground
// (service_window_windows_paint.go). The maximize button is the system's, so
// Windows 11 offers its snap layouts there. What of the row no tab or button
// takes moves the window, a double press there maximizes it and a right
// press opens the window's menu, as a title bar does: the row's page says
// where (its app-region). In full screen there is no bar, and the page takes
// the whole screen.

// The bar's measures at 96 dpi.
const (
	barBaseHeight      = tabRowHeight
	captionButtonWidth = 45
	captionButtonGap   = 1
	captionWidth       = 3*captionButtonWidth + 2*captionButtonGap
	// The top resizing edge outside the window's buttons, and the corner's
	// length along it.
	barSizingEdge   = 4
	barSizingCorner = 12
)

// titleBar is the app window's title bar: the window procedure it was given,
// how it looks, and the button the pointer is over or pressed.
type titleBar struct {
	hwnd     w32.HWND
	window   *application.WebviewWindow
	previous uintptr
	dark     bool
	// The window's buttons (their hit codes) under the pointer or pressed.
	captionHover, captionPressed uintptr
	ncTracking                   bool
	// placed is the WebView2 (its holder, Wails' own) last placed under the
	// bar here (keepPageUnder).
	placed unsafe.Pointer
	// active says the window is the one in front (WM_NCACTIVATE).
	active bool
	// access is the bar for UI Automation
	// (service_window_windows_access.go).
	access barAccess
}

var (
	titleBars    = map[w32.HWND]*titleBar{}
	titleBarProc uintptr
	// titleBarWindow is the app's window, known before Windows makes it
	// (followWindowPage), and titleBarMade says it has its bar.
	titleBarWindow *application.WebviewWindow
	titleBarMade   bool
)

func init() {
	// Made here, not as the variable's value: the procedure reaches what
	// reaches it.
	titleBarProc = systemCallback(titleBarWindowProc)
}

// takeTitleBarAtCreate gives the app's window its title bar as Windows
// makes it, before it first shows: the first window of the app's with a
// title bar and the app window's title (window.go), not the command search's
// (frameless) or a window Wails runs its calls through. It runs for every
// message to the app's windows before Wails' (login_launch_windows.go).
func takeTitleBarAtCreate(hwnd w32.HWND, message uint32, lparam uintptr) {
	if message != w32.WM_NCCREATE || titleBarMade || titleBarWindow == nil {
		return
	}
	create := *(**w32.CREATESTRUCT)(unsafe.Pointer(&lparam))
	if create.Parent != 0 || uint32(create.Style)&w32.WS_CAPTION != w32.WS_CAPTION || create.Name == nil ||
		windows.UTF16PtrToString(create.Name) != appWindowOptions("").Title {
		return
	}
	titleBarMade = true
	ground := lastWindowBackground()
	bar := &titleBar{hwnd: hwnd, window: titleBarWindow}
	bar.dark = int(ground.Red)*299+int(ground.Green)*587+int(ground.Blue)*114 < 128*1000
	titleBars[hwnd] = bar
	bar.previous = w32.SetWindowLongPtr(hwnd, w32.GWLP_WNDPROC, titleBarProc)
}

// titleBarOf is the window's title bar, nil for a window without one.
func titleBarOf(window *application.WebviewWindow) *titleBar {
	if bar := titleBars[hwndOf(window)]; bar != nil && bar.window == window {
		return bar
	}
	return nil
}

// framed says the window has its title bar (not full screen).
func framed(hwnd w32.HWND) bool {
	return uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE))&w32.WS_CAPTION == w32.WS_CAPTION
}

func scaled(hwnd w32.HWND, length int) int32 {
	return int32(float64(length)*dpiScale(hwnd) + 0.5)
}

// barHeight is the bar's height in the window's pixels, none in full screen.
func barHeight(hwnd w32.HWND) int32 {
	if !framed(hwnd) {
		return 0
	}
	return scaled(hwnd, barBaseHeight)
}

// resizeBorder is how thick the system's resizing edge is.
func resizeBorder(hwnd w32.HWND) int32 {
	dpi := w32.GetDpiForWindow(hwnd)
	return int32(w32.GetSystemMetricsForDpi(w32.SM_CYSIZEFRAME, dpi) + w32.GetSystemMetricsForDpi(w32.SM_CXPADDEDBORDER, dpi))
}

var (
	procGetClientRect  = user32.NewProc("GetClientRect")
	procEnableMenuItem = user32.NewProc("EnableMenuItem")
)

// clientRect is a window's client area, or nil once the window is gone:
// Wails' w32.GetClientRect panics there instead, and a message coming late
// to a closed window would take the whole app down with it.
func clientRect(hwnd w32.HWND) *w32.RECT {
	var rect w32.RECT
	if hwnd == 0 {
		return nil
	}
	if done, _, _ := procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rect))); done == 0 {
		return nil
	}
	return &rect
}

// barRect is the bar's place in the window's client.
func barRect(hwnd w32.HWND) *w32.RECT {
	client := clientRect(hwnd)
	if client == nil {
		return nil
	}
	return &w32.RECT{Left: 0, Top: 0, Right: client.Right, Bottom: min(barHeight(hwnd), client.Bottom)}
}

// captionRect is where the window's three buttons stand, at the bar's end.
func captionRect(hwnd w32.HWND) *w32.RECT {
	bar := barRect(hwnd)
	if bar == nil {
		return nil
	}
	bar.Left = bar.Right - scaled(hwnd, captionWidth)
	return bar
}

// buttonRects are the minimize, maximize and close buttons' places, from
// the window's end, a gap's pixel apart (no button's, the title bar's).
func buttonRects(hwnd w32.HWND) [3]w32.RECT {
	area := captionRect(hwnd)
	if area == nil {
		return [3]w32.RECT{}
	}
	var rects [3]w32.RECT
	right := area.Right
	for index := 2; index >= 0; index-- {
		left := right - scaled(hwnd, captionButtonWidth)
		rects[index] = w32.RECT{Left: left, Top: 0, Right: right, Bottom: area.Bottom}
		right = left - scaled(hwnd, captionButtonGap)
	}
	return rects
}

var buttonHits = [3]uintptr{w32.HTMINBUTTON, w32.HTMAXBUTTON, w32.HTCLOSE}

func isButtonHit(hit uintptr) bool {
	return hit == w32.HTMINBUTTON || hit == w32.HTMAXBUTTON || hit == w32.HTCLOSE
}

// hitTest says what a point of the bar is (screen coordinates in lparam):
// the top resizing edge, one of the window's buttons or the rest of the bar
// (HTCAPTION), where the row hasn't come yet; 0 below it.
func (bar *titleBar) hitTest(lparam uintptr) uintptr {
	hwnd := bar.hwnd
	sx, sy := int(int16(lparam&0xffff)), int(int16((lparam>>16)&0xffff))
	x, y, ok := w32.ScreenToClient(hwnd, sx, sy)
	area := barRect(hwnd)
	if !ok || area == nil || !framed(hwnd) || y < 0 || int32(y) >= area.Bottom {
		return 0
	}
	caption := captionRect(hwnd)
	if !w32.IsZoomed(hwnd) && (int32(y) < scaled(hwnd, 1) || (int32(y) < scaled(hwnd, barSizingEdge) && int32(x) < caption.Left)) {
		switch {
		case int32(x) < scaled(hwnd, barSizingCorner):
			return w32.HTTOPLEFT
		case int32(x) >= area.Right-scaled(hwnd, barSizingCorner):
			return w32.HTTOPRIGHT
		}
		return w32.HTTOP
	}
	for index, rect := range buttonRects(hwnd) {
		if int32(x) >= rect.Left && int32(x) < rect.Right {
			return buttonHits[index]
		}
	}
	return w32.HTCAPTION
}

// ncCalcSizeParams is NCCALCSIZE_PARAMS.
type ncCalcSizeParams struct {
	rects    [3]w32.RECT
	position uintptr
}

// titleBarWindowProc is the app window's procedure before Wails' own;
// lparam is a pointer for WM_NCCALCSIZE, a number for the rest.
func titleBarWindowProc(hwnd w32.HWND, message uint32, wparam uintptr, pointer unsafe.Pointer) uintptr {
	lparam := uintptr(pointer)
	bar := titleBars[hwnd]
	if bar == nil {
		return w32.DefWindowProc(hwnd, message, wparam, lparam)
	}
	next := func() uintptr { return w32.CallWindowProc(bar.previous, hwnd, message, wparam, lparam) }
	switch message {
	case w32.WM_NCCALCSIZE:
		// The client takes the title bar too; the edges stay the system's,
		// and a maximized window's top, past the screen's, is left out.
		if wparam == 0 || !framed(hwnd) {
			return next()
		}
		params := (*ncCalcSizeParams)(pointer)
		top := params.rects[0].Top
		result := next()
		params.rects[0].Top = top
		if w32.IsZoomed(hwnd) {
			params.rects[0].Top += resizeBorder(hwnd)
		}
		return result
	case w32.WM_NCHITTEST:
		result := next()
		if result == w32.HTCLIENT {
			if hit := bar.hitTest(lparam); hit != 0 {
				return hit
			}
		}
		return result
	case w32.WM_NCMOUSEMOVE:
		bar.pointerOverCaption(wparam)
		return next()
	case w32.WM_NCMOUSELEAVE:
		bar.pointerLeftCaption()
		return next()
	case w32.WM_NCLBUTTONDOWN, w32.WM_NCLBUTTONDBLCLK:
		if isButtonHit(wparam) {
			hideCaptionTip(hwnd)
			bar.captionPressed = wparam
			bar.redraw()
			return 0
		}
	case w32.WM_NCLBUTTONUP:
		if isButtonHit(wparam) {
			if bar.captionPressed == wparam {
				pressCaptionButton(hwnd, wparam)
			}
			bar.captionPressed = 0
			bar.redraw()
			return 0
		}
	case wmGetTitleBarInfoEx:
		result := next()
		bar.sayTitleBarParts(pointer)
		return result
	case w32.WM_GETOBJECT:
		if answer, ok := bar.answerAutomation(wparam, lparam); ok {
			return answer
		}
	case uiaPartPressed:
		bar.pressPart(int(wparam))
		return 0
	case w32.WM_SYSCOMMAND:
		// Alt let go of with no key pressed since would open the window's
		// menu to the keys, which then take what is typed next. Windows hears
		// nothing of a key of the tabs' pressed with it (hearKeys), so it
		// took Alt+B for Alt alone; and alone it does nothing here. Alt+Space
		// opens the menu as ever.
		if wparam&0xfff0 == w32.SC_KEYMENU && lparam == 0 {
			return 0
		}
		// A window button pressed leaves the keys with the page, which goes out
		// of sight with the window.
		if wparam&0xfff0 == w32.SC_MINIMIZE {
			endTabComposing(bar.window, "")
		}
	case w32.WM_ACTIVATE, w32.WM_SETFOCUS:
		if tabShown == "" {
			return next()
		}
		// The keys are the tab's shown, not the window's own page's under it.
		result := withoutOwnPage(hwnd, next)
		if message == w32.WM_SETFOCUS || wparam&0xffff != w32.WA_INACTIVE {
			keysAfterPress(bar.window)
		}
		return result
	case w32.WM_SHOWWINDOW:
		// The row is there from the window's first; and Wails shows its own
		// page's web view after the window.
		result := next()
		go onMain(func() {
			dressForTabs(bar.window)
			layTabs(bar.window, false)
			restTabs(bar.window)
		})
		return result
	case w32.WM_MOVE, w32.WM_MOVING:
		result := next()
		tabViewsMoved()
		return result
	case w32.WM_PAINT:
		bar.paint()
		bar.keepPageUnder(pageNewView)
		return 0
	case w32.WM_SIZE:
		// Wails sizes the page by this message, at the bar's height down.
		bar.keepPageUnder(pageRoomOnly)
		result := next()
		layTabs(bar.window, false)
		readyWindowMenu(hwnd)
		bar.accessChanged()
		bar.redraw()
		return result
	case w32.WM_DPICHANGED:
		result := next()
		bar.keepPageUnder(pageEveryView)
		layTabs(bar.window, false)
		bar.accessChanged()
		bar.redraw()
		return result
	case w32.WM_NCACTIVATE:
		// The bar's words are grayer while the window is behind, as a
		// title's are; Windows says which as it draws its own.
		if active := wparam != 0; active != bar.active {
			bar.active = active
			bar.redraw()
			// A window opened behind another's is told that it is active while it
			// is made, and not again as it comes in front: no other word of it
			// comes, and its page had none of the keys till it was pressed.
			if active {
				defer keysAfterPress(bar.window)
			}
		}
	case w32.WM_SETTINGCHANGE, w32.WM_THEMECHANGED:
		result := next()
		bar.accessChanged()
		bar.redraw()
		return result
	case w32.WM_TIMER:
		if wparam == captionTipTimer {
			bar.showCaptionTip()
			return 0
		}
	case w32.WM_NCDESTROY:
		forgetCaptionTip(hwnd)
		bar.endAccess()
		result := next()
		delete(titleBars, hwnd)
		return result
	}
	return next()
}

// withoutOwnPage has Wails take a message without giving the window's own page
// the keys, which it does as the window comes in front or takes the focus
// itself (v3.1.0: restoreWebviewFocus, focus) unless the window is disabled:
// it reads so from the window's style, set for the while.
func withoutOwnPage(hwnd w32.HWND, next func() uintptr) uintptr {
	style := uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE))
	w32.SetWindowLong(hwnd, w32.GWL_STYLE, style|w32.WS_DISABLED)
	result := next()
	w32.SetWindowLong(hwnd, w32.GWL_STYLE, uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE))&^w32.WS_DISABLED|style&w32.WS_DISABLED)
	return result
}

// readyWindowMenu has the window's menu offer what the window can do as it
// is sized now: WebView2 opens it for a press in the row, as it last was.
func readyWindowMenu(hwnd w32.HWND) {
	menu := w32.GetSystemMenu(hwnd, false)
	if menu == 0 {
		return
	}
	zoomed := w32.IsZoomed(hwnd)
	for command, can := range map[uint32]bool{w32.SC_RESTORE: zoomed, w32.SC_MOVE: !zoomed, w32.SC_SIZE: !zoomed, w32.SC_MAXIMIZE: !zoomed} {
		flag := uint32(w32.MF_BYCOMMAND | w32.MF_ENABLED)
		if !can {
			flag = w32.MF_BYCOMMAND | w32.MF_GRAYED
		}
		procEnableMenuItem.Call(uintptr(menu), uintptr(command), uintptr(flag))
	}
}

// pressCaptionButton does what a window button pressed and let go over it asks.
func pressCaptionButton(hwnd w32.HWND, hit uintptr) {
	command := uintptr(w32.SC_CLOSE)
	switch hit {
	case w32.HTMINBUTTON:
		command = w32.SC_MINIMIZE
	case w32.HTMAXBUTTON:
		command = w32.SC_MAXIMIZE
		if w32.IsZoomed(hwnd) {
			command = w32.SC_RESTORE
		}
	}
	w32.PostMessage(hwnd, w32.WM_SYSCOMMAND, command, 0)
}
