// Package account is who a request is, for the services that sit beside
// Leafen's documents (internal/app): the one thing about a person every
// service shares. The server decides it before any service's handler runs,
// with the same sign-in and key checks the documents use, and hands the
// service the person it found in the request's context; a service reads it
// with FromRequest and never signs anyone in itself. What a service may ask
// further about a person — whether the account may act, whether its sign-ins
// went through a second factor, whether it is the server's administrator,
// which account an address names, which language they read Leafen in,
// whether the sign-in a request came with still holds, how they signed in
// and which sign-ins keep them signed in (sign_ins.go) — comes
// as Checks when the service's routes are wired, with the address the server
// answers at and the links by which the service's own invitations let
// someone new in (invitations.go).
//
// The package keeps to the standard library, so a service built on it
// carries nothing of the documents' code or of PocketBase.
package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"
)

// Identity is the person a request acts as.
type Identity struct {
	// UserID is the account's ID, the one ID every service names a person by.
	UserID string
	// Name and Email are the account's as the request found it; Email is ""
	// for an account without one.
	Name, Email string
	// SessionID names the sign-in the request carried — a browser's or a
	// device's that joined the account — and ConnectionID the connection
	// whose key it carried instead (an agent connection, reaching all its
	// person's workspaces). PasswordID names, instead of either, the app
	// password a program outside Leafen signed in with, on a path of the
	// service's that takes them (a WebDAV client's, which can send nothing
	// but a name and a password). One of the three is set.
	SessionID, ConnectionID, PasswordID string
	// Grade is what the connection's key may do now, "" for a request that
	// carried none: a person signed in, or by an app password, does whatever
	// they may.
	Grade Grade
	// App is the installed app that made the request as the person, when one
	// did (Apps): the server has held it to what the person let it do. A
	// request a person made themselves has none.
	App App
	// AppYes says the person was asked about this very request — the app's
	// (AppAsks), or their agent's (app.Service's AgentAsks) — and said yes: what the service refuses an app unasked, it
	// does. The question told them what it does, so a service that judges by
	// what a request would change (AppQuestion, ErrAppUnasked for one that
	// changes nothing to ask about) refuses one that changed since without it.
	AppYes bool
}

// Key says whether the request carried one of its person's connections' keys
// rather than a sign-in.
func (identity Identity) Key() bool {
	return identity.ConnectionID != ""
}

type identityKey struct{}

// NewContext is a context carrying who its request is.
func NewContext(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, identity)
}

// FromContext is who the request a context belongs to is, false when it
// carried no sign-in or key: whether a route answers such a request is the
// service's own to decide.
func FromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityKey{}).(Identity)
	return identity, ok && identity.UserID != ""
}

// FromRequest is who a request is, as FromContext reads it.
func FromRequest(request *http.Request) (Identity, bool) {
	return FromContext(request.Context())
}

// Checks are the server's further checks about a person, which a service is
// handed when its routes are wired, and the address the server answers at.
// Each check reads the server's own record of the account at the moment it is
// asked; an error is a read that failed, never a refusal.
type Checks struct {
	// MayAct is false for an account the server's administrator turned off,
	// an organization suspended, or one being deleted: its sign-ins and keys
	// stop and nothing should reach it.
	MayAct func(ctx context.Context, userID string) (bool, error)
	// SecondFactor is true when the account's sign-ins went through a second
	// factor — a 2-step code, a passkey or its sign-in provider's assurance —
	// as the server's own rule for asking one reads them: what a service asks
	// before letting in someone a rule asks it of.
	SecondFactor func(ctx context.Context, userID string) (bool, error)
	// SignInWays is how each of the people named signs in (SignInWay), by
	// their ID, as one question however many they are: for a service's own
	// list of its people, which its administrators alone read. What a rule
	// asks of someone's sign-in is SecondFactor's to say, never this.
	SignInWays func(ctx context.Context, userIDs []string) (map[string]SignInWay, error)
	// Administrator is true for the server's administrator.
	Administrator func(ctx context.Context, userID string) (bool, error)
	// StillUsed is what is still open to an account that by, who looks after
	// the asking service's people, just took out of it: the server's other
	// services the account uses, by name alone. There are none for an account
	// that may not act (MayAct), and a service that is off, or doesn't answer,
	// isn't named; nor is the messenger, the one that asks today. A service
	// asks it once it has checked that by may take the account out, and only of
	// one its own people know has come: an answer for an address invited would
	// say that it has an account here. An installed app is told nothing.
	StillUsed func(ctx context.Context, by Identity, userID string) (StillUsed, error)
	// AccountByEmail is the account an address names, found as the server's
	// sign-in finds one: the address read as a sign-in reads it, whatever
	// its case and the spaces around it, among the addresses the server has
	// proven its accounts' — one an account only claimed names nobody — and
	// only an account that may act (MayAct) and is a person's, never an
	// app's. found is false for an address that names no such account.
	//
	// It is for a service's decisions inside it, such as whether a share
	// with an address reaches an account now or waits for one to come.
	// Whether an address has an account on the server is the server's to
	// keep: a service never hands what it finds out — no route answers
	// whether an address has an account, nor names the account an address
	// found. What its own answers show a person of a decision made with it —
	// whether a share that waits for an address looks different from one
	// that reached an account — is the service's to decide.
	AccountByEmail func(ctx context.Context, email string) (userID string, found bool, err error)
	// InviteAddress makes the link of an invitation of the service's, or
	// finds the one it has: the sign-in screen's address, opened with the
	// invitation, which comes back to the invitation's place. Someone new
	// gives the name others see and is in, where sign-up is closed too;
	// someone with an account here logs in, or is already; then the service
	// is told who came (Invitations.Arrived) and they go on to the place.
	//
	// The link is a path of the server's: the service writes the server's
	// address before it — PublicOrigin for someone reading it on a screen,
	// delivery's LinkOrigin in a mail. It is for the person invited, or for
	// whoever sends it to hand on: never in a log, nor in an answer to
	// anyone else. One mailed to its address through delivery (Queued.Address)
	// proves the address there; one copied from a screen proves nothing about
	// it, as the documents' own.
	//
	// Nothing in its answer, nor in how long it takes, says whether the
	// address has an account: InviteAddress doesn't look. An invitation's
	// link stays the same while it works; past its time a new one is made.
	// ErrInvitedAddress refuses an Email that is no address; any other error
	// is a service that registered no Invitations.Waits, a Next outside the
	// service's path, an account in By that may not act, or a write that
	// failed.
	InviteAddress func(ctx context.Context, invitation AddressInvitation) (link string, err error)
	// OnlyHere says whether the computer the server runs on alone reaches it:
	// a desktop app's own server, its access from elsewhere off. A service
	// then opens no port of its own on the computer's network.
	OnlyHere func() bool
	// Memory is the memory the server plans for, in bytes: its container's
	// limit, else the one its administrator set, else a share of the
	// computer's — the one plan the documents' caches and connections are
	// sized by. What a service lets be held at once (room for what other
	// servers send, pictures being drawn) is a share of it too, so a small
	// server holds less and a large one what it always had.
	Memory func() int64
	// Window marks a piece of the service's background work as under way
	// (Checks.Begin), asked for one someone asked for (BeginAsked): the server
	// gives every service its own.
	Window func(work, item string, size int64, asked bool) (over func(), err error)
	// WorkHeld says whether the server holds the work it does on its own time:
	// its data moved to another server, it follows one as its standby, or its
	// standby may have taken over. That server does the work, or may, so a
	// service begins none of its own — what falls due, what it runs again,
	// what it keeps running — and goes on from where it was once it says no.
	WorkHeld func() bool
	// MadeAt is a moment this program was made after, zero where that isn't
	// known: a clock that says an earlier one is wrong.
	MadeAt time.Time
	// DataHistory is where the server's data came from (DataHistory), read as
	// a service's file opens and nothing of its waiting work has begun.
	DataHistory func(ctx context.Context) (DataHistory, error)
	// PublicOrigin is the server's address as the answer to a request names
	// it, the address the documents' own answers carry: the one its
	// administrator wrote, else the way out the request came by (a tunnel's),
	// else the address the request was made to — https where a proxy in front
	// of the server ended https, as the server alone decides from the proxies
	// it trusts — with no slash at its end. A service names the server by it
	// wherever its answer gives a client an address to go on at (a live
	// connection's, its own place), never by the request's Host or a
	// forwarding header it reads itself, which behind a proxy that ends https
	// said http. An error is a request whose Host names no address.
	PublicOrigin func(request *http.Request) (string, error)
	// OutwardOrigin is the server's address as someone writes it elsewhere — a
	// webhook's at an outside service, the return address of an outside login
	// —, wherever they opened the server to read it: the chosen or written one,
	// else PublicOrigin's.
	OutwardOrigin func(request *http.Request) (string, error)
	// HandOnOrigin is the address of a link someone makes to hand on to
	// others, as they ask for it with a request: the server's public one, as
	// its mails' links carry it, else the one the request was made to — a
	// home's or an office's network opens that too —, "" where the server's
	// own computer alone opens it, and a link would open nothing for whoever
	// it is sent to.
	HandOnOrigin func(request *http.Request) string
	// KnownOrigin is the server's address for what someone other than whoever
	// asks reads, or what is kept: a mail a request sets going, a link in what
	// is written for others. Anyone can write any Host on a request, so where
	// PublicOrigin and HandOnOrigin answer with the address it was made to, this
	// one does only for one the server knows as its own; else it is the server's
	// chosen or written one, or the one its administrators last opened it at,
	// "" for none known. elsewhere is HandOnOrigin's kind of link, for people
	// at other computers: "" where this one alone opens it.
	KnownOrigin func(request *http.Request, elsewhere bool) string
	// RootNameHeld says whether a name right under the server's address, as
	// "tv" in /tv, is Leafen's own — a screen's, a route's, a service's, a word
	// kept for one, or one that reads as Leafen asking someone to log in —, so
	// none of an installed app's (internal/app/root_names.go).
	RootNameHeld func(name string) bool
	// FrameOrigins are the server's addresses a page it answers with, kept in
	// a frame with no origin, finds its own files at: PublicOrigin's and the
	// one the request came in on, which differ where the server is opened at
	// another of its addresses. The documents' own frames name their files by
	// the same.
	FrameOrigins func(request *http.Request) ([]string, error)
	// Accounts reads the server's accounts — people's, never an app's, and
	// none deleted or going — by address, a page at a time (AccountsWanted),
	// as the server's own list of its users has them. They are the whole
	// server's: a service that shows them to anyone but the server's
	// administrator, or an app an administrator let read people, keeps to its
	// own rules of whom a person sees.
	Accounts func(ctx context.Context, wanted AccountsWanted) ([]Account, error)
	// AccountsVersion changes whenever anything Accounts reads, or who is in
	// the company's groups, does: a service compares it with the one it saw
	// last to know whether to read them again. It says nothing else.
	AccountsVersion func(ctx context.Context) (string, error)
	// Language is the language a person reads Leafen in, by its code ("ko",
	// "en", "ja", "zh-Hans" …), by the server's one rule for it: the language
	// they chose; for one who follows their device or chose none, the first
	// their own request names that Leafen speaks, when ctx is that request's (a
	// service passes its request's context, and its mail and pushes, written with
	// no request, pass none); then the one they last read Leafen in on a screen;
	// then the server's, its administrator's choice as they set it up; then
	// English. What a service writes in Korean and English alone — its mail,
	// its pushes — is in delivery.WrittenLanguage of it, as the documents'
	// are.
	Language func(ctx context.Context, userID string) (string, error)
	// Languages is Language for each of the people named, by their ID, as one
	// question however many they are.
	Languages func(ctx context.Context, userIDs []string) (map[string]string, error)
	// LanguageAsked is Language for a request of someone with no account: the
	// first it names that Leafen speaks ("ko" for ko-KR, "zh-Hant" for zh-TW),
	// "en" where it speaks none of them; for one that names none the
	// server's, then English.
	LanguageAsked func(request *http.Request) string
	// CardLanguage is the language the card of a link to the server speaks
	// where someone with no account reads it, by its code, as the server's own
	// card does: that of the person who set the server up, as a messenger that
	// reads the link for its people says none of theirs; else LanguageAsked's.
	CardLanguage func(request *http.Request) string
	// EmailNotices is what a person chose of activity emails in Settings ›
	// Notifications, for every service that mails them its activity: whether
	// they get them at all ("Activity in my workspace"), and whether even
	// while they use Leafen, at once ("Always send email notifications").
	EmailNotices func(ctx context.Context, userID string) (on, always bool, err error)
	// Clock is the time zone a person reads times in — theirs in Settings,
	// else the server's — for what a service does or writes by their day.
	Clock func(ctx context.Context, userID string) *time.Location
	// DateFormat is the format a person has days in, as they chose it in
	// Settings: "full", "short", "month_day_year", "day_month_year",
	// "year_month_day", or "relative" to today (internal/datewords).
	DateFormat func(ctx context.Context, userID string) string
	// SessionAlive is whether the sign-in a request came with
	// (Identity.SessionID, ConnectionID or PasswordID) still signs its person
	// in, as the server reads it on each of their requests: a browser's or a
	// device's sign-in until it is logged out — that one alone, or every one
	// of the person's at once —, expires or is ended for them; a
	// connection's key until the connection is removed, its key expires or an
	// organization its person is in refuses the key by its key policy, or
	// while it may do less than the identity's Grade, where that says one —
	// what the thing kept open does, or could as it was opened;
	// an app password until it is taken back; none of them for an account
	// that may no longer act (MayAct). A service that keeps something open
	// for a sign-in, such as a live connection, asks it again from time to
	// time, as it asks MayAct, and ends what a sign-in no longer alive kept
	// open, leaving the person's other sign-ins theirs.
	SessionAlive func(ctx context.Context, identity Identity) (bool, error)
	// MaySendOutside is whether that sign-in may write now where people
	// outside the organization read: not one an agent has within a day of its
	// having read what came from outside, whose requests are asked about one
	// by one (app.Service's AgentSends). What a service keeps open for a
	// sign-in and writes by, such as an editor, asks it each time.
	MaySendOutside func(ctx context.Context, identity Identity) (bool, error)
	// GivenNow are the links that give some of a service's things, of a kind it
	// shares (bringin.Kind), as they are now: what is written there goes to
	// whoever has them.
	GivenNow func(ctx context.Context, kind string, ids []string) ([]OutsidePlace, error)
	// AskedOutside is whether the person of such a sign-in's agent said yes to
	// a place a service named (OutsidePlace's ID, no address), for the day a
	// yes holds or for the very request ctx is of: what a request sets off
	// asks it, to send to no other.
	AskedOutside func(ctx context.Context, identity Identity, service, place string) (bool, error)
	// SignIns are the sign-ins of the people named, as by may read them
	// (sign_ins.go): each person's from one device grouped (SignIn), newest
	// last sign-in first, those whose last came before before (none when it
	// is zero), at most limit of them (MostSignIns for a limit under 1 or
	// over it). The next page asks before the last one's Last. Only sign-ins that went through are there,
	// an app password's too; none named reads none.
	SignIns func(ctx context.Context, by Identity, userIDs []string, before time.Time, limit int) ([]SignIn, error)
	// SignInDays are the same sign-ins by the day, as days are in zone: one
	// for each device on each day it signed in on, and on the day it was last
	// used (SignIn.Used), whose Count is 0 where it signed in on another. The
	// newest first by SignIn.Latest, those whose Latest came before before; the
	// next page asks before the last one's Latest.
	SignInDays func(ctx context.Context, by Identity, userIDs []string, zone *time.Location, before time.Time, limit int) ([]SignIn, error)
	// Sessions are the sign-ins that keep a person signed in now, as by may
	// read them, most lately used first.
	Sessions func(ctx context.Context, by Identity, userID string) ([]Session, error)
	// EndSessions ends a person's sessions as by asks, if by may
	// (ErrSignInsNotAllowed): those named by their ID (by a key, its
	// handles), with kind "", or every one of a kind — the one by's own
	// request came with too, when it is among them. Their devices are signed
	// out at once, and each service's open connections end as SessionAlive
	// says no; the person's keys and app passwords stay.
	EndSessions func(ctx context.Context, by Identity, userID string, sessionIDs []string, kind SessionKind) error
	// SessionLimits are how long a person's sign-ins last. Only the server's
	// page changes them.
	SessionLimits func(ctx context.Context, userID string) (SessionLimits, error)
	// SignInPosture is how the server lets in the people named, answered to
	// the server's administrator alone (ErrNotServerAdministrator): the
	// person, or their agent by a key at GradeAdmin, never an installed app.
	SignInPosture func(ctx context.Context, by Identity, userIDs []string) (SignInPosture, error)
	// TakeReauth takes the proof a request carries (ReauthHeader) that its
	// person showed again it is them for action, right before the service does
	// what can't be taken back (reauth.go). It is nil once for each proof,
	// and for a key's request only where the key's person said yes to this
	// very one (Identity.AppYes); ErrReauthRequired otherwise.
	TakeReauth func(request *http.Request, action string) error
	// TakeReauthToOpen is TakeReauth for going into a place, such as an
	// organization's admin console, rather than for what can't be taken
	// back (reauth.go): the same, but nil without a proof for a person
	// signed in whose account has nothing to prove itself with.
	TakeReauthToOpen func(request *http.Request, action string) error
	// Apps are how installed apps act as the people who let them.
	Apps Apps
	// AppTables are installed apps' own places in the pages (app_tables.go).
	AppTables AppTables
	// CompanyGroups are all of the company's groups — lists of people its
	// directory sends over SCIM or its administrators keep, under its sign-in
	// connections or the server's own, not permissions — which each service
	// uses its own way.
	// They are the server's, as its sign-in connections are, and a server may
	// hold several companies: this is for what only the server's
	// administrator reads (who may use an app), for checking or naming a
	// group already chosen where nobody else learns of it, and for a service
	// whose one organization is everyone on the server — the drive and the
	// office, where an administrator narrows who finds which people and
	// groups (internal/directory). Every other place that shows groups to
	// anyone, or takes one from them, asks CompanyGroupsAmong instead.
	CompanyGroups func(ctx context.Context) ([]CompanyGroup, error)
	// CompanyGroupsAmong are the company's groups at least one of the people
	// named is in, by name, each with how many of those people are in it
	// (CompanyGroup.Members). It is the one rule of whom a service shows a
	// group to: an organization or a workspace names its own people and gets
	// the groups it may show, choose from and look up by ID — one without
	// any of its people isn't there, neither its name nor its size —, and
	// counts none of another company's people. Naming ten thousand people is
	// one question. What it answers may have changed when AccountsVersion or
	// the organization's own people have.
	CompanyGroupsAmong func(ctx context.Context, people []string) ([]CompanyGroup, error)
	// InCompanyGroups are the ids of the company's groups a person is in now.
	InCompanyGroups func(ctx context.Context, userID string) ([]string, error)
	// TellAdministrators puts a notice about one of a service's apps in each
	// of the server's administrators' inbox, and so in their mail and push as
	// their settings say: that it stopped, that its signing key was revoked,
	// or that a member asks to let it take guests (AppNotice).
	TellAdministrators func(ctx context.Context, notice AppNotice) error
	// TellPeople puts a notice about one of a service's apps in the inbox of
	// each of the people named, as TellAdministrators does the
	// administrators': what came of something they asked of them.
	TellPeople func(ctx context.Context, userIDs []string, notice AppNotice) error
	// TellAdded tells each of the people named that they were put in a
	// workspace of the service's (AddedNotice): in their inbox, and in their
	// mail and push as their settings say.
	TellAdded func(ctx context.Context, userIDs []string, notice AddedNotice) error
	// Seal locks a secret a service keeps in its own file — an app's secret
	// an administrator gave, an outside sign-in's token, a credential a
	// person gave — with the server's administrator settings key, as the
	// documents' own secrets are, so a backup keeps it sealed. Unseal opens
	// one; it fails for a value sealed under another key (a restore on
	// another server), which the service asks for again.
	Seal   func(value string) (string, error)
	Unseal func(sealed string) (string, error)
	// Returns are the return addresses the services of the outside logins have
	// for this server (SignInReturns).
	Returns SignInReturns
	// ServerName is what the server is called — one name every service
	// calls the whole server by where it names it, as the documents' start
	// screen and Server admin do: the messenger's organization, the drive's
	// and the office's. It is the name the server's administrator gave it
	// (given), else the friendly alias every server is made with, as a
	// person reading language reads it ("ko" Korean, any other English); a
	// service naming the server to no one in particular passes "".
	ServerName func(ctx context.Context, language string) (name string, given bool, err error)
	// RenameServer names the server, as its administrator does in Server
	// admin — what a service's own place for its organization's name writes,
	// so the name stays one: by the person the request is (FromContext),
	// who must be the server's administrator (ErrNotServerAdministrator).
	// "" gives the server back its alias; a name is one line of at most 40
	// letters (ErrServerNameInvalid).
	RenameServer func(ctx context.Context, name string) error
	// AppsThroughServer is the server's "Apps connect only through this
	// server" (Server admin › Apps): while it is on no installed app's screen
	// reaches an outside address directly, only its worker through the relay.
	AppsThroughServer func(ctx context.Context) (bool, error)
	// DiskRoom is how many bytes may still be written on the disk the server's
	// data is on before the server is short of room for its people's own
	// writes; known is false where the free space can't be read.
	DiskRoom func() (bytes int64, known bool)
	// NoteAdministered keeps a line in the server's audit log of what was done
	// to an installed app (Administered), naming the agent it came through
	// where ctx is that request's.
	NoteAdministered func(ctx context.Context, line Administered) error
	// ServiceStanding is how a service of the server's stands, by its name,
	// and TurnOnService turns one that is off on for everyone, for the
	// administrator by, naming the agent it came through where ctx is that
	// request's: nil once it answers, ErrServiceComing while it is still
	// coming, else why it stays off (ServiceStaysOff).
	ServiceStanding func(name string) ServiceStanding
	TurnOnService   func(ctx context.Context, name, by string) error
	// AppsDiskLow says the apps are to keep nothing new: the disk the
	// server's data is on, or with files the one stored files are on, is
	// nearer to full than the line drawn for them, which is before the one
	// people's own uploads stop at. It is read a few times a minute at most,
	// so it may be asked at every write; nil, or a disk that can't be read, is room.
	AppsDiskLow func(files bool) bool
	// MayLeave says whether something an app sends past Leafen — a call, a
	// page it opens, a mail — may leave by the data rules (DLP) of the
	// organizations it may be from: those the person userID is in, or for the
	// app's own ("") every one on the server.
	MayLeave func(ctx context.Context, userID string, what Leaving) (bool, error)
	// AppPictures says why an installed app, acting as someone (Identity.App),
	// may not write what shows pictures from these addresses outside, "" where
	// it may: whoever looks has them read from there, so it is a way out for
	// what the app sees, and goes only where the administrator lets the app
	// go. Nil where no app is installed on the server.
	AppPictures func(ctx context.Context, person Identity, addresses []string) (string, error)
	// PublicCaller is whom a request to an endpoint open to anyone counts as
	// (Caller), as the server decides it behind the proxies it trusts: one
	// rule for every public endpoint, a page plugin's and any service's.
	PublicCaller func(request *http.Request) Caller
	// AddressHidden says whether an address a request was written down with
	// (AddressOf) is one everyone behind the same port mapping has — a
	// container network's gateway — and so says nothing of who came.
	AddressHidden func(address string) bool
	// Revocations are what the trusted catalogs revoked of the platform's
	// apps, as last read (AppRevocations).
	Revocations func(ctx context.Context) (AppRevocations, error)
	// CatalogPackage is an app on the app platform one of the trusted
	// catalogs lists (catalogID, appID: its manifest id), its package
	// downloaded and checked against the entry's SHA-256 — refused where the
	// server is older than the entry's oldest Leafen or nothing lists it.
	CatalogPackage func(ctx context.Context, catalogID, appID string) (CatalogPackage, error)
	// CatalogListed is what CatalogPackage would bring now, its Data left
	// out: the entry as the catalog was read last, nothing downloaded. One it
	// lists and this server can't install is answered too, beside the refusal.
	CatalogListed func(ctx context.Context, catalogID, appID string) (CatalogPackage, error)
	// GitHubPackage is the package of the kind asked (PackageKindServiceApp
	// or PackageKindPagePlugin) a GitHub repository's release holds, by the
	// address an administrator gave, downloaded — outside any catalog, so
	// unreviewed (GitHubPackage).
	GitHubPackage func(ctx context.Context, address, kind string) (GitHubPackage, error)
	// ReadsAsLeafen says whether a name passes for Leafen's own, letters drawn
	// alike and what doesn't show taken as the eye takes them.
	ReadsAsLeafen func(name string) bool
	// VersionChange is what installing version next does to an app installed
	// at version installed: "update", "downgrade" or "reinstall", one way
	// for every kind of app.
	VersionChange func(installed, next string) string
	// NeedsLeafen is the refusal of an app that installs on Leafen oldest and
	// later where this server is older, nil where it isn't: one way for every
	// kind of app, a prerelease of Leafen counting as its release.
	NeedsLeafen func(oldest string) *NeedsLeafen
	// BugReport drafts a report of a problem in Leafen itself for an agent of
	// the person userID's, connected to the server at address, as Leafen's
	// own endpoint's leafen_bug_report does, from that tool's input in JSON
	// to its draft in JSON (internal/bugreport's Input and Draft): a
	// service's own MCP endpoint offers the same tool. It posts nothing.
	BugReport func(ctx context.Context, userID, address string, input json.RawMessage) (json.RawMessage, error)
}

// Leaving is what goes out of Leafen, as whoever it reaches reads it: a call's
// address, headers and body, or the texts of a mail.
type Leaving struct {
	To          *url.URL
	Headers     map[string]string
	ContentType string
	Body        []byte
	Texts       []string
}

// CompanyGroup is one of the company's groups: its id, its name and how
// many people are in it — all of them from Checks.CompanyGroups, those among
// the people named from Checks.CompanyGroupsAmong —, who are read with
// Checks.Accounts (AccountsWanted.Groups).
type CompanyGroup struct {
	ID string
	// Name is what the group is shown by: its own name, and where another of
	// the groups answered with it has the same one, that of the sign-in
	// connection it comes through too, "Sales (Okta)". The server's own
	// groups come through none and keep theirs. It may change as another
	// group comes or a connection is renamed, as AccountsVersion does.
	Name string
	// Own is its own name alone, as its directory or administrators gave it:
	// what someone who types a group's name means, and two groups may share.
	Own     string
	Members int
}
