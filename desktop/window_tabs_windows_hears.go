//go:build windows

package main

import (
	"log"
	"net/url"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What a tab's web view tells the app on Windows, handed on to what every
// system's tabs hear by (window_tab_hears.go, window_tab_goes.go).

// hears has the app follow what the web view's page does.
func (view *tabView) hears() {
	web := view.webView
	hearEvent(web, coreWebView2AddNavigationStarting, &iidNavigationStartingHandler, func(args *comObject) {
		address, ok := argsAddress(args, navigationArgsGetURI)
		if !ok {
			return
		}
		pressed, redirected := args.comNumber(navigationArgsGetIsUserInitiated) != 0, args.comNumber(navigationArgsGetIsRedirected) != 0
		// It doesn't say whether a script goes there or the person goes back; what an app asks for is a new window here (platform-web/src/pressedTab.ts).
		if !tabGoes(view.id, address, pressed, false, redirected, false) {
			args.call(navigationArgsPutCancel, 1)
		}
	})
	hearEvent(web, coreWebView2AddContentLoading, &iidContentLoadingHandler, func(args *comObject) {
		view.entered++
		view.errorPage = args.comNumber(contentLoadingArgsGetErrorPage) != 0
		if at, err := url.Parse(view.address()); err == nil && !passesThroughTab(at.Path) {
			view.hasPage = true
		}
		view.firstPageOver()
		view.uncoverSoon()
	})
	hearEvent(web, coreWebView2AddSourceChanged, &iidSourceChangedHandler, func(*comObject) {
		if address := view.address(); address != "" {
			tabWent(view.id, address)
		}
	})
	hearEvent(web, coreWebView2AddNavigationCompleted, &iidNavigationCompletedHandler, view.navigated)
	hearEvent(web, coreWebView2AddNewWindowRequested, &iidNewWindowRequestHandler, func(args *comObject) {
		pressed := args.comNumber(newWindowArgsGetIsUserInitiated) != 0
		if address, ok := argsAddress(args, newWindowArgsGetURI); ok && tabAsksWindow(view.id, address, pressed) {
			args.call(newWindowArgsPutHandled, 1)
		}
	})
	hearEvent(web, coreWebView2AddProcessFailed, &iidProcessFailedHandler, func(args *comObject) {
		if kind := args.comNumber(processFailedArgsGetKind); kind == processBrowserExited || kind == processRendererExited {
			log.Printf("tabs: %s's page's process ended (%d)", view.id, kind)
			go tabDied(view.id)
		}
	})
	hearEvent(web, coreWebView2AddWebMessageReceived, &iidWebMessageHandler, view.said)
	view.hearsFrames()
	hearEvent(web, coreWebView2AddFullScreenChanged, &iidFullScreenHandler, func(*comObject) {
		view.fullScreen(web.comNumber(coreWebView2GetFullScreen) != 0)
	})
	// What its pages and the frames in them ask to use, the app answers by
	// their address (page_asks_windows.go).
	hearPageAsks(web)
	if view.opening.own {
		view.servesOwnPages()
		if view.id != tabRow {
			view.textMenu = textMenusOf(web, true)
		}
	}
}

// hearsFrames hears the pages inside the page say they let a key of the
// tabs' by — an installed app's screens are in one —, and nothing else; a
// file saved; and the ground its page is on.
func (view *tabView) hearsFrames() {
	fuller := view.webView.comAs(&iidWebView4)
	if fuller == nil {
		return
	}
	defer fuller.release()
	if view.id != tabRow {
		view.hearsGround(fuller)
	}
	// A link to a file opened as a tab saves it, and has no page to show.
	hearEvent(fuller, coreWebView2AddDownloadStarting, &iidDownloadStartingHandler, func(*comObject) {
		if !view.hasPage {
			go tabOnlySaved(view.id)
			return
		}
		view.keysBackFromDownloads(downloadsLooks)
	})
	hearEvent(fuller, coreWebView2AddFrameCreated, &iidFrameCreatedHandler, func(args *comObject) {
		frame := args.comPart(frameCreatedArgsGetFrame)
		if frame == nil {
			return
		}
		defer frame.release()
		if fuller := frame.comAs(&iidFrame2); fuller != nil {
			hearEvent(fuller, frameAddWebMessageReceived, &iidFrameMessageHandler, func(args *comObject) {
				tookKeyLetBy(&view.offered, comWords(args, webMessageArgsGetText))
			})
			fuller.release()
		}
	})
}

// servesOwnPages has the app answer the web view's requests at the app's own
// address, as it answers the window's own page's: by Wails' own answer,
// which gives each request to the app's one handler (main.go), past the
// guard on what reaches the app (app_runtime_guard.go). A server's page is
// given none of it.
func (view *tabView) servesOwnPages() {
	answer := wailsPart(view.window, "webResourceRequested", "*edge.iCoreWebView2WebResourceRequestedEventHandler")
	filter, err := windows.UTF16PtrFromString(ownPageOrigin + "/*")
	if answer == nil || err != nil {
		return
	}
	var token int64
	view.webView.call(coreWebView2AddWebResourceRequested, uintptr(unsafe.Pointer(answer)), uintptr(unsafe.Pointer(&token)))
	view.webView.call(coreWebView2AddWebResourceRequestedFilter, uintptr(unsafe.Pointer(filter)), webResourcesAll)
}

// said takes a text a page's script handed the app. WebView2 has no world of
// the app's own for a script, so the page could say something else: of its
// own tab alone, and to no one but the row. One of the app's own pages'
// calls to its runtime go to Wails, as the window's own page's do.
func (view *tabView) said(args *comObject) {
	text := comWords(args, webMessageArgsGetText)
	source, _ := argsAddress(args, webMessageArgsGetSource)
	switch {
	case tookKeyLetBy(&view.offered, text), view.tookDrawn(text):
	case strings.HasPrefix(text, "wails:"):
		if !view.opening.own || !ownPageMessage(source) {
			return
		}
		if answer := wailsPart(view.window, "webMessageReceived", "*edge.iCoreWebView2WebMessageReceivedEventHandler"); answer != nil {
			answer.call(comInvoke, uintptr(unsafe.Pointer(view.webView)), uintptr(unsafe.Pointer(args)))
		}
	default:
		tabHeard(view.id, text)
	}
}

// comInvoke is the one method of a hearing past IUnknown's.
const comInvoke = 3

// navigated hears a page come whole, or not at all: its server out of
// reach, the web view gone into the browser's page for that. One the app
// stopped, or another took the place of, a file's download, an answer with
// no page: the web view went into none and stays where it was.
func (view *tabView) navigated(args *comObject) {
	if args.comNumber(navigationDoneArgsGetSuccess) != 0 {
		tabLoaded(view.id, view.address())
	} else if view.errorPage {
		go tabFailed(view.id)
	}
}

// fullScreen follows the page taking the screen whole — a video, a slide
// show — and letting go of it: the window goes with it, unless it was in
// full screen itself already.
func (view *tabView) fullScreen(on bool) {
	if view.id != tabShown {
		return
	}
	if on {
		if view.wasFullScreen = view.window.IsFullscreen(); !view.wasFullScreen {
			view.window.Fullscreen()
		}
	} else if !view.wasFullScreen {
		view.window.UnFullscreen()
	}
}
