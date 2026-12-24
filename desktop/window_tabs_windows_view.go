//go:build windows

package main

import (
	"errors"
	"log"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// A tab's web view on Windows (window_tabs.go): a WebView2 of the app's own
// beside Wails', in the same environment — one browser, whose stores its tab
// is in one of (window_tabs_windows_stores.go) —, each in a window of its own
// under the app window's, which places it and puts it over the others. The
// row of tabs is one too.
//
// WebView2 makes a web view while the app goes on: what is asked of one
// before it is there waits for it (tabView.when). All of it is on the main
// thread.

// tabView is a web view the app made in the window.
type tabView struct {
	id      string
	window  *application.WebviewWindow
	opening tabOpening
	// pane is the window it is in, of the window's size it is given.
	pane                w32.HWND
	controller, webView *comObject
	// waiting is what was asked of it before it was there.
	waiting []func()
	// visible says it was last told it shows, low that it keeps as little
	// memory as it can (tell, keepLittle).
	visible, low bool
	placed       w32.RECT
	zoom         float64
	// entered counts the pages it went into, and errorPage says the last is
	// the browser's for one that didn't come.
	entered   int
	errorPage bool
	// hasPage says it has shown a page of its own place, not only those a
	// sign-in passes through.
	hasPage bool
	// painted is the ground its page painted last, nil before one did (ground).
	painted *rgb
	// covered says it is kept out of sight till its page has drawn (uncover).
	covered bool
	// firstScript is what WebView2 knows the script for its first page alone by.
	firstScript string
	// offered is the key of the tabs' its page was given first (window_tabs_windows_keys.go).
	offered tabKeyOffer
	// textMenu is what it is told of its page's own right press's menu,
	// where the page is the app's (text_menu_windows_press.go).
	textMenu *textMenuPage
	// seen says its window is in sight in the app's.
	seen bool
	// leaving says its page goes: it is out of sight, at a shown one's pace.
	leaving bool
	// wasFullScreen says the window was in full screen before its page was.
	wasFullScreen bool
	gone          bool
}

// tabViews are the window's web views made here, by their tab's id.
var tabViews = map[string]*tabView{}

// postToApp is how a page's script hands the app a text here.
const postToApp = `((post) => (text) => post(text))(window.chrome.webview.postMessage.bind(window.chrome.webview))`

// wailsPart is one of what Wails' own web view answers with or is made of,
// by its field and kind there (wailsChromiumPart).
func wailsPart(window *application.WebviewWindow, field, kind string) *comObject {
	_, part := wailsChromiumPart(window, field, kind)
	return part
}

// newTabView starts a web view in the window, hidden, on its opening's
// address.
func newTabView(window *application.WebviewWindow, opening tabOpening) error {
	environment := wailsPart(window, "environment", "*edge.ICoreWebView2Environment")
	parent := hwndOf(window)
	if environment == nil || parent == 0 {
		return errors.New("the window has no web view to share its browser with yet")
	}
	if tabViews[opening.id] != nil {
		return errors.New("the tab has its web view")
	}
	pane := newTabPane(parent)
	if pane == 0 {
		return errors.New("the window has no room for a tab's web view")
	}
	view := &tabView{id: opening.id, window: window, opening: opening, pane: pane, covered: opening.id != tabRow, zoom: 1}
	tabViews[opening.id], tabPanes[pane] = view, view
	asked := time.Now()
	started := hearing(&iidControllerCompletedHandler, func(failed uintptr, controller *comObject) {
		if int32(failed) < 0 || controller == nil {
			view.notMade(failed)
			return
		}
		controller.call(comAddRef)
		if view.gone {
			controller.call(controllerClose)
			controller.release()
			return
		}
		view.controller = controller
		log.Printf("tabs: %s's web view came in %d ms", view.id, time.Since(asked).Milliseconds())
		view.arrives()
	}, func(answer uintptr) uintptr {
		return createController(environment, pane, opening.store, answer)
	})
	if !started {
		view.end()
		return errors.New("WebView2 makes no web view for the tab")
	}
	return nil
}

// notMade lets go of a web view WebView2 couldn't make; the tab shows so, and
// opens again as the person asks.
func (view *tabView) notMade(why uintptr) {
	log.Printf("tabs: no web view for %s: 0x%08x", view.id, uint32(why))
	if view.gone {
		return
	}
	view.end()
	if view.id == tabRow {
		dressTabWindowSoon(view.window)
		return
	}
	go tabFailed(view.id)
}

// arrives dresses the web view WebView2 made and takes it to its address,
// then does what waited for it.
func (view *tabView) arrives() {
	controller := view.controller
	if fuller := controller.comAs(&iidController3); fuller != nil {
		// Places are the window's own pixels, as Wails gives its web view's.
		fuller.call(controllerPutBoundsMode, 0)
		fuller.release()
	}
	view.paintGround()
	view.webView = controller.comPart(controllerGetWebView)
	if view.webView == nil {
		view.notMade(comNoInterface)
		return
	}
	if view.id == tabRow {
		tabStoresKnown(view.webView)
	}
	view.settle()
	view.hears()
	hearKeys(controller, &view.offered)
	passFocus(controller, view.id == tabRow)
	putBounds(controller, view.inPane())
	// It comes shown, with all the memory it likes.
	if !view.visible {
		controller.call(controllerPutIsVisible, 0)
	}
	if low := view.low; low {
		view.low = false
		view.keepLittle(low)
	}
	if view.opening.empty {
		view.answersEmpty()
	}
	view.addScripts(func() { view.goTo(view.opening.address) })
	waiting := view.waiting
	view.waiting = nil
	for _, do := range waiting {
		do()
	}
}

// settle gives the web view Wails' own settings: no status bar, no keys or
// zoom of a browser's, nothing filled in or kept of forms.
func (view *tabView) settle() {
	settings := view.webView.comPart(coreWebView2GetSettings)
	if settings == nil {
		return
	}
	defer settings.release()
	settings.call(settingsPutStatusBar, 0)
	settings.call(settingsPutZoomControl, 0)
	// A server out of reach is said in the tab's place (tabFailed), not by the
	// browser's page.
	settings.call(settingsPutBuiltInErrorPage, 0)
	if view.id == tabRow {
		settings.call(settingsPutDefaultContextMenus, 0)
		// What of it the page says moves the window (app-region) is a title
		// bar's: a double press and a right press there are too.
		if fuller := settings.comAs(&iidSettings9); fuller != nil {
			fuller.call(settingsPutNonClientRegions, 1)
			fuller.release()
		}
	}
	if fuller := settings.comAs(&iidSettings6); fuller != nil {
		fuller.call(settingsPutBrowserKeys, 0)
		fuller.call(settingsPutPasswordAutosave, 0)
		fuller.call(settingsPutGeneralAutofill, 0)
		fuller.call(settingsPutSwipe, 0)
		fuller.release()
	}
}

// addScripts adds what runs as each of the web view's pages starts, before
// the page's own, then goes on once WebView2 has them all.
func (view *tabView) addScripts(then func()) {
	scripts := []string{}
	if view.opening.own {
		scripts = append(scripts, ownPageRuntime(postToApp))
	}
	if view.id != tabRow {
		scripts = append(scripts, tabWatchScript(postToApp), tabDrawnScript(postToApp))
	}
	scripts = append(scripts, tabKeysScript(postToApp), tabLeavesScript)
	if view.opening.first != "" {
		scripts = append(scripts, view.opening.first)
	}
	left := len(scripts)
	for at, script := range scripts {
		first := view.opening.first != "" && at == len(scripts)-1
		text, err := windows.UTF16PtrFromString(script)
		added := err == nil && hearing(&iidAddScriptHandler, func(_ uintptr, id *comObject) {
			if first && id != nil {
				view.firstScript = windows.UTF16PtrToString((*uint16)(unsafe.Pointer(id)))
			}
			if left--; left == 0 && !view.gone {
				then()
			}
		}, func(answer uintptr) uintptr {
			return view.webView.call(coreWebView2AddScriptToExecuteOnDocumentCreated, uintptr(unsafe.Pointer(text)), answer)
		})
		if !added {
			if left--; left == 0 {
				then()
			}
		}
	}
}

// firstPageOver takes the script for the web view's first page alone away.
func (view *tabView) firstPageOver() {
	if view.firstScript == "" {
		return
	}
	if id, err := windows.UTF16PtrFromString(view.firstScript); err == nil {
		view.webView.call(coreWebView2RemoveScriptOnDocumentCreated, uintptr(unsafe.Pointer(id)))
	}
	view.firstScript = ""
}

// address is where the web view's page is.
func (view *tabView) address() string {
	if view.webView == nil {
		return ""
	}
	address, _ := argsAddress(view.webView, coreWebView2GetSource)
	return address
}

// when does something with the web view, once it is there.
func (view *tabView) when(do func()) {
	if view.gone {
		return
	}
	if view.webView == nil {
		view.waiting = append(view.waiting, do)
		return
	}
	do()
}

func (view *tabView) goTo(address string) {
	if text, err := windows.UTF16PtrFromString(address); err == nil {
		view.webView.call(coreWebView2Navigate, uintptr(unsafe.Pointer(text)))
	}
}

func (view *tabView) run(script string) {
	if text, err := windows.UTF16PtrFromString(script); err == nil {
		view.webView.call(coreWebView2ExecuteScript, uintptr(unsafe.Pointer(text)), 0)
	}
}

// place puts the web view's window at a place in the app window's client,
// and the web view over all of it.
func (view *tabView) place(rect w32.RECT) {
	if view.placed == rect {
		return
	}
	view.placed = rect
	width, height := max(0, rect.Right-rect.Left), max(0, rect.Bottom-rect.Top)
	w32.SetWindowPos(view.pane, 0, int(rect.Left), int(rect.Top), int(width), int(height), w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
	if view.controller != nil {
		putBounds(view.controller, view.inPane())
	}
}

// show puts the web view's window over the others, or out of sight.
func (view *tabView) show(seen bool) {
	if view.seen == seen {
		return
	}
	view.seen = seen
	if seen {
		w32.SetWindowPos(view.pane, w32.HWND_TOP, 0, 0, 0, 0, w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOACTIVATE|w32.SWP_SHOWWINDOW)
	} else {
		w32.ShowWindow(view.pane, w32.SW_HIDE)
	}
}

// tell tells the web view whether it shows — its page goes on out of sight,
// slowed as a browser's tab behind is — and says whether that changed. Only
// a change is told: each such call waits on its browser.
func (view *tabView) tell(visible bool) bool {
	if view.visible == visible {
		return false
	}
	view.visible = visible
	if view.controller != nil {
		if !visible {
			view.run(composingEnds)
		}
		view.controller.call(controllerPutIsVisible, comBool(visible))
	}
	return true
}

// keepLittle has the web view keep as little memory as it can, or all it
// likes: what it keeps to be quick goes, and what it needs comes back as it
// is used.
func (view *tabView) keepLittle(low bool) {
	if view.low == low {
		return
	}
	view.low = low
	if view.webView == nil {
		return
	}
	if fuller := view.webView.comAs(&iidWebView19); fuller != nil {
		target := uintptr(memoryTargetNormal)
		if low {
			target = memoryTargetLow
		}
		fuller.call(coreWebView2PutMemoryTarget, target)
		fuller.release()
	}
}

func comBool(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

// reload has the page write down what it holds and load itself again; one
// too busy to by pageLeaveWait is loaded again by the app.
func (view *tabView) reload() {
	entered := view.entered
	view.when(func() { view.run(reloadPageScript) })
	time.AfterFunc(pageLeaveWait, func() {
		onMain(func() {
			if !view.gone && view.webView != nil && view.entered == entered {
				view.webView.call(coreWebView2Reload)
			}
		})
	})
}

// focus gives the web view the keys.
func (view *tabView) focus() {
	view.when(func() {
		if view.visible && (view == shownTabView() || view.id == tabRow) {
			rowByKeys = view.id == tabRow
			view.controller.call(controllerMoveFocus, moveFocusProgrammatic)
		}
	})
}

// tabViewsMoved tells the web views shown their window moved, which places
// what their pages drop down past them.
func tabViewsMoved() {
	for _, view := range tabViews {
		if view.seen && view.controller != nil {
			view.controller.call(controllerNotifyMoved)
		}
	}
}

// end lets go of the web view and its window.
func (view *tabView) end() {
	if view.gone {
		return
	}
	view.gone = true
	view.waiting = nil
	delete(tabViews, view.id)
	if view.controller != nil {
		view.controller.call(controllerClose)
		view.webView.release()
		view.controller.release()
		view.webView, view.controller = nil, nil
	}
	delete(tabPanes, view.pane)
	w32.DestroyWindow(view.pane)
}
