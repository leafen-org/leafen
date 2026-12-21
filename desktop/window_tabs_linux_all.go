//go:build linux && !android

package main

/*
void leafenShowAllTabs(void *window, void *made, double end, double foot);
void leafenHideAllTabs(void *made);
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// showAllTabsWindow shows the window of every tab under the row's button,
// whose end and foot these are in the app's window, with the keys: its page
// in a popover there (window_tabs_linux_all.c).
func showAllTabsWindow(window, made *application.WebviewWindow, end, foot float64) {
	if native, its := window.NativeWindow(), made.NativeWindow(); native != nil && its != nil {
		C.leafenShowAllTabs(native, its, C.double(end), C.double(foot))
	}
}

// hideAllTabsWindow takes it out of sight.
func hideAllTabsWindow(made *application.WebviewWindow) {
	if its := made.NativeWindow(); its != nil {
		C.leafenHideAllTabs(its)
	}
}

// leafenAllTabsClosed hears that GTK closed it: a press outside it, Escape.
//
//export leafenAllTabsClosed
func leafenAllTabsClosed() { onMain(hideAllTabs) }
