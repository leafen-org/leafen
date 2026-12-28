//go:build windows

package main

import (
	"encoding/json"
	"strings"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// The tabs' keys on Windows (window_tab_keys.go): WebView2 tells the app of
// a key with Ctrl or Alt before its page hears it — in the row, in a tab and
// in the window's own page alike (hearKeys). One of the tabs' own is taken
// there. One that is the page's first goes to the page, whose script, run
// before any of the page's in each of its frames, says once the page has
// heard it whether it let it by (tabKeysScript); the app takes it then, if
// it was pressed: no page presses a key by itself.

// keyPress is a key with what is held with it.
type keyPress struct {
	key              uint32
	ctrl, alt, shift bool
}

// tabPress is what a key of the tabs' does, and whether the page hears it first.
type tabPress struct {
	does      string
	pageFirst bool
}

// keysByName are the keys of the tabs' table that aren't a letter or a digit.
var keysByName = map[string]uint32{"TAB": w32.VK_TAB, "PAGEUP": w32.VK_PRIOR, "PAGEDOWN": w32.VK_NEXT, "F4": w32.VK_F4}

// keyPressOf reads a key as the table writes it ("Ctrl+Shift+T").
func keyPressOf(written string) keyPress {
	press := keyPress{}
	for _, part := range strings.Split(strings.ToUpper(written), "+") {
		switch key, named := keysByName[part]; {
		case part == "CTRL":
			press.ctrl = true
		case part == "ALT":
			press.alt = true
		case part == "SHIFT":
			press.shift = true
		case named:
			press.key = key
		default:
			press.key = uint32(part[0])
		}
	}
	return press
}

// tabPresses are the tabs' keys.
var tabPresses = func() map[keyPress]tabPress {
	presses := map[keyPress]tabPress{}
	for _, key := range tabKeys {
		for _, written := range key.keys {
			presses[keyPressOf(written)] = tabPress{key.does, false}
		}
		for _, written := range key.pageFirst {
			presses[keyPressOf(written)] = tabPress{key.does, true}
		}
	}
	return presses
}()

// tabKeyOffer is a key of the tabs' a page was given first, and when.
type tabKeyOffer struct {
	does string
	at   time.Time
}

// tabKeyOffered is how long a page has to say it let a key by.
const tabKeyOffered = 2 * time.Second

// physicalKey is COREWEBVIEW2_PHYSICAL_KEY_STATUS.
type physicalKey struct {
	repeats, scanCode                     uint32
	extended, menuDown, wasDown, released int32
}

// tabKeyOf is what a key pressed now, with what is held, is of the tabs'.
// The left Alt alone counts: the right one writes letters on many keyboards
// (AltGr, which comes with Ctrl) and changes to Korean on others. A key of
// the number pad is none, as those write a character by its number with Alt.
func tabKeyOf(key uint32, status physicalKey) (tabPress, bool) {
	held := func(key int32) bool { return w32.GetKeyState(key) < 0 }
	press := keyPress{key: key, ctrl: held(w32.VK_CONTROL), alt: held(w32.VK_MENU), shift: held(w32.VK_SHIFT)}
	if held(w32.VK_LWIN) || held(w32.VK_RWIN) || press.alt && (press.ctrl || held(w32.VK_RMENU)) {
		return tabPress{}, false
	}
	if (key == w32.VK_PRIOR || key == w32.VK_NEXT) && status.extended == 0 {
		return tabPress{}, false
	}
	pressed, ok := tabPresses[press]
	return pressed, ok
}

// hearKeys has the keys of one of the window's web views go to the tabs and
// to the window first (service_window_windows_keys.go); offered keeps a key
// of the tabs' its page hears before them.
func hearKeys(controller *comObject, offered *tabKeyOffer) bool {
	return hearEvent(controller, controllerAddAcceleratorKeyPressed, &iidAcceleratorKeyPressedHandler, func(args *comObject) {
		if kind := args.comNumber(acceleratorArgsGetKeyEventKind); kind != keyEventKindKeyDown && kind != keyEventKindSystemKeyDown {
			return
		}
		key, status := uint32(args.comNumber(acceleratorArgsGetVirtualKey)), physicalKey{}
		args.call(acceleratorArgsGetPhysicalKey, uintptr(unsafe.Pointer(&status)))
		if pressed, ok := tabKeyOf(key, status); ok {
			// Held down, a key goes along the tabs, but opens or closes one.
			again := status.wasDown != 0 && pressed.does != "next" && pressed.does != "previous"
			switch {
			case !pressed.pageFirst:
				args.call(acceleratorArgsPutHandled, 1)
				if !again {
					go keyOfTableDoes(pressed.does)
				}
			case !again:
				offer := tabKeyOffer{does: pressed.does, at: time.Now()}
				*offered = offer
				if offer.does == reloadKey {
					reloadsUnanswered(offered, offer)
				}
			}
			return
		}
		if do := windowKeyDoes(key); do != nil {
			args.call(acceleratorArgsPutHandled, 1)
			go onMain(do)
		}
	})
}

// reloadsUnanswered loads the page again where it says nothing of the key it
// was given to (reloadKey): one that failed to load, or that hangs, is what
// the key is pressed for.
func reloadsUnanswered(offered *tabKeyOffer, offer tabKeyOffer) {
	time.AfterFunc(tabKeyOffered, func() {
		onMain(func() {
			if *offered == offer {
				*offered = tabKeyOffer{}
				keyOfTableDoes(reloadKey)
			}
		})
	})
}

// letByMark starts what tabKeysScript hands the app.
const letByMark = `{"letBy":`

// composingEnds has a page end the text being composed in it as it stands,
// as its script hears (tabKeysScript).
const (
	composingEndsEvent = "leafen:composing-ends"
	composingEnds      = `window.dispatchEvent(new Event("` + composingEndsEvent + `"))`
)

// tabKeysScript has a page say, of the keys of the tabs' it hears first,
// each one it let by: nothing in it stopped what the key does by itself; ""
// for one it took; and end the text being composed as it is told
// (composingEnds).
func tabKeysScript(post string) string {
	type pressed struct {
		Key   uint32 `json:"key"`
		Ctrl  bool   `json:"ctrl"`
		Alt   bool   `json:"alt"`
		Shift bool   `json:"shift"`
		Does  string `json:"does"`
	}
	presses := []pressed{}
	for press, taken := range tabPresses {
		if taken.pageFirst {
			presses = append(presses, pressed{press.key, press.ctrl, press.alt, press.shift, taken.does})
		}
	}
	table, err := json.Marshal(presses)
	if err != nil {
		return ""
	}
	return `(() => {
  const post = ` + post + `;
  const keys = ` + string(table) + `;
  const after = window.setTimeout.bind(window);
  let composing = null;
  window.addEventListener("compositionstart", () => (composing = document.activeElement), true);
  window.addEventListener("compositionend", () => (composing = null), true);
  // A field let go of keeps what was composed in it, and is where it was as it is taken again; a frame's, its own.
  window.addEventListener("` + composingEndsEvent + `", () => {
    const field = composing ?? (document.activeElement instanceof HTMLIFrameElement ? document.activeElement : null);
    if (!field) return;
    HTMLElement.prototype.blur.call(field);
    HTMLElement.prototype.focus.call(field, { preventScroll: true });
  });
  window.addEventListener("keydown", (event) => {
    const key = event.isTrusted && keys.find((one) =>
      one.key === event.keyCode && one.ctrl === event.ctrlKey && one.alt === event.altKey && one.shift === event.shiftKey);
    if (key) after(() => post('` + letByMark + `' + JSON.stringify(event.defaultPrevented ? "" : key.does) + "}"));
  }, true);
})();`
}

// tookKeyLetBy takes a page's word that it let the key of the tabs' it was
// given by, and says whether the text was that.
func tookKeyLetBy(offered *tabKeyOffer, text string) bool {
	if !strings.HasPrefix(text, letByMark) {
		return false
	}
	offer, said := *offered, struct{ LetBy string }{}
	*offered = tabKeyOffer{}
	if json.Unmarshal([]byte(text), &said) == nil && offer.does != "" && offer.does == said.LetBy && time.Since(offer.at) < tabKeyOffered {
		go keyOfTableDoes(offer.does)
	}
	return true
}

// Where the keys of one of the window's web views go as Tab leaves its page.
const (
	controllerAddMoveFocusRequested = 13
	moveFocusArgsGetReason          = 3
	moveFocusArgsPutHandled         = 5
	moveFocusProgrammatic           = 0
)

// passFocus has Tab past the end of a web view's page go on into the row,
// and past the row's into the page shown, the same way around.
func passFocus(controller *comObject, row bool) {
	hearEvent(controller, controllerAddMoveFocusRequested, &iidMoveFocusRequestedHandler, func(args *comObject) {
		reason := args.comNumber(moveFocusArgsGetReason)
		next := tabViews[tabRow]
		if row {
			next = shownTabView()
		}
		if reason == moveFocusProgrammatic || next == nil || next.controller == nil {
			return
		}
		args.call(moveFocusArgsPutHandled, 1)
		rowByKeys, keysGoing = !row, 0
		next.controller.call(controllerMoveFocus, uintptr(reason))
	})
	if row {
		// A press in the row leaves the keys with the page, as in a browser.
		hearEvent(controller, controllerAddGotFocus, &iidFocusChangedHandler, func(*comObject) {
			if window := links.appWindow(); window != nil && !rowByKeys {
				go onMain(func() { keysAfterPress(window) })
			}
			rowByKeys = false
		})
	}
}

// rowByKeys says the row takes the keys by Tab, or while no page is there to
// have them, not by a press in it.
var rowByKeys bool

// keysGoing is how often more keysAfterPress looks where the keys are, 0
// while it doesn't.
var keysGoing int

// How soon keysAfterPress looks again, and how often once the press is over.
const (
	keysLook  = 20 * time.Millisecond
	keysLooks = 12
)

// keysAfterPress gives the keys to the page shown, once the press that
// showed it is let go of: a tab shows as it is pressed, and taking the keys
// from the row then would end the drag the press may become; and as the
// window comes in front. The row's browser may still be taking them for that
// press, and tells no second time that it has them, so for a moment it is
// looked whether they stayed.
func keysAfterPress(window *application.WebviewWindow) {
	if !pressGoesOn() {
		focusShownPage(window)
	}
	if keysGoing == 0 {
		lookForKeys(window)
	}
	keysGoing = keysLooks
}

func lookForKeys(window *application.WebviewWindow) {
	time.AfterFunc(keysLook, func() {
		onMain(func() {
			if keysGoing == 0 {
				return
			}
			if !pressGoesOn() {
				if keysGoing--; keysAstray(window) {
					focusShownPage(window)
				}
			}
			if keysGoing > 0 {
				lookForKeys(window)
			}
		})
	})
}

// pressGoesOn says whether the mouse's left or middle button is held.
func pressGoesOn() bool {
	return w32.GetAsyncKeyState(w32.VK_LBUTTON)&0x8000 != 0 || w32.GetAsyncKeyState(w32.VK_MBUTTON)&0x8000 != 0
}

// keysAstray says whether no page has the keys: the app's window has them
// itself, as a dialog of a page's over it left them, or the row's web view
// does — the window of its browser's that has them is in the row's.
func keysAstray(window *application.WebviewWindow) bool {
	has, row := w32.GetFocus(), tabViews[tabRow]
	if has == 0 || row == nil {
		return false
	}
	in, _, _ := procIsChild.Call(uintptr(row.pane), uintptr(has))
	return in != 0 || has == hwndOf(window)
}

var procIsChild = user32.NewProc("IsChild")
