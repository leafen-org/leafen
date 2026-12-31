package account

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// An app installed on the server acts as the person who uses it, and only
// once that person let it: the server's administrator installs an app, each
// person allows it, the first time they open it, the services it asks to
// use as them, and takes that back when they like. An app's request then
// goes the way a request of the person's own agent goes — under a
// connection of theirs, through the one border every key of theirs meets —
// and does there what they may, no more: never their sign-in, their keys and
// connections, the server's administration or an organization's, and
// nothing in an organization that takes no keys.

// App is the installed app a request came from.
type App struct {
	// ID names the app by the id its maker gave it ("app:com.example.leave"),
	// Name is what people call it.
	ID, Name string
}

// AppPages is the pages among the services an app asks to use; the others
// go by the name each is mounted with.
const AppPages = "pages"

// AppInvitations is what an app does as a person beside the services: it
// invites others to dates by mail, in the person's name and with their mail
// address, once they let it.
const AppInvitations = "invitations"

// AnywhereOutside stands, among the addresses an app would have something
// written in Leafen go to, for any on the internet: what an HTML file, or a
// packed one, may name. No site has it.
const AnywhereOutside = "https://anywhere.invalid/"

// AppMay is what an app may do in a service as a person.
type AppMay string

const (
	// AppReads reads what the person reads there.
	AppReads AppMay = "read"
	// AppChanges reads and changes what the person may there.
	AppChanges AppMay = "change"
)

// AppAccess is what an app may do as a person, by the service's name.
type AppAccess map[string]AppMay

// Covers says whether the access holds all of asked.
func (access AppAccess) Covers(asked AppAccess) bool {
	for service, may := range asked {
		if held := access[service]; held != may && held != AppChanges {
			return false
		}
	}
	return true
}

// Within is the access held to what asked names, for an app that asks for
// less than it did.
func (access AppAccess) Within(asked AppAccess) AppAccess {
	within := AppAccess{}
	for service, may := range access {
		if wanted, named := asked[service]; named {
			if may == AppChanges {
				may = wanted
			}
			within[service] = may
		}
	}
	return within
}

// String is the access as a connection keeps it: "drive:change pages:read".
func (access AppAccess) String() string {
	parts := make([]string, 0, len(access))
	for service, may := range access {
		parts = append(parts, service+":"+string(may))
	}
	slices.Sort(parts)
	return strings.Join(parts, " ")
}

// ReadAppAccess reads what String wrote; what it can't read is no access.
func ReadAppAccess(text string) AppAccess {
	access := AppAccess{}
	for _, part := range strings.Fields(text) {
		if service, may, found := strings.Cut(part, ":"); found && (AppMay(may) == AppReads || AppMay(may) == AppChanges) {
			access[service] = AppMay(may)
		}
	}
	return access
}

// AppRule is what a service says of a request an app makes on its routes as
// a person (app.Service's Apps).
type AppRule string

const (
	// AppClosed is never an app's: the service's administration, an
	// organization's, what is the person's alone. It is what a service that
	// says nothing says.
	AppClosed AppRule = ""
	// AppOpen is the app's to do once the person let it use the service:
	// to read, or to change too where the request changes anything.
	AppOpen AppRule = "open"
	// AppAsks is the app's only with the person's yes each time: what can't
	// be taken back, and what opens something to people outside. The service
	// words the question (app.Service's AppQuestion).
	AppAsks AppRule = "asks"
)

// AppQuestion is what an app's request would do, for its person to say yes
// or no to, in their language.
type AppQuestion struct {
	// Does is what it does and to what, as a title says it: "파일 영구 삭제 ·
	// ‘계약서.docx’". Details say more, a line each: whom it opens something
	// to and what they could do, the values it sets and those they replace.
	// Names in them are others' to choose: each is said on one line, no
	// longer than a name is.
	Does    string   `json:"does"`
	Details []string `json:"details,omitempty"`
	// Sent is what else the request sends that has no words of its own, as it
	// is sent, for a person who looks closer.
	Sent []string `json:"sent,omitempty"`
	// Effect is what a yes lets happen, where Does doesn't say it.
	Effect string `json:"effect,omitempty"`
	// Final is one that can't be undone.
	Final    bool   `json:"final,omitempty"`
	Language string `json:"language"`
	// Means is Does, Details and Effect by what each line means, for a
	// screen that says them in its person's language (internal/meant): the
	// sentences are Korean or English alone. A line without a meaning reads
	// as its sentence there.
	Means *meant.Question `json:"means,omitempty"`
	// Kind names what kind of change it is among the service's own, such as
	// "files.delete": an agent's person may then say yes for an hour
	// (app.Service's AgentAsks), to what of that kind the question names
	// (Hour). "" offers them this once alone.
	Kind string `json:"-"`
	// Always asks an agent's person each time, whatever their connection
	// says — one handed everything without asking too — and never for an
	// hour: installing an app on the server, say.
	Always bool `json:"-"`
	// Act names what Does says is done, whatever it is done to (meant.Line's
	// Act): Say sets it, and a service that words Does itself does.
	Act string `json:"-"`
}

// Reading is how much an agent is given of the things a request names, and of
// those its answer has besides (app.Service's AgentReads).
type Reading int

const (
	// ReadsAll is their words, of both.
	ReadsAll Reading = iota
	// ReadsNamed is the words of what the request names; anything else in its
	// answer is there by its name.
	ReadsNamed
	// ReadsNames is their names alone, of both.
	ReadsNames
)

// OutsidePlace is a place outside the server a request would send to: what it
// is told apart by, and as a person reads it (app.Service's AgentSends).
type OutsidePlace struct {
	ID   string
	Name string
	// Address says it is a web address, whole, that the server reads as the
	// request is kept: a link's preview.
	Address bool
	// Told says it is such an address, which the server sends word to from
	// then on.
	Told bool
	// Kept says it is a file or a folder that people from outside open.
	Kept bool
	// Shown says it is what such people are shown of someone or of the whole
	// place: a profile, a workspace's name.
	Shown bool
	// Opened says it is someone from outside, whom what is here is opened to,
	// by their address.
	Opened bool
	// Taken says it is a link that gives whoever has it what is there now
	// (Checks.GivenNow).
	Taken bool
	// Passed says it is where an app runs that is told what is written, by the
	// address it is told at: the server's own is no place outside.
	Passed bool
	// Runs is an app's action that may send outside by itself.
	Runs *OutsideRun
	// App says it is an app put on here, which is handed what is written: its
	// maker's server keeps it, or its code asks addresses of its own.
	App bool
	// By names the workflows that are on and send there, where the request sets
	// them off; "" where it sends there itself.
	By string
}

// OutsideRun is an app's action an agent has run, which reaches outside the
// server: whom it goes to is among what it is given.
type OutsideRun struct {
	App, AppName, Action, Name string
	Input                      []byte
	// Seen says it sends nothing itself: people from outside come to the app.
	Seen bool
	// Asks says the app words a question of its own for each run, on a
	// connection that asks.
	Asks bool
}

// Hour names what a yes for an hour to the question is to, "" where it is
// asked each time: what its first line says is done (meant.Hour), so the
// name a person reads and what goes ahead by their yes are one.
func (question AppQuestion) Hour() string {
	if question.Always {
		return ""
	}
	return meant.Hour(question.Kind, question.Act, question.Final)
}

// Say has a question say its lines: as sentences in language, and by what
// each means.
func (question *AppQuestion) Say(language string, does meant.Line, details, effect []meant.Line) {
	question.Does, question.Act, question.Details, question.Effect = does.In(language), does.Act(), nil, ""
	for _, line := range details {
		question.Details = append(question.Details, line.In(language))
	}
	said := make([]string, 0, len(effect))
	for _, line := range effect {
		said = append(said, line.In(language))
	}
	question.Effect = strings.Join(said, " ")
	question.Means = meant.Asked(does, details, effect)
}

// Key names a question by all it says: a yes is to that, and a request that
// would ask something else by then asks anew.
func (question AppQuestion) Key() string {
	said, _ := json.Marshal(question)
	sum := sha256.Sum256(said)
	return hex.EncodeToString(sum[:])
}

// AppRefusal is a service's own refusal of a request it was asked to word the
// question for (app.Service's AppQuestion): one it would refuse whatever the
// person said. It is the request's answer, and they aren't asked.
type AppRefusal struct {
	Status int
	// Body is the answer, in the service's own form, sent as JSON.
	Body any
}

func (AppRefusal) Error() string { return "the service refuses it" }

// AppService is a service an app may ask a person to let it use. Says,
// where set, is what letting an app do that much there means, beyond reading
// or changing as the person — a line they read before they let it; none for
// nothing more.
type AppService struct {
	Name, Title string
	Says        func(may AppMay) meant.Line
}

// AppWorkspace is a workspace of the pages an app reaches as a person.
type AppWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Member says the person is one of the workspace's own people there:
	// its owner, or a member who isn't limited to some pages. A guest, or a
	// member limited to the pages shared with them, is not — what is meant
	// for all of a workspace's people isn't theirs to see. It is told with
	// each workspace so an app needn't ask the members list of every one.
	Member bool `json:"member"`
}

// AppCall is a request an app makes as a person.
type AppCall struct {
	App App
	// Person is who it acts as, as the request it is made for carries them:
	// what an agent's key does through an app is held to that key's grade too.
	Person Identity
	// For is that request; its answer names the server by the address it came to.
	For *http.Request
	// Method and Target are the request's: Target an address of the server's
	// own, its path as it stands (PlainPath), under the pages' API or a service.
	Method, Target string
	Header         http.Header
	Body           []byte
	// Yes is the question the person said yes to (AppQuestion.Key), "" for
	// a request they haven't been asked about.
	Yes string
}

// AppAnswer is what an app's request was answered.
type AppAnswer struct {
	Status int
	Header http.Header
	Body   []byte
	// Asks is the question the request waits on, nothing done: it goes on
	// once made again with the person's yes to it.
	Asks *AppQuestion
}

// AppFile is a file's bytes an app reads as a person (Apps' File).
type AppFile struct {
	Status int
	// Header says what the bytes are: their Content-Type, Content-Length,
	// Content-Disposition, Content-Range, Accept-Ranges, ETag, Last-Modified,
	// Cache-Control, Content-Security-Policy and X-Content-Type-Options.
	Header http.Header
	// Body is the bytes as they are read, or the refusal of a status that
	// isn't 2xx in the pages' error form. Closing it ends the read; its
	// reader closes it.
	Body io.ReadCloser
}

var (
	// ErrAppNotAllowed is a request to a service its person hasn't let the app use.
	ErrAppNotAllowed = errors.New("the person hasn't let this app use it")
	// ErrAppNoService is a request no service that takes apps' answers.
	ErrAppNoService = errors.New("no service that takes apps' requests answers this path")
	// ErrAppUnasked is a request a service says is asked about (AppAsks)
	// that needs no question this time — it opens nothing to anyone, or
	// couldn't be made anyway —: it goes on to the service's handler.
	ErrAppUnasked = errors.New("nothing to ask about")
	// ErrAppNoWay is a person no app may act as now: their account may not
	// act, or their organization's sign-in rule holds their keys.
	ErrAppNoWay = errors.New("no app may act as this person now")
)

// Apps are how the platform's apps act as people.
type Apps struct {
	// Services are the pages and the mounted services that take apps'
	// requests and answer now, each by its name and title.
	Services func(ctx context.Context) []AppService
	// Off is a mounted service that takes apps' requests and is off, by its
	// name, as Services gives it once it is on.
	Off func(name string) (AppService, bool)
	// Allowed is what a person lets an app do now, false when they let it
	// nothing. Nothing, and true, is what they let it held back until they are
	// asked again (the server's app.Service.AppOutgrown).
	Allowed func(ctx context.Context, appID, userID string) (AppAccess, bool, error)
	// Everyone is what each person lets an app do, by their account's ID, as
	// they let it and whatever holds it back now: of those who may act now.
	Everyone func(ctx context.Context, appID string) (map[string]AppAccess, error)
	// Workspaces are the pages' workspaces an app reaches as the person,
	// which the pages' API is asked by; none where they haven't let it use
	// the pages.
	Workspaces func(ctx context.Context, appID, userID string) ([]AppWorkspace, error)
	// Allow lets an app do what access says as the person, in place of what
	// they let it before. The platform calls it only for a person who
	// pressed it on their own screen.
	Allow func(ctx context.Context, app App, userID string, access AppAccess) error
	// Keep holds what everyone let an app do to what its new version asks
	// for: what it asks for no longer, a later one asks them for again.
	Keep func(ctx context.Context, appID string, asked AppAccess) error
	// End takes back what a person let an app do, or everyone with userID
	// "", as the app is removed.
	End func(ctx context.Context, appID, userID string) error
	// Changed tells everyone's open screens that the installed apps, or who
	// may use them, changed: what they list is read again. It doesn't wait.
	Changed func()
	// Call makes an app's request. A refusal of the service's or the
	// server's is its answer, in the service's own error form; an answer
	// longer than 1 MiB is one of status 413, never the part that fit. The
	// request ends with ctx.
	Call func(ctx context.Context, call AppCall) (AppAnswer, error)
	// ServiceAt names the service a request's path goes to, "" for none that takes apps' requests.
	ServiceAt func(path string) string
	// File reads a file's bytes as Call would make the request, under the
	// same rules: a GET of a file's own address under the pages' API
	// (/api/leafen/v1/files/{id}, its query as the route takes it — a
	// picture's width w, say), with a Range header if it likes. The file is
	// one its person may download, and its organization didn't turn the app
	// off in its pages; the bytes go on as they are read, never held whole,
	// however large the file, until the body is closed or ctx ends. It
	// asks nothing. Another request is ErrAppNoService.
	File func(ctx context.Context, call AppCall) (AppFile, error)
}
