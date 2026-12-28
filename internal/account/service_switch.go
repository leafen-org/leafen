package account

import "errors"

// ServiceStanding is how one of the server's services stands: what a service
// asks of another it is no use without, as an installed app that keeps files
// asks of the drive.
type ServiceStanding string

const (
	// ServiceIsOn is one that answers — or none the server has by that name.
	ServiceIsOn ServiceStanding = ""
	// ServiceTurnsOn is one that is off, which an administrator turns on.
	ServiceTurnsOn ServiceStanding = "turnsOn"
	// ServiceSetOff is one the server's own setting keeps off: nothing here
	// turns it on.
	ServiceSetOff ServiceStanding = "setOff"
)

// ErrServiceComing is a service still coming on, its data taking long to
// bring up: it is on in a while, or stays off, as the server's list says.
var ErrServiceComing = errors.New("the service is still coming on")

// ServiceStaysOff is why a service didn't come on: its cause, by a name the
// screens have words for, and the same in English.
type ServiceStaysOff struct{ Cause, Why string }

func (off ServiceStaysOff) Error() string { return off.Why }
