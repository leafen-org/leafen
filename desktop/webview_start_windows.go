//go:build windows

package main

import (
	"bytes"
	"errors"
	"io"
	"log"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A tab's page is a WebView2 of its own (window_tabs_windows.go), which
// Wails makes on the window's thread and waits for, up to a minute; one not
// ready by then ended the whole app without a word (the Windows VM,
// 2026-12-06: the page started ahead wasn't ready in a minute on a busy
// computer, the window stood that minute and the app was gone). Wails (v3.1.0)
// gives the app no say: it logs the failure with the standard log, by its
// own handler (closing the web view put that handler back in place of the
// app's), and ends the process. So the app watches its log for that line:
// while a tab's window is made, the line unwinds its making as a panic,
// which Wails' call recovers and the app's panic handler lets go
// (appPanic), and the tab makes its page again a moment later
// (tabViewMissed). Another window's web view not starting still ends the
// app, now saying why.

// webViewStartFailedLine is what Wails' handler logs as it ends the process.
const webViewStartFailedLine = "[WebView2 Error] "

// tabViewStart is a tab's window being made, and whether its web view
// didn't start.
type tabViewStart struct{ failed bool }

// tabViewsMaking are the tabs' windows being made, the last the newest: a
// web view's start lets the window's thread run other work meanwhile,
// which may make another, whose start ends first.
var tabViewsMaking []*tabViewStart

// webViewStartEnds tells the person why the app ends, once a window that
// isn't a tab's couldn't start its web view (watchWebViewStarts).
var webViewStartEnds func(error)

// tabViewStartFailed unwinds the making of a tab's window whose web view
// didn't start.
type tabViewStartFailed struct{ err error }

func (failed tabViewStartFailed) Error() string {
	return "a tab's page couldn't start: " + failed.err.Error()
}

func (failed tabViewStartFailed) Unwrap() error { return failed.err }

// newTabViewWindow makes a tab's window, or says nil where its web view
// didn't start; the window made for it is closed then.
func newTabViewWindow(options application.WebviewWindowOptions) *application.WebviewWindow {
	making := &tabViewStart{}
	tabViewsMaking = append(tabViewsMaking, making)
	window := application.Get().Window.NewWithOptions(options)
	tabViewsMaking = tabViewsMaking[:len(tabViewsMaking)-1]
	if making.failed {
		window.Close()
		return nil
	}
	return window
}

// watchWebViewStarts puts the watch before the app's log; ends tells the
// person why a window that isn't a tab's couldn't start, before the app ends.
func watchWebViewStarts(ends func(error)) {
	webViewStartEnds = ends
	log.SetOutput(webViewStartWatch{next: log.Writer()})
}

// webViewStartWatch passes the log on, and takes Wails' line for a web view
// that didn't start, on the window's thread that made it.
type webViewStartWatch struct{ next io.Writer }

func (watch webViewStartWatch) Write(line []byte) (int, error) {
	written, err := watch.next.Write(line)
	at := bytes.Index(line, []byte(webViewStartFailedLine))
	if at < 0 {
		return written, err
	}
	failure := errors.New(strings.TrimSpace(string(line[at+len(webViewStartFailedLine):])))
	if len(tabViewsMaking) > 0 {
		tabViewsMaking[len(tabViewsMaking)-1].failed = true
		panic(tabViewStartFailed{failure})
	}
	if ends := webViewStartEnds; ends != nil {
		webViewStartEnds = nil
		ends(failure)
	}
	return written, err
}

// appPanic lets a tab's web view not starting go, its making unwound; any
// other panic ends the app, as Wails' own handler does.
func appPanic(details *application.PanicDetails) {
	var failed tabViewStartFailed
	if errors.As(details.Error, &failed) {
		log.Print(failed)
		return
	}
	application.Fatal("panic error: %v\n%s", details.Error, details.StackTrace)
}
