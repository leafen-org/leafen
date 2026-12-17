//go:build windows

package main

import (
	"encoding/json"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// The Windows app's window goes to the services beside the pages itself
// (service_visit.go), its page drawn by WebView2 as Edge's. Where the page
// goes is decided as WebView2 starts each navigation and the visit follows
// the page as its content starts loading (new_window_windows.go).

// pageAnswerWait is the most the app waits for the page to answer a script:
// a page that doesn't answer by then holds nothing it could still send.
const pageAnswerWait = 2 * time.Second

// pageAddress is the address of the window's page now.
func pageAddress(window *application.WebviewWindow) string {
	var address string
	application.InvokeSync(func() {
		if _, view := webView2Of(window); view != nil {
			address, _ = argsAddress(view, coreWebView2GetSource)
		}
	})
	return address
}

// holdsScript asks the page what a browser closing it would: the field being
// typed in let go, as leaving it saves it, then whether something on the
// page would ask to stay — its beforeunload, which says so by preventing the
// default.
const holdsScript = `(() => {
  const field = document.activeElement;
  if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) field.blur();
  const asked = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(asked);
  return asked.defaultPrevented;
})()`

// pageHolds says whether the window's page holds something unsent, as it
// would ask a browser closing it.
func pageHolds(window *application.WebviewWindow) bool {
	answer, ok := runPageScript(window, holdsScript)
	var holds bool
	return ok && json.Unmarshal([]byte(answer), &holds) == nil && holds
}

// groundScript reads what the page shows right under the title bar: the
// ground of the first thing drawn at its top edge with a ground of its own,
// else the page's, as red, green and blue; null where nothing says. A
// colored ground there — a notice's band across the top — is passed over
// for what it lies on: the bar takes the page's own shade, not a notice's.
const groundScript = `(() => {
  const ground = (color) => {
    const m = /rgba?\(([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:[, /]+([\d.]+))?/.exec(color || "");
    if (!m || (m[4] !== undefined && Number(m[4]) < 0.5)) return null;
    const channels = [m[1], m[2], m[3]].map((channel) => Math.min(255, Math.round(Number(channel))));
    return Math.max(...channels) - Math.min(...channels) > 48 ? null : channels;
  };
  for (let e = document.elementFromPoint(innerWidth / 2, 1); e; e = e.parentElement) {
    const said = ground(getComputedStyle(e).backgroundColor);
    if (said) return said;
  }
  return ground(getComputedStyle(document.body || document.documentElement).backgroundColor)
    ?? ground(getComputedStyle(document.documentElement).backgroundColor);
})()`

// groundLookAgain is how often the page's ground is read again while a
// visit's page shows: WebView2 tells nothing of a page's colors changing (a
// theme turned dark, a screen drawn late), as WebKit does.
const groundLookAgain = time.Second

// pageGround follows a visit's page's ground: following says so, and turn
// counts each start and stop so that a reading for an earlier one is let go.
var pageGround struct {
	mu        sync.Mutex
	following bool
	turn      int
}

// followPageGround has the title bar draw itself on a visit's page's ground,
// light or dark as it is, which can't say so as the window's own page does
// (setSystemBars), and follow it, or stops.
func followPageGround(window *application.WebviewWindow, on bool) {
	pageGround.mu.Lock()
	pageGround.turn++
	turn, wasFollowing := pageGround.turn, pageGround.following
	pageGround.following = on
	pageGround.mu.Unlock()
	if on {
		go followGround(window, turn)
	} else if wasFollowing {
		// The window's own page says its own as it loads; till then, as it last was.
		matchLastTheme(window)
	}
}

// followGround reads the page's ground now and again for as long as this
// turn follows it, while the window shows, the title bar drawn on it each
// time it changed.
func followGround(window *application.WebviewWindow, turn int) {
	current := func() bool {
		pageGround.mu.Lock()
		defer pageGround.mu.Unlock()
		return pageGround.following && pageGround.turn == turn
	}
	var last []int
	for current() {
		if !window.IsVisible() {
			time.Sleep(groundLookAgain)
			continue
		}
		if answer, ok := runPageScript(window, groundScript); ok && current() {
			var ground []int
			if json.Unmarshal([]byte(answer), &ground) == nil && len(ground) == 3 && !equalInts(ground, last) {
				last = ground
				color := rgb{uint8(ground[0]), uint8(ground[1]), uint8(ground[2])}
				dark := ground[0]*299+ground[1]*587+ground[2]*114 < 128*1000
				onMain(func() {
					if bar := titleBarOf(window); bar != nil && current() {
						bar.theme(dark, color)
					}
				})
			}
		}
		time.Sleep(groundLookAgain)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// markScript gives each page the window loads the app window's mark on its
// root element from its start: the screens of a service the window goes to
// read it to leave out what the window's title bar holds — the way back to
// the services, the service's name (shared-web/src/appWindow.ts). WebView2
// runs it before the page has a root element, so it marks the root as it
// comes, before any script of the page's runs.
const markScript = `(() => {
  const mark = () => document.documentElement?.setAttribute("data-leafen-app-window", "");
  if (document.documentElement) return mark();
  new MutationObserver((_, watching) => {
    if (!document.documentElement) return;
    mark();
    watching.disconnect();
  }).observe(document, { childList: true });
})();`

// markWebViewPages gives the window's WebView2 the mark from its next page
// on; on the main thread, once for each WebView2 (new_window_windows.go).
func markWebViewPages(webView *comObject) {
	script, err := windows.UTF16PtrFromString(markScript)
	if err != nil {
		return
	}
	webView.call(coreWebView2AddScriptToExecuteOnDocumentCreated, uintptr(unsafe.Pointer(script)), 0)
}

// Places in the COM method tables of WebView2.h.
const (
	coreWebView2AddScriptToExecuteOnDocumentCreated = 27
	coreWebView2ExecuteScript                       = 29
)

var iidExecuteScriptCompletedHandler = windows.GUID{Data1: 0x49511172, Data2: 0xcc67, Data3: 0x4bca,
	Data4: [8]byte{0x99, 0x23, 0x13, 0x71, 0x12, 0xf4, 0xc4, 0xcc}}

// scriptAnswer is an ICoreWebView2ExecuteScriptCompletedHandler, a COM
// object whose first word is its methods, for one script: it hears the
// script's value as JSON, and lives while WebView2 holds it (scriptAnswers).
type scriptAnswer struct {
	methods *[4]uintptr
	refs    int
	done    chan string
}

var (
	scriptAnswerMethods [4]uintptr
	// scriptAnswers keeps each answer held for as long as WebView2 holds it.
	scriptAnswers = struct {
		mu   sync.Mutex
		held map[*scriptAnswer]bool
	}{held: map[*scriptAnswer]bool{}}
)

func init() {
	queryInterface := systemCallback(func(answer *scriptAnswer, iid *windows.GUID, object *unsafe.Pointer) uintptr {
		if *iid != iidUnknown && *iid != iidExecuteScriptCompletedHandler {
			*object = nil
			return comNoInterface
		}
		answer.hold(1)
		*object = unsafe.Pointer(answer)
		return 0
	})
	addRef := systemCallback(func(answer *scriptAnswer) uintptr { return uintptr(answer.hold(1)) })
	release := systemCallback(func(answer *scriptAnswer) uintptr { return uintptr(answer.hold(-1)) })
	invoke := systemCallback(func(answer *scriptAnswer, failed uintptr, value *uint16) uintptr {
		said := ""
		if int32(failed) >= 0 && value != nil {
			said = windows.UTF16PtrToString(value)
		}
		select {
		case answer.done <- said:
		default:
		}
		return 0
	})
	scriptAnswerMethods = [4]uintptr{queryInterface, addRef, release, invoke}
}

// hold changes how many hold the answer, letting it go at none.
func (answer *scriptAnswer) hold(change int) int {
	scriptAnswers.mu.Lock()
	defer scriptAnswers.mu.Unlock()
	answer.refs += change
	if answer.refs > 0 {
		scriptAnswers.held[answer] = true
	} else {
		delete(scriptAnswers.held, answer)
	}
	return answer.refs
}

// runPageScript runs a script in the window's page and gives its value as
// JSON, false where it didn't run or didn't answer by pageAnswerWait. It
// runs in the page's own world: WebView2 has no other.
func runPageScript(window *application.WebviewWindow, script string) (string, bool) {
	answer := &scriptAnswer{methods: &scriptAnswerMethods, done: make(chan string, 1)}
	started := false
	application.InvokeSync(func() {
		_, view := webView2Of(window)
		text, err := windows.UTF16PtrFromString(script)
		if view == nil || err != nil {
			return
		}
		answer.hold(1)
		started = view.call(coreWebView2ExecuteScript, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(answer))) == 0
		answer.hold(-1)
	})
	if !started {
		return "", false
	}
	select {
	case said := <-answer.done:
		return said, said != ""
	case <-time.After(pageAnswerWait):
		return "", false
	}
}
