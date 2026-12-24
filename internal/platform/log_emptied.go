package platform

import (
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// What the platform lets go of is gone from its files. platform.db is opened
// with secure_delete on (store.go), so a row's bytes are written over as it is
// changed or deleted, the pages it leaves unused too: 'fast' leaves those as
// they were, and with them most of a mail longer than a page. The file's log
// still has the pages as they were, and is emptied a moment after a mail was
// let go of, once for all that go in that moment.
//
// It costs a small write nothing that can be told from its own spread; an app
// whose package is as large as one may be is removed, or its version replaced,
// some 0.2–0.5 s slower at a NAS's speed.

const (
	// logEmptied is how long after something was let go of the log is
	// emptied, and logEmptiedAgain when it is tried again, someone reading it.
	logEmptied      = 5 * time.Second
	logEmptiedAgain = 30 * time.Second
)

// emptyLogSoon has the log of one of the platform's files, or an app's
// (appdata_wiped.go), emptied in a moment. A server that stops first empties it
// as it closes the file.
func (service *Service) emptyLogSoon(path string) {
	opening := service.openings.Now()
	if opening.Over() {
		return
	}
	if _, soon := service.emptying.LoadOrStore(path, true); soon {
		return
	}
	opening.Go("emptying a log", func() {
		for wait := logEmptied; ; wait = logEmptiedAgain {
			select {
			case <-opening.Stopping():
				return
			case <-time.After(wait):
			}
			// What is let go of from here on is another moment's.
			service.emptying.Delete(path)
			if emptied, _ := datafiles.EmptyLog(opening, path); emptied {
				return
			}
			if _, soon := service.emptying.LoadOrStore(path, true); soon {
				return
			}
		}
	})
}

// mailsGone has platform.db's log emptied, a mail having been let go of.
func (service *Service) mailsGone() {
	service.emptyLogSoon(filepath.Join(service.folder, FileName))
}
