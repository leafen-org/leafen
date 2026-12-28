package datafiles

import "sync"

// A service its administrator turned off keeps its file in the set: every
// backup, restore, replica and copy of the data folder carries it as a file,
// so turning the service on again brings back what it kept. But the server
// doesn't open it as it starts — nor upgrade it, copy it aside or put its
// service under maintenance —: nothing of the service runs, its loops and
// what it reads into memory included, until it is on again and the server
// opens the file, bringing it up to the program's steps then: as it turns the
// service on while it serves (Wake), or at a start (Upgrade).

var resting struct {
	sync.Mutex
	off func(service string) bool
}

// Rest tells the set how to know which services are off, before Upgrade:
// their files stay closed. A server started again in the same program tells
// it again, so a service turned on since opens then. Nil has every file open.
func Rest(off func(service string) bool) {
	resting.Lock()
	defer resting.Unlock()
	resting.off = off
}

// Resting says whether a file stays closed now: its service's is off, or,
// for a file several services share (File.For), every one of theirs.
func Resting(file File) bool {
	resting.Lock()
	off := resting.off
	resting.Unlock()
	return restsWhile(file, off)
}

// restsWhile is Resting while off says which services are.
func restsWhile(file File, off func(service string) bool) bool {
	if off == nil {
		return false
	}
	if len(file.For) == 0 {
		return off(file.Service)
	}
	for _, service := range file.For {
		if !off(service) {
			return false
		}
	}
	return true
}
