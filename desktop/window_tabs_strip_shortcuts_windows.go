//go:build windows

package main

import (
	"strings"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// On Windows the app's own keys never reach the strip's page: Wails takes
// them before it (tabKeyBindings, its AcceleratorKeyPressed) and they stop
// there (answerAppKeys), so any shortcut the strip passes on is a page's or
// an app menu item's whose key the page answers itself (app_menu_windows.go)
// — or one of the app's that Wails read without its modifier, let go before
// a busy window thread read it, which the menu's item answers here once.

// stripShortcut does what a shortcut pressed on the strip does: the app
// menu's item for it, where it answers in place; else the page takes the
// keys and the key is pressed again there, as the person pressed it, for the
// page to answer its own way (its undo, its paste, its search).
func (t *windowTabs) stripShortcut(frame *tabFrame, press stripKeyPress) {
	tab := frame.active
	if tab == nil || tab.window == nil || press.KeyCode <= 0 || press.KeyCode > 0xfe {
		return
	}
	if entry := menuEntryForKey(appMenuEntries(frame, currentWords()), press); entry != nil {
		entry.do()
		return
	}
	focusTabView(frame, tab)
	pressAgain(press)
}

// menuEntryForKey is the app menu's item with the key, if one answers in place.
func menuEntryForKey(entries []menuEntry, press stripKeyPress) *menuEntry {
	for index := range entries {
		entry := &entries[index]
		if found := menuEntryForKey(entry.sub, press); found != nil {
			return found
		}
		if entry.keys != "" && !entry.presses && entry.do != nil && sameKeys(entry.keys, press) {
			return entry
		}
	}
	return nil
}

// sameKeys says whether a menu item's keys, as it shows them ("Ctrl+Alt+L",
// "Ctrl+Plus"), are the key pressed. "Plus" is the = key, with Shift or not.
func sameKeys(keys string, press stripKeyPress) bool {
	parts := strings.Split(strings.ToLower(keys), "+")
	key := parts[len(parts)-1]
	held := map[string]bool{}
	for _, part := range parts[:len(parts)-1] {
		held[part] = true
	}
	shift := press.Shift
	if key == "plus" {
		key, shift = "=", held["shift"]
	}
	return key == codeKey(press.Code) && held["ctrl"] == press.Ctrl && held["alt"] == press.Alt &&
		held["shift"] == shift && held["win"] == press.Meta
}

// codeKey names a key by its place on the keyboard as the menu writes it.
func codeKey(code string) string {
	if name, ok := strings.CutPrefix(code, "Key"); ok && len(name) == 1 {
		return strings.ToLower(name)
	}
	if name, ok := strings.CutPrefix(code, "Digit"); ok && len(name) == 1 {
		return name
	}
	switch code {
	case "Backslash":
		return "\\"
	case "BracketLeft":
		return "["
	case "BracketRight":
		return "]"
	case "Minus":
		return "-"
	case "Equal":
		return "="
	case "Tab":
		return "tab"
	}
	return strings.ToLower(code)
}

// pressAgain presses the key where the keys are now, with the modifiers it
// was pressed with: those the person still holds are left as they are, so
// the next key pressed with them is still theirs; any let go meanwhile are
// pressed and let go around it. A key reaches the page by its place on the
// keyboard too (its scan code), which the page reads it by.
func pressAgain(press stripKeyPress) {
	var inputs []keyboardInput
	var added []uint16
	for _, held := range []struct {
		on  bool
		key uint16
	}{{press.Ctrl, w32.VK_CONTROL}, {press.Shift, w32.VK_SHIFT}, {press.Alt, w32.VK_MENU}, {press.Meta, w32.VK_LWIN}} {
		if held.on && w32.GetAsyncKeyState(int(held.key))&0x8000 == 0 && !(held.key == w32.VK_LWIN && w32.GetAsyncKeyState(w32.VK_RWIN)&0x8000 != 0) {
			inputs = append(inputs, keyInput(held.key, false))
			added = append(added, held.key)
		}
	}
	key := uint16(press.KeyCode)
	inputs = append(inputs, keyInput(key, false), keyInput(key, true))
	for index := len(added) - 1; index >= 0; index-- {
		inputs = append(inputs, keyInput(added[index], true))
	}
	procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

// keyInput is a key's press or release as a keyboard sends it: its virtual
// key, its scan code and, for the keys beside the letters' block (arrows,
// Home, End, the page keys, Insert, Delete, Windows' keys), the extended mark.
func keyInput(key uint16, up bool) keyboardInput {
	input := keyboardInput{kind: 1, key: key, scan: uint16(w32.MapVirtualKey(uint(key), 0))}
	if (key >= 0x21 && key <= 0x28) || key == 0x2d || key == 0x2e || key == w32.VK_LWIN || key == w32.VK_RWIN {
		input.flags |= w32.KEYEVENTF_EXTENDEDKEY
	}
	if up {
		input.flags |= w32.KEYEVENTF_KEYUP
	}
	return input
}

// stripMenuKeys: Windows has no menu bar to leave keys to.
func stripMenuKeys() []string { return nil }
