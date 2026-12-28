package account

import (
	"context"
	"database/sql"
	"io"
)

// Keep is whether a service keeps an account from being deleted yet, why,
// and what the refusal says of it: the server asks each service just before
// it deletes an account, whoever deletes it — the person, a server
// administrator or their organization — and refuses the deletion while any
// service keeps the account, naming the service, its reason and what the
// service says beside it, on the screens and to an agent alike.
type Keep struct {
	// Why is the reason, "" for none: the service lets the account go.
	Why Reason
	// Count is how many of the person's things in the service keep the
	// account — items they own that someone else must take over first, say
	// — for the refusal to name; 0 names none, as for a seat.
	Count int
	// Where is the address, under the service's own path, where whoever
	// deletes the account hands on what keeps it (an administrator's page of
	// the service, say), for the refusal to lead to; "" leads nowhere. One
	// outside the service's path is left out.
	Where string
}

// Reason is why a service keeps an account.
type Reason string

const (
	// ForOwnership: the person holds something in the service that someone
	// else must take over first — a seat, as a messenger organization's
	// primary owner does, or items they own (Count).
	ForOwnership Reason = "ownership"
	// ForLegalHold: a legal hold in the service names the person.
	ForLegalHold Reason = "legal_hold"
)

var (
	// Kept is no reason: the service lets the account go.
	Kept = Keep{}
	// KeptForOwnership keeps the account for what the person holds
	// (ForOwnership).
	KeptForOwnership = Keep{Why: ForOwnership}
	// KeptForLegalHold keeps the account for a legal hold (ForLegalHold).
	KeptForLegalHold = Keep{Why: ForLegalHold}
)

// Of is the keep with how many of the person's things keep the account and
// where they are handed on, which its refusal names and leads to:
// account.KeptForOwnership.Of(files, "/drive/…") for someone who still owns
// files there.
func (keep Keep) Of(count int, where string) Keep {
	keep.Count, keep.Where = max(count, 0), where
	return keep
}

// Keeps says whether the service keeps the account.
func (keep Keep) Keeps() bool { return keep.Why != "" }

// Departure is what a service is asked and told about accounts being
// deleted. A service that keeps nothing of people leaves it empty.
type Departure struct {
	// Keep is asked just before an account is deleted, with the account's ID:
	// Kept lets it go, anything else keeps it. An error keeps it too, as an
	// answer the server couldn't read.
	Keep func(ctx context.Context, userID string) (Keep, error)
	// KeepAtRest is Keep while an administrator has the service off: its file
	// is closed, so it is read as it lies, over what the server hands (Rest),
	// and the answer is the one Keep would give were the service on. A service
	// that sets Keep sets it too, or lets go of whom it keeps while it is off.
	KeepAtRest func(ctx context.Context, rest Rest) (Keep, error)
	// Leave is told that an account is going, just before the server clears
	// its name and photo: the service keeps them for what the person leaves
	// behind in it. It may be told the same again, when the deletion's last
	// step runs again, and gives the same result.
	Leave func(ctx context.Context, departed Departed) error
}

// Rest is what a service that is off is asked of an account over
// (Departure.KeepAtRest).
type Rest struct {
	UserID string
	// File has read use one of the server's data files, by its service's name:
	// the service's own, or one it shares. It lies as the release that last had
	// the service on left it, so read asks only for what every step since the
	// first a service could be turned off at has, and changes nothing. A file
	// that was never made isn't read.
	File func(service string, read func(*sql.DB) error) error
	// Accounts reads the server's accounts (Checks.Accounts).
	Accounts func(ctx context.Context, wanted AccountsWanted) ([]Account, error)
}

// Departed is an account as it was just before it went.
type Departed struct {
	UserID string
	// Name is the name the account showed, "" for none.
	Name string
	// Photo opens the photo the account showed — its bytes and their content
	// type, or a nil reader once it is gone — and is nil for an account that
	// showed none (a drawn icon or its first letter).
	Photo func(ctx context.Context) (io.ReadCloser, string, error)
}
