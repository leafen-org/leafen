//go:build !leafen_noapps

package app

import (
	"errors"
	"fmt"
	"strings"

	"leafen.org/leafen/internal/appengine"
)

// appRunFailure is what a failed run's record keeps: a code its screen puts
// in words (appRunWords), as the app platform's (appengine.FailureCode), and
// one more for a module larger than Leafen runs. A module that couldn't be
// loaded keeps the engine's words, which `leafen app dev` prints to its maker.
func appRunFailure(err error) string {
	switch {
	case errors.Is(err, errAppWorkerBusy):
		return "busy"
	case errors.Is(err, errAppWorkerModuleTooLarge):
		return fmt.Sprintf("module_too_large:%d", appWorkerModuleMaxBytes)
	}
	return appengine.FailureCode(err)
}

// appCallFailure is what a call that waited its turn keeps of why it failed:
// its run's code (appRunFailure), and where that says no more than that it
// did, what was said — a call may fail before its run, as one to a hook the
// app no longer has.
func appCallFailure(err error) string {
	code := appRunFailure(err)
	if code == "failed" {
		line, _, _ := strings.Cut(err.Error(), "\n")
		code += ":" + line
	}
	runes := []rune(code)
	return string(runes[:min(len(runes), 500)])
}

// appRunFailureReason says why none of a worker's functions run on this
// server, for the app's screen or the agent that called one, or "": a run
// tried again ends the same.
func appRunFailureReason(err error) string {
	switch {
	case errors.Is(err, errAppWorkerModuleTooLarge):
		return fmt.Sprintf("the app's worker module is larger than Leafen runs (%d MB at most)", appWorkerModuleMaxBytes>>20)
	case appengine.DoesntLoad(err):
		return "the app's worker module doesn't load on this server"
	}
	return ""
}
