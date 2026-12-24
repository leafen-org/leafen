//go:build !unix && !windows

package appengine

// limitProcess has nothing to narrow where the system has no
// per-process limits the worker can set on itself.
func limitProcess() {}

func runBelow() {}

func callPace() *pace { return nil }
