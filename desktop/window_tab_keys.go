//go:build (darwin && !ios) || windows || (linux && !android)

package main

// The tabs' keys are in one table a system (tabKeys in
// window_tab_keys_<system>.go), which what hears the window's keys reads and
// the tabs' menu names. A key of `keys` is the tabs' before the page hears
// it, chosen to be none of the pages', the services' or the editors'; one of
// `pageFirst` is the tabs' only where the page let it by.

// tabKey is what a key of the tabs' does, as tabKeyEvent names it, and the
// keys for it, written as Wails' accelerators are.
type tabKey struct {
	does      string
	keys      []string
	pageFirst []string
}

// TabKeyWords are the keys the tabs' menu names beside its lines, as the
// system writes them; "" for a line with none.
type TabKeyWords struct {
	Close  string `json:"close"`
	Reopen string `json:"reopen"`
}
