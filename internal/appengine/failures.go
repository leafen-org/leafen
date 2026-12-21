package appengine

import (
	"errors"
	"strings"
)

// moduleUnloaded begins the engine's words for a module it couldn't load —
// not a WebAssembly module, or one that asks for what no module is given.
const moduleUnloaded = "the module doesn't load: "

// FailureCode is what the record of a failed run keeps of why: a code its
// screen puts in words, never a module's own text, the page plugins' and the
// app platform's alike. A refusal keeps its reason, the module's words to
// people; a module that doesn't load keeps the engine's, for its maker.
func FailureCode(err error) string {
	var refusal Refusal
	var past PastLimit
	text, _, _ := strings.Cut(err.Error(), "\n")
	switch {
	case errors.As(err, &refusal):
		return "refused:" + refusal.Reason
	case errors.As(err, &past):
		return "past_limit:" + strings.TrimPrefix(past.Text, "the call ran past ")
	case errors.Is(err, ErrBusy):
		return "busy"
	case errors.Is(err, ErrStopped):
		return "worker_stopped"
	case strings.HasPrefix(text, moduleUnloaded):
		return "module_not_loaded:" + strings.TrimPrefix(text, moduleUnloaded)
	case strings.HasPrefix(text, "the output is larger than ") && strings.HasSuffix(text, " bytes"):
		// The module's side says so, in its child (Serve).
		return "output_too_large:" + strings.TrimSuffix(strings.TrimPrefix(text, "the output is larger than "), " bytes")
	}
	return "failed"
}

// DoesntLoad says a run failed for its module doesn't load here, as each run of it will.
func DoesntLoad(err error) bool { return strings.HasPrefix(err.Error(), moduleUnloaded) }
