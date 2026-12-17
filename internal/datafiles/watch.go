package datafiles

import (
	"maps"
	"slices"
	"sync"
)

// Most of the set is known before the server starts, but a file that comes
// and goes with what a service holds — each app the platform runs keeps one
// — is registered while the server runs (Register). What reads the set once
// and keeps going on it, as a replica does from the moment it starts
// sending, learns of such a file by watching the set (Watch) and takes it
// in then, rather than at the server's next start.

var (
	watchers   = map[int]func(File){}
	nextWatch  int
	watchersMu sync.Mutex
)

// Watch calls notify with each file a service registers from now on, once
// the file is in the set (Services), until stop is called. notify runs in
// the goroutine that registers the file, which waits for it: it notes the
// file and returns, leaving the work to its own goroutine. A file may be
// registered before the service makes it, as the platform registers an
// app's file just before it makes it on installing the app.
func Watch(notify func(File)) (stop func()) {
	watchersMu.Lock()
	defer watchersMu.Unlock()
	id := nextWatch
	nextWatch++
	watchers[id] = notify
	return func() {
		watchersMu.Lock()
		defer watchersMu.Unlock()
		delete(watchers, id)
	}
}

// announce tells the watchers (Watch) of a file just registered.
func announce(file File) {
	watchersMu.Lock()
	notifies := slices.Collect(maps.Values(watchers))
	watchersMu.Unlock()
	for _, notify := range notifies {
		notify(file)
	}
}

// ServiceName says whether a name could be a service's file: one Register
// takes, not the documents' file or the server's log. A server reading
// names it didn't register itself — from a replica another server wrote —
// keeps to these.
func ServiceName(name string) bool {
	return ValidName(name) && name != DocumentsFile && name != logFile
}
