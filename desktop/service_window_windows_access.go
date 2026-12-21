//go:build windows

package main

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// The title bar for UI Automation — what a screen reader such as Narrator
// reads and presses, and what Accessibility Insights checks — as the bar is
// drawn (service_window_windows_frame.go). The window answers for itself
// (WM_GETOBJECT): its title bar where the bar is drawn, and in it the
// window's own three buttons, minimize, maximize or restore and close, where
// each is drawn, named as their tips are, each pressed as it is (Invoke).
// The row of tabs and the page follow, their web views' own. The system's
// title bar, which it would place by the window's frame alone (the bar is in
// the window's client), is left out. The buttons take no keys: the window
// isn't a dialog, and the pages keep Tab — the keys reach them through the
// window's menu. In full screen there is no bar. UI Automation asks on
// threads of its own, not the window's: the elements answer from the window
// itself, which any thread may ask.

// The window's parts for UI Automation: the window itself, its bar, and the
// bar's buttons in its order.
const (
	uiaWindow = iota
	uiaBar
	uiaMinimize
	uiaMaximize
	uiaClose
	uiaParts
)

// barAccess holds a bar's elements, made as the first reader asks, and what
// its parts said when last told.
type barAccess struct {
	elements [uiaParts]*uiaElement
	said     string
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
	return part >= uiaMinimize && part <= uiaClose
}

// shownParts are the bar's buttons it shows, in its order; none in full
// screen, where there is no bar.
func (bar *titleBar) shownParts() []int {
	if !framed(bar.hwnd) {
		return nil
	}
	return []int{uiaMinimize, uiaMaximize, uiaClose}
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

func inRect(rect w32.RECT, x, y int32) bool {
	return x >= rect.Left && x < rect.Right && y >= rect.Top && y < rect.Bottom
}

func floatBits(bits uintptr) float64 { return math.Float64frombits(uint64(bits)) }

// partName is what a part says: the bar the app's name, the window's
// buttons as their tips do.
func (bar *titleBar) partName(part int) string {
	switch part {
	case uiaBar:
		return plainWindowTitle
	case uiaMinimize, uiaMaximize, uiaClose:
		return captionTipText(bar.hwnd, buttonHits[part-uiaMinimize])
	}
	return ""
}

// partIDs are the parts' automation ids, words no screen shows.
var partIDs = [uiaParts]string{uiaBar: "TitleBar", uiaMinimize: "Minimize", uiaMaximize: "Maximize", uiaClose: "Close"}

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
	if pressablePart(part) && bar.partShown(part) {
		pressCaptionButton(bar.hwnd, buttonHits[part-uiaMinimize])
	}
}

// accessChanged tells the readers, once one has asked, when the bar's buttons
// changed — shown or gone, or saying something else — so they read them
// again.
func (bar *titleBar) accessChanged() {
	if bar.access.elements[uiaWindow] == nil {
		return
	}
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
