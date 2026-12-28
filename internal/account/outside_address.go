package account

import "context"

// The server's address is written at outside services too: the return address
// an administrator registered with a login's service, and a webhook's. The
// server can't change it there. So as its address changes a service says what
// of its own it is written for (AddressAtOutside), and its logins go on
// through the return address their service has (SignInReturns), as the pages'
// own do.

// AddressAtOutside is what an administrator wrote the server's address for at
// outside services, of a service's: its outside logins, and whether outside
// programs call webhooks of its.
type AddressAtOutside struct {
	SignIns  []OutsideSignIn
	Webhooks bool
}

// OutsideSignIn is an outside login by a client the administrator registered
// with its service: Key names it among all the server's, Name is what the
// administrators know it by, and Path where at the server it comes back.
type OutsideSignIn struct{ Key, ClientID, Name, Path string }

// SignInReturns are the return addresses the services of outside logins have.
// After the server's address changes, a login goes back through the earlier
// one, which forwards here, until the administrator says the new one is added
// there; one that came back to it ends that.
type SignInReturns struct {
	// For is where a login that starts now comes back: current, the one written
	// at its service, or the earlier address the service has while that forwards
	// there. One begun at another address of the server's (here), its own
	// computer's, comes back there where the last did: that is what the service
	// has. before says someone connected it already, which tells the same where
	// no return is kept: the server didn't keep them once.
	For func(ctx context.Context, key, clientID, current, here string, before bool) string
	// Landing is where a browser sent to a return address ends up, at the
	// server's address now.
	Landing func(back string) string
	// Came keeps the return address a login just came back by.
	Came func(ctx context.Context, key, clientID, back string)
	// Earlier is the address For answers in place of current, "" where it is
	// current itself that the service has, and whether the administrator said
	// current is added.
	Earlier func(ctx context.Context, key, clientID, current string) (earlier string, added bool)
	// SetAdded keeps what the administrator says of it, and whether that was
	// new; kept is false where no login by it is known.
	SetAdded func(ctx context.Context, key, current string, added bool) (changed, kept bool, err error)
}
