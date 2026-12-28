//go:build windows || (linux && !android)

package main

// Windows' and Linux's keys for the tabs: the left Alt with a key that opens
// no menu of the editors' and writes no letter. Alt pressed with Ctrl, as the
// right Alt of many keyboards is (AltGr), is none of them, and neither is a
// digit of the number pad, which writes a character with Alt. Alt with a
// digit is the page's first: a spreadsheet renames its sheet by Alt+1. So is
// Ctrl+R, the window's own (reloadKey): a table fills its chosen cells from
// their first column by it, a spreadsheet too, and only where the page has no
// use for it does it load the page again.
var tabKeys = []tabKey{
	{does: "new", keys: []string{"Alt+B"}, pageFirst: []string{"Ctrl+T"}},
	{does: "reopen", keys: []string{"Alt+Shift+B"}, pageFirst: []string{"Ctrl+Shift+T"}},
	{does: "close", keys: []string{"Ctrl+W", "Ctrl+F4"}},
	{does: "next", keys: []string{"Alt+PageDown"}, pageFirst: []string{"Ctrl+Tab"}},
	{does: "previous", keys: []string{"Alt+PageUp"}, pageFirst: []string{"Ctrl+Shift+Tab"}},
	{does: "1", pageFirst: []string{"Alt+1"}},
	{does: "2", pageFirst: []string{"Alt+2"}},
	{does: "3", pageFirst: []string{"Alt+3"}},
	{does: "4", pageFirst: []string{"Alt+4"}},
	{does: "5", pageFirst: []string{"Alt+5"}},
	{does: "6", pageFirst: []string{"Alt+6"}},
	{does: "7", pageFirst: []string{"Alt+7"}},
	{does: "8", pageFirst: []string{"Alt+8"}},
	{does: "9", pageFirst: []string{"Alt+9"}},
	{does: reloadKey, pageFirst: []string{"Ctrl+R"}},
}

// reloadKey is what the one key of the table that isn't the tabs' does: it
// loads the page shown again.
const reloadKey = "reload"

// keyOfTableDoes does what a key of the table does, for the tabs or for the
// page shown.
func keyOfTableDoes(does string) {
	if does != reloadKey {
		tabKeyPressed(does)
		return
	}
	onMain(func() {
		if window := links.appWindow(); window != nil {
			reloadByKey(window)
		}
	})
}

// tabKeyWords are the keys as the tabs' menu names them.
var tabKeyWords = TabKeyWords{Close: "Ctrl+W", Reopen: "Alt+Shift+B"}
