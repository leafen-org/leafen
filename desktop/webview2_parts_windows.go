//go:build windows

package main

import "golang.org/x/sys/windows"

// What the app calls of WebView2 for the web views it makes itself
// (window_tabs_windows_view.go): the places of the methods in the COM method
// tables of WebView2.h, the interfaces that have them, and those WebView2
// tells the app by (webview2_hears_windows.go).

const (
	comAddRef                                 = 1
	environmentCreateController               = 3
	environmentCreateWebResourceResponse      = 4
	environmentCreateControllerOptions        = 20 // ICoreWebView2Environment10
	environmentCreateControllerWithOptions    = 21 // ICoreWebView2Environment10
	controllerOptionsPutProfileName           = 4
	controllerNotifyMoved                     = 23
	controllerClose                           = 24
	controllerGetWebView                      = 25
	controllerPutBackground                   = 27 // ICoreWebView2Controller2
	controllerPutBoundsMode                   = 35 // ICoreWebView2Controller3
	coreWebView2GetSettings                   = 3
	coreWebView2Navigate                      = 5
	coreWebView2AddSourceChanged              = 11
	coreWebView2AddNavigationCompleted        = 15
	coreWebView2AddPermissionRequested        = 23
	coreWebView2AddProcessFailed              = 25
	coreWebView2RemoveScriptOnDocumentCreated = 28
	coreWebView2Reload                        = 31
	coreWebView2AddWebMessageReceived         = 34
	coreWebView2OpenDevTools                  = 51
	coreWebView2AddFullScreenChanged          = 52
	coreWebView2GetFullScreen                 = 54
	coreWebView2AddWebResourceRequested       = 55
	coreWebView2AddWebResourceRequestedFilter = 57
	coreWebView2AddDOMContentLoaded           = 64 // ICoreWebView2_2
	coreWebView2AddFrameCreated               = 73 // ICoreWebView2_4
	coreWebView2AddDownloadStarting           = 75 // ICoreWebView2_4
	newWindowArgsGetIsUserInitiated           = 8
	frameAddWebMessageReceived                = 22 // ICoreWebView2Frame2
	frameCreatedArgsGetFrame                  = 3
	coreWebView2GetProfile                    = 105 // ICoreWebView2_13
	coreWebView2PutMemoryTarget               = 120 // ICoreWebView2_19
	profileClearAll                           = 12  // ICoreWebView2Profile2
	profileDelete                             = 24  // ICoreWebView2Profile8
	settingsPutStatusBar                      = 10
	settingsPutDefaultContextMenus            = 14
	settingsPutZoomControl                    = 18
	settingsPutBuiltInErrorPage               = 20
	settingsPutBrowserKeys                    = 24 // ICoreWebView2Settings3
	settingsPutPasswordAutosave               = 26 // ICoreWebView2Settings4
	settingsPutGeneralAutofill                = 28 // ICoreWebView2Settings4
	settingsPutSwipe                          = 32 // ICoreWebView2Settings6
	settingsPutNonClientRegions               = 38 // ICoreWebView2Settings9
	webMessageArgsGetText                     = 5
	navigationDoneArgsGetSuccess              = 3
	processFailedArgsGetKind                  = 3
	contentLoadingArgsGetErrorPage            = 3
	webResourceArgsPutResponse                = 5

	webResourcesAll       = 0
	memoryTargetNormal    = 0
	memoryTargetLow       = 1
	processBrowserExited  = 0
	processRendererExited = 1
)

var (
	iidControllerCompletedHandler = windows.GUID{Data1: 0x6c4819f3, Data2: 0xc9b7, Data3: 0x4260,
		Data4: [8]byte{0x81, 0x27, 0xc9, 0xf5, 0xbd, 0xe7, 0xf6, 0x8c}}
	iidSourceChangedHandler = windows.GUID{Data1: 0x3c067f9f, Data2: 0x5388, Data3: 0x4772,
		Data4: [8]byte{0x8b, 0x48, 0x79, 0xf7, 0xef, 0x1a, 0xb3, 0x7c}}
	iidNavigationCompletedHandler = windows.GUID{Data1: 0xd33a35bf, Data2: 0x1c49, Data3: 0x4f98,
		Data4: [8]byte{0x93, 0xab, 0x00, 0x6e, 0x05, 0x33, 0xfe, 0x1c}}
	iidProcessFailedHandler = windows.GUID{Data1: 0x79e0aea4, Data2: 0x990b, Data3: 0x42d9,
		Data4: [8]byte{0xaa, 0x1d, 0x0f, 0xcc, 0x2e, 0x5b, 0xc7, 0xf1}}
	iidWebMessageHandler = windows.GUID{Data1: 0x57213f19, Data2: 0x00e6, Data3: 0x49fa,
		Data4: [8]byte{0x8e, 0x07, 0x89, 0x8e, 0xa0, 0x1e, 0xcb, 0xd2}}
	iidWebResourceRequestedHandler = windows.GUID{Data1: 0xab00b74c, Data2: 0x15f1, Data3: 0x4646,
		Data4: [8]byte{0x80, 0xe8, 0xe7, 0x63, 0x41, 0xd2, 0x5d, 0x71}}
	iidFullScreenHandler = windows.GUID{Data1: 0xe45d98b1, Data2: 0xafef, Data3: 0x45be,
		Data4: [8]byte{0x8b, 0xaf, 0x6c, 0x77, 0x28, 0x86, 0x7f, 0x73}}
	iidAddScriptHandler = windows.GUID{Data1: 0xb99369f3, Data2: 0x9b11, Data3: 0x47b5,
		Data4: [8]byte{0xbc, 0x6f, 0x8e, 0x78, 0x95, 0xfc, 0xea, 0x17}}
	iidController2 = windows.GUID{Data1: 0xc979903e, Data2: 0xd4ca, Data3: 0x4228,
		Data4: [8]byte{0x92, 0xeb, 0x47, 0xee, 0x3f, 0xa9, 0x6e, 0xab}}
	iidController3 = windows.GUID{Data1: 0xf9614724, Data2: 0x5d2b, Data3: 0x41dc,
		Data4: [8]byte{0xae, 0xf7, 0x73, 0xd6, 0x2b, 0x51, 0x54, 0x3b}}
	iidSettings6 = windows.GUID{Data1: 0x11cb3acd, Data2: 0x9bc8, Data3: 0x43b8,
		Data4: [8]byte{0x83, 0xbf, 0xf4, 0x07, 0x53, 0x71, 0x4f, 0x87}}
	iidSettings9 = windows.GUID{Data1: 0x0528a73b, Data2: 0xe92d, Data3: 0x49f4,
		Data4: [8]byte{0x92, 0x7a, 0xe5, 0x47, 0xdd, 0xda, 0xa3, 0x7d}}
	iidWebView4 = windows.GUID{Data1: 0x20d02d59, Data2: 0x6df2, Data3: 0x42dc,
		Data4: [8]byte{0xbd, 0x06, 0xf9, 0x8a, 0x69, 0x4b, 0x13, 0x02}}
	iidDownloadStartingHandler = windows.GUID{Data1: 0xefedc989, Data2: 0xc396, Data3: 0x41ca,
		Data4: [8]byte{0x83, 0xf7, 0x07, 0xf8, 0x45, 0xa5, 0x57, 0x24}}
	iidDOMContentLoadedHandler = windows.GUID{Data1: 0x4bac7e9c, Data2: 0x199e, Data3: 0x49ed,
		Data4: [8]byte{0x87, 0xed, 0x24, 0x93, 0x03, 0xac, 0xf0, 0x19}}
	iidFrameCreatedHandler = windows.GUID{Data1: 0x38059770, Data2: 0x9baa, Data3: 0x11eb,
		Data4: [8]byte{0xa8, 0xb3, 0x02, 0x42, 0xac, 0x13, 0x00, 0x03}}
	iidFrame2 = windows.GUID{Data1: 0x7a6a5834, Data2: 0xd185, Data3: 0x4dbf,
		Data4: [8]byte{0xb6, 0x3f, 0x4a, 0x9b, 0xc4, 0x31, 0x07, 0xd4}}
	iidFrameMessageHandler = windows.GUID{Data1: 0xe371e005, Data2: 0x6d1d, Data3: 0x4517,
		Data4: [8]byte{0x93, 0x4b, 0xa8, 0xf1, 0x62, 0x9c, 0x62, 0xa5}}
	iidMoveFocusRequestedHandler = windows.GUID{Data1: 0x69035451, Data2: 0x6dc7, Data3: 0x4cb8,
		Data4: [8]byte{0x9b, 0xce, 0xb2, 0xbd, 0x70, 0xad, 0x28, 0x9f}}
	iidEnvironment10 = windows.GUID{Data1: 0xee0eb9df, Data2: 0x6f12, Data3: 0x46ce,
		Data4: [8]byte{0xb5, 0x3f, 0x3f, 0x47, 0xb9, 0xc9, 0x28, 0xe0}}
	iidWebView13 = windows.GUID{Data1: 0xf75f09a8, Data2: 0x667e, Data3: 0x4983,
		Data4: [8]byte{0x88, 0xd6, 0xc8, 0x77, 0x3f, 0x31, 0x5e, 0x84}}
	iidProfile8 = windows.GUID{Data1: 0xfbf70c2f, Data2: 0xeb1f, Data3: 0x4383,
		Data4: [8]byte{0x85, 0xa0, 0x16, 0x3e, 0x92, 0x04, 0x40, 0x11}}
	iidClearedHandler = windows.GUID{Data1: 0xe9710a06, Data2: 0x1d1d, Data3: 0x49b2,
		Data4: [8]byte{0x82, 0x34, 0x22, 0x6f, 0x35, 0x84, 0x6a, 0xe5}}
	iidWebView19 = windows.GUID{Data1: 0x6921f954, Data2: 0x79b0, Data3: 0x437f,
		Data4: [8]byte{0xa9, 0x97, 0xc8, 0x58, 0x11, 0x89, 0x7c, 0x68}}
)
