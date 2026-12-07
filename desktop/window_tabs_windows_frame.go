//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// A frame's title bar on Windows, as Notion's Windows app has it (7.44.1:
// titleBarStyle "hidden" with a titleBarOverlay the tab bar's height): the
// strip of tabs is the title bar, and the window's three buttons — minimize,
// maximize or restore, close — stand at its end, drawn by the app as
// Electron's overlay draws them (45px each and 1px between them, Notion's
// 137px — measured in Notion 7.44.1's Windows app; the overlay's color over
// the tab bar's end, the page's color, its
// symbols in the pages' secondary icon color, a hover and a press darker or
// lighter and close red). The frame keeps its resizing edges; the strip's top edge and the
// buttons' top resize it too, and the maximize button is the system's, so
// Windows 11 offers its snap layouts there. The strip's web view takes the
// title bar but the buttons' room, each tab's page the rest
// (window_tabs_windows.go).

const (
	captionButtonWidth = 45
	captionButtonGap   = 1
	captionWidth       = 3*captionButtonWidth + 2*captionButtonGap
	// The buttons' glyphs (Segoe Fluent Icons, Segoe MDL2 Assets before
	// Windows 11), as Windows draws its own.
	glyphMinimize = ''
	glyphMaximize = ''
	glyphRestore  = ''
	glyphClose    = ''
)

// frameChrome is a frame's title bar state: the window procedure it was
// given and the button the pointer is over or pressed.
type frameChrome struct {
	window         *application.WebviewWindow
	previous       uintptr
	hover, pressed uintptr
	tracking       bool
	maximized      bool
	// onShow is the state it enters as it first shows
	// (window_tabs_windows_show.go).
	onShow frameShow
	// stripKeys says the strip held the keys as the window went behind.
	stripKeys bool
	// altAtFront is the Alt key's state if it was held as the window came in
	// front, else zero (appMenuByKey).
	altAtFront uint16
}

var (
	frameChromes  = map[w32.HWND]*frameChrome{}
	frameProc     uintptr
	glyphFonts    = map[int32]w32.HFONT{}
	glyphFontFace = "Segoe Fluent Icons"
)

func init() {
	// Made here, not as the variable's value: the procedure reaches the
	// app's menu, whose windows reach the procedure.
	frameProc = syscall.NewCallback(frameWindowProc)
	if windows.RtlGetVersion().BuildNumber < 22000 {
		glyphFontFace = "Segoe MDL2 Assets"
	}
}

// takeTitleBar gives the frame's title bar to the strip and the buttons,
// once, by a window procedure of its own before Wails' window's.
func takeTitleBar(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if hwnd == 0 || frameChromes[hwnd] != nil {
		return
	}
	chrome := &frameChrome{window: window}
	frameChromes[hwnd] = chrome
	chrome.previous = w32.SetWindowLongPtr(hwnd, w32.GWLP_WNDPROC, frameProc)
	w32.SetWindowPos(hwnd, 0, 0, 0, 0, 0, w32.SWP_FRAMECHANGED|w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
	placeFrameViews(hwnd)
}

// paintFrameChrome draws the frame's buttons again, as the pages' colors
// change.
func paintFrameChrome(window *application.WebviewWindow) {
	if hwnd := hwndOf(window); hwnd != 0 && frameChromes[hwnd] != nil {
		w32.InvalidateRect(hwnd, captionRect(hwnd), false)
	}
}

// framed says the frame has its title bar (not full screen).
func framed(hwnd w32.HWND) bool {
	return uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE))&w32.WS_CAPTION == w32.WS_CAPTION
}

// resizeBorder is how thick the system's resizing edge is.
func resizeBorder(hwnd w32.HWND) int32 {
	dpi := w32.GetDpiForWindow(hwnd)
	return int32(w32.GetSystemMetricsForDpi(w32.SM_CYSIZEFRAME, dpi) + w32.GetSystemMetricsForDpi(w32.SM_CXPADDEDBORDER, dpi))
}

var procGetClientRect = windows.NewLazySystemDLL("user32.dll").NewProc("GetClientRect")

// clientRect is a window's client area, or nil once the window is gone.
// Wails' w32.GetClientRect panics there instead, and what comes to a closed
// frame late — the caption line's 16ms tick after Ctrl+Shift+W, a page
// starting, a menu or a move — took the whole app down with it (the Windows
// VM, 2026-12-06). Every client area the app reads goes through here.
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

func captionRect(hwnd w32.HWND) *w32.RECT {
	client := clientRect(hwnd)
	if client == nil {
		return nil
	}
	return &w32.RECT{Left: client.Right - scaled(hwnd, captionWidth), Top: 0, Right: client.Right, Bottom: scaled(hwnd, stripHeight())}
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

// hitTest says what a point of the title bar the strip leaves is: the top
// resizing edge (its top row, its last 12px the corner's, as over Notion's
// buttons in its Windows app), or one of the buttons.
func hitTest(hwnd w32.HWND, lparam uintptr) uintptr {
	x, y, ok := w32.ScreenToClient(hwnd, int(int16(lparam&0xffff)), int(int16((lparam>>16)&0xffff)))
	if !ok || y < 0 || int32(y) >= scaled(hwnd, stripHeight()) {
		return 0
	}
	if !w32.IsZoomed(hwnd) && framed(hwnd) && int32(y) < scaled(hwnd, 1) {
		if area := captionRect(hwnd); area != nil && int32(x) >= area.Right-scaled(hwnd, 12) {
			return w32.HTTOPRIGHT
		}
		return w32.HTTOP
	}
	if !framed(hwnd) {
		return 0
	}
	for index, rect := range buttonRects(hwnd) {
		if int32(x) >= rect.Left && int32(x) < rect.Right {
			return buttonHits[index]
		}
	}
	// The gaps between the buttons are the title bar's, to drag by.
	if area := captionRect(hwnd); area != nil && int32(x) >= area.Left {
		return w32.HTCAPTION
	}
	return 0
}

// ncCalcSizeParams is NCCALCSIZE_PARAMS.
type ncCalcSizeParams struct {
	rects    [3]w32.RECT
	position uintptr
}

// frameWindowProc is a frame's window procedure before Wails' own; lparam
// is a pointer for WM_NCCALCSIZE, a number for the rest.
func frameWindowProc(hwnd w32.HWND, message uint32, wparam uintptr, pointer unsafe.Pointer) uintptr {
	lparam := uintptr(pointer)
	chrome := frameChromes[hwnd]
	if chrome == nil {
		return w32.DefWindowProc(hwnd, message, wparam, lparam)
	}
	next := func() uintptr { return w32.CallWindowProc(chrome.previous, hwnd, message, wparam, lparam) }
	switch message {
	case w32.WM_NCCALCSIZE:
		// The client takes the title bar too; the edges stay the system's.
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
			if hit := hitTest(hwnd, lparam); hit != 0 {
				return hit
			}
		}
		return result
	case w32.WM_NCMOUSEMOVE:
		// The buttons light and name themselves (window_tabs_windows_tips.go).
		chrome.pointerOverCaption(hwnd, wparam)
		return next()
	case w32.WM_NCMOUSELEAVE:
		chrome.pointerLeftCaption(hwnd)
		return next()
	case w32.WM_TIMER:
		if wparam == captionTipTimer {
			chrome.showCaptionTip(hwnd)
			return 0
		}
	case w32.WM_NCLBUTTONDOWN, w32.WM_NCLBUTTONDBLCLK:
		if isButtonHit(wparam) {
			hideCaptionTip(hwnd)
			chrome.pressed = wparam
			w32.InvalidateRect(hwnd, captionRect(hwnd), false)
			return 0
		}
	case w32.WM_NCLBUTTONUP:
		if isButtonHit(wparam) {
			if chrome.pressed == wparam {
				pressButton(hwnd, wparam)
			}
			chrome.pressed = 0
			w32.InvalidateRect(hwnd, captionRect(hwnd), false)
			return 0
		}
	case w32.WM_PAINT:
		paintCaption(hwnd, chrome)
		return 0
	case w32.WM_ENTERMENULOOP, w32.WM_ENTERSIZEMOVE, w32.WM_EXITMENULOOP, w32.WM_EXITSIZEMOVE:
		// No page is started ahead while one is open (inputRested).
		windowLoop(message == w32.WM_ENTERMENULOOP || message == w32.WM_ENTERSIZEMOVE)
		return next()
	case w32.WM_MEASUREITEM, w32.WM_DRAWITEM:
		// The app's menu's lines (app_menu_windows_drawn.go).
		if drawnMenuLine(hwnd, message, pointer) {
			return 1
		}
	case w32.WM_SIZE, w32.WM_DPICHANGED:
		result := uintptr(0)
		if message == w32.WM_SIZE && wparam != w32.SIZE_MINIMIZED {
			result = w32.CallWindowProc(chrome.previous, hwnd, message, wparam, stripSizeParam(hwnd, lparam))
		} else {
			result = next()
		}
		placeFrameViews(hwnd)
		w32.InvalidateRect(hwnd, captionRect(hwnd), false)
		// The strip resizes by its top edge only while not maximized.
		if maximized := w32.IsZoomed(hwnd); maximized != chrome.maximized {
			chrome.maximized = maximized
			for _, frame := range desktopTabs.frames {
				if hwndOf(frame.window) == hwnd {
					desktopTabs.drawStrip(frame)
				}
			}
		}
		return result
	case w32.WM_MOVE:
		result := next()
		for _, tab := range hostedTabs(hwnd) {
			if controller := controllerOf(tab.window); controller != nil {
				controller.call(controllerNotifyParentChanged)
			}
		}
		return result
	case w32.WM_SYSCOMMAND:
		if wparam&0xfff0 == w32.SC_MINIMIZE {
			chrome.stripKeys = isStripView(hwnd, viewWithKeys(hwnd))
		}
		if appMenuByKey(chrome, hwnd, wparam, lparam) {
			return 0
		}
	case w32.WM_ACTIVATE:
		// Where the keys are as another window comes in front, before they
		// leave this one (keysLeftOnStrip): the strip's web view or a page's.
		// Minimized, they left already (WM_SYSCOMMAND below).
		if view := viewWithKeys(hwnd); wparam&0xffff == w32.WA_INACTIVE && view != 0 {
			chrome.stripKeys = isStripView(hwnd, view)
		}
		chrome.altAtFront = altHeldComingInFront(wparam)
		result := next()
		w32.InvalidateRect(hwnd, captionRect(hwnd), false)
		return result
	case w32.WM_STYLECHANGING:
		keepVisibility(wparam, pointer)
		return next()
	case w32.WM_SHOWWINDOW:
		// About to show: first off the screen till its strip has drawn, and
		// in the state it is to enter (aboutToShow).
		if wparam != 0 && aboutToShow(hwnd, chrome) {
			return 0
		}
		return next()
	case w32.WM_NCDESTROY:
		forgetCaptionTip(hwnd)
		forgetCaptionFade(hwnd)
		result := next()
		delete(frameChromes, hwnd)
		return result
	}
	return next()
}

// pressButton does what a button pressed and let go over it asks.
func pressButton(hwnd w32.HWND, hit uintptr) {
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

// stripSizeParam is a frame's WM_SIZE as Wails takes it for the strip's web
// view, which it sizes to what the message says: the strip's own size, not
// the whole client. Given the whole client, the strip, in front of the
// pages, covered them with its ground on each step of a resize until
// placeFrameViews put it back along the top — the page stood blank under
// the strip in frame after frame of an edge dragged (the Windows VM,
// 2026-12-06). A strip grown over the window for its menu takes it all.
func stripSizeParam(hwnd w32.HWND, lparam uintptr) uintptr {
	if _, grown := stripRooms[hwnd]; grown {
		return lparam
	}
	width := max(0, int32(lparam&0xffff)-scaled(hwnd, captionWidth))
	height := scaled(hwnd, stripHeight())
	return uintptr(uint32(width)&0xffff | (uint32(height)&0xffff)<<16)
}

// hostedTabs are the tabs whose pages are in the frame.
func hostedTabs(hwnd w32.HWND) []*appTab {
	var tabs []*appTab
	for _, tab := range desktopTabs.allTabs() {
		if tab.host != nil && tab.window != nil && hwndOf(tab.host.window) == hwnd {
			tabs = append(tabs, tab)
		}
	}
	return tabs
}

// placeFrameViews sets the strip's web view in the title bar but the
// buttons' room, and the tabs' pages under it, after Wails has given the
// strip the whole window.
func placeFrameViews(hwnd w32.HWND) {
	chrome := frameChromes[hwnd]
	client := clientRect(hwnd)
	if chrome == nil || client == nil || client.Right <= 0 || client.Bottom <= 0 {
		return
	}
	if strip := controllerOf(chrome.window); strip != nil {
		putBounds(strip, stripBounds(hwnd, client))
	}
	for _, tab := range hostedTabs(hwnd) {
		if controller := controllerOf(tab.window); controller != nil {
			putBounds(controller, tabViewPlace(hwnd, tab))
		}
	}
}

// paintCaption draws the buttons as Electron's titleBarOverlay does (its
// WinCaptionButton): over the strip's color the overlay's (white at 10% in
// light), a hover 0x1A and a press 0x33 of black in light or white in dark
// (1.3 times over a colored overlay), close #E81123 with a white symbol.
func paintCaption(hwnd w32.HWND, chrome *frameChrome) {
	var paint w32.PAINTSTRUCT
	hdc := w32.BeginPaint(hwnd, &paint)
	defer w32.EndPaint(hwnd, &paint)
	area := captionRect(hwnd)
	if area == nil {
		return
	}
	look := desktopTabs.look
	// Under the buttons is the tab bar's end: the page's color with its line.
	page := cssColor(look.Colors["page"], rgb{0xff, 0xff, 0xff})
	symbol := cssColor(look.Colors["icon"], rgb{0x91, 0x91, 0x8e})
	base, hovered, pressedAlpha := rgb{}, 0x22, 0x42
	if look.Dark {
		page = cssColor(look.Colors["page"], rgb{0x19, 0x19, 0x19})
		base, hovered, pressedAlpha = rgb{0xff, 0xff, 0xff}, 0x1a, 0x33
	}
	border := cssColorOn(look.Colors["line"], page, page.over(rgb{0x2a, 0x1c, 0x00}, 0x12))
	bar := page
	if !look.Dark {
		bar, border = page.over(rgb{0xff, 0xff, 0xff}, 0x1a), border.over(rgb{0xff, 0xff, 0xff}, 0x1a)
	}
	bar, border = shadedCaption(hwnd, bar, border)
	border = fadedCaptionLine(hwnd, bar, border)
	fillRect(hdc, *area, bar)
	// The tab bar's bottom line runs on under the buttons, as Notion's tab
	// bar runs under its overlay.
	line := *area
	line.Top = line.Bottom - 1
	fillRect(hdc, line, border)
	if !framed(hwnd) {
		return
	}
	glyphs := [3]rune{glyphMinimize, glyphMaximize, glyphClose}
	if w32.IsZoomed(hwnd) {
		glyphs[1] = glyphRestore
	}
	font := glyphFont(scaled(hwnd, 10))
	old := w32.SelectObject(hdc, w32.HGDIOBJ(font))
	defer w32.SelectObject(hdc, old)
	w32.SetBkMode(hdc, w32.TRANSPARENT)
	for index, rect := range buttonRects(hwnd) {
		hit := buttonHits[index]
		fill, color := bar, symbol
		switch {
		case hit == w32.HTCLOSE && chrome.pressed == hit:
			fill, color = bar.over(rgb{0xe8, 0x11, 0x23}, 0x98), rgb{0xff, 0xff, 0xff}
		case hit == w32.HTCLOSE && chrome.hover == hit:
			fill, color = rgb{0xe8, 0x11, 0x23}, rgb{0xff, 0xff, 0xff}
		case chrome.pressed == hit:
			fill = bar.over(base, pressedAlpha)
		case chrome.hover == hit:
			fill = bar.over(base, hovered)
		}
		// A hover or press lies over the line; close's red covers it.
		under := rect
		if hit != w32.HTCLOSE || (chrome.pressed != hit && chrome.hover != hit) {
			under.Bottom--
		}
		fillRect(hdc, under, fill)
		if hit == w32.HTMINBUTTON {
			// Minimize is a 10px line through the middle of the symbols' 10px
			// box, as the overlay draws it (the font's sits a pixel higher).
			width := scaled(hwnd, 10)
			left, top := (rect.Left+rect.Right)/2-width/2, (rect.Top+rect.Bottom)/2
			fillRect(hdc, w32.RECT{Left: left, Top: top, Right: left + width, Bottom: top + max(1, scaled(hwnd, 1))}, color)
			continue
		}
		w32.SetTextColor(hdc, color.ref())
		text := windows.StringToUTF16(string(glyphs[index]))
		w32.DrawText(hdc, text, -1, &rect, w32.DT_CENTER|w32.DT_VCENTER|w32.DT_SINGLELINE|w32.DT_NOPREFIX)
	}
}

func fillRect(hdc w32.HDC, rect w32.RECT, color rgb) {
	brush := w32.CreateSolidBrush(color.ref())
	w32.FillRect(hdc, &rect, brush)
	w32.DeleteObject(w32.HGDIOBJ(brush))
}

// glyphFont is the buttons' symbol font at a pixel size, made once.
func glyphFont(size int32) w32.HFONT {
	if font, ok := glyphFonts[size]; ok {
		return font
	}
	// Smoothed in grays, as the overlay's symbols are, without ClearType's
	// colored edges.
	logFont := w32.LOGFONT{Height: -size, Weight: 400, CharSet: 1, Quality: w32.ANTIALIASED_QUALITY}
	copy(logFont.FaceName[:len(logFont.FaceName)-1], windows.StringToUTF16(glyphFontFace))
	font := w32.CreateFontIndirect(&logFont)
	glyphFonts[size] = font
	return font
}
