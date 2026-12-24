package account

import "errors"

// ErrSetAside is the end of a piece of a service's background work that
// ended the server again and again: it isn't begun (Checks.Window).
var ErrSetAside = errors.New("the server ended in this work again and again: it is set aside")

// Begin marks a piece of a service's background work as under way, and gives
// what says it is over, to be called however it ends. It is for work the
// service takes up again by itself as the server starts and whose memory
// grows with what it works on: a mark still there at a start is work the
// server ended in, and at the third such end the work isn't begun but
// answers ErrSetAside, for the service to go on without it.
//
// work is the service's own short name for the kind of work, a to z; item
// the piece's ID, letters, digits, "_" and "-", with where it had come to in
// it for work that goes on from there, so that work which moves on between
// two ends isn't counted as stuck; size how much it works on, in bytes: a
// piece that became half or twice as large is tried anew, as every one is
// once the server plans for more memory. A server that keeps no such marks
// lets everything begin.
func (checks Checks) Begin(work, item string, size int64) (over func(), err error) {
	if checks.Window == nil {
		return func() {}, nil
	}
	return checks.Window(work, item, size)
}

// BeginAnew lets go of what holds a piece of work, where the service told
// whoever asked for it that it stopped, and leaves it to them to have it
// tried again.
func (checks Checks) BeginAnew(work, item string) {
	if checks.WindowAnew != nil {
		checks.WindowAnew(work, item)
	}
}
