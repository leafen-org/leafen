//go:build windows

package main

import "golang.org/x/sys/windows"

// What a page in the app's windows on Windows asks to use is answered here,
// for every web view the app has — a window's own (new_window_windows.go) and
// a tab's (window_tabs_windows_hears.go) — and each frame in its pages, by
// the app's rule (page_asks.go) and the address WebView2 gives with the ask.
// WebView2 asks the person itself where the app leaves it the answer, as
// Edge does, over the window and naming the page's site: the camera and the
// microphone; and the clipboard, which the app's own page reads only on the
// person's press of its own Paste (shared-web/src/copyParts.ts readPaste),
// as the paste keys do, while another site asks first. The location is asked
// for by the app, as on a Mac and Linux (page_asks_location.go): WebView2
// would keep a no for good, with no place in the app to take it back.
//
// Wails answers a window's own web view too, before the app hears it, with
// nothing given (window.go windowsAsksLeftToApp), so an ask the app hasn't
// answered is WebView2's own question.

// Places in the COM method tables of WebView2.h.
const (
	permissionArgsGetURI        = 3
	permissionArgsGetKind       = 4
	permissionArgsGetPressed    = 5
	permissionArgsPutState      = 7
	permissionArgsGetDeferral   = 8
	deferralComplete            = 3
	permissionArgsPutHandled    = 10 // ICoreWebView2PermissionRequestedEventArgs2
	frameAddPermissionRequested = 24 // ICoreWebView2Frame3
)

// What a page asks for, as WebView2 numbers it (COREWEBVIEW2_PERMISSION_KIND).
const (
	webViewAsksMicrophone = 1
	webViewAsksCamera     = 2
	webViewAsksLocation   = 3
	webViewAsksClipboard  = 6
	// Several downloads at once (a message's files all saved) and playing
	// sound unasked, which the app's window on a Mac and Linux lets every
	// page do (window.go): the messenger's sounds and players.
	webViewAsksDownloads = 7
	webViewAsksAutoplay  = 9
	// What else a page may ask for, each of which WebView2 asks the person.
	webViewAsksNotices = 4
	webViewAsksSensors = 5
	webViewAsksFiles   = 8
	webViewAsksFonts   = 10
	webViewAsksMIDI    = 11
	webViewAsksWindows = 12
)

// WebView2's answers (COREWEBVIEW2_PERMISSION_STATE).
const (
	webViewAsksPerson = 0
	webViewGives      = 1
	webViewRefuses    = 2
)

var (
	iidPermissionRequestedHandler = windows.GUID{Data1: 0x15e1c6a3, Data2: 0xc72a, Data3: 0x4df3,
		Data4: [8]byte{0x91, 0xd7, 0xd0, 0x97, 0xfb, 0xec, 0x6b, 0xfd}}
	iidFramePermissionRequestedHandler = windows.GUID{Data1: 0x845d0edd, Data2: 0x8bd8, Data3: 0x429b,
		Data4: [8]byte{0x99, 0x15, 0x48, 0x21, 0x78, 0x9f, 0x23, 0xe9}}
	iidPermissionArgs2 = windows.GUID{Data1: 0x74d7127f, Data2: 0x9de6, Data3: 0x4200,
		Data4: [8]byte{0x87, 0x34, 0x42, 0xd6, 0xfb, 0x4f, 0xf7, 0x41}}
	iidFrame3 = windows.GUID{Data1: 0xb50d82cc, Data2: 0xcc28, Data3: 0x481d,
		Data4: [8]byte{0x96, 0x14, 0xcb, 0x04, 0x88, 0x95, 0xe6, 0xa0}}
)

// askAnswered is the app's answer to a page's ask of a kind, at an address:
// the app's own page is the app, which may use everything but what WebView2
// asks the person for as a browser does; another site goes by the app's
// rule, and the rest as a browser, which asks.
func askAnswered(kind int32, address string) int32 {
	own, asks := ownPageAddress(address), pageAskOther
	switch kind {
	case webViewAsksMicrophone, webViewAsksCamera:
		asks = pageAskCapture
	case webViewAsksClipboard:
		asks = pageAskClipboard
	case webViewAsksLocation:
		asks = pageAskLocation
	case webViewAsksDownloads, webViewAsksAutoplay:
		return webViewGives
	}
	if asks == pageAskOther {
		if own {
			return webViewGives
		}
		return webViewAsksPerson
	}
	switch pageAskAnswer(asks, address) {
	case pageAskGiven:
		return webViewGives
	case pageAskPerson:
		return webViewAsksPerson
	case pageAskPaste:
		if own {
			return webViewGives
		}
		return webViewAsksPerson
	}
	return webViewRefuses
}

// hearPageAsks has the app answer what a web view's pages ask to use, and
// what each frame in them does. A frame there already as the app begins to
// hear is not heard: none is, in the page a window starts on.
func hearPageAsks(webView *comObject) {
	letGoOfGiven(webView)
	declined := map[string]bool{}
	hearEvent(webView, coreWebView2AddPermissionRequested, &iidPermissionRequestedHandler, func(args *comObject) {
		answerPageAsk(args, webView, declined)
	})
	fuller := webView.comAs(&iidWebView4)
	if fuller == nil {
		return
	}
	defer fuller.release()
	hearEvent(fuller, coreWebView2AddFrameCreated, &iidFrameCreatedHandler, func(args *comObject) {
		if frame := args.comPart(frameCreatedArgsGetFrame); frame != nil {
			hearFrameAsks(frame)
			frame.release()
		}
	})
}

// hearFrameAsks has the app answer what a frame in a page, and the frames in
// it, ask to use, as the site the frame shows: never the app's own page,
// whatever address WebView2 names. The page's own hearing then hears none of
// it.
func hearFrameAsks(frame *comObject) {
	fuller := frame.comAs(&iidFrame3)
	if fuller == nil {
		return
	}
	defer fuller.release()
	hearEvent(fuller, frameAddPermissionRequested, &iidFramePermissionRequestedHandler, func(args *comObject) {
		answerPageAsk(args, nil, nil)
		if handled := args.comAs(&iidPermissionArgs2); handled != nil {
			handled.call(permissionArgsPutHandled, 1)
			handled.release()
		}
	})
}

// answerPageAsk gives WebView2 the app's answer to an ask: the page's a web
// view is on, or a frame's, for which webView is nil, as at no address of the
// app's own or its servers'. WebView2 names the site that asks alone; where
// that is the page's, the page's address says which page of it. declined are
// the sites the person said no to in the web view (askLocationAt).
func answerPageAsk(args, webView *comObject, declined map[string]bool) {
	inFrame, address := webView == nil, ""
	if !inFrame {
		address, _ = argsAddress(args, permissionArgsGetURI)
		if page, ok := argsAddress(webView, coreWebView2GetSource); ok && siteOf(page) != "" && siteOf(page) == siteOf(address) {
			address = page
		}
	}
	kind := args.comNumber(permissionArgsGetKind)
	answer := askAnswered(kind, address)
	if answeredByApp(kind, address) || inFrame && answer != webViewAsksPerson {
		keepNoAnswer(args)
	}
	if kind == webViewAsksLocation && answer == webViewAsksPerson {
		askLocationAt(args, address, declined)
		return
	}
	args.call(permissionArgsPutState, uintptr(answer))
}

// askLocationAt has the person asked whether the page at an address may have
// the location, WebView2 waiting for what they say. Told no, the web view's
// page isn't asked about again till the person presses what asks for it: one
// that asks by itself, over and over, has them asked once.
func askLocationAt(args *comObject, address string, declined map[string]bool) {
	site := siteOf(address)
	if declined[site] && args.comNumber(permissionArgsGetPressed) == 0 {
		args.call(permissionArgsPutState, webViewRefuses)
		return
	}
	// Held by another of its interfaces, the ask is there still as they answer.
	held := args.comAs(&iidPermissionArgs2)
	if held == nil {
		args.call(permissionArgsPutState, webViewRefuses)
		return
	}
	waits := args.comPart(permissionArgsGetDeferral)
	if waits == nil {
		held.release()
		args.call(permissionArgsPutState, webViewRefuses)
		return
	}
	askForLocation(address, func(yes bool) {
		onMain(func() {
			declined[site] = !yes
			answer := webViewRefuses
			if yes {
				answer = webViewGives
			}
			held.call(permissionArgsPutState, uintptr(answer))
			waits.call(deferralComplete)
			waits.release()
			held.release()
		})
	})
}
