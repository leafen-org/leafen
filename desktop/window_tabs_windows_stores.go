//go:build windows

package main

import (
	"log"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The stores the tabs' pages keep what they keep in (window_tab_stores.go),
// on Windows: each a profile of WebView2's, by its name, in the one browser
// all of the app's web views share. "" is the one Wails' own web view uses.

// storesApart says what tabStoresApart does, known once the row is there,
// which is before any tab.
var storesApart atomic.Bool

// tabStoresKnown sees whether this computer's WebView2 can make a web view in
// a store of its own, and remove one: those of before 2024 can't do both.
func tabStoresKnown(webView *comObject) {
	profile := profileOf(webView)
	storesApart.Store(profile != nil)
	profile.release()
}

// tabStoresApart says whether web views' stores can be kept apart by name.
func tabStoresApart() bool { return storesApart.Load() }

// profileOf is the store a web view is in, for the caller to release, nil
// where this WebView2 can't remove one.
func profileOf(webView *comObject) *comObject {
	fuller := webView.comAs(&iidWebView13)
	if fuller == nil {
		return nil
	}
	defer fuller.release()
	profile := fuller.comPart(coreWebView2GetProfile)
	if profile == nil {
		return nil
	}
	defer profile.release()
	return profile.comAs(&iidProfile8)
}

// createController has WebView2 make a web view in a window, its pages in a
// store, which is made with the first web view in it.
func createController(environment *comObject, in w32.HWND, store string, answer uintptr) uintptr {
	if store == "" {
		return environment.call(environmentCreateController, uintptr(in), answer)
	}
	fuller := environment.comAs(&iidEnvironment10)
	if fuller == nil {
		return comNoInterface
	}
	defer fuller.release()
	options := fuller.comPart(environmentCreateControllerOptions)
	if options == nil {
		return comNoInterface
	}
	defer options.release()
	name, err := windows.UTF16PtrFromString(store)
	if err != nil {
		return comNoInterface
	}
	if failed := options.call(controllerOptionsPutProfileName, uintptr(unsafe.Pointer(name))); int32(failed) < 0 {
		return failed
	}
	return fuller.call(environmentCreateControllerWithOptions, uintptr(in), uintptr(unsafe.Pointer(options)), answer)
}

// storeGoing is what WebView2 answers of a store it was told to remove
// already (ERROR_INVALID_STATE).
const storeGoing = 0x8007139f

// removeTabStore removes a store no web view is in any more, and says whether
// it went. Only a web view in it has it to remove, so one is made, never
// seen. What is kept there goes at once, and WebView2 takes the store's folder
// away: there and then, or where something holds it still, as the app's
// browser ends or next starts.
func removeTabStore(store string, done func(removed bool)) {
	row := tabViews[tabRow]
	if row == nil || store == "" {
		done(false)
		return
	}
	environment := wailsPart(row.window, "environment", "*edge.ICoreWebView2Environment")
	if environment == nil {
		done(false)
		return
	}
	answered := func(why uintptr) {
		if uint32(why) != 0 && uint32(why) != storeGoing {
			log.Printf("tabs: a store isn't removed: 0x%08x", uint32(why))
		}
		done(uint32(why) == 0 || uint32(why) == storeGoing)
	}
	var refused uintptr
	if !hearing(&iidControllerCompletedHandler, func(failed uintptr, controller *comObject) {
		if int32(failed) < 0 || controller == nil {
			answered(failed)
			return
		}
		controller.call(comAddRef)
		emptyStore(controller, answered)
	}, func(answer uintptr) uintptr {
		refused = createController(environment, w32.HWND_MESSAGE, store, answer)
		return refused
	}) {
		answered(refused)
	}
}

// emptyStore empties the store of the web view made to remove it, removes it
// and lets go of the web view.
func emptyStore(controller *comObject, answered func(why uintptr)) {
	webView := controller.comPart(controllerGetWebView)
	var profile *comObject
	if webView != nil {
		profile = profileOf(webView)
	}
	end := func(why uintptr) {
		profile.release()
		webView.release()
		controller.call(controllerClose)
		controller.release()
		answered(why)
	}
	if profile == nil {
		end(comNoInterface)
		return
	}
	// Where it can't be emptied it is removed all the same.
	remove := func(uintptr) { end(profile.call(profileDelete)) }
	if !hearingDone(&iidClearedHandler, remove, func(answer uintptr) uintptr { return profile.call(profileClearAll, answer) }) {
		remove(0)
	}
}
