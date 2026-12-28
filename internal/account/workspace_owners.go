package account

import (
	"context"
	"errors"
)

// WorkspaceOwners is how the server's owner looks after the seat of primary
// owner of a service's workspaces, which each have one: whoever holds it may
// be gone, or sign in no more, and nobody else in there can hand it on
// (app.Service's WorkspaceOwners, for a service that has such a seat). The
// server alone asks, for its owner, who has shown again it is them. The
// service says of a workspace its name, and of its people their names and
// roles: nothing of what is in it.
type WorkspaceOwners struct {
	// List are the service's workspaces, by name.
	List func(ctx context.Context) ([]OwnedWorkspace, error)
	// Heirs are who may be made a workspace's primary owner. An error is
	// ErrNoSuchWorkspace for none.
	Heirs func(ctx context.Context, ask HeirsAsked) (Heirs, error)
	// HandOn makes someone a workspace's primary owner, whoever was one of
	// its owners from then on, and keeps a line of it in the workspace's own
	// record. What it answers tells those it is about, once the server has
	// kept its line too. It refuses one who can't be (ErrNotAnHeir), and
	// whoever asks as long as another may be (ErrOtherHeirs), as they are at
	// the very change.
	HandOn func(ctx context.Context, hand WorkspaceHandOn) (told func(context.Context), err error)
}

// Why a workspace isn't handed on.
var (
	ErrNoSuchWorkspace = errors.New("no such workspace")
	ErrNotAnHeir       = errors.New("not an active full member of the workspace, or its primary owner already")
	ErrOtherHeirs      = errors.New("the workspace has another active full member")
)

// OwnedWorkspace is a workspace as the server's owner finds it.
type OwnedWorkspace struct {
	ID, Name string
	// Owner is its primary owner's name, "" for none.
	Owner string
	// OwnerActs is whether they are in it and their account may act.
	OwnerActs bool
}

// HeirsAsked is whose heirs are asked for, by whom (an account), narrowed to
// names that hold Find, at most Most.
type HeirsAsked struct {
	Workspace, By, Find string
	Most                int
}

// Heir is someone who may be made a workspace's primary owner: a full member
// of it whose account may act, no guest, nobody only invited. ID is the
// service's own for them.
type Heir struct {
	ID, Name, Role string
	// FullName and Joined tell apart those of a workspace who go by one name:
	// their name in full where they go by another, and when they came to it (in
	// Unix seconds). "" and 0 for one whose name is theirs alone.
	FullName string
	Joined   int64
	// Apart is what tells one from another when even those are the same: their
	// account's address, or their ID here where it has none. "" for one the
	// rest tells apart.
	Apart string
}

// Heirs are who may be made a workspace's primary owner. Whoever asks isn't
// among them while anyone else may be: as its primary owner they would reach
// what its people wrote to each other. With nobody else they are the only one
// (Alone).
type Heirs struct {
	Workspace OwnedWorkspace
	People    []Heir
	Alone     bool
	// Asker is whoever asks, their ID there, where they aren't among People
	// for others being: "" for anyone else.
	Asker string
	// More says there are others than People.
	More bool
}

// WorkspaceHandOn is a workspace handed on by the server's owner (By) to one
// of its Heirs (To, their ID there).
type WorkspaceHandOn struct {
	Workspace, To string
	By            Account
	// Keep keeps the server's own line of it, once the service has made sure
	// it can be and right before it is: it isn't, where Keep fails.
	Keep func(workspace OwnedWorkspace, to string) error
}
