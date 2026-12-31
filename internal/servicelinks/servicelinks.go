// Package servicelinks is how a link to one service's thing, put into
// another service, is read: a page, a database, a drive's file or folder
// pasted into a messenger conversation. The thing stays where it is, once;
// the link points at it. Each person who sees the link sees it as the
// service holding the thing lets them — its title and picture where they
// can open it, that they can't where they can't, that it is gone where it
// was deleted (Card). Whoever put the link where people can't open it is
// asked whether to give them access, and a yes gives it within their own
// rights, by the holding service's sharing rules (Share); someone still
// without it asks the thing's owner from the holding service's own screen.
// No service copies another's thing or reads its store: each holding
// service gives a Provider, the server registers them as it starts
// (Register), and a service that shows links calls this package alone
// (Cards, Reach, Share), never asking which service an address is.
//
// A link is read as the request that asks about it is: by the person, their
// agent's key or an installed app acting as them (account.Identity), whom
// the holding service judges as it judges their own requests to it. An app
// learns of a service's things through a link only as far as its person let
// it use that service (Set.UseAppAccess), and the service's own rules about
// apps let it — another service's way is no way around them.
//
// The package keeps to the standard library and the account package, so a
// service built on it carries nothing of another's code.
package servicelinks

import (
	"context"
	"time"

	"leafen.org/leafen/internal/account"
)

// Role is what a person may do with a linked thing, in the words every
// holding service shares: a service whose own roles differ (the pages'
// full access, edit, comment and view; the drive's owner and organizer)
// gives its nearest one, and none above Writer.
type Role string

const (
	// Reader opens and reads it.
	Reader Role = "reader"
	// Commenter reads it and comments on it.
	Commenter Role = "commenter"
	// Writer changes it too.
	Writer Role = "writer"
)

// Rank orders the roles, 0 for none: a role holds those of a lower rank.
func (role Role) Rank() int {
	switch role {
	case Reader:
		return 1
	case Commenter:
		return 2
	case Writer:
		return 3
	}
	return 0
}

// Card is what a link shows one person.
type Card struct {
	// Address is the link as it was asked about.
	Address string
	// Service names the service holding what it names ("pages", "drive").
	Service string
	// Kind is what it names, in its service's own words: the pages' "page"
	// or "database", the drive's "file", "folder" or "shared_drive"; ID is
	// its service's own ID for it. Both are "" for a person who can't open
	// it, as is all that describes it below.
	Kind string
	ID   string
	// CanOpen says the person can open it now, as Role.
	CanOpen bool
	Role    Role
	// CanShare says the person may give others access to it, up to their
	// own Role: whether to ask them when people can't open it.
	CanShare bool
	// Gone says it was deleted — in its service's trash, or gone for good —
	// where its service tells the person so: one in a trash may still open
	// (CanOpen), as its service shows it under its trash's banner. A person
	// who can't open it and isn't told it is gone sees only that they can't:
	// a service says nothing more of a thing to someone it doesn't open to.
	Gone bool
	// Title, Icon (an emoji, or an address on this server the person's own
	// sign-in opens), Thumbnail (such an address too), MimeType, Owner (a
	// name) and Modified describe it, where the person can open it. A link's card shows the
	// thing as its service draws it; the showing service copies none of it
	// to keep, since a thing the person may no longer open would show still.
	Title, Icon, Thumbnail, MimeType, Owner string
	Modified                                time.Time
}

// Said is who said yes to a share: a service gives one only once someone
// was asked and said yes: whoever puts a file in a conversation is asked
// whether to change its permissions.
type Said string

const (
	// SaidByPerson: the person themselves pressed yes on a screen of the
	// service that calls, signed in — no agent's key, no app, no app
	// password. It is not asked again.
	SaidByPerson Said = "person"
	// SaidWhenAsked: the person's agent (a connection's key) or an app
	// acting as them made the request, the server asked them about it and
	// they said yes (account.Identity.AppYes). It is not asked again.
	SaidWhenAsked Said = "asked"
)

// SaidOf is who said yes to a request, as the request's identity shows it,
// for a service that asked about the very request that shares — a press
// of its own screen's yes, or a request of an agent or app that its rules
// (app.Service's AgentAsks, its app rule AppAsks) had the person asked
// about: SaidByPerson for a person signed in themselves, SaidWhenAsked for
// an agent's or app's request they said yes to, "" for one no one was
// asked about.
func SaidOf(identity account.Identity) Said {
	switch {
	case identity.UserID == "":
		return ""
	case identity.Key() || identity.App.ID != "" || identity.PasswordID != "":
		if identity.AppYes {
			return SaidWhenAsked
		}
		return ""
	case identity.SessionID != "":
		return SaidByPerson
	}
	return ""
}

// Share is a share of what a link names, asked of its holding service.
type Share struct {
	// Actor gives it: whoever put the link there, as the request that asks
	// carries them. They give no more than they may give themselves.
	Actor account.Identity
	// Address is the link.
	Address string
	// People are those it is given to, by their account IDs.
	People []string
	// Role is what they get: Reader, Commenter or Writer.
	Role Role
	// Notify asks the holding service to tell them by mail, where its own
	// sharing lets the one who shares choose; one that always tells — the
	// pages tell a person in their inbox of every page shared with them —
	// tells them whatever it says.
	Notify bool
	// Said is who said yes to it (SaidOf).
	Said Said
	// unasked says the actor is an agent whose connection its person set to
	// act without being asked (Set.UseAsking): the server asks them about
	// nothing it does, through any service's way.
	unasked bool
}

// Yes says whether the share may go as far as asking goes: someone said yes
// to it as Said claims, read against who Actor is — a person's own yes
// needs a request of theirs signed in, with no key, app or app password; an
// asked yes one the server asked them about (account.Identity.AppYes) — or
// the actor is an agent whose connection its person set to act unasked,
// which the server tells (Set.UseAsking). A holding service gives nothing
// to a share it says no to: what an agent or an app does through another
// service's way goes through that way's asking first, and a share opens
// something to more people, which is the person's to say. Whether the
// actor may share at all — their role, a key's grade, an app's grant — is
// the holding service's own to read.
func (share Share) Yes() bool {
	switch share.Said {
	case SaidByPerson:
		return SaidOf(share.Actor) == SaidByPerson
	case SaidWhenAsked:
		return SaidOf(share.Actor) == SaidWhenAsked
	}
	return share.unasked && share.Actor.Key() && share.Actor.App.ID == ""
}

// Shared is what a share did: those who can now open it — given access, or
// holding it already — and those it couldn't give to, each with why.
type Shared struct {
	Given   []string
	Refused map[string]Refusal
}

// Reason is why a share, or a part of it, was refused, in the words every
// holding service shares; the screen that asked words it in its own way.
type Reason string

const (
	// Unasked: no one said yes to it (Share.Yes) — an agent's or app's
	// request its person wasn't asked about.
	Unasked Reason = "unasked"
	// NotPermitted: the actor may not give it — they can't share the thing,
	// or not with this role.
	NotPermitted Reason = "not_permitted"
	// Policy: the holding service's or its organization's rules keep it from
	// that person — sharing outside the organization or with guests turned
	// off, a data protection rule, a block between the two.
	Policy Reason = "policy"
	// Full: the thing is shared with as many people as it may be, or would
	// be with these; a group or the organization reaches more.
	Full Reason = "full"
	// NoAccount: no account of the server that may be given it has that ID.
	NoAccount Reason = "no_account"
	// Deleted: what the link names was deleted, or names nothing.
	Deleted Reason = "deleted"
	// Failed: anything else, which Message says.
	Failed Reason = "failed"
)

// Refusal is why someone couldn't be given access, or, as a Share's error,
// why no one could: the shared Reason, the holding service's own code for
// it (the Drive API's reason, the pages' error code) and its words, in
// English.
type Refusal struct {
	Reason  Reason
	Code    string
	Message string
}

func (refusal Refusal) Error() string {
	if refusal.Message != "" {
		return refusal.Message
	}
	return "the share was refused: " + string(refusal.Reason)
}

// Provider is what a holding service gives for the links to its things.
// Each address it is handed is a path of the server's own — the address
// with this server's origin taken off (Set), its query and anchor kept.
// Who asks is the request's identity, as it came to the service that shows
// the link: the service judges it as it judges their own requests — whether
// it is on for them, what an administrator lets an agent's key or an app do
// there, what of its things an app reaches. An app comes to it only once its
// person let it use the service (Set.UseAppAccess).
type Provider struct {
	// Service names it, as Card.Service, by the name an app is let use it
	// by (account.AppAccess).
	Service string
	// Claims says whether a path is one of its things' addresses, by its
	// shape alone: what it names, and whether anyone can open it, Cards
	// says.
	Claims func(path string) bool
	// Cards is what the paths show the viewer: a card for each, in their
	// order. One naming nothing the service knows, or nothing the viewer's
	// way in reaches, is a card with no ID, which they can't open.
	Cards func(ctx context.Context, viewer account.Identity, paths []string) ([]Card, error)
	// Reach is those of the people, by their account IDs and in their
	// order, who can't open what the path names, told to the one who asks
	// as the service lets them ask — a refusal (a Refusal as its error)
	// where it wouldn't answer their own request. It is asked only once the
	// one who asks can open it themselves, as their card says (Set.Reach
	// reads it first): who can't open a thing is told to no one it isn't
	// open to, whichever service holds it. Whether each can open it
	// is all it asks of them — none of what a card says of it, its title,
	// its owner or their role, is read for anyone —, and they are judged
	// together: what is the same for all of them is read once, so a
	// conversation of many people costs one check of access for each.
	Reach func(ctx context.Context, asker account.Identity, path string, people []string) ([]string, error)
	// Guests, when set, is those of the people — some who can't open what the
	// path names — whom access to it brings into its organization as guests,
	// or finds one of there: said before it is given, as giving it does more
	// than open the one thing. It is asked as Reach is, for someone who may
	// share it (their card's CanShare) alone. A service with no guests of its
	// own has none.
	Guests func(ctx context.Context, asker account.Identity, path string, people []string) ([]string, error)
	// Share gives Share.People access to what Share.Address (a path) names,
	// by the service's own sharing rules and no more than the actor may
	// give, once someone said yes to it (Share.Yes): a refusal of the whole
	// share is a Refusal as its error.
	Share func(ctx context.Context, share Share) (Shared, error)
	// Decide, when set, answers one of its requests for access (Request.ID)
	// as a grantor answered it in another service (Set.Decide), by its own
	// approval; without it, its requests are answered on its own screens.
	Decide func(ctx context.Context, grantor account.Identity, id string, approve bool) error
}
