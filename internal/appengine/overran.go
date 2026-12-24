package appengine

import (
	"sync"
	"time"
)

// How a run past its time ends. The runtime can have a module look at its
// time each time it goes round a loop, and end itself; but each look leaves
// the module's machine code for the runtime and comes back, and an app that
// sorts or counts spent most of its run looking. So a module runs without,
// and one still running past its time is ended with its child, a process of
// its own: the child says when the function begins, and the parent ends the
// child overrun after the call's time. The next call then starts a child and
// compiles its module anew, the other apps' that child kept too; so a module
// that ran past its time looks at it from then on, and costs no other app its
// child twice. A child that is no process (Serve) can't be ended so, and has
// every module look.

// overrun is how long past its time a run may still answer by itself: one
// that slept or waited till then ends in moments, on a busy server too.
const overrun = time.Second

// overran are the modules, by digest, one of whose runs was ended with its
// child since the server started.
var overran sync.Map

func ranOver(module string) bool {
	_, ran := overran.Load(module)
	return ran
}
