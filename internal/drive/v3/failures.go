package v3

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"runtime"
	"strings"
)

// errNoStoredFiles is a server whose drive was given nowhere to keep its files' content.
var errNoStoredFiles = errors.New("nowhere to keep stored files")

// noteFailure tells the server's log why the drive couldn't do what was
// asked, and where in it, beside the request log's line of the answer: a
// change refused for a moment's reason — its file busy, the disk full — left
// nothing to find it by. A request whose person went away before its answer
// is no failure.
func noteFailure(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	// The place that answered is the first that isn't one of the ways to answer so.
	places := make([]uintptr, 4)
	frames := runtime.CallersFrames(places[:runtime.Callers(2, places)])
	frame, more := frames.Next()
	for more && (strings.HasSuffix(frame.Function, ".writeBackendError") || strings.HasSuffix(frame.Function, ".writeFailure")) {
		frame, more = frames.Next()
	}
	log.Printf("drive: a request couldn't be answered (%s:%d): %v", filepath.Base(frame.File), frame.Line, err)
}
