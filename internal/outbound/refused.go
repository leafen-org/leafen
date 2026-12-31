package outbound

import (
	"errors"
	"fmt"
)

// Why a call or a socket was refused, by the names every no of the app
// platform's has (internal/platform/refusals.go), beside the sentence.
const (
	WhyRequest = "request"
	WhySize    = "size"
	WhyListed  = "not_declared"
	WhyClosed  = "not_approved"
	WhyNotSet  = "not_set"
	WhyLogin   = "login_refused"
	WhyFailed  = "failed"
	WhyGone    = "gone"
	WhyTooMany = "too_many"
	// WhyCertificate is a server's certificate that isn't one to trust (trust.go).
	WhyCertificate = "certificate"
)

// Refused is an error with why, for a caller that tells its apps so.
type Refused struct {
	Why string
	// Cause is what stood in the way, "" where that isn't known (cause.go).
	Cause string
	err   error
	// inside says a name led inside the server's network, which the sentence
	// doesn't: what is there is no app's to learn, only its administrator's.
	inside bool
}

func (refused *Refused) Error() string { return refused.err.Error() }
func (refused *Refused) Unwrap() error { return refused.err }

// Named gives an error its reason, its sentence as it is.
func Named(why string, err error) error { return &Refused{Why: why, err: err} }

// NamedBy is Named with its cause.
func NamedBy(why, cause string, err error) error { return &Refused{Why: why, Cause: cause, err: err} }

// causeOf is the cause an error has, "" where it has none.
func causeOf(err error) string {
	if named := (*Refused)(nil); errors.As(err, &named) {
		return named.Cause
	}
	return ""
}

// whyOf is the reason an error has, or the one said where it has none.
func whyOf(err error, otherwise string) string {
	if named := (*Refused)(nil); errors.As(err, &named) {
		return named.Why
	}
	return otherwise
}

// refuse is a refusal of a kind (Errors), for a reason, in a sentence.
func refuse(kind error, why, format string, values ...any) error {
	return &Refused{Why: why, err: fmt.Errorf("%w: %s", kind, fmt.Sprintf(format, values...))}
}
