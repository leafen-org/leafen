package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// Why the platform says no to an app, by one list of names, whichever of its
// functions was asked: a worker is told it as reason, and a screen as its
// error's code. An app goes by the name; the sentence beside it is for whoever
// writes the app, and at a screen for its person. A new function takes its
// names from here, and one that needs another adds it here and to the guide.
const (
	// reasonNotHere: this Leafen hasn't it.
	reasonNotHere = "not_here"
	// reasonNotDeclared: the manifest doesn't say the app does it.
	reasonNotDeclared = "not_declared"
	// reasonNotApproved: the administrator hasn't opened it.
	reasonNotApproved = "not_approved"
	// reasonAsksAgain: its person is to let the app act as them again first,
	// as it could send further than they were told (out_consent.go).
	reasonAsksAgain = "asks_again"
	// reasonNotSet: the administrator hasn't given what it needs, such as
	// mail settings, an address or a secret.
	reasonNotSet = "not_set"
	// reasonGuests: people without an account can't, nor what they set going.
	reasonGuests = "guests"
	// reasonChanges: an action that only reads (reads) can't.
	reasonChanges = "changes_something"
	// reasonRequest: it wasn't asked as the function takes it.
	reasonRequest = "request"
	// reasonSize: it is larger than the function takes.
	reasonSize = "size"
	// reasonBusy: no place for it came free in time.
	reasonBusy = "busy"
	// reasonTooMany: more than is let in a while; retryAfter says for how many seconds.
	reasonTooMany = "too_many"
	// reasonDiskLow: the server is short of disk space, so nothing new is kept.
	reasonDiskLow = "disk_low"
	// reasonLogin: the mail server turned away the account Leafen logged a socket in with.
	reasonLogin = outbound.WhyLogin
	// reasonCertificate: the server's certificate isn't one to trust, and stays so until it or the one trusted there changes.
	reasonCertificate = outbound.WhyCertificate
	// reasonNotFound: someone it names isn't one its person finds here.
	reasonNotFound = "not_found"
	// reasonGone: the link, the file or the room is over.
	reasonGone = "gone"
	// reasonFailed: Leafen itself couldn't, and it may go another time.
	reasonFailed = "failed"
)

// Who closed what a call needs, as the cause of a no that has one name for
// them all, where Leafen knows: whom to ask, and for what, differs. A rule of
// an organization's says that it is one, and never which, nor what it met.
const (
	// causeOutsideClosed, with reasonNotApproved: every app's ways out are shut on this server.
	causeOutsideClosed = "outside_closed"
	// causePartClosed, with reasonNotApproved: this app's own part is, and is opened among its details.
	causePartClosed = "part_closed"
	// causeDataRules, with reasonNotApproved: an organization's data rules keep what this very call takes along.
	causeDataRules = "data_rules"
	// causeMailOff, with reasonNotSet: the server sends no mail of anyone's.
	causeMailOff = "mail_off"
)

// hostNo is a host function's no, as its worker is told it.
type hostNo struct {
	Message string `json:"error"`
	Reason  string `json:"reason"`
	// RetryAfter is in how many seconds it may be asked again, with reasonTooMany.
	RetryAfter int `json:"retryAfter,omitzero"`
	// Cause is what stood in the way of a call outside (outbound.CauseDNS and
	// those beside it), or who closed the way (causeOutsideClosed and those
	// beside it), where that is known, and URL the last address the call was at
	// or was sent to.
	Cause string `json:"cause,omitempty"`
	URL   string `json:"url,omitempty"`
	// What leafen_link knows of an endpoint's address where the server's own isn't set (endpoint_short.go).
	*endpointPaths
}

func (no *hostNo) Error() string { return no.Message }

// saysNo is a host function's no for a reason.
func saysNo(reason, format string, values ...any) *hostNo {
	return &hostNo{Message: fmt.Sprintf(format, values...), Reason: reason}
}

// by is the no with its cause.
func (no *hostNo) by(cause string) *hostNo {
	told := *no
	told.Cause = cause
	return &told
}

// toldNo is the answer a worker is given for a host function's error. One that
// has no reason of its own is Leafen's not to have managed: failed.
func toldNo(err error) []byte {
	no := (*hostNo)(nil)
	if !errors.As(err, &no) {
		no = saysNo(reasonFailed, "%v", err)
	}
	answer, _ := json.Marshal(no)
	return answer
}

// notHere answers a host function this Leafen doesn't have: one named for a
// part that isn't built, or one a worker made for a later Leafen calls
// (appengine.Call.Unknown). The worker runs all the same, and goes on without.
func notHere(name string) appengine.HostFunc {
	return func(context.Context, []byte) ([]byte, error) {
		return nil, saysNo(reasonNotHere, "This Leafen has no %s.", name)
	}
}
