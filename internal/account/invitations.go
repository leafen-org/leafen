package account

import (
	"context"
	"errors"
	"time"
)

// AddressInvitation is a service's own invitation as Checks.InviteAddress
// takes it: to one address, or — with no Email — a link whoever holds may use. Where
// the server's sign-up is closed it still lets its person make an account,
// as the documents' invitations do.
type AddressInvitation struct {
	// Service is the service's name, as it registered (its Service.Name).
	Service string
	// ID names the invitation in the service's own records: what the service
	// is asked of later (Invitations.Waits), and what one invitation's link
	// is kept under. An ID stays with its address; an invitation made anew,
	// or to another address, has another ID.
	ID string
	// Email is the address the invitation is for: only that address makes an
	// account with it, or the account that holds it takes it. "" is a link
	// many may use, which proves no address.
	Email string
	// By is the account that sends the invitation, or made or last turned on
	// the link: the first screen names who sent one to an address, and the
	// server's administrator sees whose invitation let an account in.
	By string
	// ByOwner is true where By lets people into what the invitation is to as
	// one who runs it, on their own say — a messenger workspace's owner or
	// administrator inviting to it, whom nobody approves —, not as anyone
	// may share something: its mail goes at the pace a workspace's owner's
	// invitations into it go, not at anyone's. The service says so only of
	// an invitation its own rules let By make unasked.
	ByOwner bool
	// To is what the invitation is to, as people of the service call it — a
	// messenger workspace's name, a folder's — for the first screen to say.
	// "" says the service alone.
	To string
	// Next is the service's place the invitation leads to once its person is
	// in: a path under the service's own, with its query. "" is the
	// service's first screen.
	Next string
	// Lifetime is how long the link works from now. The service's word is the
	// one there is: asked for again with another time, the link the
	// invitation has works so long from then, longer or shorter, and again
	// where its time had passed. 0 is InvitationLifetime from when the link
	// is first made, and stays so; one past it gets another link. The service
	// may end an invitation sooner, by what Waits says.
	Lifetime time.Duration
}

// InvitationLifetime is how long an invitation's link works where the
// service gives no time of its own: as long as the documents' own.
const InvitationLifetime = 7 * 24 * time.Hour

// ErrInvitedAddress says an invitation's Email can't be an address.
var ErrInvitedAddress = errors.New("the invitation's address is no mail address")

// Invitations is what a service is asked and told about the invitations it
// made links for (Checks.InviteAddress). A service that makes none leaves it
// empty, and InviteAddress refuses it.
type Invitations struct {
	// Waits is asked each time a link is opened or used: whether the
	// invitation still lets someone in — neither taken, withdrawn nor turned
	// off, its own time and count not run out. Only the service knows, so
	// nobody is let in by an invitation it doesn't answer for: one it
	// doesn't know is false, and an error, or no answer within a few
	// seconds, lets no one in for now. It is asked outside any of the
	// server's writes, and answers from the service's own records.
	Waits func(ctx context.Context, id string) (bool, error)
	// Ended is asked, as Waits is, of an invitation that lets no one in any
	// more, as someone opens its link: how it stands for them. userID is the
	// account that opens it signed in, "" for someone with none. Without it,
	// the account an invitation's address is goes on to its place whatever
	// became of it, for the place to say, and anyone else hears every way it
	// may have ended.
	Ended func(ctx context.Context, id, userID string) (InvitationEnd, error)
	// TakenOut is asked, as Waits is, of an invitation that waits, as the
	// account userID opens it signed in: whether another took that account
	// out of what the invitation is to since it was made. It lets that
	// account in no more then, and everyone else as before. Without it, an
	// invitation that waits lets in whoever opens it.
	TakenOut func(ctx context.Context, id, userID string) (bool, error)
	// Arrived is told who came by an invitation that waited, just before
	// they go on to its place (AddressInvitation.Next): the service lets them in to
	// what it was to, or asks them there first. The server found the link in
	// the person's hand and, for an invitation to an address, the address
	// theirs or given them by it; the service need not check either again.
	// It may be told the same person again, when they open the link once
	// more, and gives the same result. The server keeps who came with the
	// write that let them in and tells the service until it answers nil: a
	// failure is recorded and it is told again in a while, and a server that
	// stopped meanwhile tells it as it starts, while the invitation still
	// waits. The person waits for it some seconds, then goes on to the place
	// all the same.
	//
	// Someone who came another way — an invited address signing in by the
	// server's sign-in provider, without the link — isn't told of: the
	// service finds them by the address (Checks.AccountByEmail).
	Arrived func(ctx context.Context, arrival Arrival) error
}

// InvitationEnd is how an invitation that lets no one in stands for whoever
// opens its link. "" is one its service can't say of, which reads as every
// way it may have ended.
type InvitationEnd string

const (
	// InvitationIn is one whose person is in what it was to all the same —
	// they took it before, most often, and open their mail's link again — or
	// comes in at its place, by another invitation that waits for them there:
	// they go on to the place.
	InvitationIn InvitationEnd = "in"
	// InvitationTaken is one somebody took, who isn't in there now, or isn't
	// the one who opens it.
	InvitationTaken InvitationEnd = "taken"
	// InvitationWithdrawn is one taken back.
	InvitationWithdrawn InvitationEnd = "withdrawn"
	// InvitationTakenOut is one made before the account that opens it was
	// taken out of what it was to (Invitations.TakenOut).
	InvitationTakenOut InvitationEnd = "takenOut"
)

// Arrival is someone who came by an invitation.
type Arrival struct {
	// ID is the invitation's, as the service gave it.
	ID string
	// UserID is the account that came by it.
	UserID string
	// New is true when the invitation made the account, and false for one
	// that was here already and opened the link signed in.
	New bool
	// Company is true for one of the company's own, as far as the server
	// knows them as they come: an address proven theirs is on its verified
	// domains, or anyone may sign up here. A service that keeps outsiders
	// apart takes a new account without it for a guest. One who came by a
	// link copied from a screen has proven no address by it, so it is false
	// for them whatever address the link named.
	Company bool
}
