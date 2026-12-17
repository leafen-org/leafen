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
// as it leaves or presses. So does the bar's icon alone, the way back to the
// start screen: "서비스 바꾸기" (service_bar_icon.go). The buttons are the
// title bar's, so their pointer is followed here rather than by the tip's own.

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

// tipOverPart starts the tip of the bar's own button the pointer comes
// over, or takes the last one away as it leaves it: only the icon alone
// has one, its words being its tip's.
func (bar *titleBar) tipOverPart(part int) {
	hideCaptionTip(bar.hwnd)
	if part == partServices && bar.pressed == partNone {
		w32.SetTimer(bar.hwnd, captionTipTimer, captionTipDelay, 0)
	}
}

// showCaptionTip shows the tip of the button the pointer rests on.
func (bar *titleBar) showCaptionTip() {
	hwnd := bar.hwnd
	w32.KillTimer(hwnd, captionTipTimer)
	words := ""
	switch {
	case bar.captionHover != 0 && bar.captionPressed == 0:
		words = captionTipText(hwnd, bar.captionHover)
	case bar.hover == partServices && bar.pressed == partNone && bar.words != nil:
		words = bar.words.Services
	}
	if words == "" {
		return
	}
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
	at := uintptr(uint16(int32(x)+int32(10*scale))) | uintptr(uint16(int32(y)+int32(15*scale)))<<16
	w32.SendMessage(tip, w32.TTM_TRACKPOSITION, 0, at)
	w32.SendMessage(tip, w32.TTM_TRACKACTIVATE, 1, uintptr(unsafe.Pointer(&info)))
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
