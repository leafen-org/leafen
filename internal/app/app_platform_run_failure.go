//go:build !leafen_noapps

package app

import (
	"errors"
	"fmt"
	"strings"
)

// appRunFailure is what a failed run's record keeps: a code its screen puts
// in words (AppJobsDialog), never a worker's own text. An app's refusal keeps
// its reason, the app's words to the person; a module the engine couldn't
// load keeps the engine's, which `leafen app dev` prints to its maker.
func appRunFailure(err error) string {
	var past appWorkerPastLimit
	var refusal appWorkerRefusal
	text := err.Error()
	switch {
	case errors.As(err, &refusal):
		return "refused:" + refusal.Reason
	case errors.As(err, &past):
		return "past_limit:" + strings.TrimPrefix(past.Text, "the call ran past ")
	case errors.Is(err, errAppWorkerBusy):
		return "busy"
	case errors.Is(err, errAppWorkerModuleTooLarge):
		return fmt.Sprintf("module_too_large:%d", appWorkerModuleMaxBytes)
	case errors.Is(err, errAppWorkerStopped):
		return "worker_stopped"
	case strings.HasPrefix(text, appWorkerModuleUnloaded):
		reason, _, _ := strings.Cut(strings.TrimPrefix(text, appWorkerModuleUnloaded), "\n")
		return "module_not_loaded:" + reason
	case strings.HasPrefix(text, "the output is larger than ") && strings.HasSuffix(text, " bytes"):
		// The worker's own words, from its process (internal/appengine).
		return "output_too_large:" + strings.TrimSuffix(strings.TrimPrefix(text, "the output is larger than "), " bytes")
	}
	return "failed"
}

// appWorkerModuleUnloaded begins the engine's words for a module it couldn't
// load — not a WebAssembly module, or one that asks for what no worker is
// given (internal/appengine).
const appWorkerModuleUnloaded = "the module doesn't load: "

// appRunFailureReason says why none of a worker's functions run on this
// server, for the app's screen or the agent that called one, or "": a run
// tried again ends the same.
func appRunFailureReason(err error) string {
	switch {
	case errors.Is(err, errAppWorkerModuleTooLarge):
		return fmt.Sprintf("the app's worker module is larger than Leafen runs (%d MB at most)", appWorkerModuleMaxBytes>>20)
	case strings.HasPrefix(err.Error(), appWorkerModuleUnloaded):
		return "the app's worker module doesn't load on this server"
	}
	return ""
}
