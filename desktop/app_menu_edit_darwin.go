//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

void leafenEditItemsPressKeys(void *window);
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// 편집 › 실행 취소, 다시 실행 and 모두 선택 are ⌘Z, ⇧⌘Z and ⌘A: each presses its
// key in the web view in front, which gives it to whatever has the focus
// there, as it does the key pressed by hand (app_menu_edit_darwin.m) — a
// page's text, a database's cell, a message being written, a document in its
// editor's own frame, a field of an app's screen, whoever's page that is. So
// each steps back its own way, and nothing in a page answers for the menu. An
// app's frame is given the key alone, which it has when the person presses it.
//
// What the page leaves — a plain field, which takes no key — WebKit gives back
// to the menu bar, and the item then does the web view's own undo:, redo: or
// selectAll:. Those alone knew nothing of an editor's steps: a split line
// stayed split, a document's change stayed as it was, and Select All chose the
// whole page's text at once. In a window with no page in front — a save
// panel's name — it is AppKit's command for what has the focus.

// addEditItems adds the three to 편집, in its order: undo and redo, and what
// comes between them and Select All.
func addEditItems(edit *application.Menu, words shellWords, between func()) {
	edit.Add(words.say("menu.edit.undo")).SetAccelerator("CmdOrCtrl+Z")
	edit.Add(words.say("menu.edit.redo")).SetAccelerator("CmdOrCtrl+Shift+Z")
	edit.AddSeparator()
	between()
	edit.Add(words.say("menu.edit.selectAll")).SetAccelerator("CmdOrCtrl+A")
}

// editItemsPressKeys has the items of the menu bar put in place just now press
// their keys, for the app's window; on the main thread.
func editItemsPressKeys(window *application.WebviewWindow) {
	if window == nil {
		return
	}
	onceMade(window, func() { C.leafenEditItemsPressKeys(window.NativeWindow()) })
}
