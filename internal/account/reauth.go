package account

import "errors"

// A service may have its person prove again that it is them, as the server's
// own reset does, with their password, a passkey or a 2-step verification
// code, for one of two kinds of things:
//
//   - Right before what can't be taken back — a workspace deleted for good —
//     (Checks.TakeReauth). An account with none of those ways goes through the
//     outside login it comes in by again, and one without such a login (the
//     desktop app's own owner) types the server's name instead: a last look at
//     what it is about to do.
//   - To go into a place that holds a whole organization — its admin
//     console — (Checks.TakeReauthToOpen). An account with none of those ways
//     has nothing to prove itself with but being signed in, which its request
//     shows already, and at most a login no app's window opens: it goes in
//     unasked, unless its company made it. What can't be taken back in there
//     takes a proof of its own, with Checks.TakeReauth.
//
// The proof is the server's to ask and to check, one way for every service
// and both kinds, and a service never reads a password itself:
//
//   - The service's screen asks the shared screen layer to check
//     (shared-web/src/reauth.ts, its window reauthWindow.ts), naming the
//     action, and whether it opens a place. The person answers there, to the
//     server, and the screen gets a proof of it.
//   - The screen sends the proof with the request it is for, in the header
//     ReauthHeader.
//   - The service's handler takes it with Checks.TakeReauth, or
//     Checks.TakeReauthToOpen, naming the same action, right before it acts:
//     nothing else says the person was asked.
//     Refused (ErrReauthRequired), it answers its own error form with the
//     code ReauthRequired, which its screen checks the person on and sends
//     again.
//
// A proof works once, within five minutes, for the action it was made for,
// from the sign-in it was made on. A service names an action by itself and
// what it is, with what it is done to where that matters —
// "messenger.workspace.delete:T0123" —, in ASCII letters, digits and
// ".", ":", "_", "-", "/", 160 of them at most.
//
// A connection's key has no one to prove anything: an agent's request passes
// only as one its person said yes to (Identity.AppYes), so a service that
// takes a proof has the same request wait for the agent's person (app.Service's
// AgentAsks, its AppQuestion with Always and Final), and without that yes it is
// refused. An installed app's passes the same way, where the service takes one
// at all (AppAsks). An app password never passes.

const (
	// ReauthHeader carries the proof with the request it is for.
	ReauthHeader = "X-Leafen-Reauth"
	// ReauthRequired is the code a service's refusal names when the person
	// is to prove again that it is them.
	ReauthRequired = "reauth_required"
)

// ErrReauthRequired is a request without a proof that holds for what it does.
var ErrReauthRequired = errors.New(ReauthRequired)
