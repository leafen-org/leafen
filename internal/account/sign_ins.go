package account

import (
	"errors"
	"time"
)

// A person's sign-ins are the server's, one for every service: how they
// signed in, and the sign-ins that keep them signed in now. A service reads
// them, and ends them, only by Checks (SignIns, Sessions, EndSessions,
// SessionLimits), each asked as the one its request carries (Identity) —
// never by reading the server's records itself. How long a sign-in lasts is
// set on the server's own page, never in a service.
//
// What the one asking gets is the server's own rule for them, in one place:
//   - A person signed in, or the person's agent by a key at GradeAdmin,
//     reads them; an installed app (Identity.App), a program signed in by an
//     app password, and a key below GradeAdmin read none, as on the server's
//     own pages.
//   - A key reads no address, country or user agent — Device names the
//     device as the screen does —, and in place of a session's ID a handle
//     made for that key alone, which EndSessions takes from it.
//   - Whose a service shows them to is the service's to decide, as it is
//     for Checks.Accounts: they are the whole server's.
//   - Only the person themself, the server's administrator, or an
//     administrator of the SSO connection that manages the person ends a
//     person's sign-ins — the connection's administrator only those the
//     server's managed-users page lets them sign out: none of the server's
//     administrators, the connection's own, or the owners of the
//     organizations its people work in. No administrator ends the server
//     owner's but the owner. An end of another's is kept in the server's
//     audit log, as one made on the server's page is. A service asks a key's
//     person before it ends anyone's, as the server's page does, by its
//     AgentAsks.

// SignInWay is how an account signs in, as a list of people says it in one
// word.
type SignInWay string

const (
	// SignInPassword is by the account's password alone.
	SignInPassword SignInWay = "password"
	// SignInTwoFactor is through a second factor too, as Checks.SecondFactor
	// reads it: a 2-step code or a passkey.
	SignInTwoFactor SignInWay = "two_factor"
	// SignInSSO is through a provider's sign-in, a company's SAML or OIDC
	// connection's or the Google login's — whatever second factor the provider
	// asked.
	SignInSSO SignInWay = "sso"
	// SignInDevice is by its devices alone, each joined by a code or by the
	// invitation that made the account: nobody chose it a password.
	SignInDevice SignInWay = "device"
)

// Client is what a sign-in was made with.
type Client string

const (
	// ClientBrowser is a browser — or Leafen's app on a computer whose sign-in
	// the server kept before it noted the app's window.
	ClientBrowser Client = "browser"
	// ClientDesktop is Leafen's app on a computer (macOS, Windows), told by
	// the window it signed in from, as its user agent is a browser's. Any
	// program can claim that window, so it says where a sign-in came from and
	// never what anyone may do.
	ClientDesktop Client = "desktop"
	// ClientAndroid and ClientIOS are a phone's or a tablet's, its app or its
	// browser, by the system its user agent names.
	ClientAndroid Client = "android"
	ClientIOS     Client = "ios"
	// ClientApp is a program outside Leafen that signed in with one of the
	// person's app passwords (a WebDAV client): it has no session to end;
	// its password is taken back on the person's account page.
	ClientApp Client = "app"
)

// SignIn is a person's sign-ins from one device — one program at one
// address —, as Checks.SignIns groups them.
type SignIn struct {
	UserID string
	// First and Last are when the first and the last of them signed in, and
	// Count how many there were.
	First, Last time.Time
	Count       int
	// Used, in Checks.SignInDays alone, is when a sign-in from the device was
	// last used, on the line of the day that was; zero on any other's.
	Used   time.Time
	Client Client
	// Device names the device as the server's screens do ("macOS ·
	// Chrome", "macOS · Leafen app"), "" for one its user agent doesn't say.
	Device string
	// UserAgent and IP are as the sign-in came — IP "" where the server
	// never learned it (a container's network hid it) — and Country the
	// country of IP, "" where it has none known. All three are "" for a
	// key's request.
	UserAgent, IP, Country string
}

// Latest is the last there is of the device on the line: a sign-in, or a use.
func (one SignIn) Latest() time.Time {
	if one.Used.After(one.Last) {
		return one.Used
	}
	return one.Last
}

// Session is a sign-in that keeps its person signed in now: a browser's,
// or a device's that joined their account.
type Session struct {
	// ID names it to EndSessions; to a key, a handle made for that key alone.
	ID     string
	Client Client
	// Device, UserAgent, IP and Country are as SignIn's.
	Device                 string
	UserAgent, IP, Country string
	// Created is when it signed in, LastUsed when it was last used.
	Created, LastUsed time.Time
	// Proved is when its person last proved it is them: as it signed in, or,
	// of a device or an app carried on from another sign-in, as that one did.
	// Zero where no one did, or it isn't known. Of an account with no way to
	// prove itself at this address it is Created: asked, its person would
	// have nothing to answer with.
	Proved time.Time
}

// SessionKind is which of a person's sessions EndSessions ends when none
// are named.
type SessionKind string

const (
	// SessionsAll is every one.
	SessionsAll SessionKind = "all"
	// SessionsMobile is a phone's or a tablet's (ClientAndroid, ClientIOS).
	SessionsMobile SessionKind = "mobile"
	// SessionsWeb is every other: browsers' and Leafen's app's on a computer
	// (ClientBrowser, ClientDesktop).
	SessionsWeb SessionKind = "web"
)

// SessionLimits are how long a person's sign-ins last, as the server's
// sign-in rules have them for that person now.
type SessionLimits struct {
	// Browser is how long a browser's sign-in lasts unused: each day it is
	// used it is renewed for as long again.
	Browser time.Duration
	// Device is how long the sign-in of a device that joined the account (an
	// app's) lasts, 0 for until it is ended.
	Device time.Duration
	// Most, when not 0, is the longest any sign-in of theirs lasts from when
	// it was made, whatever its use: what the sign-in connection that
	// manages them asks.
	Most time.Duration
}

// MostSignIns is the most one page of Checks.SignIns holds.
const MostSignIns = 1000

var (
	// ErrSignInsNotAllowed refuses the one asking: an installed app, an
	// app password's program or a key below GradeAdmin, reading or ending
	// anyone's sign-ins; anyone but the person, the server's administrator
	// and an administrator of the SSO connection that reaches them ending a
	// person's; an administrator other than the owner ending the server
	// owner's; an account that may no longer act.
	ErrSignInsNotAllowed = errors.New("not allowed to read or end these logins")
	// ErrNoSession refuses an end that names a session that isn't one of
	// the person's open ones, or a person who isn't one of the server's: none
	// of those named is ended.
	ErrNoSession = errors.New("no such session of the person's is open")
	// ErrSessionKind refuses an end that names sessions and a kind both, or
	// neither, or a kind there isn't.
	ErrSessionKind = errors.New("name the sessions, or a kind of them: all, mobile or web")
)
