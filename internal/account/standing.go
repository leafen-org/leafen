package account

import "context"

// Standing is how an account stands among a service's own people.
type Standing string

const (
	// StandsAsMember is one of the service's people: a messenger workspace's
	// member, someone an administrator put in the drive's organization.
	StandsAsMember Standing = "member"
	// StandsAsGuest is someone the service let into a part of it alone: a
	// messenger channel's guest, a visitor a drive's item was shared with.
	StandsAsGuest Standing = "guest"
)

// Standings is what a service that has members of its own says of how the
// server's accounts stand in it: the server tells from every service's word,
// and its documents', whether an account is a guest of the whole server
// (Account.Guest). A service whose people are whichever accounts open it
// leaves it empty.
//
// Both are answered from the service's own records, whether or not it
// answers requests now, and never by reading Checks.Accounts or
// Checks.AccountsVersion, which ask them. An error, or no answer within a
// few seconds, says nothing of anyone; meanwhile whoever came to the server
// by the service's invitations, and is no member elsewhere, is taken for a
// guest.
type Standings struct {
	// Of is how each of the accounts stands in the service; one it leaves out
	// has no standing there.
	Of func(ctx context.Context, userIDs []string) (map[string]Standing, error)
	// Version changes whenever an answer of Of may have: Checks.AccountsVersion
	// is made of it.
	Version func(ctx context.Context) (string, error)
}
