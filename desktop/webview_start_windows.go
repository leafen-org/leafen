//go:build windows

package main

import (
	"bytes"
	"errors"
	"io"
	"log"
	"strings"
)

// Wails makes a window's WebView2 on the window's thread and waits for it, up
// to a minute; one not ready by then ends the whole app without a word.
// Wails (v3.1.0) gives the app no say: it logs the failure with the standard
// log, by its own handler, and ends the process. So the app watches its log
// for that line and tells the person why it ends first.

// webViewStartFailedLine is what Wails' handler logs as it ends the process.
const webViewStartFailedLine = "[WebView2 Error] "

// webViewStartEnds tells the person why the app ends, once a window couldn't
// start its web view (watchWebViewStarts).
var webViewStartEnds func(error)

// watchWebViewStarts puts the watch before the app's log; ends tells the
// person why a window couldn't start, before the app ends.
func watchWebViewStarts(ends func(error)) {
	webViewStartEnds = ends
	log.SetOutput(webViewStartWatch{next: log.Writer()})
}

// webViewStartWatch passes the log on, and takes Wails' line for a web view
// that didn't start.
type webViewStartWatch struct{ next io.Writer }

func (watch webViewStartWatch) Write(line []byte) (int, error) {
	written, err := watch.next.Write(line)
	at := bytes.Index(line, []byte(webViewStartFailedLine))
	if at < 0 {
		return written, err
	}
	if ends := webViewStartEnds; ends != nil {
		webViewStartEnds = nil
		ends(errors.New(strings.TrimSpace(string(line[at+len(webViewStartFailedLine):]))))
	}
	return written, err
}
