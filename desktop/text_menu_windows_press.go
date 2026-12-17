//go:build windows

package main

import (
	"context"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// A right press in a Windows app's page that draws its own menu, as the
// window's web view asks for its own menu (ContextMenuRequested): the page
// says as it loads that it draws the menu (Draws), and from then until the
// window's next page the web view's menu for a press in it never shows —
// the app takes the web view's request instead and keeps whether the web
// view found the word pressed misspelt: the verdict of the checker that
// draws the red underline, in the languages it checks it in, which the
// page's menu goes by (Spelling), so the two never disagree on a word.
// The request's lines carry no words for its corrections (WebView2 leaves
// their labels empty), so those come from Windows' own spell checker,
// which is the web view's checker for every language Windows checks. A frame
// inside the page keeps the web view's own menu.

// Places in the COM method tables of WebView2.h.
const (
	coreWebView2AddContextMenuRequested = 100 // ICoreWebView2_11
	contextMenuArgsGetMenuItems         = 3
	contextMenuArgsGetTarget            = 4
	contextMenuArgsPutHandled           = 8
	contextMenuTargetGetIsMainFrame     = 5
	contextMenuTargetGetPageURI         = 6
	contextMenuTargetGetFrameURI        = 7
	menuItemsGetCount                   = 3
	menuItemsGetValueAtIndex            = 4
	menuItemGetName                     = 3
	comQueryInterface                   = 0
)

var (
	iidCoreWebView2_11 = windows.GUID{Data1: 0x0be78e56, Data2: 0xc193, Data3: 0x4051,
		Data4: [8]byte{0xb9, 0x43, 0x23, 0xb4, 0x60, 0xc0, 0x8b, 0xdb}}
	iidContextMenuRequestedHandler = windows.GUID{Data1: 0x04d3fe1d, Data2: 0xab87, Data3: 0x42fb,
		Data4: [8]byte{0xa8, 0x98, 0xda, 0x24, 0x1d, 0x35, 0xb6, 0x3c}}
)

// spellingLine is the name the web view gives a misspelt word's
// corrections in its menu: its menu for a word it found misspelt has them.
const spellingLine = "spellcheck"

// How long the page's ask for its press's spelling waits for the web view's
// request, which comes as the press ends, before the ask.
const textMenuPressWait = 400 * time.Millisecond

// textMenuWindow is a window whose pages may draw their own menu: whether
// the one in it now does, and what the web view said of its latest press.
// WebView2 holds its answers as long as the window, and so does
// textMenuWindows. Kept on the main thread.
type textMenuWindow struct {
	requested, loading textMenuAnswer
	// The holder of the WebView2 it answers, Wails' own (webView2Of).
	holder  unsafe.Pointer
	draws   bool
	press   *textMenuPress
	pressed chan struct{}
}

// textMenuAnswer is an answer to the window's WebView2, a COM object whose
// first word is its methods: an ICoreWebView2ContextMenuRequestedEventHandler
// or an ICoreWebView2ContentLoadingEventHandler, as its iid says.
type textMenuAnswer struct {
	methods *[4]uintptr
	iid     *windows.GUID
	owner   *textMenuWindow
}

// textMenuPress is what the web view said of a press: whether the word at it
// is misspelt; taken once the page's menu has asked.
type textMenuPress struct {
	misspelt, taken bool
	at              time.Time
}

// A press the page's menu didn't ask of by then was one it opened no menu
// for, or none with a word: a later ask is another press's.
const textMenuPressKept = 2 * time.Second

var (
	textMenuWindows              = map[*application.WebviewWindow]*textMenuWindow{}
	contextMenuAnswerMethods     [4]uintptr
	textMenuLoadingAnswerMethods [4]uintptr
)

func init() {
	queryInterface := systemCallback(func(answer *textMenuAnswer, iid *windows.GUID, object *unsafe.Pointer) uintptr {
		if *iid != iidUnknown && *iid != *answer.iid {
			*object = nil
			return comNoInterface
		}
		*object = unsafe.Pointer(answer)
		return 0
	})
	held := systemCallback(func(*textMenuAnswer) uintptr { return 1 })
	contextMenuAnswerMethods = [4]uintptr{queryInterface, held, held, systemCallback(contextMenuRequested)}
	textMenuLoadingAnswerMethods = [4]uintptr{queryInterface, held, held, systemCallback(textMenuPageLoading)}
}

// TextMenuDraws is what the app answers a page that draws its own menu:
// whether it takes the web view's own menu for it — else the page keeps
// that from showing itself — and whether spelling is checked as one types.
type TextMenuDraws struct {
	Takes    bool `json:"takes"`
	Checking bool `json:"checking"`
}

// Draws: the asking page draws the right press's menu itself, until its
// window's next page. Windows' spell checker is made ready meanwhile, before
// a press asks for it (text_menu_windows_checker.go).
func (*TextMenu) Draws(ctx context.Context) TextMenuDraws {
	window, _ := ctx.Value(application.WindowKey).(*application.WebviewWindow)
	readySpellCheckers()
	return application.InvokeSyncWithResult(func() TextMenuDraws {
		return TextMenuDraws{Takes: window != nil && takeTextMenus(window), Checking: textMenuChecking}
	})
}

// takeTextMenus answers the window's WebView2 unless it already does, and
// has its page's presses taken; false where its WebView2 can't be.
func takeTextMenus(window *application.WebviewWindow) bool {
	owner := textMenuWindows[window]
	if owner == nil {
		owner = &textMenuWindow{pressed: make(chan struct{}, 1)}
		owner.requested = textMenuAnswer{methods: &contextMenuAnswerMethods, iid: &iidContextMenuRequestedHandler, owner: owner}
		owner.loading = textMenuAnswer{methods: &textMenuLoadingAnswerMethods, iid: &iidContentLoadingHandler, owner: owner}
		textMenuWindows[window] = owner
	}
	holder, webView := webView2Of(window)
	if webView == nil {
		return false
	}
	if holder != owner.holder {
		var latest *comObject
		if webView.call(comQueryInterface, uintptr(unsafe.Pointer(&iidCoreWebView2_11)), uintptr(unsafe.Pointer(&latest))) != 0 || latest == nil {
			return false
		}
		var token int64
		added := latest.call(coreWebView2AddContextMenuRequested, uintptr(unsafe.Pointer(&owner.requested)), uintptr(unsafe.Pointer(&token))) == 0
		comRelease(unsafe.Pointer(latest))
		if !added {
			return false
		}
		webView.call(coreWebView2AddContentLoading, uintptr(unsafe.Pointer(&owner.loading)), uintptr(unsafe.Pointer(&token)))
		owner.holder = holder
	}
	owner.draws = true
	return true
}

// textMenuPageLoading: the window's next page draws its own menu only once
// it says so.
func textMenuPageLoading(answer *textMenuAnswer, _, _ *comObject) uintptr {
	answer.owner.draws, answer.owner.press = false, nil
	return 0
}

// contextMenuRequested takes a press in the page that draws its own menu —
// in the page itself, not a frame in it, which WebView2 tells by the
// frame's address (its own main-frame flag reads false in the page too):
// the web view shows no menu, and the app keeps whether it found the word
// misspelt, for the page's menu to ask (Spelling).
func contextMenuRequested(answer *textMenuAnswer, _, args *comObject) uintptr {
	owner := answer.owner
	if !owner.draws {
		return 0
	}
	var target *comObject
	if args.call(contextMenuArgsGetTarget, uintptr(unsafe.Pointer(&target))) != 0 || target == nil {
		return 0
	}
	var mainFrame int32
	target.call(contextMenuTargetGetIsMainFrame, uintptr(unsafe.Pointer(&mainFrame)))
	page, frame := comWords(target, contextMenuTargetGetPageURI), comWords(target, contextMenuTargetGetFrameURI)
	comRelease(unsafe.Pointer(target))
	if mainFrame == 0 && (frame == "" || frame != page) {
		return 0
	}
	args.call(contextMenuArgsPutHandled, 1)
	owner.press = &textMenuPress{misspelt: hasSpellingLines(args), at: time.Now()}
	select {
	case owner.pressed <- struct{}{}:
	default:
	}
	return 0
}

// hasSpellingLines says whether the web view's own menu offers corrections:
// it found the word pressed misspelt.
func hasSpellingLines(args *comObject) bool {
	var items *comObject
	if args.call(contextMenuArgsGetMenuItems, uintptr(unsafe.Pointer(&items))) != 0 || items == nil {
		return false
	}
	defer comRelease(unsafe.Pointer(items))
	var count uint32
	items.call(menuItemsGetCount, uintptr(unsafe.Pointer(&count)))
	for index := uint32(0); index < count; index++ {
		var item *comObject
		if items.call(menuItemsGetValueAtIndex, uintptr(index), uintptr(unsafe.Pointer(&item))) != 0 || item == nil {
			continue
		}
		name := comWords(item, menuItemGetName)
		comRelease(unsafe.Pointer(item))
		if name == spellingLine {
			return true
		}
	}
	return false
}

// comWords reads words a WebView2 object gives at its method place.
func comWords(object *comObject, place int) string {
	var words *uint16
	if object.call(place, uintptr(unsafe.Pointer(&words))) != 0 || words == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(words))
	return windows.UTF16PtrToString(words)
}

// pressSpelling is what the web view said of the asking page's latest right
// press — whether the word at it is misspelt —, heard false when the page
// doesn't draw its menu or no request came. It waits a moment for the
// request, which may come after the ask; not on the main thread.
func pressSpelling(window *application.WebviewWindow) (misspelt, heard bool) {
	until := time.Now().Add(textMenuPressWait)
	for {
		var pressed chan struct{}
		done := application.InvokeSyncWithResult(func() bool {
			owner := textMenuWindows[window]
			if owner == nil || !owner.draws {
				return true
			}
			if press := owner.press; press != nil && !press.taken && time.Since(press.at) < textMenuPressKept {
				press.taken = true
				misspelt, heard = press.misspelt, true
				return true
			}
			pressed = owner.pressed
			return false
		})
		left := time.Until(until)
		if done || left <= 0 {
			return misspelt, heard
		}
		select {
		case <-pressed:
		case <-time.After(left):
		}
	}
}
