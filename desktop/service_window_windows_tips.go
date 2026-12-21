//go:build windows

package main

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The window's buttons light as the pointer comes over one, and name
// themselves when it rests there, as a title bar's buttons do: the system's
// own tip — the program's manifest asks for the common controls 6, whose tip
// it is (build/windows/winres.json) — "최소화", "최대화" or "복원", "닫기",
// half a second after the pointer comes, 10 right and 15 down from it, gone
// as it leaves or presses. The buttons are the title bar's, so their pointer
// is followed here rather than by the tip's own.

const (
	captionTipTimer = 0x4c54 // "LT"
	captionTipDelay = 500
)

// toolInfo is TTTOOLINFOW.
type toolInfo struct {
	size     uint32
	flags    uint32
	hwnd     w32.HWND
	id       uintptr
	rect     w32.RECT
	instance uintptr
	text     *uint16
	param    uintptr
	reserved uintptr
}

const (
	toolTrack    = 0x0020 // TTF_TRACK
	toolAbsolute = 0x0080 // TTF_ABSOLUTE
)

// captionTips are each window's tip, made the first time it shows.
var captionTips = map[w32.HWND]w32.HWND{}

// pointerOverCaption follows the pointer over the window's buttons: the one
// under it lights, and its tip comes once it rests there.
func (bar *titleBar) pointerOverCaption(hit uintptr) {
	hwnd := bar.hwnd
	hover := uintptr(0)
	if isButtonHit(hit) {
		hover = hit
	}
	if hover != bar.captionHover {
		bar.captionHover = hover
		bar.redraw()
		hideCaptionTip(hwnd)
		if hover != 0 && bar.captionPressed == 0 {
			w32.SetTimer(hwnd, captionTipTimer, captionTipDelay, 0)
		}
	}
	if !bar.ncTracking {
		bar.ncTracking = w32.TrackMouseEvent(&w32.TRACKMOUSEEVENT{CbSize: uint32(unsafe.Sizeof(w32.TRACKMOUSEEVENT{})),
			DwFlags: w32.TME_LEAVE | w32.TME_NONCLIENT, HwndTrack: hwnd})
	}
}

// pointerLeftCaption puts the buttons and the tip back as the pointer leaves.
func (bar *titleBar) pointerLeftCaption() {
	bar.ncTracking = false
	hideCaptionTip(bar.hwnd)
	if bar.captionHover != 0 || bar.captionPressed != 0 {
		bar.captionHover, bar.captionPressed = 0, 0
		bar.redraw()
	}
}

// showCaptionTip shows the tip of the button the pointer rests on.
func (bar *titleBar) showCaptionTip() {
	hwnd := bar.hwnd
	w32.KillTimer(hwnd, captionTipTimer)
	if bar.captionHover == 0 || bar.captionPressed != 0 {
		return
	}
	words := captionTipText(hwnd, bar.captionHover)
	x, y, ok := w32.GetCursorPos()
	if !ok {
		return
	}
	tip := captionTips[hwnd]
	if tip == 0 {
		controls := w32.INITCOMMONCONTROLSEX{DwICC: w32.ICC_WIN95_CLASSES}
		controls.DwSize = uint32(unsafe.Sizeof(controls))
		w32.InitCommonControlsEx(&controls)
		tip = w32.CreateWindowEx(w32.WS_EX_TOPMOST, windows.StringToUTF16Ptr("tooltips_class32"), nil,
			w32.WS_POPUP|w32.TTS_NOPREFIX|w32.TTS_ALWAYSTIP, 0, 0, 0, 0, hwnd, 0, 0, nil)
		if tip == 0 {
			return
		}
		captionTips[hwnd] = tip
		info := captionToolInfo(hwnd, "")
		w32.SendMessage(tip, w32.TTM_ADDTOOL, 0, uintptr(unsafe.Pointer(&info)))
	}
	info := captionToolInfo(hwnd, words)
	w32.SendMessage(tip, w32.TTM_UPDATETIPTEXT, 0, uintptr(unsafe.Pointer(&info)))
	scale := dpiScale(hwnd)
	left, top := x+int(10*scale), y+int(15*scale)
	w32.SendMessage(tip, w32.TTM_TRACKPOSITION, 0, tipPoint(left, top))
	w32.SendMessage(tip, w32.TTM_TRACKACTIVATE, 1, uintptr(unsafe.Pointer(&info)))
	// Its size is known once it shows, before it is drawn.
	if inside, moved := captionTipInside(tip, left, top, x, y, scale); moved {
		w32.SendMessage(tip, w32.TTM_TRACKPOSITION, 0, inside)
	}
}

// tipPoint is a place on the screen as TTM_TRACKPOSITION takes it.
func tipPoint(left, top int) uintptr {
	return uintptr(uint16(int16(left))) | uintptr(uint16(int16(top)))<<16
}

// captionTipInside is where the tip stands kept whole on the screen under
// it, as the system keeps its own title bar's tips, and whether that is
// another place than where it was put: a tip placed absolutely isn't moved by
// the system, and at the close button of a window against the screen's right
// edge — a maximized one's — it stood half off the screen. With no room under
// the pointer it goes above it.
func captionTipInside(tip w32.HWND, left, top, pointerX, pointerY int, scale float64) (uintptr, bool) {
	bubble := w32.GetWindowRect(tip)
	screen := w32.MONITORINFO{CbSize: uint32(unsafe.Sizeof(w32.MONITORINFO{}))}
	if bubble == nil || !w32.GetMonitorInfo(w32.MonitorFromPoint(pointerX, pointerY, w32.MONITOR_DEFAULTTONEAREST), &screen) {
		return 0, false
	}
	width, height, work := int(bubble.Right-bubble.Left), int(bubble.Bottom-bubble.Top), screen.RcWork
	x := max(int(work.Left), min(left, int(work.Right)-width))
	y := top
	if y+height > int(work.Bottom) {
		y = pointerY - height - int(4*scale)
	}
	y = max(int(work.Top), y)
	return tipPoint(x, y), x != left || y != top
}

// hideCaptionTip takes the tip away, and the one coming.
func hideCaptionTip(hwnd w32.HWND) {
	w32.KillTimer(hwnd, captionTipTimer)
	if tip := captionTips[hwnd]; tip != 0 {
		info := captionToolInfo(hwnd, "")
		w32.SendMessage(tip, w32.TTM_TRACKACTIVATE, 0, uintptr(unsafe.Pointer(&info)))
	}
}

// forgetCaptionTip ends the window's tip with it.
func forgetCaptionTip(hwnd w32.HWND) {
	if tip := captionTips[hwnd]; tip != 0 {
		w32.DestroyWindow(tip)
		delete(captionTips, hwnd)
	}
}

func captionToolInfo(hwnd w32.HWND, text string) toolInfo {
	info := toolInfo{flags: toolTrack | toolAbsolute, hwnd: hwnd, id: 1}
	info.size = uint32(unsafe.Sizeof(info))
	if text != "" {
		info.text = windows.StringToUTF16Ptr(text)
	}
	return info
}

// captionTipText is a button's name in the window's language.
func captionTipText(hwnd w32.HWND, hit uintptr) string {
	words := currentWords()
	switch hit {
	case w32.HTMINBUTTON:
		return words.say("caption.minimize")
	case w32.HTMAXBUTTON:
		if w32.IsZoomed(hwnd) {
			return words.say("caption.restore")
		}
		return words.say("caption.maximize")
	}
	return words.say("caption.close")
}
