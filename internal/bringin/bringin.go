// Package bringin is the one promise by which something kept in a Leafen goes
// to another by a link: what a service lets others take, the file it goes in,
// and how a server that was given the link brings it in. Every service fills
// it (app.Service's BringIn), the pages too; an installed app fills it by its
// manifest, which the app platform reads for it. The server does the rest
// once for all of them: the link and its page, reading it from another server,
// the windows, the work that goes on through a restart, the undoing.
//
// Whoever makes a file may have made it by hand. So nothing in it is believed:
// not what it says it holds, not that something in it was allowed, not who
// made it. What may send or open something outside comes in shut, its address
// kept apart from what shows it (Held), and only someone here opens it.
package bringin

import (
	"context"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// The file: a ZIP with its entries stored, About first (AboutEntry), then each
// part's bytes whole (PartEntry).
const (
	Format         = "leafen.share"
	FormatVersion  = 1
	Extension      = ".leafenshare"
	FileMediaType  = "application/vnd.leafen.share+zip"
	AboutMediaType = "application/vnd.leafen.share+json"
	AboutEntry     = "leafen/share.json"
	PartEntry      = "leafen/parts/%d"

	// AboutMost bounds About, PartsMost and RolesMost what it lists.
	AboutMost = 1 << 20
	PartsMost = 50
	RolesMost = 50
)

// The kinds the services have now, "<service>.<what>".
const (
	KindPage      = "pages.page"
	KindWorkspace = "pages.workspace"
	KindChannel   = "messenger.channel"
	KindFiles     = "drive.files"
	KindApp       = "apps.app"
	KindSetup     = "apps.setup"
	KindPlugin    = "pages.plugin"
)

// About is what a file says of itself, and what a link answers before the
// file is asked for. It is shown as what the other server says, never acted
// on: each service looks at its part itself (Service.Look).
type About struct {
	Format        string `json:"format"`
	FormatVersion int    `json:"formatVersion"`
	// Leafen is the version that made it, NeedsLeafen the oldest that brings
	// all of it in.
	Leafen      string `json:"leafen"`
	NeedsLeafen string `json:"needsLeafen"`
	// Share names what is shared, the same each time its link's file is made anew, and Made when this file was.
	// Anyone can write another's: it finds what Leafen's list may have of it, and never makes it reviewed.
	Share string    `json:"share"`
	Made  time.Time `json:"made"`
	Title string    `json:"title"`
	Words string    `json:"words,omitempty"`
	// ShapeOnly says its content was left out.
	ShapeOnly bool   `json:"shapeOnly,omitzero"`
	Bytes     int64  `json:"bytes"`
	Parts     []Part `json:"parts"`
	Roles     []Role `json:"roles,omitempty"`
	// Joins are what stands between parts. No service makes one yet, and none
	// is brought in: the server says which couldn't be (LeftOut), and the
	// parts come in apart.
	Joins []Join `json:"joins,omitempty"`
}

// Part is one thing in a file. A kind this server doesn't know, or a later
// version of one it does, is left out and said, and the rest comes in.
type Part struct {
	N       int    `json:"n"`
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	// NeedsLeafen is the oldest Leafen that knows this kind at this version.
	NeedsLeafen string   `json:"needsLeafen,omitempty"`
	Title       string   `json:"title"`
	Needs       []Need   `json:"needs,omitempty"`
	Holds       Contents `json:"holds"`
	// Bytes and SHA256 are of the part's bytes as they came, counted again by
	// whoever gets them. With Kind and Version they are the part's
	// fingerprint (Fingerprint), which a review is of.
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Fingerprint names a part's content: the kind and version it is read as, and
// its bytes. What stands beside it in About — titles, words, the roles'
// names, what it says it holds and needs — isn't in it.
func Fingerprint(kind string, version int, sha256 string) string {
	return kind + "@" + strconv.Itoa(version) + ":" + sha256
}

// Need is what has to be here before a part comes in: a service that is on,
// or an app or a page plugin that is installed. One of the three is set.
type Need struct {
	Service string  `json:"service,omitempty"`
	App     *AppRef `json:"app,omitempty"`
	Plugin  *AppRef `json:"plugin,omitempty"`
}

// AppRef is an app, or a page plugin, by its manifest's id. Listed says Leafen's own list has
// it: it is installed from there whatever the file holds. Part is the part of
// the file that has its package, 0 for none.
type AppRef struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Listed  bool   `json:"listed,omitzero"`
	Part    int    `json:"part,omitzero"`
}

// Role stands where a person did. A part names it by RoleMark and its ID.
type Role struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RoleMark goes before a role's ID wherever a part's own format names a person by an ID.
const RoleMark = "role:"

// Join is something of one part's that works with another's.
type Join struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Version     int             `json:"version"`
	NeedsLeafen string          `json:"needsLeafen,omitempty"`
	Title       string          `json:"title"`
	From        JoinEnd         `json:"from"`
	To          JoinEnd         `json:"to"`
	Value       json.RawMessage `json:"value,omitempty"`
}

// JoinEnd is a part and, by the part's own ID for it, what in it.
type JoinEnd struct {
	Part int    `json:"part"`
	At   string `json:"at"`
}

// Contents is what a part holds, told before it is brought in.
type Contents struct {
	Counts []Count `json:"counts,omitempty"`
	// Risky are the files that could run on someone's computer. None is
	// brought in unless the person chose it (Bringing.Take).
	Risky []RiskyFile `json:"risky,omitempty"`
	// Shut is how many things come in shut, by what they are.
	Shut map[HeldWhat]int `json:"shut,omitempty"`
	// Inside is the same by its names, where they were asked for (Looking.Names).
	Inside Inside `json:"-"`
}

// Count is how many of something, by a name the screens have words for.
type Count struct {
	Of string `json:"of"`
	N  int    `json:"n"`
}

// RiskyFile is one of them, by its ID in the part.
type RiskyFile struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Bytes int64     `json:"bytes"`
	Why   RiskyKind `json:"why"`
}

// RiskyKind is why a file is risky.
type RiskyKind string

const (
	RiskyProgram RiskyKind = "program" // it runs: a program, an installer, a script
	RiskyMacro   RiskyKind = "macro"   // an office document with macros
	RiskyPacked  RiskyKind = "packed"  // an archive that has one of them, or can't be looked into
)

// Thing is what someone shares: a page, a workspace, a channel, a file or a
// folder, an app, an app's setup — by its kind and the service's own ID.
type Thing struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// Offer is what the share window shows before a link is made.
type Offer struct {
	Title string `json:"title"`
	// Goes is what would go, and Stays what stays behind.
	Goes  Contents `json:"goes"`
	Stays []Count  `json:"stays,omitempty"`
	// Roles are the people in it, each as the role it would go as.
	Roles []OfferedRole `json:"roles,omitempty"`
	// Shape says it can go without its content.
	Shape bool   `json:"shape"`
	Needs []Need `json:"needs,omitempty"`
}

// Standing is how a thing stands now. It is asked each time someone takes by
// a link, and again while they take, so it is read from what the service
// keeps of its changes, never from the content.
//
// Reach and Mark are compared with what they were, nothing more. Either may
// change more often than it says, and never less: one that stays the same
// while less may be seen goes on giving what was closed.
type Standing struct {
	// Public says anyone on the web sees it now, and that what they see is
	// what goes (Packing.Public). A kind whose web view is something else than what
	// goes is never public.
	Public bool
	// Reach changes when less of it may be had than before, by whoever By is
	// or, where it is public, by the web: closed, taken off the web, in the
	// trash, a property hidden, a file deleted.
	Reach string
	// Mark changes when packing it might give other bytes, and whenever Reach
	// does. "" for a kind that doesn't follow (Kind.Follows).
	Mark string
}

// OfferedRole is a person of the sharer's as the role that would go. The
// person never does: UserID is for the share window alone.
type OfferedRole struct {
	Role
	UserID string `json:"userId"`
}

// Packing is a part being made. The same content and the same roles give the
// same bytes each time: no time it was made at, nothing at random, everything
// in one order.
type Packing struct {
	By        account.Identity
	Thing     Thing
	ShapeOnly bool
	// Public says only what anyone on the web sees of it goes, of what By may
	// read. It is asked anew: one that isn't public any more is a *Refusal,
	// never packed as By reads it.
	Public bool
	// Out takes the part's bytes. It refuses what must not leave
	// (ErrLeaves), whichever service writes it.
	Out io.Writer
	// Role is the role a person goes as, by their account's ID: the same one
	// each time the same link's file is made.
	Role func(userID string) string
}

// Packed is what was put in it.
type Packed struct {
	Version     int
	NeedsLeafen string
	Title       string
	Holds       Contents
	Needs       []Need
}

// Place is somewhere a part may go.
type Place struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Within is where it is, as the person reads it: the workspace of a page, say.
	Within string `json:"within,omitempty"`
}

// Opened is a part's bytes, as they came.
type Opened interface {
	io.ReaderAt
	io.Closer
	Size() int64
}

// Looking is a part looked at before it is brought in.
type Looking struct {
	By   account.Identity
	Part Part
	Open func() (Opened, error)
	// Names asks for what is in it by name too (Contents.Inside). All of them are held at once, so a server that reads
	// what someone else made has it counted alone.
	Names bool
}

// Bringing is a part being brought in, one turn at a time. The same turn may
// be asked for again — the server stopped before it kept how the last one
// went —, and gives what it gave.
type Bringing struct {
	// ID is the bringing in's, the same for all its parts and turns: with
	// Part.N it names what this part made.
	ID string
	// By is who brings it in: the account alone, as the work goes on without
	// a request of theirs. What they may do is asked again each turn.
	By string
	// From is the server whose link it came by, its name and port as the
	// person saw them, "" for a file they had.
	From string
	Part Part
	Open func() (Opened, error)
	// Place is the Place.ID chosen, "" for a kind that has none.
	Place string
	// People are the accounts the roles were given to; a role with none is left empty.
	People map[string]string
	// Take are the RiskyFile.IDs the person chose to have.
	Take []string
	// Done are the parts that came in before this one.
	Done []Brought
	// State is what the last turn gave, nil at the first.
	State json.RawMessage
}

// Turn is how a turn went: one of End, Waits and State says what is next.
type Turn struct {
	State       json.RawMessage
	Done, Total int
	// Rest is how long to leave it before the next turn.
	Rest time.Duration
	// Waits is what it can't go on without: it is asked again once that may
	// have come.
	Waits *Need
	// WaitsAdministrator says an administrator has to do it, as an app's install.
	WaitsAdministrator bool
	End                *Brought
}

// Brought is a part that is in.
type Brought struct {
	N    int    `json:"n"`
	Kind string `json:"kind"`
	// Opens is the address it opens at, and Ref what the service finds it by again.
	Opens   string          `json:"opens"`
	Ref     json.RawMessage `json:"ref"`
	LeftOut []LeftOut       `json:"leftOut,omitempty"`
	// Unsaid is what it held past what its file said of it, nil for nothing.
	// The host counts it: no service sets it.
	Unsaid *Contents `json:"unsaid,omitempty"`
}

// LeftOut is what didn't come in, or not as it was.
type LeftOut struct {
	What  string     `json:"what"`
	Name  string     `json:"name,omitempty"`
	Count int        `json:"count,omitzero"`
	Why   meant.Line `json:"why"`
}

// HeldWhat is what a thing that came in shut is.
type HeldWhat string

const (
	HeldAutomation HeldWhat = "automation" // runs by itself: a database's automation, a workflow
	HeldSends      HeldWhat = "sends"      // a button's step that sends outside
	HeldFrame      HeldWhat = "frame"      // another site's screen, picture or file, or HTML
)

// HeldState is where it stands.
type HeldState string

const (
	HeldShut   HeldState = "shut"
	HeldOpen   HeldState = "open"
	HeldBarred HeldState = "barred" // the organization's settings keep it shut
	HeldBlank  HeldState = "blank"  // it has nowhere to send yet: it goes on once someone here says where
	HeldGone   HeldState = "gone"   // it isn't there any more, or someone here changed it
)

// Held is a thing that came in shut, as the window after shows it.
type Held struct {
	ID    string    `json:"id"`
	What  HeldWhat  `json:"what"`
	State HeldState `json:"state"`
	Name  string    `json:"name"`
	// Where is what it is in, and At the address that opens it.
	Where string `json:"where"`
	At    string `json:"at"`
	// To are the addresses, mail addresses and places outside this server it
	// goes to, as they are written, whole, none for one that sends nothing
	// outside; Sends what goes there. An automation or a button with any
	// stays shut even in a part Leafen reviewed.
	To    []string     `json:"to,omitempty"`
	Sends []meant.Line `json:"sends,omitempty"`
	// Unsaid says it may send somewhere outside that To can't name, as nobody
	// knows it before it runs. It stays shut as one with any To does.
	Unsaid bool `json:"unsaid,omitempty"`
	// Same is how many things this one line stands for: every frame of one site.
	Same int `json:"same"`
}

// Kind is a kind a service has.
type Kind struct {
	ID      string
	Version int
	// Reads are the earlier versions it still brings in.
	Reads []int
	// Placed says the person chooses where it goes (Service.Places).
	Placed bool
	// Administrator says only the server's administrator brings it in.
	Administrator bool
	// Follows says a link of it may give what it is now, not what it was when
	// the link was made: Stands tells cheaply that it changed.
	Follows bool
}

// Service is what a service fills. A service nothing of which goes to other
// Leafens leaves it empty; one that has kinds fills all of it
// (checkServiceBringIn).
type Service struct {
	Kinds []Kind

	// Offer says what would go, asked as the share window opens: with public,
	// what anyone on the web sees of it (Packing.Public). A *Refusal says why
	// they may not share it.
	Offer func(ctx context.Context, by account.Identity, thing Thing, shapeOnly, public bool) (Offer, error)
	// Stands says how it stands now. A *Refusal says By may not share it any
	// more, or it is gone: its link gives nothing until they may again.
	Stands func(ctx context.Context, by account.Identity, thing Thing) (Standing, error)
	// Pack writes a part, as By may read what it is of.
	Pack func(ctx context.Context, packing Packing) (Packed, error)

	// Places are where By may put a part of a kind, the likeliest first, found
	// by words where some are given.
	Places func(ctx context.Context, by account.Identity, kind, words string) ([]Place, error)
	// Look reads a part through and says what it truly holds. It keeps nothing.
	Look func(ctx context.Context, looking Looking) (Contents, error)
	// Bring brings a part in, a turn at a time. Nobody but the server sees
	// anything of it before End.
	Bring func(ctx context.Context, bringing Bringing) (Turn, error)

	// Held are the things of a part that came in shut, open ones too.
	Held func(ctx context.Context, by account.Identity, id string, brought Brought) ([]Held, error)
	// Open opens some of them for everyone, as By may. The server asks it by
	// itself for a part Leafen reviewed, in one place (bring_in_run.go): a
	// service brings every part in shut, and knows nothing of reviews.
	Open func(ctx context.Context, by account.Identity, id string, brought Brought, held []string) error
	// Close shuts some of them again for everyone, wherever they were copied
	// to since: what a review was taken back of, as an administrator chooses.
	// It deletes nothing, and what someone here made their own stays theirs.
	Close func(ctx context.Context, by account.Identity, id string, brought Brought, held []string) error
	// Undo puts away all a part brought in, to where the service's deleted
	// things wait, a turn at a time.
	Undo func(ctx context.Context, by string, id string, brought Brought, state json.RawMessage) (Turn, error)

	// Came are those of some things a request names or an answer has that came
	// in, or were made a copy of one that did, wherever they were moved since;
	// anything else is in none. An agent that
	// reads one of them has read what someone it doesn't work for wrote, and
	// asks its person before it sends anything outside. Parts are all that came
	// in of the service's kinds, put away since or not. With By, a thing has its
	// name as that person finds it, "" for one they may not open.
	Came func(ctx context.Context, by account.Identity, parts []PartIn, asked Asked) ([]Came, error)
}

// Asked are the things asked about: by their IDs, and by the names a list shows
// that gives no ID with them, where the service has such a list.
type Asked struct{ IDs, Names []string }

// PartIn is a part that is in: which bringing in it is of, and what it became.
type PartIn struct {
	Of      string
	Brought Brought
}

// Came is a thing that came in.
type Came struct {
	ID string
	// Of is the bringing in it came by, "" where that isn't kept.
	Of   string
	Name string
	// Shown is what of it is shown wherever it is listed: its name, a channel's
	// topic, what a workflow is said to do. One that may tell its reader to do
	// something is read as the thing itself (directions.In).
	Shown []string
}

// Refusal is a no with its reason, said as it is to whoever asked. Any other
// error is a read or a write that failed, which is tried again.
type Refusal struct {
	Code string
	Why  meant.Line
}

func (refusal *Refusal) Error() string { return "import refused: " + refusal.Code }
