package app

import (
	"net/http"
	"time"
)

// A refused device code says which of two things it is, as far as this
// server can tell. A code is twelve digits on every server, so one typed on
// another server than the one that showed it — a person with a server on
// each computer, one at work and one to try things on — looks like any
// wrong code. One this server still holds as ended — used, run out, or
// ended as the window that showed it closed — is its own for certain: it is
// answered with deviceCodeEndedCause beside the code, and the screen says
// only that it ended. An ended code is held a day (deviceCodeEndedKept),
// cleared as its owner makes another after that. Any other — never given
// here, or ended long ago — is answered naming this server's address, so
// the person can see whether the code came from another.
//
// A code used or run out signs no one in, so telling its holder that it
// ended tells nothing a guesser could use; wrong tries count against the
// address and the server either way (account_device_codes.go).

// deviceCodeEndedKept is how long an ended code is held to say so.
const deviceCodeEndedKept = 24 * time.Hour

// deviceCodeEndedCause is the cause a refusal of a code this server gave
// that ended carries (api_error_because.go).
const deviceCodeEndedCause = "deviceCodeEnded"

// deviceCodeUnknownMessage is the refusal's words for a code this server
// doesn't hold, naming the address its codes show under their QR.
func deviceCodeUnknownMessage(request *http.Request) string {
	here := ""
	if origin, err := outwardServerOrigin(request); err == nil && origin != "" {
		here = ", and this one is at " + origin
	}
	return "That code isn't one this server holds. It may be another Leafen's: the address under the QR where it was shown " +
		"names the server it works on" + here + ". Or it was mistyped, or it ended long ago. Get a new code."
}
