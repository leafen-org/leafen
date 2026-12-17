//go:build windows

package main

import (
	"fmt"
	"math"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// The title bar for UI Automation — what a screen reader such as Narrator
// reads and presses, and what Accessibility Insights checks — as the bar is
// drawn (service_window_windows_frame.go). The window answers for itself
// (WM_GETOBJECT): its title bar where the bar is drawn, and in it, in the
// bar's order, its buttons where each is drawn, named as each says — while a
// service shows, the way back to the start screen and "웹으로 열기", then always
// the window's own three, minimize, maximize or restore and close, named as
// their tips are — each pressed as it is (Invoke). The page follows, its
// web view's own. The system's title bar, which it would place by the
// window's frame alone (the bar is in the window's client), is left out. The
// bar's buttons take no keys: the window isn't a dialog, and the page keeps
// Tab — the keys reach them through the window's menu
// (service_window_windows_menu.go). In full screen there is no bar.
// UI Automation asks on threads of its own, not the window's: the elements
// answer from the bar as the window's thread last saw it (barSeen) and from
// the window itself, which any thread may ask.

// The window's parts for UI Automation: the window itself, its bar, and the
// bar's buttons in its order.
const (
	uiaWindow = iota
	uiaBar
	uiaServices
	uiaOnWeb
	uiaMinimize
	uiaMaximize
	uiaClose
	uiaParts
)

// barAccess holds a bar's elements, made as the first reader asks, the bar
// as the window's thread last saw it, and what its parts said when last
// told.
type barAccess struct {
	elements [uiaParts]*uiaElement
	seen     atomic.Pointer[barSeen]
	said     string
}

// barSeen is the bar as the window's thread saw it: the service's words
// (none on the start screen) and where the bar's own buttons stand, which
// their words, measured in the bar's fonts, decide.
type barSeen struct {
	words  *ServiceBarWords
	places barPlaces
}

// see keeps the bar as it is now for the readers, on the window's thread.
func (bar *titleBar) see() {
	seen := &barSeen{places: bar.buttonPlaces()}
	if bar.words != nil {
		words := *bar.words
		seen.words = &words
	}
	bar.access.seen.Store(seen)
}

// seen is the bar as last seen; nothing shown before it was.
func (bar *titleBar) seen() *barSeen {
	if seen := bar.access.seen.Load(); seen != nil {
		return seen
	}
	return &barSeen{}
}

// element is one of the bar's elements.
func (bar *titleBar) element(part int) *uiaElement {
	if bar.access.elements[uiaWindow] == nil {
		for made := range bar.access.elements {
			bar.access.elements[made] = newUIAElement(bar, made)
		}
	}
	return bar.access.elements[part]
}

// answerAutomation answers a reader's asking for the window's own elements
// (WM_GETOBJECT), and says whether it was that.
func (bar *titleBar) answerAutomation(wparam, lparam uintptr) (uintptr, bool) {
	if int32(lparam) != uiaRootObjectID || procUiaReturnRawElementProvider.Find() != nil {
		return 0, false
	}
	root := bar.element(uiaWindow)
	if bar.access.seen.Load() == nil {
		bar.see()
	}
	answer, _, _ := procUiaReturnRawElementProvider.Call(uintptr(bar.hwnd), wparam, lparam, uintptr(root.asSimple()))
	return answer, true
}

// endAccess lets the readers go as the window ends: its elements answer
// that they are gone.
func (bar *titleBar) endAccess() {
	if bar.access.elements[uiaWindow] == nil {
		return
	}
	procUiaReturnRawElementProvider.Call(uintptr(bar.hwnd), 0, 0, 0)
	for _, element := range bar.access.elements {
		element.gone.Store(true)
		if procUiaDisconnectProvider.Find() == nil {
			procUiaDisconnectProvider.Call(uintptr(element.asSimple()))
		}
	}
}

// pressablePart says whether the part is one of the bar's buttons.
func pressablePart(part int) bool {
	return part >= uiaServices && part <= uiaClose
}

// isCaptionPart says whether the part is one of the window's own three.
func isCaptionPart(part int) bool {
	return part >= uiaMinimize && part <= uiaClose
}

// shownParts are the bar's buttons it shows, in its order; none in full
// screen, where there is no bar.
func (bar *titleBar) shownParts() []int {
	if !framed(bar.hwnd) {
		return nil
	}
	parts := make([]int, 0, uiaParts)
	if words := bar.seen().words; words != nil {
		parts = append(parts, uiaServices, uiaOnWeb)
	}
	return append(parts, uiaMinimize, uiaMaximize, uiaClose)
}

// partShown says whether the window shows the part now.
func (bar *titleBar) partShown(part int) bool {
	if part == uiaWindow {
		return true
	}
	if part == uiaBar {
		return framed(bar.hwnd)
	}
	for _, shown := range bar.shownParts() {
		if shown == part {
			return true
		}
	}
	return false
}

// partNear is the part a reader goes to from part in a direction
// (NavigateDirection), -1 for none: the window holds the bar, the bar its
// buttons. The window's own way out and its other children are the
// system's.
func (bar *titleBar) partNear(part int, direction int32) int {
	shown := bar.shownParts()
	switch part {
	case uiaWindow:
		if (direction == uiaNavigateFirstChild || direction == uiaNavigateLastChild) && framed(bar.hwnd) {
			return uiaBar
		}
	case uiaBar:
		switch direction {
		case uiaNavigateParent:
			return uiaWindow
		case uiaNavigateFirstChild:
			if len(shown) > 0 {
				return shown[0]
			}
		case uiaNavigateLastChild:
			if len(shown) > 0 {
				return shown[len(shown)-1]
			}
		}
	default:
		if direction == uiaNavigateParent {
			return uiaBar
		}
		for index, at := range shown {
			if at != part {
				continue
			}
			if direction == uiaNavigateNext && index+1 < len(shown) {
				return shown[index+1]
			}
			if direction == uiaNavigatePrevious && index > 0 {
				return shown[index-1]
			}
		}
	}
	return -1
}

// clientPlace is where a part is drawn in the window's client; empty while
// the window doesn't show it.
func (bar *titleBar) clientPlace(part int) w32.RECT {
	if !bar.partShown(part) {
		return w32.RECT{}
	}
	switch part {
	case uiaBar:
		if area := barRect(bar.hwnd); area != nil {
			return *area
		}
	case uiaServices, uiaOnWeb:
		places := bar.seen().places
		return map[int]w32.RECT{uiaServices: places.services, uiaOnWeb: places.onWeb}[part]
	case uiaMinimize, uiaMaximize, uiaClose:
		return buttonRects(bar.hwnd)[part-uiaMinimize]
	}
	return w32.RECT{}
}

// partPlace is where a part is drawn, on the screen.
func (bar *titleBar) partPlace(part int) uiaRect {
	place := bar.clientPlace(part)
	if place.Right <= place.Left || place.Bottom <= place.Top {
		return uiaRect{}
	}
	left, top := w32.ClientToScreen(bar.hwnd, int(place.Left), int(place.Top))
	return uiaRect{left: float64(left), top: float64(top), width: float64(place.Right - place.Left), height: float64(place.Bottom - place.Top)}
}

// partAtPoint is the bar's part at a point of the screen (the bits of its
// two doubles), the bar's button before the bar; the window for neither.
func (bar *titleBar) partAtPoint(xBits, yBits uintptr) int {
	sx, sy := floatBits(xBits), floatBits(yBits)
	x, y, ok := w32.ScreenToClient(bar.hwnd, int(sx), int(sy))
	if !ok {
		return uiaWindow
	}
	for _, part := range bar.shownParts() {
		if inRect(bar.clientPlace(part), int32(x), int32(y)) {
			return part
		}
	}
	if inRect(bar.clientPlace(uiaBar), int32(x), int32(y)) {
		return uiaBar
	}
	return uiaWindow
}

func floatBits(bits uintptr) float64 { return math.Float64frombits(uint64(bits)) }

// partName is what a part says: the bar the window's title, as it reads;
// the way back as it reads (its words, or its tip's for its dots alone); the
// window's buttons as their tips do.
func (bar *titleBar) partName(part int) string {
	words := bar.seen().words
	if words == nil && part != uiaBar && !isCaptionPart(part) {
		return ""
	}
	switch part {
	case uiaBar:
		if words != nil {
			return words.Name
		}
		return plainWindowTitle
	case uiaServices:
		if words.Start != "" {
			return words.Start
		}
		return words.Services
	case uiaOnWeb:
		return words.OnWeb
	case uiaMinimize, uiaMaximize, uiaClose:
		return captionTipText(bar.hwnd, buttonHits[part-uiaMinimize])
	}
	return ""
}

// partIDs are the parts' automation ids, words no screen shows.
var partIDs = [uiaParts]string{uiaBar: "TitleBar", uiaServices: "SwitchService", uiaOnWeb: "OpenOnWeb",
	uiaMinimize: "Minimize", uiaMaximize: "Maximize", uiaClose: "Close"}

// partProperty answers a reader's asking a part's property; nothing for one
// it doesn't hold, and the window's are its window's.
func (bar *titleBar) partProperty(part int, property int32, value *variant) {
	if part == uiaWindow {
		return
	}
	switch property {
	case uiaControlTypeProperty:
		value.setInt(uiaButtonControlType)
		if part == uiaBar {
			value.setInt(uiaTitleBarControlType)
		}
	case uiaNameProperty:
		value.setString(bar.partName(part))
	case uiaAutomationIDProperty:
		value.setString(partIDs[part])
	case uiaHelpTextProperty:
		// The way back named by its words says what it does as its tip would.
		if words := bar.seen().words; part == uiaServices && words != nil && words.Start != "" {
			value.setString(words.Services)
		}
	case uiaFocusableProperty, uiaHasFocusProperty:
		value.setBool(false)
	case uiaEnabledProperty:
		value.setBool(true)
	}
}

// uiaPartPressed is the window's own message for a part pressed by a
// reader (wparam), posted as Invoke may not wait for the press.
const uiaPartPressed = w32.WM_APP + 0x4d

func postPartPress(hwnd w32.HWND, part int) {
	w32.PostMessage(hwnd, uiaPartPressed, uintptr(part), 0)
}

// pressPart does what a reader's press of a part asks, as a press of the
// button does.
func (bar *titleBar) pressPart(part int) {
	if !pressablePart(part) || !bar.partShown(part) {
		return
	}
	switch part {
	case uiaServices:
		bar.press(partServices)
	case uiaOnWeb:
		bar.press(partOnWeb)
	default:
		pressCaptionButton(bar.hwnd, buttonHits[part-uiaMinimize])
	}
}

// accessChanged keeps the bar as it is now for the readers, once one has
// asked, and tells them when its buttons changed — shown or gone, or saying
// something else — so they read them again.
func (bar *titleBar) accessChanged() {
	if bar.access.elements[uiaWindow] == nil {
		return
	}
	bar.see()
	said := ""
	for _, part := range bar.shownParts() {
		said += fmt.Sprintf("%d %s\x00", part, bar.partName(part))
	}
	if said == bar.access.said {
		return
	}
	bar.access.said = said
	if !framed(bar.hwnd) || !uiaClientsListening() || procUiaRaiseStructureChangedEvent.Find() != nil {
		return
	}
	id := [uiaElementPartsInRuntime]int32{uiaAppendRuntimeID, uiaBar}
	procUiaRaiseStructureChangedEvent.Call(uintptr(bar.element(uiaBar).asSimple()), uiaChildrenInvalidated,
		uintptr(unsafe.Pointer(&id[0])), uiaElementPartsInRuntime)
}

// The window's own buttons are also where its title bar's parts stand for
// what reads a window's title bar the older way (WM_GETTITLEBARINFOEX): the
// bar is in the window's client, so the system alone would place them by
// the window's frame.

// wmGetTitleBarInfoEx asks a window where its title bar's parts stand.
const wmGetTitleBarInfoEx = 0x033F

// titleBarInfo is TITLEBARINFOEX: the bar, then its parts — the bar itself,
// a part no one uses, minimize, maximize, help and close — their states
// and places, on the screen.
type titleBarInfo struct {
	size   uint32
	bar    w32.RECT
	states [6]uint32
	places [6]w32.RECT
}

// The parts' places in titleBarInfo, and their states.
const (
	titleBarMinimize = 2
	titleBarMaximize = 3
	titleBarHelp     = 4
	titleBarClose    = 5
	stateInvisible   = 0x8000  // STATE_SYSTEM_INVISIBLE
	stateOffscreen   = 0x10000 // STATE_SYSTEM_OFFSCREEN
	statePressed     = 0x8     // STATE_SYSTEM_PRESSED
)

// sayTitleBarParts fills in the window's answer where its title bar's parts
// stand (the system's own answer in it already): the bar and its three
// buttons where they are drawn, the help button none.
func (bar *titleBar) sayTitleBarParts(answer unsafe.Pointer) {
	info := (*titleBarInfo)(answer)
	area := barRect(bar.hwnd)
	if info == nil || info.size < uint32(unsafe.Sizeof(titleBarInfo{})) || area == nil || !framed(bar.hwnd) {
		return
	}
	onScreen := func(rect w32.RECT) w32.RECT {
		left, top := w32.ClientToScreen(bar.hwnd, int(rect.Left), int(rect.Top))
		right, bottom := w32.ClientToScreen(bar.hwnd, int(rect.Right), int(rect.Bottom))
		return w32.RECT{Left: int32(left), Top: int32(top), Right: int32(right), Bottom: int32(bottom)}
	}
	info.bar = onScreen(*area)
	for index, rect := range buttonRects(bar.hwnd) {
		part := [3]int{titleBarMinimize, titleBarMaximize, titleBarClose}[index]
		info.places[part] = onScreen(rect)
		info.states[part] &^= stateInvisible | stateOffscreen | statePressed
		if bar.captionPressed == buttonHits[index] {
			info.states[part] |= statePressed
		}
	}
	info.states[titleBarHelp] |= stateInvisible
}
